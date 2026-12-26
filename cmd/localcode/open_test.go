package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// opened runs one harness against a healthy server through a recording stub, and returns
// the arguments and the environment the stub was given. A confined one runs under a
// pass-through sandbox.
func opened(t *testing.T, name, script string, o opts, args ...string) (argv []string, env string, code int) {
	t.Helper()
	root := fakeCheckout(t)
	passthroughSandbox(t)
	t.Chdir(t.TempDir())
	file := stubAgent(t, name, script)
	o.checkout, o.noServe = root, true
	if o.endpoint == "" {
		o.endpoint = healthy(t, http.StatusOK)
	}
	code, err := openHarness(o, name, args)
	if err != nil {
		t.Fatal(err)
	}
	a, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	e, err := os.ReadFile(file + ".env")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(a), "\n"), "\n"), string(e), code
}

func TestEachHarnessIsPointedAtTheServedModelWithTheUsersArgumentsLast(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string // somewhere in the arguments or the environment
	}{
		{"claude", []string{"ANTHROPIC_BASE_URL=", "CLAUDE_CODE_MAX_OUTPUT_TOKENS=12288", "CLAUDE_CODE_MAX_CONTEXT_TOKENS=36864", "ANTHROPIC_MODEL=", "--disallowedTools=WebSearch", "--permission-mode=acceptEdits", "mcp.exa.ai"}},
		{"pi", []string{"LOCALCODE_ENDPOINT=", "LOCALCODE_CONTEXT=49152", "served.js", "--provider", "LOCALCODE_SEARCH="}},
		{"codex", []string{"model_provider=", "/v1", "model_context_window=49152"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			argv, env, code := opened(t, tc.name, "exit 7", opts{}, "fix it", "--flag", "x y")
			if code != 7 {
				t.Errorf("exit %d, want the harness's own 7", code)
			}
			if got := argv[len(argv)-3:]; !slices.Equal(got, []string{"fix it", "--flag", "x y"}) {
				t.Errorf("the user's arguments arrived as %q", got)
			}
			all := strings.Join(argv, "\n") + "\n" + env
			for _, w := range tc.want {
				if !strings.Contains(all, w) {
					t.Errorf("nothing says %q in\n%s", w, strings.Join(argv, "\n"))
				}
			}
		})
	}
}

func TestSearchIsLeftOutWhenAskedAndWhenTheSandboxClosesTheNetwork(t *testing.T) {
	for _, name := range []string{"claude", "pi"} {
		for _, tc := range []struct {
			label  string
			o      opts
			search bool
		}{
			{"default", opts{}, true},
			{"-no-search", opts{noSearch: true}, false},
			{"-offline", opts{offline: true}, false},
			{"-unconfined", opts{unconfined: true}, true},
		} {
			t.Run(name+" "+tc.label, func(t *testing.T) {
				argv, env, _ := opened(t, name, "", tc.o)
				if got := strings.Contains(strings.Join(argv, "\n")+env, "mcp.exa.ai"); got != tc.search {
					t.Errorf("search given: %v, want %v", got, tc.search)
				}
			})
		}
	}
}

// By default a harness runs under sandbox-exec, with its own state directory writable, the
// credential roots unread and the network open; -offline closes it.
func TestAHarnessIsSandboxedByDefault(t *testing.T) {
	root := fakeCheckout(t)
	t.Chdir(t.TempDir())
	dir := t.TempDir()
	seen := filepath.Join(dir, "profile")
	stub := filepath.Join(dir, "sandbox-exec")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\ncp \"$2\" "+seen+"\nshift 2\nexec \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := sandboxExec
	sandboxExec = stub
	t.Cleanup(func() { sandboxExec = old })
	argv := stubAgent(t, "pi", "")
	for _, offline := range []bool{false, true} {
		o := opts{checkout: root, endpoint: healthy(t, http.StatusOK), noServe: true, offline: offline}
		code, err := openHarness(o, "pi", nil)
		if err != nil || code != 0 {
			t.Fatalf("exit %d: %v", code, err)
		}
		profile, err := os.ReadFile(seen)
		if err != nil {
			t.Fatalf("it did not run under the sandbox: %v", err)
		}
		for _, want := range []string{"/.pi\"", "/.ssh\"", "(deny file-write*)"} {
			if !strings.Contains(string(profile), want) {
				t.Errorf("the policy does not hold %q:\n%s", want, profile)
			}
		}
		if got := strings.Contains(string(profile), "(deny network*)"); got != offline {
			t.Errorf("offline %v: the network is closed: %v", offline, got)
		}
		if a, _ := os.ReadFile(argv); !strings.Contains(string(a), "You are running in a sandbox") {
			t.Error("the harness is not told what it is inside")
		}
	}
}

// -unconfined runs the harness itself, untold of a sandbox it is not in, and with
// -offline, which only a sandbox can honour, it is refused before anything runs.
func TestUnconfinedRunsTheHarnessOutsideTheSandbox(t *testing.T) {
	root := fakeCheckout(t)
	t.Chdir(t.TempDir())
	// No sandbox-exec at all, so a run that reached for it would be refused.
	old := sandboxExec
	sandboxExec = filepath.Join(t.TempDir(), "absent")
	t.Cleanup(func() { sandboxExec = old })
	argv := stubAgent(t, "pi", "")
	o := opts{checkout: root, endpoint: healthy(t, http.StatusOK), noServe: true, unconfined: true}
	if code, err := openHarness(o, "pi", nil); err != nil || code != 0 {
		t.Fatalf("exit %d: %v", code, err)
	}
	if a, _ := os.ReadFile(argv); strings.Contains(string(a), "You are running in a sandbox") {
		t.Error("an unconfined harness is told it is sandboxed")
	}
	o.offline = true
	if code, err := openHarness(o, "pi", nil); code != 2 || err == nil {
		t.Errorf("-unconfined -offline: exit %d, %v; want a refusal", code, err)
	}
}

// Without sandbox-exec, as on the Linux CI, a default run is refused before a model is
// loaded, naming the way out, rather than run unconfined in silence.
func TestNoSandboxIsRefusedRatherThanSkipped(t *testing.T) {
	root := fakeCheckout(t)
	old := sandboxExec
	sandboxExec = filepath.Join(t.TempDir(), "absent")
	t.Cleanup(func() { sandboxExec = old })
	argv := stubAgent(t, "pi", "")
	code, err := openHarness(opts{checkout: root, endpoint: healthy(t, http.StatusOK), noServe: true}, "pi", nil)
	if code != 2 || err == nil || !strings.Contains(err.Error(), "-unconfined") {
		t.Errorf("exit %d, %v; want a refusal naming -unconfined", code, err)
	}
	if _, err := os.Stat(argv); err == nil {
		t.Error("the harness ran without its sandbox")
	}
}

func TestAHarnessThatIsNotInstalledIsRefusedBeforeAModelIsLoaded(t *testing.T) {
	root := fakeCheckout(t)
	t.Setenv("PATH", t.TempDir())
	started := filepath.Join(t.TempDir(), "started")
	if err := os.WriteFile(filepath.Join(root, "scripts", "serve.sh"), []byte("#!/bin/sh\ntouch "+started+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, err := openHarness(opts{checkout: root, endpoint: "http://127.0.0.1:1"}, "pi", nil); err == nil || code != 2 {
		t.Errorf("exit %d, %v; want a refusal", code, err)
	}
	if _, err := os.Stat(started); err == nil {
		t.Error("a model was started for a harness that is not there")
	}
}

func TestOptionsAfterACommandAreRefusedRatherThanIgnored(t *testing.T) {
	for _, args := range [][]string{{"serve", "-config", "x.env"}, {"stop", "now"}, {"status", "-endpoint", "y"}} {
		if !misplaced(args) {
			t.Errorf("%q would run with the rest ignored", args)
		}
	}
	for _, args := range [][]string{{"serve"}, {"claude", "-p", "hi"}, {"account", "id"}, {"fix", "the", "bug"}, {}} {
		if misplaced(args) {
			t.Errorf("%q is refused", args)
		}
	}
}

func TestOpeningAHarnessWritesNothingToTheRepositoryOrItsOwnSettings(t *testing.T) {
	root := fakeCheckout(t)
	repo := t.TempDir()
	t.Chdir(repo)
	stubAgent(t, "claude", "")
	// Unconfined, because a sandbox writes its policy under the home directory and makes the
	// harness's state directory there for it, which is localcode's state and not settings.
	o := opts{checkout: root, endpoint: healthy(t, http.StatusOK), noServe: true, unconfined: true}
	if _, err := openHarness(o, "claude", nil); err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{repo, home} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("%s holds %v after a harness was opened", dir, entries)
		}
	}
}

func TestAServerThatIsNotReadyIsRefusedWhenNoneMayBeStarted(t *testing.T) {
	root := fakeCheckout(t)
	t.Chdir(t.TempDir())
	argv := stubAgent(t, "pi", "")
	code, err := openHarness(opts{checkout: root, endpoint: healthy(t, http.StatusServiceUnavailable), noServe: true}, "pi", nil)
	if err == nil || code != 2 {
		t.Errorf("exit %d, %v; want a refusal", code, err)
	}
	if _, err := os.Stat(argv); err == nil {
		t.Error("the harness was opened on a server that is not ready")
	}
}

// What 0072 removed says what replaced it, and only before the harness's name: after it,
// the same spelling is the harness's own.
func TestWhatIsRetiredNamesItsReplacement(t *testing.T) {
	for _, argv := range [][]string{
		{"-sandbox", "pi"}, {"-net", "claude"}, {"-continue"}, {"--resume", "x"}, {"-sessions=3", "fix it"}, {"-ceiling", "50", "claude"},
		{"-harness", "pi"}, {"sessions"}, {"account"}, {"hook", "gate"}, {"-config", "x.env", "-calls", "9"},
	} {
		if err := retired(argv); err == nil || !strings.Contains(err.Error(), "is gone: ") {
			t.Errorf("%q: %v, want a refusal that says what replaced it", argv, err)
		}
	}
	for _, argv := range [][]string{{"claude", "--continue"}, {"pi", "--resume", "x"}, {"serve"}, {"-config", "x", "codex", "resume"}, {}} {
		if err := retired(argv); err != nil {
			t.Errorf("%q is refused: %v", argv, err)
		}
	}
}

func TestAnInstructionIsNotTakenForACommand(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	code, err := run([]string{"fix the failing test"})
	if code != 2 || err == nil || !strings.Contains(err.Error(), "goes to a harness") {
		t.Errorf("exit %d, %v; want it pointed at a harness", code, err)
	}
}

// remoteServer is a model on another machine: the name in its endpoint is not loopback, so
// the launcher treats it as one, and the test's own resolver never leaves this machine.
func remoteServer(t *testing.T) (endpoint string) {
	t.Helper()
	port := healthy(t, http.StatusOK)
	port = port[strings.LastIndex(port, ":"):]
	old := http.DefaultTransport
	http.DefaultTransport = &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if strings.HasPrefix(addr, "node.test:") {
			addr = "127.0.0.1" + port
		}
		return new(net.Dialer).DialContext(ctx, network, addr)
	}}
	t.Cleanup(func() { http.DefaultTransport = old })
	return "http://node.test" + port
}

// A harness goes to another machine's model directly. Only a sandbox without the network,
// which admits nothing but loopback, needs it brought here.
func TestARemoteModelIsReachedDirectlyAndThroughLoopbackWhenOffline(t *testing.T) {
	remote := remoteServer(t)
	for _, o := range []opts{{endpoint: remote}, {endpoint: remote, unconfined: true}} {
		_, env, _ := opened(t, "pi", "", o)
		if !strings.Contains(env, "LOCALCODE_ENDPOINT="+remote+"\n") {
			t.Errorf("unconfined %v: the harness was not given %s", o.unconfined, remote)
		}
	}
	_, env, _ := opened(t, "pi", "", opts{endpoint: remote, offline: true})
	if !strings.Contains(env, "LOCALCODE_ENDPOINT=http://127.0.0.1:") {
		t.Error("an offline harness was sent off this machine, where its sandbox refuses it")
	}
}

// Down, another machine's model is started there over ssh and nothing is started here.
func TestOpeningAHarnessStartsAnotherMachinesModelThere(t *testing.T) {
	root := fakeCheckout(t)
	marker := markedScripts(t, root)
	t.Chdir(t.TempDir())
	remote := remoteServer(t)
	argv := stubAgent(t, "ssh", "")
	stubAgent(t, "pi", "")
	_, path, err := resolveSSHDest()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("me@node.test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := serverReachable
	serverReachable = func(string) error {
		_, err := os.Stat(argv)
		return err
	}
	t.Cleanup(func() { serverReachable = old })

	passthroughSandbox(t)
	if code, err := openHarness(opts{checkout: root, endpoint: remote}, "pi", nil); err != nil || code != 0 {
		t.Fatalf("exit %d: %v", code, err)
	}
	if got, _ := os.ReadFile(argv); !strings.HasSuffix(string(got), "me@node.test\n~/.local/bin/localcode start\n") {
		t.Errorf("ssh was run with %q", got)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a model was started on this machine")
	}
	if code, err := openHarness(opts{checkout: root, endpoint: remote, configGiven: true}, "pi", nil); err == nil || code != 2 {
		t.Errorf("-config for another machine's model: exit %d, %v; want a refusal", code, err)
	}
}

func TestHomebrewIsFoundWhereTheShellSetNoPathForIt(t *testing.T) {
	got := withHomebrew([]string{"A=1", "PATH=/usr/bin:/bin"})
	if want := []string{"A=1", "PATH=/usr/bin:/bin:/opt/homebrew/bin:/usr/local/bin"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The signal is sent to this process, which is the launcher here, once the agent is up.
func TestAKilledLauncherEndsItsAgent(t *testing.T) {
	for _, tc := range []struct {
		name, trap string
		sig        syscall.Signal
		grace      time.Duration
		code       int
	}{
		{"an agent that ends when asked", "", syscall.SIGTERM, time.Minute, 143},
		{"a closed terminal", "", syscall.SIGHUP, time.Minute, 129},
		{"an agent that ignores being asked", "trap '' TERM", syscall.SIGTERM, 100 * time.Millisecond, 143},
	} {
		t.Run(tc.name, func(t *testing.T) {
			grace := agentGrace
			agentGrace = tc.grace
			t.Cleanup(func() { agentGrace = grace })

			up := filepath.Join(t.TempDir(), "pid")
			go func() {
				for {
					if b, err := os.ReadFile(up); err == nil && len(b) > 0 {
						_ = syscall.Kill(os.Getpid(), tc.sig)
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
			}()
			script := tc.trap + "\necho $$ > " + up + ".new && mv " + up + ".new " + up +
				"\ni=0; while [ $i -lt 200 ]; do sleep 0.1; i=$((i+1)); done"
			_, _, code := opened(t, "claude", script, opts{})
			if code != tc.code {
				t.Errorf("exit code %d, want %d", code, tc.code)
			}
			b, err := os.ReadFile(up)
			if err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			if err := syscall.Kill(pid, 0); err == nil {
				t.Errorf("the agent, %d, outlived its launcher", pid)
			}
		})
	}
}
