package harness

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sanyatihy/localcode/internal/eval"
)

// Each harness is replaced by one that writes down what it was given, and the driver has to
// hand it the launcher's own configuration, a state directory of the run's and no key.
func TestLaunchedOpensWhatTheLauncherOpensWithStateOfItsOwn(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	// sandbox-exec too: this checks the wrapping, and the kernel's half is macOS's.
	for name, body := range map[string]string{
		"claude": "", "pi": "", "codex": "",
		"sandbox-exec": "while [ \"$1\" != \"${1#-}\" ]; do shift 2; done\nexec \"$@\"\n",
	} {
		if body == "" {
			body = "{ echo \"$0\"; printf '%s\\n' \"$@\"; } > args\nenv > env\n"
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	// This machine's own settings are not the test's.
	defer func(f func() string) { LocalEnvFile = f }(LocalEnvFile)
	LocalEnvFile = func() string { return "" }
	t.Setenv("ACME_API_KEY", "not-for-a-harness")

	for name, want := range map[string]struct{ args, env []string }{
		"claude-code": {[]string{"-p", "bypassPermissions", "--disallowedTools=WebSearch"},
			[]string{"CLAUDE_CONFIG_DIR=STATE", "ANTHROPIC_BASE_URL=http://127.0.0.1:9", "ANTHROPIC_MODEL=Stub.gguf"}},
		"pi":    {[]string{"--session-dir", "STATE", "--provider", "localcode"}, []string{"LOCALCODE_CONTEXT=65536"}},
		"codex": {[]string{"exec", `sandbox_mode="danger-full-access"`}, []string{"CODEX_HOME=STATE"}},
	} {
		t.Run(name, func(t *testing.T) {
			d, ok := NewLaunched(name, Session{Root: root, Search: true,
				Served: Served{Endpoint: "http://127.0.0.1:9", Model: "Stub.gguf", Context: 65536}})
			if !ok {
				t.Fatal("not a harness the launcher opens")
			}
			r := eval.Run{Workdir: t.TempDir(), StateDir: t.TempDir(), Instruction: "fix it"}
			if err := d.Drive(context.Background(), r); err == nil || !strings.Contains(err.Error(), "sandbox") {
				t.Fatalf("ran with its prompts off and no sandbox: %v", err)
			}
			r.SandboxProfile = "/p.sb"
			if err := d.Drive(context.Background(), r); err != nil {
				t.Fatal(err)
			}
			read := func(file string) []string {
				b, err := os.ReadFile(filepath.Join(r.Workdir, file))
				if err != nil {
					t.Fatal(err)
				}
				return strings.Split(strings.TrimSpace(string(b)), "\n")
			}
			args, env := read("args"), read("env")
			if args[len(args)-1] != "fix it" {
				t.Errorf("the instruction is not last: %q", args)
			}
			for _, w := range want.args {
				if w = strings.Replace(w, "STATE", r.StateDir, 1); !slices.Contains(args, w) {
					t.Errorf("no %q in %q", w, args)
				}
			}
			for _, w := range want.env {
				if w = strings.Replace(w, "STATE", r.StateDir, 1); !slices.Contains(env, w) {
					t.Errorf("no %q in its environment", w)
				}
			}
			for _, kv := range env {
				if strings.HasPrefix(kv, "ACME_API_KEY=") {
					t.Error("it was given a key")
				}
			}
			if strings.Contains(strings.Join(args, " "), SearchURL) {
				t.Error("it was given a search the sandbox closes")
			}
		})
	}
}
