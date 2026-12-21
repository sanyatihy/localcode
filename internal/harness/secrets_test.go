package harness

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestWithoutSecretsHidesWhatLooksLikeOneUnlessItIsNamed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pass-env")
	old := PassFile
	PassFile = func() string { return file }
	t.Cleanup(func() { PassFile = old })

	env := []string{
		"PATH=/bin", "HOME=/h", "PWD=/w", "SSH_AUTH_SOCK=/s", "EDITOR=vim", "SITE=https://example.com/a:b@c",
		"OPENAI_API_KEY=x", "github_token=x", "VAULT_TOKEN=", "NEXUS_ADMIN_PASSWORD=x", "SLACK_SIGNING_SECRET=x",
		"GOOGLE_APPLICATION_CREDENTIALS=/f", "DATABASE_URL=postgres://me:pw@db/x", "PIP_INDEX_URL=https://:pw@host/simple",
	}
	kept, hidden := WithoutSecrets(env)
	if want := env[:6]; !slices.Equal(kept, want) {
		t.Errorf("kept %q, want %q", kept, want)
	}
	if len(hidden) != 8 {
		t.Errorf("hid %q, want the other eight", hidden)
	}

	if err := os.WriteFile(file, []byte("# this project's deploys\nVAULT_TOKEN\n\n  DATABASE_URL\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	kept, hidden = WithoutSecrets(env)
	if !slices.Contains(kept, "VAULT_TOKEN=") || !slices.Contains(kept, "DATABASE_URL=postgres://me:pw@db/x") || len(hidden) != 6 {
		t.Errorf("the pass file let through %q and hid %q", kept, hidden)
	}
}

// What a harness is given for the session is not a secret of the owner's, whatever it is
// called, and each still has what it needs once the owner's own are gone.
func TestEveryHarnessLosesTheOwnersKeysAndKeepsItsOwnSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("OWNER_API_TOKEN", "stand-in")
	t.Setenv("ANTHROPIC_API_KEY", "stand-in")
	t.Setenv("OPENAI_API_KEY", "stand-in")
	for name, own := range map[string]string{"claude": "ANTHROPIC_AUTH_TOKEN=local", "pi": "LOCALCODE_CONTEXT=49152", "codex": ""} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		o, err := Open(name, Session{Root: filepath.Join("..", ".."),
			Served: Served{Endpoint: "http://127.0.0.1:8081", Model: "m", Context: 49152}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, kv := range o.Env {
			if slices.Contains([]string{"OWNER_API_TOKEN=stand-in", "ANTHROPIC_API_KEY=stand-in", "OPENAI_API_KEY=stand-in"}, kv) {
				t.Errorf("%s was given %s", name, kv)
			}
		}
		if own != "" && !slices.Contains(o.Env, own) {
			t.Errorf("%s lost its own %s", name, own)
		}
		if !slices.Contains(o.Hidden, "OWNER_API_TOKEN") {
			t.Errorf("%s: what was hidden is not reported: %q", name, o.Hidden)
		}
		if name == "codex" && !slices.Contains(o.Args, "features.shell_snapshot=false") {
			t.Error("codex reads ~/.zshrc again through its shell snapshot, and brings the keys back")
		}
	}
}
