package eval

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Module is a fixture of several files, which only a harness can be given. Two trees, both
// with every file named as it is staged plus .txt, for the reason Patch gives: the module as
// it is handed over, and the tests that grade it.
type Module struct {
	Dir   string `json:"-"`
	Tree  string `json:"tree"`
	Tests string `json:"tests"`
	Cases int    `json:"cases"` // subtests the hidden tests run, as Patch.Cases
}

// copyTree writes a fixture tree into dir under its real names, and returns what it wrote.
func copyTree(tree, dir string) ([]string, error) {
	var wrote []string
	err := filepath.WalkDir(tree, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(tree, path)
		if err != nil {
			return err
		}
		name, ok := strings.CutSuffix(rel, ".txt")
		if !ok {
			return fmt.Errorf("%s: a fixture's file is named with .txt after its real name", path)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// The grader runs outside the harness's sandbox, so a link the harness left in the
		// module would carry this write, or a directory made for it, wherever it points.
		// Checked before anything is made.
		for at := name; at != "."; at = filepath.Dir(at) {
			if info, err := os.Lstat(filepath.Join(dir, at)); err == nil && info.Mode()&fs.ModeSymlink != 0 {
				return fmt.Errorf("%s is a link, and the module's own file goes there", at)
			}
		}
		to := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		wrote = append(wrote, name)
		return os.WriteFile(to, body, 0o644)
	})
	return wrote, err
}

// dropTests removes every test in dir. A module is graded by the hidden tests alone: one the
// harness wrote may share a name with one of them, and would then fail the build of an answer
// that is right.
func dropTests(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		return os.Remove(path)
	})
}
