package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Patch tasks hand the model broken code and check the answer by compiling it and
// running a test it never sees. That is the strongest deterministic signal available
// here: no string matching against a reference solution, so any correct fix passes
// and a plausible-looking wrong one does not.
// Fixture sources carry a .txt suffix so the go tool does not compile them as part
// of this module. They are deliberately broken — left as .go, `go test ./...` on this
// repo would build and fail them, and the gate that proves the scorer works would be
// permanently red for the wrong reason.
type Patch struct {
	Dir      string `json:"-"`         // fixture directory, filled in at load
	Source   string `json:"source"`    // file the model must rewrite, e.g. broken.go.txt
	TestFile string `json:"test_file"` // unseen test run against the answer, e.g. verify_test.go.txt

	// Cases is how many subtests the unseen test runs, for a fixture that gives partial
	// credit. Declared rather than counted from the run, because an answer that panics or
	// hangs reports only the subtests it reached. Zero gives none.
	Cases int `json:"cases,omitempty"`

	// Stages make one long task fail fast: each is asked in turn in one conversation and its
	// tests run on that reply, and the first that fails ends the task. Cases is then the
	// number of stages, and credit is how many were passed. The first is the task's own
	// message.
	Stages []Stage `json:"stages,omitempty"`
	Run    string  `json:"-"` // the -run pattern of the stage being graded
}

// Stage is one step of a staged task: what is asked, and which of the hidden tests grade it,
// as a pattern for go test -run. The tests of the stages before it belong in the pattern too.
type Stage struct {
	Ask string `json:"ask"`
	Run string `json:"run"`
}

var fenceRE = regexp.MustCompile("(?s)```(?:go|golang)?\\s*\n(.*?)```")

// extractCode pulls Go source out of a reply. Models wrap code in fences most of the
// time and occasionally do not, so both are accepted — refusing unfenced code would
// score a formatting habit as a wrong answer.
func extractCode(reply string) string {
	if m := fenceRE.FindStringSubmatch(reply); len(m) == 2 {
		return strings.TrimSpace(m[1])
	}
	return strings.TrimSpace(reply)
}

// runPatch writes the model's code beside the unseen test and runs `go test`.
// Compilation failure and test failure are reported apart: one is the model
// producing invalid Go, the other is it producing Go that is wrong.
func runPatch(ctx context.Context, p Patch, code string) (Outcome, string) {
	outcome, detail, _ := scorePatch(ctx, p, code)
	return outcome, detail
}

// scorePatch is runPatch with the number of the fixture's subtests the answer passed, which
// is zero for a fixture that declares no cases.
func scorePatch(ctx context.Context, p Patch, code string) (Outcome, string, int) {
	if code == "" {
		return FailEmpty, "no code in reply", 0
	}
	work, err := os.MkdirTemp("", "localcode-patch-")
	if err != nil {
		return FailServer, fmt.Sprintf("tempdir: %v", err), 0
	}
	defer func() { _ = os.RemoveAll(work) }()

	testSrc, err := os.ReadFile(filepath.Join(p.Dir, p.TestFile))
	if err != nil {
		return FailServer, fmt.Sprintf("fixture test unreadable: %v", err), 0
	}
	const gomod = "module localcodepatch\n\ngo 1.26\n"
	// Written under fixed .go names: the fixture keeps a .txt suffix to stay out of
	// this module, but the scratch module needs real Go filenames to compile.
	writes := map[string][]byte{
		"go.mod":         []byte(gomod),
		"answer.go":      []byte(code),
		"verify_test.go": testSrc,
	}
	for name, data := range writes {
		if err := os.WriteFile(filepath.Join(work, name), data, 0o644); err != nil {
			return FailServer, fmt.Sprintf("write %s: %v", name, err), 0
		}
	}

	// Bounded: a model can emit code that compiles and then loops forever. That is a
	// failed answer, not a broken harness, so it is scored rather than fatal.
	runCtx, cancel := context.WithTimeout(ctx, patchTestBudget)
	defer cancel()
	var flags []string
	if p.Run != "" {
		flags = []string{"-run", p.Run}
	}
	return grade(runCtx, work, p.Cases, patchTestBudget, flags...)
}

// grade runs the tests in dir and scores them, with the subtests that passed when the fixture
// counts any. budget is what ctx was given, named for the detail.
func grade(ctx context.Context, dir string, cases int, budget time.Duration, flags ...string) (Outcome, string, int) {
	if cases > 0 {
		flags = append(flags, "-json")
	}
	out, err := goTest(ctx, dir, flags...)
	passed := 0
	if cases > 0 {
		out, passed = readTestEvents(out)
		passed = min(passed, cases)
	}
	switch {
	case err == nil:
		return Pass, "", passed
	case ctx.Err() != nil:
		return FailTest, fmt.Sprintf("test run exceeded %s (likely non-terminating)", budget), passed
	case isBuildFailure(out):
		// Kept apart from a test failure: one is invalid Go, the other is Go that is wrong. In
		// a module, the packages that did build keep what they passed.
		return FailCompile, truncate(firstUseful(string(out)), 200), passed
	}
	return FailTest, truncate(firstUseful(string(out)), 200), passed
}

// readTestEvents turns `go test -json` back into the text the plain run prints, less the
// lines that only say a test started, and counts the subtests that passed. A line that is
// not an event, as a build error on stderr is not, is kept as it stands.
func readTestEvents(events []byte) (text []byte, passed int) {
	for _, line := range bytes.SplitAfter(events, []byte("\n")) {
		var e struct{ Action, Test, Output string }
		if json.Unmarshal(line, &e) != nil {
			text = append(text, line...)
			continue
		}
		if e.Action == "pass" && strings.Contains(e.Test, "/") {
			passed++
		}
		if !strings.HasPrefix(e.Output, "=== ") {
			text = append(text, e.Output...)
		}
	}
	return text, passed
}

// patchTestBudget bounds one scored answer. Well above the seconds a fixture's own tests
// take, and short enough that a non-terminating answer costs a minute rather than a sweep.
const patchTestBudget = 90 * time.Second

// firstUseful skips go's noise lines and the lines that only name a test, so the recorded
// detail is the actual error.
func firstUseful(s string) string {
	for _, line := range strings.Split(s, "\n") {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(l, "#") || l == "FAIL" || strings.HasPrefix(l, "ok ") ||
			strings.HasPrefix(l, "--- PASS") || strings.HasPrefix(l, "PASS") || strings.HasPrefix(l, "--- FAIL") {
			continue
		}
		return l
	}
	return strings.TrimSpace(s)
}
