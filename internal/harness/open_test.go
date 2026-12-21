package harness

import (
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
