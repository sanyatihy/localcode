package harness

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sanyatihy/localcode/internal/eval"
)

// The offline condition is applied where every adapter passes through, so no harness can
// be scored offline by an adapter that forgot to apply it.
func TestSandboxedWrapsOnlyWhenARunAsksForIt(t *testing.T) {
	online := eval.Run{Workdir: "/w"}
	name, args := sandboxed(online, "pi", []string{"-p", "fix it"})
	if name != "pi" || !slices.Equal(args, []string{"-p", "fix it"}) {
		t.Errorf("an online run was changed: %s %v", name, args)
	}

	t.Setenv("HOME", "/h")
	offline := eval.Run{Workdir: "/w", SandboxProfile: "/repo/harness/offline.sb"}
	name, args = sandboxed(offline, "pi", []string{"-p", "fix it"})
	if name != "sandbox-exec" {
		t.Errorf("offline run executes %q, not the sandbox", name)
	}
	want := []string{"-f", "/repo/harness/offline.sb", "-D", "HOME=/h", "pi", "-p", "fix it"}
	if !slices.Equal(args, want) {
		t.Errorf("args = %v, want %v", args, want)
	}
}

// The profile is the whole condition, so what it denies is asserted rather than trusted to
// stay as written: a profile that stopped denying the network would score every harness as
// offline-capable and read as a finding.
func TestTheCommittedOfflineProfileDeniesTheNetworkButKeepsLoopback(t *testing.T) {
	b, err := os.ReadFile("../../harness/offline.sb")
	if err != nil {
		t.Fatal(err)
	}
	body := string(b)
	if !strings.Contains(body, "(deny network*)") {
		t.Error("the profile no longer denies the network")
	}
	// A harness runs with its permission prompts off in here.
	if !strings.Contains(body, "(deny file-write*)") {
		t.Error("the profile no longer confines what is written")
	}
	// Without loopback the model itself is unreachable, and every harness would fail for
	// a reason that has nothing to do with being offline.
	if !strings.Contains(body, "(local ip)") || !strings.Contains(body, "localhost:*") {
		t.Error("the profile no longer allows the loopback the model is served on")
	}
}

// A harness that leaves a command running in the background takes it with it when it ends.
func TestAHarnessLeavesNothingRunning(t *testing.T) {
	dir := t.TempDir()
	mark := "localcode-left-behind-" + filepath.Base(dir)
	script := filepath.Join(dir, "harness")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n(exec -a "+mark+" sleep 300) >/dev/null 2>&1 &\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), eval.Run{Workdir: dir}, script, os.Environ()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if out, err := exec.Command("pgrep", "-f", mark).Output(); err == nil {
		_ = exec.Command("pkill", "-f", mark).Run()
		t.Errorf("a command it started is still running: %s", out)
	}
}
