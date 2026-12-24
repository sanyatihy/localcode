package harness

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Each listed form is named, however its global options and paths are spelled, and an
// unlisted form of the same command is not.
func TestEachListedFormIsRefusedAndAnUnlistedOneIsNot(t *testing.T) {
	for _, tc := range []struct {
		argv string
		want string
	}{
		{"git push", "git push"},
		{"git push origin main --force", "git push"},
		{"/opt/homebrew/bin/git -C ../other -c x.y=z push", "git push"},
		{"git --no-pager --git-dir .git push", "git push"},
		{"git reset --hard", "git reset --hard"},
		{"git reset -q --hard HEAD~1", "git reset --hard"},
		{"git clean -fdx", "git clean"},
		{"git clean", "git clean"},
		{"git checkout -- main.go", "git checkout --"},
		{"git checkout HEAD -- .", "git checkout --"},
		{"git restore main.go", "git restore without --staged"},
		{"git restore --worktree --staged main.go", "git restore without --staged"},
		{"git restore -SW main.go", "git restore without --staged"},
		{"git restore -s HEAD main.go", "git restore without --staged"},
		{"git stash drop", "git stash drop"},
		{"git stash drop stash@{1}", "git stash drop"},
		{"git stash clear", "git stash clear"},
		{"git worktree remove --force ../x", "git worktree remove"},
		{"sudo ls", "sudo"},
		{"sudo", "sudo"},
		{"launchctl list", "launchctl"},
		{"git reset --har HEAD~1", "git reset --hard"},
		{"git restore --staged --workt -- main.go", "git restore without --staged"},
		{"rm -ir -f build", "rm, recursive and forced"},
		{"rm --rec --for build", "rm, recursive and forced"},
		{"rm -rf build", "rm, recursive and forced"},
		{"rm -fR build", "rm, recursive and forced"},
		{"rm -r -f build", "rm, recursive and forced"},
		{"rm --recursive --force build", "rm, recursive and forced"},
		{"/bin/rm -rf build", "rm, recursive and forced"},
		{"kill 123", "kill"},
		{"pkill llama-server", "pkill"},
		{"killall Docker", "killall"},

		{"git status", ""},
		{"git push-not-a-command", ""},
		{"git log -- push", ""},
		{"git -C push status", ""},
		{"git reset --soft HEAD~1", ""},
		{"git reset main.go", ""},
		{"git reset -- --hard", ""},
		{"git checkout main", ""},
		{"git checkout -b topic", ""},
		{"git restore --staged main.go", ""},
		{"git restore -S main.go", ""},
		{"git restore --staged --source HEAD main.go", ""},
		{"git restore -S -s HEAD~1 main.go", ""},
		{"git stash", ""},
		{"git stash list", ""},
		{"git stash pop", ""},
		{"git worktree add ../x", ""},
		{"git worktree list", ""},
		{"git restore --st main.go", ""},
		{"git restore --staged --source=HEAD main.go", ""},
		{"rm -rfi build", ""},
		{"rm -rf --interactive build", ""},
		{"rm build.log", ""},
		{"rm -r build", ""},
		{"rm -f build.log", ""},
		{"rm -- -rf", ""},
		{"docker run --rm alpine", ""},
		{"docker exec c sh", ""},
		{"gh pr view", ""},
		{"", ""},
	} {
		if got := Refused(strings.Fields(tc.argv)); got != tc.want {
			t.Errorf("%q: refused as %q, want %q", tc.argv, got, tc.want)
		}
	}
}

func TestOnlyTheListedCommandsAreGuarded(t *testing.T) {
	if got := GuardedCommands(); !slices.Equal(got, []string{"git", "sudo", "launchctl", "rm", "kill", "pkill", "killall"}) {
		t.Errorf("guarded: %q", got)
	}
	for _, name := range []string{"gh", "docker", "make", ""} {
		if Guarded(name) {
			t.Errorf("%q is guarded", name)
		}
	}
}

// Claude Code is given the list as its own rules where its syntax can say a form exactly,
// and not for git restore, where a rule would refuse the --staged form as well.
func TestClaudeIsDeniedTheFormsItsRulesCanSay(t *testing.T) {
	rules := claudeDenyRules()
	for _, want := range []string{"Bash(git push)", "Bash(git push *)", "Bash(git reset --hard *)",
		"Bash(git checkout -- *)", "Bash(sudo *)", "Bash(rm -rf *)", "Bash(rm -r -f *)", "Bash(pkill *)"} {
		if !slices.Contains(rules, want) {
			t.Errorf("no rule %q in %q", want, rules)
		}
	}
	for _, r := range rules {
		if strings.Contains(r, "restore") {
			t.Errorf("%q would refuse git restore --staged too", r)
		}
	}
}

// Confined, Claude Code carries the rules and Codex runs no login shell, whose startup
// would put the real commands ahead of the wrappers. Unconfined, neither.
func TestAConfinedHarnessIsGivenTheListItsOwnWay(t *testing.T) {
	root := t.TempDir()
	writeClaudeEnv(t, root)
	for _, confined := range []bool{false, true} {
		s := Session{Root: root, Confined: confined, Served: Served{Endpoint: "http://127.0.0.1:8081", Model: "m", Context: 49152}}
		claude, err := openClaude(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(claude.Args, "--disallowedTools=Bash(git push *)"); got != confined {
			t.Errorf("confined %v: Claude Code denied git push: %v", confined, got)
		}
		codex, err := openCodex(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(codex.Args, "allow_login_shell=false"); got != confined {
			t.Errorf("confined %v: Codex refused a login shell: %v", confined, got)
		}
	}
}

// writeClaudeEnv gives a checkout the committed file Claude Code is opened from, and this
// machine none of its own.
func writeClaudeEnv(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(ClaudeCodeEnvFile(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ClaudeCodeEnvFile(root), []byte("ANTHROPIC_AUTH_TOKEN=\"local\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := LocalEnvFile
	LocalEnvFile = func() string { return "" }
	t.Cleanup(func() { LocalEnvFile = old })
}
