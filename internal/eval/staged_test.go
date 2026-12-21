package eval

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A staged task is one conversation: each stage's request carries the replies before it
// without their reasoning, and the first stage that fails is the last one asked.
func TestAStagedTaskStopsAtTheFirstStageThatFails(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs go test per stage")
	}
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Every stage's tests compile against the file as given, as a real staged task's must.
	write("broken.go.txt", "package main\n\nfunc One() int { return 0 }\n\nfunc Two() int { return 0 }\n")
	write("verify_test.go.txt", "package main\n\nimport \"testing\"\n\n"+
		"func TestStage1(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(One())\n\t}\n}\n\n"+
		"func TestStage2(t *testing.T) {\n\tif Two() != 2 {\n\t\tt.Fatal(Two())\n\t}\n}\n\n"+
		"func TestStage3(t *testing.T) {}\n")
	replies := []string{
		"package main\n\nfunc One() int { return 1 }\n\nfunc Two() int { return 0 }\n",
		"package main\n\nfunc One() int { return 1 }\n\nfunc Two() int { return 3 }\n",
		"package main\n\nfunc One() int { return 1 }\n\nfunc Two() int { return 2 }\n",
	}
	var mu sync.Mutex
	var asked [][]Message
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		asked = append(asked, req.Messages)
		n := len(asked)
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{
				"reasoning_content": "thinking", "content": "```go\n" + replies[n-1] + "```"}}},
			"usage": map[string]any{"prompt_tokens": 100 * n, "completion_tokens": 10},
		})
	}))
	defer srv.Close()

	task := &Task{ID: "staged", Kind: "patch", MaxTokens: 64, TimeoutSeconds: 60,
		Messages: []Message{{Role: "user", Content: "fix\n```go\n{{BODY}}\n```"}},
		Patch: &Patch{Dir: dir, Source: "broken.go.txt", TestFile: "verify_test.go.txt", Stages: []Stage{
			{Run: "^TestStage1$"}, {Ask: "now Two", Run: "^TestStage[12]$"}, {Ask: "now Three", Run: "^TestStage[1-3]$"}}}}
	prof := &Profile{Name: "p", Thinking: ThinkingSpec{Mechanism: "chat_template_kwarg", Key: "enable_thinking"},
		Reasoning: ReasoningSpec{ResponseField: "reasoning_content"}}
	res, err := NewClient(srv.URL, 5*time.Second).Run(context.Background(), task, Sampling{}, nil, "", prof)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != FailTest || res.CasesPassed != 1 || res.Cases != 3 || !strings.HasPrefix(res.Detail, "stage 2: verify_test.go:") {
		t.Errorf("scored %q with %d of %d (%s), want stage 2 failed with 1 of 3", res.Outcome, res.CasesPassed, res.Cases, res.Detail)
	}
	if len(asked) != 2 {
		t.Fatalf("%d stages were asked, want the conversation to end at the one that failed", len(asked))
	}
	second := asked[1]
	if len(second) != 3 || second[1].Role != "assistant" || !strings.Contains(second[1].Content, "return 1") ||
		strings.Contains(second[1].Content, "thinking") || second[2].Content != "now Two" {
		t.Errorf("the second stage was asked as %+v", second)
	}
	if res.PromptTokens != 300 || res.CompletionTokens != 20 {
		t.Errorf("the row sums to %d in and %d out, want 300 and 20", res.PromptTokens, res.CompletionTokens)
	}
}
