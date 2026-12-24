package harness

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Every harness sends an effort of its own, and a model refuses one it does not have. Only the
// model whose levels are known here is given one, the one the node serves, and the user's
// arguments come after it.
func TestEveryHarnessAsksQwen4ForTheServedEffort(t *testing.T) {
	for model, want := range map[string]bool{"Qwen4-35B-A3B-UD-Q4_K_M.gguf": true, "Qwen3.8-27B-Q4_K_M.gguf": false} {
		s := Session{Served: Served{Endpoint: "http://127.0.0.1:8081", Model: model, Context: 49152}}
		codex, err := openCodex(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(codex.Args, `model_reasoning_effort="xhigh"`); got != want {
			t.Errorf("%s: Codex given xhigh %v, want %v", model, got, want)
		}
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Dir(ClaudeCodeEnvFile(root)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ClaudeCodeEnvFile(root), []byte("ANTHROPIC_AUTH_TOKEN=\"local\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		defer func(f func() string) { LocalEnvFile = f }(LocalEnvFile)
		LocalEnvFile = func() string { return "" }
		claude, err := openClaude(Session{Root: root, Served: s.Served})
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(claude.Args, "--effort=xhigh"); got != want {
			t.Errorf("%s: Claude Code given xhigh %v, want %v (%q)", model, got, want, claude.Args)
		}
		pi, err := openPi(s)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.Index(pi.Args, "--thinking")
		if got := i >= 0 && pi.Args[i+1] == "xhigh"; got != want {
			t.Errorf("%s: Pi given xhigh %v, want %v (%q)", model, got, want, pi.Args)
		}
	}
}

// A reply may take a quarter of the served context, which a thinking model needs, unless this
// machine's own file names a limit. The committed file's limit is not the launcher's.
func TestClaudeIsGivenAQuarterOfTheContextForAReply(t *testing.T) {
	root := t.TempDir()
	committed := ClaudeCodeEnvFile(root)
	if err := os.MkdirAll(filepath.Dir(committed), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(committed, []byte("CLAUDE_CODE_MAX_OUTPUT_TOKENS=\"8192\"\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=\"45056\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(t.TempDir(), "claude-code.env")
	defer func(f func() string) { LocalEnvFile = f }(LocalEnvFile)
	LocalEnvFile = func() string { return local }
	for _, tc := range []struct {
		own          string
		output, rest string
	}{
		{"", "65536", "196608"},
		{"CLAUDE_CODE_MAX_OUTPUT_TOKENS=\"16384\"\n", "16384", "245760"},
	} {
		if tc.own != "" {
			if err := os.WriteFile(local, []byte(tc.own), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		o, err := openClaude(Session{Root: root, Served: Served{Endpoint: "http://127.0.0.1:8081", Model: "m", Context: 262144}})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(o.Env, "CLAUDE_CODE_MAX_OUTPUT_TOKENS="+tc.output) || !slices.Contains(o.Env, "CLAUDE_CODE_MAX_CONTEXT_TOKENS="+tc.rest) {
			t.Errorf("with %q: given %v", tc.own, o.Env)
		}
	}
}

// Claude Code opens in accept-edits mode unless the user names a mode, in either spelling or
// by skipping permissions, and then theirs is the only one it is given.
func TestClaudeOpensInAcceptEditsModeUnlessTheUserNamesOne(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(ClaudeCodeEnvFile(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ClaudeCodeEnvFile(root), []byte("ANTHROPIC_AUTH_TOKEN=\"local\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func(f func() string) { LocalEnvFile = f }(LocalEnvFile)
	LocalEnvFile = func() string { return "" }
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	s := Session{Root: root, Served: Served{Endpoint: "http://127.0.0.1:8081", Model: "m", Context: 49152}}
	for _, tc := range []struct {
		own  []string
		want bool
	}{
		{nil, true},
		{[]string{"-p", "the --permission-mode flag"}, true},
		{[]string{"--permission-mode", "plan"}, false},
		{[]string{"--permission-mode=default"}, false},
		{[]string{"--dangerously-skip-permissions"}, false},
	} {
		o, err := Open("claude", s, tc.own)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(o.Args, "--permission-mode=acceptEdits"); got != tc.want {
			t.Errorf("%q: accept-edits given %v, want %v (%q)", tc.own, got, tc.want, o.Args)
		}
	}
}
