package eval

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tasks with partial credit are held to the rule the ranking suite is: a correct answer
// passes every case and a near miss does not. The answers are files because they are long, and
// each near miss is one edit to the correct one, so what it gets wrong is the edit.
type nearMiss struct{ label, from, to string }

func edited(t *testing.T, correct string, m nearMiss) string {
	t.Helper()
	if n := strings.Count(correct, m.from); n != 1 {
		t.Fatalf("%s: its edit matches %d places, want 1", m.label, n)
	}
	return strings.Replace(correct, m.from, m.to, 1)
}

// A staged near miss fails at a known stage and passes every stage before it.
func TestTheStagedSheetDiscriminates(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs go test per stage")
	}
	task, err := LoadTask(filepath.Join("..", "..", "tasks", "graded", "sheet", "task.json"))
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join("testdata", "graded", "sheet.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	correct := string(body)
	broken, err := os.ReadFile(filepath.Join(task.Patch.Dir, task.Patch.Source))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		miss  nearMiss
		fails int // the stage it first fails; 0 for a correct answer
	}{
		{nearMiss{"is correct", "", ""}, 0},
		{nearMiss{"is the file as given", "", ""}, 1},
		{nearMiss{"takes a cycle for a zero", "return Value{Err: Cycle}", "return Value{}"}, 2},
		{nearMiss{"evaluates again whatever it read", "if c.known {", "if false {"}, 3},
		{nearMiss{"brings everything it read up to date", "\t\t\t\tsame = false\n\t\t\t\tbreak\n", "\t\t\t\tsame = false\n"}, 3},
		{nearMiss{"compares from right to left", "left = &expr{op: op, args: []*expr{left, p.sum()}}", "left = &expr{op: op, args: []*expr{left, p.compare()}}"}, 4},
		{nearMiss{"reads a range by column", "for r := min(r1, r2); r <= max(r1, r2); r++ {\n\t\t\tfor c := min(c1, c2); c <= max(c1, c2); c++ {",
			"for c := min(c1, c2); c <= max(c1, c2); c++ {\n\t\t\tfor r := min(r1, r2); r <= max(r1, r2); r++ {"}, 5},
		{nearMiss{"folds the case of cells but not of IF, SUM and corners", "return strings.ToUpper(p.text[from:p.at])", "return p.text[from:p.at]"}, 6},
	} {
		t.Run(tc.miss.label, func(t *testing.T) {
			t.Parallel()
			code := correct
			switch {
			case tc.miss.label == "is the file as given":
				code = string(broken)
			case tc.miss.from != "":
				code = edited(t, correct, tc.miss)
			}
			for i, stage := range task.Patch.Stages {
				p := *task.Patch
				p.Stages, p.Run = nil, stage.Run
				got, detail, _ := scorePatch(context.Background(), p, code)
				if want := i+1 == tc.fails; (got != Pass) != want {
					t.Errorf("stage %d scored %q (%s)", i+1, got, detail)
				}
				if got != Pass {
					break
				}
			}
		})
	}
}

func TestGradedFixturesDiscriminate(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs go test per case")
	}
	misses := map[string][]nearMiss{
		"txn-store": {
			{"forgets that a read conflicts", "wrote || t.reads[key]", "wrote"},
			{"counts a deletion of nothing as a change", "if v == nil && s.at(k, s.now) == nil {", "if false {"},
			{"loses a savepoint it returned to", "t.saves = t.saves[:i+1]", "t.saves = t.saves[:i]"},
			{"keeps every version", "defer s.prune()", ""},
		},
	}
	paths, err := DiscoverTasks(filepath.Join("..", "..", "tasks", "graded"))
	if err != nil || len(paths) != len(misses)+1 {
		t.Fatalf("%d graded tasks against %d checked here and the staged one (%v)", len(paths), len(misses), err)
	}
	for _, path := range paths {
		task, err := LoadTask(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(task.Patch.Stages) > 0 {
			continue // TestTheStagedSheetDiscriminates
		}
		t.Run(task.ID, func(t *testing.T) {
			t.Parallel()
			body, err := os.ReadFile(filepath.Join("testdata", "graded", task.ID+".go.txt"))
			if err != nil {
				t.Fatal(err)
			}
			correct := string(body)
			if got, detail, n := scorePatch(context.Background(), *task.Patch, correct); got != Pass || n != task.Patch.Cases {
				t.Fatalf("a correct answer scored %q with %d of %d (%s)", got, n, task.Patch.Cases, detail)
			}
			broken, err := os.ReadFile(filepath.Join(task.Patch.Dir, task.Patch.Source))
			if err != nil {
				t.Fatal(err)
			}
			if got, _, _ := scorePatch(context.Background(), *task.Patch, string(broken)); got != FailTest {
				t.Errorf("the file as given scored %q: it must compile and fail", got)
			}
			for _, m := range misses[task.ID] {
				got, detail, n := scorePatch(context.Background(), *task.Patch, edited(t, correct, m))
				if got != FailTest || n == 0 {
					t.Errorf("the answer that %s scored %q with %d (%s), want a failed test and some credit", m.label, got, n, detail)
				}
			}
		})
	}
}

func TestTheModuleForHarnessesDiscriminates(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs go test per case")
	}
	loaded, err := LoadTask(filepath.Join("..", "..", "tasks", "harness", "ledger", "task.json"))
	if err != nil {
		t.Fatal(err)
	}
	task, err := Tier2From(loaded)
	if err != nil {
		t.Fatal(err)
	}
	correct := map[string]string{}
	root := filepath.Join("testdata", "module", "ledger")
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := os.ReadFile(path)
		rel, _ := filepath.Rel(root, path)
		correct[strings.TrimSuffix(rel, ".txt")] = string(body)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	score := func(t *testing.T, writes map[string]string) Result {
		t.Helper()
		res, _, err := RunTier2(context.Background(), &fakeDriver{name: "fake", writes: writes}, task, Conditions{Desk: unattended(t)})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	t.Run("answers", func(t *testing.T) {
		t.Parallel()
		if got := score(t, nil); got.Outcome != FailTest || got.CasesPassed > task.Cases/4 {
			t.Errorf("the module as given scored %q with %d of %d: it must compile and fail most", got.Outcome, got.CasesPassed, task.Cases)
		}
		if got := score(t, correct); got.Outcome != Pass || got.CasesPassed != task.Cases {
			t.Errorf("a correct answer scored %q with %d of %d (%s)", got.Outcome, got.CasesPassed, task.Cases, got.Detail)
		}
	})
	for file, m := range map[string]nearMiss{
		"money/money.go":       {"allows commas anywhere", `(\d+|\d{1,3}(,\d{3})+)`, `(\d[\d,]*)`},
		"rates/rates.go":       {"rounds every half away from zero", "(c == 0 && q.Bit(0) == 1)", "c == 0"},
		"store/store.go":       {"takes a longer name for one below", `strings.HasPrefix(p.Account, account+":")`, "strings.HasPrefix(p.Account, account)"},
		"importer/importer.go": {"imports what comes before the mistake", "next := s.Clone()", "next := s"},
		"report/report.go":     {"counts the first day as already there", "first-1)", "first)"},
	} {
		t.Run(m.label, func(t *testing.T) {
			t.Parallel()
			writes := map[string]string{}
			for name, body := range correct {
				writes[name] = body
			}
			writes[file] = edited(t, correct[file], m)
			if got := score(t, writes); got.Outcome != FailTest || got.CasesPassed < task.Cases/2 || got.CasesPassed == task.Cases {
				t.Errorf("scored %q with %d of %d, want a failed test that keeps the rest", got.Outcome, got.CasesPassed, task.Cases)
			}
		})
	}
}
