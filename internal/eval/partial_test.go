package eval

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A row's partial credit is the subtests that passed out of those the fixture declares, so
// an answer that dies halfway is charged for the cases it never reached.
func TestPatchCountsTheCasesAnAnswerPasses(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs go test per case")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "verify_test.go.txt"), []byte(`package main

import (
	"strconv"
	"testing"
)

func TestDouble(t *testing.T) {
	for _, n := range []int{1, 2, 3, 4} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			if got := Double(n); got != 2*n {
				t.Errorf("Double(%d) = %d", n, got)
			}
		})
	}
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	const head = "package main\n\nfunc Double(n int) int {\n"
	for _, tc := range []struct {
		name, code string
		outcome    Outcome
		passed     int
	}{
		{"every case", head + "\treturn 2 * n\n}\n", Pass, 4},
		{"some cases", head + "\tif n > 3 {\n\t\treturn 0\n\t}\n\treturn 2 * n\n}\n", FailTest, 3},
		{"a panic after two", head + "\tif n == 3 {\n\t\tpanic(n)\n\t}\n\treturn 2 * n\n}\n", FailTest, 2},
		{"does not compile", head + "}\n", FailCompile, 0},
		{"no code", "", FailEmpty, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Patch{Dir: dir, TestFile: "verify_test.go.txt", Cases: 4}
			outcome, detail, passed := scorePatch(context.Background(), p, tc.code)
			if outcome != tc.outcome || passed != tc.passed {
				t.Errorf("scored %q with %d of 4 (%s), want %q with %d", outcome, passed, detail, tc.outcome, tc.passed)
			}
			if tc.outcome == FailCompile && detail == "" {
				t.Error("a build error lost its text on the way through the event stream")
			}
			p.Cases = 0
			if outcome, _, passed := scorePatch(context.Background(), p, tc.code); outcome != tc.outcome || passed != 0 {
				t.Errorf("with no cases declared: %q with %d, want %q and no credit", outcome, passed, tc.outcome)
			}
		})
	}
}
