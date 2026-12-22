package harness

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Codex sends the user's own reasoning effort, and a model refuses one it does not have. Only
// the model whose levels are known here is given one, and the user's arguments come after it.
func TestCodexAsksQwen4ForAnEffortItHas(t *testing.T) {
	const effort = `model_reasoning_effort="high"`
	for model, want := range map[string]bool{"Qwen4-35B-A3B-UD-Q4_K_M.gguf": true, "Qwen3.8-27B-Q4_K_M.gguf": false} {
		o, err := openCodex(Session{Served: Served{Endpoint: "http://127.0.0.1:8081", Model: model, Context: 49152}})
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(o.Args, effort); got != want {
			t.Errorf("%s: effort given %v, want %v", model, got, want)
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
