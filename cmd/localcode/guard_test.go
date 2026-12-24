package main

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sanyatihy/localcode/internal/harness"
)

// TestMain lets this test binary stand in for localcode linked under a guarded name, as
// main does, so the wrappers are tested as the process a harness runs.
func TestMain(m *testing.M) {
	if name := filepath.Base(os.Args[0]); harness.Guarded(name) {
		os.Exit(guard(name, os.Args[1:], os.Stderr))
	}
	os.Exit(m.Run())
}

// Through the wrappers, each listed form is refused with a message naming it and the real
// command never runs, and an unlisted form reaches the real command with its arguments.
func TestTheWrappersRefuseEachListedFormAndRunTheRest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	guard, err := writeGuard()
	if err != nil {
		t.Fatal(err)
	}
	// The real commands, further down PATH: each says it ran, and with what.
	real := t.TempDir()
	for _, name := range harness.GuardedCommands() {
		body := "#!/bin/sh\necho \"real " + name + " $*\"\n"
		if err := os.WriteFile(filepath.Join(real, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", guard+string(os.PathListSeparator)+real)
	for _, tc := range []struct {
		argv    []string
		refused string
	}{
		{[]string{"git", "push", "origin", "main"}, "git push"},
		{[]string{"git", "reset", "--hard"}, "git reset --hard"},
		{[]string{"git", "clean", "-fd"}, "git clean"},
		{[]string{"git", "checkout", "--", "x"}, "git checkout --"},
		{[]string{"git", "restore", "x"}, "git restore without --staged"},
		{[]string{"git", "stash", "drop"}, "git stash drop"},
		{[]string{"git", "stash", "clear"}, "git stash clear"},
		{[]string{"git", "worktree", "remove", "../x"}, "git worktree remove"},
		{[]string{"sudo", "true"}, "sudo"},
		{[]string{"launchctl", "list"}, "launchctl"},
		{[]string{"docker", "run", "alpine"}, "docker run"},
		{[]string{"docker", "exec", "c", "sh"}, "docker exec"},
		{[]string{"git", "status"}, ""},
		{[]string{"git", "restore", "--staged", "x"}, ""},
		{[]string{"git", "stash", "list"}, ""},
		{[]string{"git", "worktree", "list"}, ""},
		{[]string{"docker", "ps"}, ""},
	} {
		var stdout, stderr bytes.Buffer
		cmd := exec.Command(tc.argv[0], tc.argv[1:]...)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		if tc.refused != "" {
			if err == nil || !strings.Contains(stderr.String(), "`"+tc.refused+"` is refused") {
				t.Errorf("%q: %v, %q; want it refused as %q", tc.argv, err, stderr.String(), tc.refused)
			}
			if stdout.Len() > 0 {
				t.Errorf("%q reached the real command: %q", tc.argv, stdout.String())
			}
			continue
		}
		if want := "real " + strings.Join(tc.argv, " ") + "\n"; err != nil || stdout.String() != want {
			t.Errorf("%q: %v, %q (%q); want %q", tc.argv, err, stdout.String(), stderr.String(), want)
		}
	}
}

// A wrapper with no real command behind it says so rather than calling itself forever.
func TestAWrapperWithNothingBehindItSaysSo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	guard, err := writeGuard()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", guard)
	out, err := exec.Command("docker", "ps").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "no docker on PATH") {
		t.Errorf("%v, %q; want it to name what is missing", err, out)
	}
}

// A sandboxed harness finds the wrappers first on its PATH, and the policy keeps them from
// being written whatever the writable file opens.
func TestASandboxedHarnessFindsTheWrappersFirstAndCannotWriteThem(t *testing.T) {
	_, env, _ := opened(t, "pi", "", opts{})
	guard, err := guardDir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(env, "\nPATH="+guard+string(os.PathListSeparator)) && !strings.HasPrefix(env, "PATH="+guard) {
		t.Errorf("the wrappers are not first on PATH:\n%s", env)
	}
	if target, err := os.Readlink(filepath.Join(guard, "git")); err != nil || target == "" {
		t.Errorf("no git wrapper: %v", err)
	}
	_, env, _ = opened(t, "pi", "", opts{unconfined: true})
	if strings.Contains(env, guard) {
		t.Error("an unconfined harness was given the wrappers")
	}
}

func TestTheProfileDeniesWritingTheWrappersLast(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	home, _ := os.UserHomeDir()
	if err := os.MkdirAll(filepath.Join(home, ".config", "localcode"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A writable line that would open them, which the last rule closes again.
	if err := os.WriteFile(filepath.Join(home, ".config", "localcode", "writable"), []byte("~/.local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, err := writeSandboxProfile(t.TempDir(), t.TempDir(), true, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	guard, _ := guardDir()
	last := string(body)[strings.LastIndex(strings.TrimSuffix(string(body), "\n"), "\n")+1:]
	if !strings.HasPrefix(last, "(deny file-write* (subpath "+sbplString(guard)+") (literal ") {
		t.Errorf("the profile does not end denying the wrappers and this binary:\n%s", body)
	}
}

// The boundary itself, where it exists: under the policy a session can neither replace a
// wrapper nor write through one to the binary it links to. The home and this test binary
// are under the temporary directory, which the profile allows, so the refusal is the last
// rule's.
func TestSandboxRefusesAWriteToTheWrappers(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		t.Skip("no sandbox-exec on this platform")
	}
	t.Setenv("HOME", t.TempDir())
	guard, err := writeGuard()
	if err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	profile, err := writeSandboxProfile(t.TempDir(), cwd, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	git := filepath.Join(guard, "git")
	for _, script := range []string{"rm -f " + git, "ln -sf /bin/sh " + git, "echo x >> " + git} {
		out, err := exec.Command("/usr/bin/sandbox-exec", "-f", profile, "/bin/sh", "-c", script).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "Operation not permitted") {
			t.Errorf("%s: %v, %q; want the sandbox to refuse it", script, err, out)
		}
	}
	if err := exec.Command("/usr/bin/sandbox-exec", "-f", profile, "/bin/sh", "-c", "echo x > "+filepath.Join(cwd, "f")).Run(); err != nil {
		t.Errorf("the project is not writable under the same profile: %v", err)
	}
}

func TestTheContainerRuntimesAndTheSSHAgentAreDeniedTheirSockets(t *testing.T) {
	home := t.TempDir()
	got := deniedSockets(home, "/private/tmp/agent.sock", "unix:///private/tmp/docker.sock")
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{filepath.Join(resolved, ".docker"), filepath.Join(resolved, ".colima"),
		"/private/var/run/docker.sock", "/private/tmp/docker.sock", "/private/tmp/agent.sock"} {
		if !slices.Contains(got, want) {
			t.Errorf("%s is not denied: %q", want, got)
		}
	}
	if got := deniedSockets(home, "", "tcp://127.0.0.1:2375"); slices.ContainsFunc(got, func(p string) bool {
		return strings.Contains(p, "2375") || p == ""
	}) {
		t.Errorf("a TCP DOCKER_HOST or an absent agent became a socket rule: %q", got)
	}
}

// listen serves a unix socket that greets whoever connects.
func listen(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("hello\n"))
			_ = c.Close()
		}
	}()
}

// The boundary itself: Docker's socket and the agent's are refused under either network
// setting, -offline included, which otherwise admits every unix socket, and a socket of
// the project's own still answers.
func TestSandboxRefusesTheDockerAndAgentSockets(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		t.Skip("no sandbox-exec on this platform")
	}
	// Short, because a socket's path may not pass 104 bytes and a test's temporary
	// directory on macOS nearly does alone.
	home, err := os.MkdirTemp("/tmp", "lc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("HOME", home)
	docker := filepath.Join(home, ".docker", "run", "docker.sock")
	agent := filepath.Join(home, "agent", "Listeners")
	own := filepath.Join(home, "repo", "own.sock")
	for _, p := range []string{docker, agent, own} {
		listen(t, p)
	}
	t.Setenv("SSH_AUTH_SOCK", agent)
	cwd := filepath.Join(home, "repo")
	for _, network := range []bool{true, false} {
		profile, err := writeSandboxProfile(t.TempDir(), cwd, network, nil)
		if err != nil {
			t.Fatal(err)
		}
		greet := func(sock string) string {
			out, _ := exec.Command("/usr/bin/sandbox-exec", "-f", profile, "/usr/bin/nc", "-U", sock).CombinedOutput()
			return string(out)
		}
		for _, sock := range []string{docker, agent} {
			if got := greet(sock); strings.Contains(got, "hello") {
				t.Errorf("network %v: %s answered inside the sandbox", network, sock)
			}
		}
		if got := greet(own); !strings.Contains(got, "hello") {
			t.Errorf("network %v: the project's own socket did not answer: %q", network, got)
		}
	}
}
