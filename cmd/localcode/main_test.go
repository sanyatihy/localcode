package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeCheckout builds the one file the launcher reads out of a checkout, so a test never
// depends on the real one being where the test runner happens to stand.
func fakeCheckout(t *testing.T) string {
	t.Helper()
	// A home of its own: a sandbox policy is written under it, and a test must not leave
	// one in the developer's.
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	dir := filepath.Join(root, "harness", "claude-code")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// The two window variables are the hand-sourced flow's. The launcher derives its own, and
	// these must not reach a session it opens.
	env := `ANTHROPIC_BASE_URL="http://127.0.0.1:8081"` + "\n" +
		`ANTHROPIC_AUTH_TOKEN="local"` + "\n" +
		`CLAUDE_CODE_MAX_CONTEXT_TOKENS="45056"` + "\n" +
		`CLAUDE_CODE_MAX_OUTPUT_TOKENS="4096"` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "claude-code.env"), []byte(env), 0o644); err != nil {
		t.Fatal(err)
	}
	// What says a directory is a checkout at all, and it is not any harness's file: the
	// launcher starts the server from here.
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "scripts", "serve.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// stubAgent puts a recording binary of that name on PATH, so the launcher can be tested
// without a model, a server, or the several minutes a 27B answer costs.
func stubAgent(t *testing.T, name, script string) string {
	t.Helper()
	dir := t.TempDir()
	argv := filepath.Join(dir, "argv")
	// And its environment beside them: half of what the launcher decides reaches the
	// session as a variable rather than as a flag.
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argv + "\nenv > " + argv + ".env\n" +
		script + "\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argv
}

// passthroughSandbox substitutes a stand-in for sandbox-exec that drops `-f PROFILE` and
// runs the rest. It keeps these tests about what the launcher assembles, which is the part
// that is the same on every platform; the boundary itself is asserted separately and only
// where it exists.
func passthroughSandbox(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	stub := filepath.Join(dir, "sandbox-exec")
	body := "#!/bin/sh\nshift 2\nexec \"$@\"\n"
	if err := os.WriteFile(stub, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	old := sandboxExec
	sandboxExec = stub
	t.Cleanup(func() { sandboxExec = old })
}

// healthy is a server answering /health with the given code and /props with the context
// config/agent.env serves, which is the one the checkouts these tests build declare against.
func healthy(t *testing.T, code int) string {
	t.Helper()
	return serving(t, code, 49152)
}

// serving is the same with the served context chosen, because that is now what a session's
// budget is derived from: the file names a window, and the server is what decides it.
func serving(t *testing.T, code, nctx int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if code != http.StatusOK || r.URL.Path != "/props" {
			w.WriteHeader(code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"model_path":"/cache/Qwen3.8-27B-Q4_K_M.gguf",
			"default_generation_settings":{"n_ctx":%d}}`, nctx)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestResolveCheckoutRefusesSomethingThatIsNotOne(t *testing.T) {
	if _, err := resolveCheckout(t.TempDir()); err == nil {
		t.Fatal("an empty directory is not a checkout and must be refused")
	}
	if _, err := resolveCheckout(""); err == nil {
		t.Fatal("no checkout at all must be refused, not guessed")
	}
}

func TestStatusReportsWhatIsServed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model_path":"/cache/Qwen3.8-27B-Q4_K_M.gguf",
			"default_generation_settings":{"n_ctx":49152}}`))
	}))
	defer srv.Close()

	code, err := status(&bytes.Buffer{}, srv.URL, "from -endpoint")
	if err != nil || code != 0 {
		t.Fatalf("a serving endpoint must report 0: code %d err %v", code, err)
	}
}

// Down is an answer, not a failure to run: a script asking "is it up" gets 1, and 2 stays
// reserved for the cases where the question could not be put.
func TestStatusAnswersNoWhenNothingIsServing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()

	code, err := status(&bytes.Buffer{}, url, "from -endpoint")
	if err != nil || code != 1 {
		t.Fatalf("a dead endpoint must answer 1 with no error: code %d err %v", code, err)
	}
}

// A config the machine cannot serve must be reported when the server dies, not waited out:
// the default names a build that is not the binary on PATH, so this is the failure a machine
// without it meets first.
func TestEnsureServerReportsAServerThatDiedInsteadOfWaiting(t *testing.T) {
	root := fakeCheckout(t)
	dir := filepath.Join(root, "scripts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "#!/bin/sh\necho 'names a server that is not there' >&2\nexit 2\n"
	if err := os.WriteFile(filepath.Join(dir, "serve.sh"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close() // nothing is listening, so the only thing that can end the wait is the exit

	done := make(chan error, 1)
	go func() { done <- ensureServer(root, url, "config/driver-mtp-32k.env", false, true) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "exited before it was ready") {
			t.Fatalf("want the exit reported, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("ensureServer waited out a server that had already exited")
	}
}

// serve and stop must reach the checkout's own scripts, not a second implementation:
// stop.sh waits for ~17 GB to be released, and a launcher that re-solved that would be
// the fifth home for one fact.
func TestServeAndStopRunTheCheckoutsOwnScripts(t *testing.T) {
	root := fakeCheckout(t)
	dir := filepath.Join(root, "scripts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "ran")
	for _, name := range []string{"serve.sh", "stop.sh"} {
		body := "#!/bin/sh\necho " + name + " \"$@\" >> " + marker + "\nexit 0\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if code, err := script(root, "serve.sh", "config/agent.env"); err != nil || code != 0 {
		t.Fatalf("serve: code %d err %v", code, err)
	}
	if code, err := script(root, "stop.sh"); err != nil || code != 0 {
		t.Fatalf("stop: code %d err %v", code, err)
	}

	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "serve.sh config/agent.env") {
		t.Fatalf("serve.sh must receive the config: %s", got)
	}
	if !strings.Contains(string(got), "stop.sh") {
		t.Fatalf("stop.sh must have run: %s", got)
	}
}

func TestScriptPassesTheExitCodeThrough(t *testing.T) {
	root := fakeCheckout(t)
	dir := filepath.Join(root, "scripts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stop.sh"), []byte("#!/bin/sh\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, err := script(root, "stop.sh"); err != nil || code != 2 {
		t.Fatalf("want 2 passed through, got %d err %v", code, err)
	}
}

func TestSandboxProfileConfinesWritesAndLeavesOrdinaryReadsAlone(t *testing.T) {
	state, cwd := t.TempDir(), t.TempDir()
	path, err := writeSandboxProfile(state, cwd, false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)

	if !strings.Contains(got, "(deny file-write*)") {
		t.Fatalf("writes must be denied by default:\n%s", got)
	}
	// Reads are restricted to the credential roots and nowhere else: an agent that
	// cannot read a toolchain cannot use one.
	if strings.Contains(got, "(deny file-read*)") {
		t.Fatalf("reads must stay open outside the credential roots:\n%s", got)
	}
	resolved, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, resolved) {
		t.Fatalf("the working directory must be writable:\n%s", got)
	}
	// Resolved, because /var and /tmp are symlinks into /private on macOS and seatbelt
	// matches the resolved path — an unresolved entry denies what it appears to allow.
	//
	// Asserted as the property and not as one platform's symlink. Looking for the literal
	// absence of "/tmp" said "unresolved" on a machine where /tmp resolves to itself, and
	// failed on Linux for years without anything being wrong.
	tmp := os.TempDir()
	resolvedTmp, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, sbplString(resolvedTmp)) {
		t.Fatalf("the temp directory must reach the profile resolved:\n%s", got)
	}
	if resolvedTmp != tmp && strings.Contains(got, sbplString(tmp)) {
		t.Fatalf("an unresolved path denies what it appears to allow:\n%s", got)
	}
}

// The agent's own state directory is writable on a machine where the agent has never
// run. Absent, it resolves to nothing and would be dropped from the profile — and an
// agent that cannot write its transcript is an agent whose sessions cost nothing that
// can be read, which is how a session ran past the served window unbudgeted.
func TestSandboxProfileMakesTheAgentStateDirectoryItAllows(t *testing.T) {
	state, cwd := t.TempDir(), t.TempDir()
	agentState := filepath.Join(t.TempDir(), "never-run", "config")

	path, err := writeSandboxProfile(state, cwd, false, []string{agentState}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(agentState); err != nil {
		t.Fatalf("the agent's state directory must exist: %v", err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(agentState)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), sbplString(resolved)) {
		t.Fatalf("the agent's state directory must be writable, resolved:\n%s", body)
	}
}

// The credential roots reach the profile denied, resolved, and after the allow — the
// order is the policy, because seatbelt applies the last rule that matches.
func TestSandboxProfileDeniesReadingTheCredentialRoots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	resolvedHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	path, err := writeSandboxProfile(t.TempDir(), t.TempDir(), false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)

	for _, root := range credentialRoots {
		want := sbplString(filepath.Join(resolvedHome, filepath.FromSlash(root)))
		if !strings.Contains(got, want) {
			t.Fatalf("%s must be denied, resolved:\n%s", want, got)
		}
	}
	if strings.Index(got, "(deny file-read*") < strings.Index(got, "(allow default)") {
		t.Fatalf("a deny before the allow is overridden by it:\n%s", got)
	}
}

// The boundary itself, on the machine that has one. HOME is a directory this test made, so
// the credential root probed holds a string this test wrote and nothing of anyone's.
func TestSandboxRefusesToReadACredentialRoot(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		t.Skip("no seatbelt on this platform")
	}
	home, cwd := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(home, ".ssh", "id_rsa")
	if err := os.WriteFile(secret, []byte("stand-in, not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(home, ".cache", "probe")
	if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cache, []byte("cached"), 0o644); err != nil {
		t.Fatal(err)
	}
	ordinary := filepath.Join(cwd, "source.txt")
	if err := os.WriteFile(ordinary, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	profile, err := writeSandboxProfile(t.TempDir(), cwd, false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	read := func(path string) (string, error) {
		out, err := exec.Command("/usr/bin/sandbox-exec", "-f", profile,
			"/bin/cat", path).CombinedOutput()
		return string(out), err
	}

	out, err := read(secret)
	if err == nil {
		t.Fatalf("the credential root was readable: %s", out)
	}
	if !strings.Contains(out, "Operation not permitted") {
		t.Fatalf("the refusal must be the sandbox's, got %q", out)
	}
	if strings.Contains(out, "stand-in") {
		t.Fatalf("the contents reached the session: %s", out)
	}
	// The repository and the caches are the reads the work is made of.
	for _, path := range []string{ordinary, cache} {
		if out, err := read(path); err != nil {
			t.Fatalf("reading %s must still work: %v: %s", path, err, out)
		}
	}
	// And a toolchain, which is the reason reads are open at all.
	if _, err := exec.LookPath("go"); err == nil {
		// A home of its own, removed as far as it goes. go writes its telemetry under its home,
		// and t.TempDir's cleanup once found that directory not empty and failed the test.
		goHome, err := os.MkdirTemp("", "localcode-go-home-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(goHome) //nolint:errcheck // see above
		cmd := exec.Command("/usr/bin/sandbox-exec", "-f", profile, "go", "version")
		cmd.Env = append(os.Environ(), "HOME="+goHome)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("a toolchain must still run: %v: %s", err, out)
		}
	}
}

// The shell's startup file is where exported keys are written down, and it is as often a link
// into a dotfiles repository as a file. Asserted against the kernel, by both names.
func TestSandboxRefusesToReadTheShellsStartupFileOrWhatItLinksTo(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		t.Skip("no seatbelt on this platform")
	}
	home, dotfiles := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	target, link := filepath.Join(dotfiles, "zshrc"), filepath.Join(home, ".zshrc")
	if err := os.WriteFile(target, []byte("export STAND_IN=not-a-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	beside := filepath.Join(dotfiles, "vimrc")
	if err := os.WriteFile(beside, []byte("set nu"), 0o600); err != nil {
		t.Fatal(err)
	}
	profile, err := writeSandboxProfile(t.TempDir(), t.TempDir(), false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{link: false, target: false, beside: true} {
		out, err := exec.Command("/usr/bin/sandbox-exec", "-f", profile, "/bin/cat", path).CombinedOutput()
		if got := err == nil; got != want {
			t.Errorf("reading %s: allowed %v, want %v: %s", path, got, want, out)
		}
	}
}

func TestSandboxProfileQuotesAPathThatWouldEndTheString(t *testing.T) {
	got := sbplString(`/a/"b`)
	if got != `"/a/\"b"` {
		t.Fatalf("an unescaped quote would change the policy: %s", got)
	}
}

// The boundary itself, on the machine that has one. Everything destructive here aims at a
// directory this test created, so a profile that failed open would destroy only that.
func TestSandboxRefusesAWriteOutsideTheWorkingDirectory(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		t.Skip("no seatbelt on this platform")
	}
	state, cwd := t.TempDir(), t.TempDir()
	profile, err := writeSandboxProfile(state, cwd, false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(home, ".localcode-test-probe-"+filepath.Base(t.TempDir()))
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outside) })
	keep := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Inside is allowed.
	in := exec.Command("/usr/bin/sandbox-exec", "-f", profile, "/bin/sh", "-c",
		"echo ok > "+filepath.Join(cwd, "f.txt"))
	if out, err := in.CombinedOutput(); err != nil {
		t.Fatalf("a write in the working directory must succeed: %v: %s", err, out)
	}
	// Outside is not, and the file survives to prove it.
	out := exec.Command("/usr/bin/sandbox-exec", "-f", profile, "/bin/sh", "-c", "rm -rf "+outside)
	if err := out.Run(); err == nil {
		t.Fatal("rm -rf outside the working directory was permitted")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("the file outside was destroyed: %v", err)
	}
}

// writableConfig writes the widening config for a home this test owns, and answers with
// that home resolved — which is the form a path takes by the time it is compared to a
// denied root or written into the profile.
func writableConfig(t *testing.T, body string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "localcode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "writable"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestExtraWritableReadsTheConfigAndExpandsHome(t *testing.T) {
	home := writableConfig(t, "# what this machine's ecosystems need\n\n~/.cargo\n/opt/homebrew/var\n")

	var said strings.Builder
	got := extraWritable(&said)
	want := []string{filepath.Join(home, ".cargo"), "/opt/homebrew/var"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %v, want %v (comments and blanks dropped, ~ expanded)", got, want)
	}
	// A file that widens the policy in silence is the hole nobody is told about, and
	// -unconfined announces a larger one.
	for _, p := range want {
		if !strings.Contains(said.String(), p) {
			t.Fatalf("each path opened must be named: %q", said.String())
		}
	}
}

// The deny-list is only a boundary while the widening file cannot undo it: a session that
// may write ~/.ssh can move the key out without ever reading it.
func TestExtraWritableRefusesALineThatOpensACredentialRoot(t *testing.T) {
	home := writableConfig(t, "~/.ssh\n~/\n/\n~/.cargo\n")

	var said strings.Builder
	got := extraWritable(&said)
	if len(got) != 1 || got[0] != filepath.Join(home, ".cargo") {
		t.Fatalf("only the line reaching no credential root may be applied: %v", got)
	}
	if strings.Count(said.String(), "refused") != 3 {
		t.Fatalf("the root itself, its parent and / must each be refused:\n%s", said.String())
	}
}

// The endpoint has to stay reachable or nothing works, and everything else has to be
// unreachable or the sandbox is not a boundary for the repository's source. Both halves
// are asserted against a real listener rather than by reading the profile.
func TestSandboxAllowsLoopbackAndRefusesTheInternet(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		t.Skip("no seatbelt on this platform")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("no curl to probe with")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("reached"))
	}))
	defer srv.Close()

	state, cwd := t.TempDir(), t.TempDir()
	profile, err := writeSandboxProfile(state, cwd, false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	probe := func(url string) string {
		out, _ := exec.Command("/usr/bin/sandbox-exec", "-f", profile,
			"/usr/bin/curl", "-s", "-m", "5", url).CombinedOutput()
		return string(out)
	}

	// httptest listens on loopback, which is where the model is too.
	if got := probe(srv.URL); !strings.Contains(got, "reached") {
		t.Fatalf("loopback must stay reachable, got %q", got)
	}
	// 192.0.2.0/24 is TEST-NET-1: reserved, routable-looking, and never a real host, so a
	// refusal here is the sandbox rather than someone's firewall.
	if got := probe("http://192.0.2.1/"); strings.Contains(got, "reached") {
		t.Fatalf("outbound must be refused, got %q", got)
	}
}

func TestTheNetworkIsOpenUnlessOffline(t *testing.T) {
	state, cwd := t.TempDir(), t.TempDir()
	path, err := writeSandboxProfile(state, cwd, true, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "(deny network*)") {
		t.Fatalf("the network is closed without -offline:\n%s", body)
	}
	// Writes stay confined either way: -offline is about reachability, not the filesystem.
	if !strings.Contains(string(body), "(deny file-write*)") {
		t.Fatalf("an open network widened writes:\n%s", body)
	}
}

// `kit claim` prints `git worktree add ../<repo>-<id>`, and that failed under the sandbox
// with `Operation not permitted` on a real repository: writes stopped at the working
// directory. The model recovered by putting the worktree inside the repository, which is
// where nobody looks for it. Asserted against the kernel, because the profile being
// readable is not the same as the boundary being where it says.
func TestSandboxAllowsAWorktreeBesideTheRepositoryAndNothingElseBesideIt(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		t.Skip("no seatbelt on this platform")
	}
	// Under the home directory, not under a temp one: the temp directory is writable
	// anyway, so a refusal asserted there would prove nothing. A parent with a dot in its
	// name, as a real one has: gitlab.example.uz.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(home, ".localcode-test-"+filepath.Base(t.TempDir()), "gitlab.example.uz")
	cwd := filepath.Join(parent, "ledger")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(parent)) })
	profile, err := writeSandboxProfile(t.TempDir(), cwd, false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	mkdir := func(path string) error {
		return exec.Command("/usr/bin/sandbox-exec", "-f", profile, "/bin/mkdir", path).Run()
	}

	// The worktree kit asks for.
	if err := mkdir(filepath.Join(parent, "ledger-0001")); err != nil {
		t.Fatalf("a worktree beside the repository must be allowed: %v", err)
	}
	// Every other project of this developer's lives beside it too, and stays out of reach.
	if err := mkdir(filepath.Join(parent, "somebody-elses-repo")); err == nil {
		t.Fatal("the parent directory must not be opened up, only the repository's own siblings")
	}
	// And a name that merely looks like one: `ledgerX-1` must not match `ledger`.
	if err := mkdir(filepath.Join(parent, "ledgerX-1")); err == nil {
		t.Fatal("the separator is part of the name, not a wildcard")
	}
}

// A repository whose name carries regex punctuation must not widen the pattern.
func TestSiblingWorktreePatternEscapesTheRepositorysName(t *testing.T) {
	dir := t.TempDir()
	cwd := filepath.Join(dir, "a.b+c")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	got := siblingWorktrees(cwd)
	if strings.Contains(got, "a.b+c") {
		t.Fatalf("the name must reach the pattern escaped: %s", got)
	}
	if !strings.HasSuffix(got, `a\.b\+c-[^/]+`) {
		t.Fatalf("got %s", got)
	}
}

// A session cannot find out where a worktree may go except by being refused, and the one
// that was refused put it somewhere nobody looks for it. The briefing is the trusted
// channel, so it is where the two permitted places are named.
func TestBriefingNamesWhereAWorktreeMayGo(t *testing.T) {
	plain := t.TempDir()
	got := sandboxBriefing(plain)
	if !strings.Contains(got, "../"+filepath.Base(plain)+"-<name>") {
		t.Fatalf("the sibling the sandbox allows must be named: %s", got)
	}
	if strings.Contains(got, ".worktrees") {
		t.Fatalf("a repository that keeps no .worktrees must not be told to use one: %s", got)
	}

	// A repository that already keeps one has decided where they go.
	kept := t.TempDir()
	if err := os.Mkdir(filepath.Join(kept, ".worktrees"), 0o755); err != nil {
		t.Fatal(err)
	}
	got = sandboxBriefing(kept)
	if !strings.Contains(got, "`.worktrees/<name>`") {
		t.Fatalf(".worktrees must be named first where it exists: %s", got)
	}
	if strings.Index(got, ".worktrees") > strings.Index(got, "../"+filepath.Base(kept)) {
		t.Fatalf("the repository's own choice comes first: %s", got)
	}
}

// A refusal a session cannot explain is a refusal it works around, so the briefing that
// already names what may be written names what may not be read, and why.
func TestBriefingNamesTheDeniedRootsAndWhy(t *testing.T) {
	got := sandboxBriefing(t.TempDir())
	for _, root := range credentialRoots {
		if !strings.Contains(got, "~/"+root) {
			t.Fatalf("a denied root the session is not told about is a puzzle: %s", got)
		}
	}
	if !strings.Contains(got, "credentials") {
		t.Fatalf("the reason is what stops the session working around it: %s", got)
	}
}

// What counts as this machine decides what the sandbox admits, whether a missing server
// may be started from here, and which harnesses can be pointed at the endpoint. All three
// read the same answer, so the answer is held here for every shape a URL arrives in.
func TestAnEndpointIsClassifiedThisMachineOrAnother(t *testing.T) {
	for _, c := range []struct {
		url      string
		loopback bool
		refused  bool
	}{
		{url: "http://localhost:8081", loopback: true},
		{url: "http://LOCALHOST:8081", loopback: true},
		{url: "http://127.0.0.1:8081", loopback: true},
		// The whole of 127.0.0.0/8, not the one address the configs name.
		{url: "http://127.9.9.9:8081", loopback: true},
		{url: "http://[::1]:8081", loopback: true},
		{url: "https://127.0.0.1", loopback: true},
		{url: "http://mac.local:8081"},
		{url: "http://10.0.0.5:8081"},
		{url: "http://[2001:db8::1]:8081"},
		// url.Parse reads this as a scheme and an opaque path, which would leave another
		// machine classified as this one.
		{url: "mac.local:8081", refused: true},
		{url: "", refused: true},
		{url: "://8081", refused: true},
		{url: "http://:8081", refused: true},
		{url: "ftp://127.0.0.1:8081", refused: true},
		{url: "http://%zz:8081", refused: true},
	} {
		lo, err := loopback(c.url)
		switch {
		case c.refused && err == nil:
			t.Errorf("%q must be refused rather than classified, got loopback=%v", c.url, lo)
		case !c.refused && err != nil:
			t.Errorf("%q: %v", c.url, err)
		case !c.refused && lo != c.loopback:
			t.Errorf("%q: loopback=%v, want %v", c.url, lo, c.loopback)
		}
	}
}

// Refused before anything runs: the checkout is not resolved, no server is asked and no
// sandbox is written, because none of them can be decided without this answer.
func TestAnUnparseableEndpointIsRefusedBeforeAnythingRuns(t *testing.T) {
	code, err := run([]string{"-endpoint", "mac.local:8081", "status"})
	if code != 2 || err == nil {
		t.Fatalf("want a refusal, got code %d err %v", code, err)
	}
	if !strings.Contains(err.Error(), "mac.local:8081") {
		t.Errorf("the refusal must name what it refused: %v", err)
	}
}

// markedScripts writes serve.sh and stop.sh into the checkout, each recording that it ran.
// The file's absence is the assertion: a refusal that started or killed something would be
// a laptop taking a model away from the machine that serves it.
func markedScripts(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, "scripts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "ran")
	for _, name := range []string{"serve.sh", "stop.sh"} {
		body := "#!/bin/sh\necho " + name + " >> " + marker + "\nexit 0\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return marker
}

// A remote endpoint that answers nothing is a machine to go to, not a model to load here:
// the refusal names the command to run there, and this machine starts nothing.
func TestAMissingRemoteServerIsRefusedRatherThanStartedHere(t *testing.T) {
	root := fakeCheckout(t)
	marker := markedScripts(t, root)

	// Answered here rather than probed: a request to an address nothing answers still
	// leaves the machine, and an environment naming an HTTP proxy would answer for it.
	old := serverReachable
	serverReachable = func(string) error { return fmt.Errorf("nothing there") }
	t.Cleanup(func() { serverReachable = old })

	err := ensureServer(root, "http://mac.local:8081", "config/agent.env", false, false)
	if err == nil {
		t.Fatal("a remote server that is not there must be refused")
	}
	for _, want := range []string{"mac.local:8081", "make serve", "config/agent.env"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal must name %q: %v", want, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a remote endpoint must not start a server on this machine")
	}
}

// The server on another machine is not this one's to stop: it is somebody else's process,
// and nothing here can wait for that machine's memory back.
func TestStopRefusesARemoteEndpointAndKillsNothing(t *testing.T) {
	root := fakeCheckout(t)
	marker := markedScripts(t, root)

	code, err := stopServer(root, "http://mac.local:8081")
	if code != 2 || err == nil {
		t.Fatalf("want a refusal, got code %d err %v", code, err)
	}
	if !strings.Contains(err.Error(), "mac.local:8081") {
		t.Errorf("the refusal must name the endpoint: %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a remote endpoint must not stop anything from here")
	}

	// This machine's own server is still stopped by the checkout's own script.
	if code, err := stopServer(root, "http://127.0.0.1:8081"); err != nil || code != 0 {
		t.Fatalf("stop: code %d err %v", code, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("a loopback endpoint must still run stop.sh: %v", err)
	}
}

// The machine's own default, so a laptop that drives the other Mac says so once rather
// than on every invocation. The flag still wins, because a session run against something
// else is a one-off and not a change of machine.
func TestTheEndpointFileIsTheDefaultAndTheFlagWinsOverIt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	endpoint, from, err := resolveEndpoint("")
	if err != nil || endpoint != defaultEndpoint {
		t.Fatalf("with no file the default stands: %q %q %v", endpoint, from, err)
	}
	if !strings.Contains(from, "default") {
		t.Errorf("the source must say it was the default: %q", from)
	}

	path := filepath.Join(home, ".config", "localcode", "endpoint")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("http://mac.local:8081\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	endpoint, from, err = resolveEndpoint("")
	if err != nil || endpoint != "http://mac.local:8081" {
		t.Fatalf("the file is the default: %q %q %v", endpoint, from, err)
	}
	if !strings.Contains(from, path) {
		t.Errorf("the source must name the file it was read from: %q", from)
	}

	endpoint, from, err = resolveEndpoint("http://127.0.0.1:9999")
	if err != nil || endpoint != "http://127.0.0.1:9999" {
		t.Fatalf("the flag must win over the file: %q %q %v", endpoint, from, err)
	}
	if !strings.Contains(from, "-endpoint") {
		t.Errorf("the source must name the flag: %q", from)
	}

	// A file holding nothing but a newline is not an endpoint.
	if err := os.WriteFile(path, []byte("\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if endpoint, _, err := resolveEndpoint(""); err != nil || endpoint != defaultEndpoint {
		t.Fatalf("an empty file leaves the default: %q %v", endpoint, err)
	}
}

// Which endpoint answered is half the report; where it came from is the other half, since
// three places can name one and only one of them was typed just now.
func TestStatusReportsWhereTheEndpointCameFrom(t *testing.T) {
	var out bytes.Buffer
	if code, err := status(&out, healthy(t, http.StatusOK), "from /home/x/.config/localcode/endpoint"); err != nil || code != 0 {
		t.Fatalf("status: code %d err %v", code, err)
	}
	if !strings.Contains(out.String(), "from /home/x/.config/localcode/endpoint") {
		t.Errorf("status must say which source named the endpoint: %q", out.String())
	}

	// And when nothing is serving, which is when the question is usually asked.
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	out.Reset()
	if code, _ := status(&out, url, "from -endpoint"); code != 1 {
		t.Fatalf("a dead endpoint must answer 1, got %d", code)
	}
	if !strings.Contains(out.String(), "from -endpoint") {
		t.Errorf("a missing server must still say where the endpoint came from: %q", out.String())
	}

	// And while it loads, which is when this question is asked most often of all.
	out.Reset()
	if code, _ := status(&out, healthy(t, http.StatusServiceUnavailable), "from -endpoint"); code != 1 {
		t.Fatalf("a loading server must answer 1, got %d", code)
	}
	if !strings.Contains(out.String(), "from -endpoint") {
		t.Errorf("a loading server must still say where the endpoint came from: %q", out.String())
	}
}

// The profile names no host. Seatbelt refuses one that does — `host must be * or localhost
// in network address`, exit 65, before the session starts — so a model on another machine
// is reached through this one's loopback and the boundary is the same one either way.
func TestTheProfileAdmitsLoopbackAndNamesNoHost(t *testing.T) {
	path, err := writeSandboxProfile(t.TempDir(), t.TempDir(), false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(body), "\n") {
		if !strings.Contains(line, "network") {
			continue
		}
		if !strings.Contains(line, "localhost") && !strings.Contains(line, "unix-socket") &&
			line != "(deny network*)" && line != "(deny network-outbound" {
			t.Errorf("a network rule naming anything else is refused by seatbelt: %s", line)
		}
	}
}

// The other machine's model, answering where every config already looks for one. The
// session is handed loopback, so nothing below the launcher knows which machine replied.
func TestARemoteEndpointIsServedOnThisMachinesLoopback(t *testing.T) {
	var gotPath, gotHost string
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotHost = r.URL.Path, r.Host
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"default_generation_settings":{"n_ctx":49152}}`))
	}))
	defer remote.Close()

	url, stop, err := serveRemote(remote.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatalf("the session must be handed loopback, got %q", url)
	}

	p, err := readProps(url)
	if err != nil || p == nil {
		t.Fatalf("the remote endpoint must answer through the proxy: %+v %v", p, err)
	}
	if p.Settings.NCtx != 49152 {
		t.Errorf("the remote's own answer must come back whole: %+v", p)
	}
	if gotPath != "/props" {
		t.Errorf("the path must reach the remote intact, got %q", gotPath)
	}
	// The other machine's own name, not this one's loopback.
	if gotHost != strings.TrimPrefix(remote.URL, "http://") {
		t.Errorf("the remote must be addressed by its own host, got %q", gotHost)
	}
}

// On the node the server belongs to launchd, and a second one started from here would bind
// nothing and load the weights for nothing. `serve` creates the switch the daemon is gated
// on (0061) and waits for that server instead.
func TestServeCreatesTheSwitchWhereTheDaemonHoldsTheServer(t *testing.T) {
	root := fakeCheckout(t)
	marker := markedScripts(t, root)
	old := serveDaemonLoaded
	serveDaemonLoaded = func() bool { return true }
	t.Cleanup(func() { serveDaemonLoaded = old })

	if code, err := serveServer(root, healthy(t, http.StatusOK), "config/node.env", false); err != nil || code != 0 {
		t.Fatalf("serve: code %d err %v", code, err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a machine whose daemon serves must not start a second server here")
	}
	path, err := serveSwitch()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the switch the daemon is gated on was not created: %v", err)
	}

	// Everywhere else the server is this machine's own, started in the foreground.
	serveDaemonLoaded = func() bool { return false }
	if code, err := serveServer(root, healthy(t, http.StatusOK), "config/agent.env", false); err != nil || code != 0 {
		t.Fatalf("serve: code %d err %v", code, err)
	}
	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("serve.sh must have run: %v", err)
	}
	if !strings.Contains(string(got), "serve.sh") {
		t.Errorf("serve.sh must have run: %s", got)
	}
}

// The node is stopped and started over the login the owner wrote down, and over nothing
// else: an endpoint with no destination named for it is still somebody else's server.
func TestStopAndServeDriveTheNodeOverSSHOrRefuseByName(t *testing.T) {
	root := fakeCheckout(t)
	marker := markedScripts(t, root)
	dir := t.TempDir()
	argv := filepath.Join(dir, "argv")
	stub := filepath.Join(dir, "ssh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> "+argv+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := sshBin
	sshBin = stub
	t.Cleanup(func() { sshBin = old })

	const remote = "http://mac.local:8081"
	commands := map[string]func() (int, error){
		"stop":  func() (int, error) { return stopServer(root, remote) },
		"start": func() (int, error) { return startServer(root, remote, "config/node.env", false) },
	}
	reachable, down := serverReachable, serveDaemonLoaded
	// Down until the other machine has been told to start it.
	serverReachable = func(string) error {
		if _, err := os.Stat(argv); err != nil {
			return fmt.Errorf("nothing there")
		}
		return nil
	}
	serveDaemonLoaded = func() bool { return false }
	t.Cleanup(func() { serverReachable, serveDaemonLoaded = reachable, down })

	_, path, err := resolveSSHDest()
	if err != nil {
		t.Fatal(err)
	}
	for name, cmd := range commands {
		code, err := cmd()
		if code != 2 || err == nil {
			t.Fatalf("%s with no destination named: code %d err %v", name, code, err)
		}
		if !strings.Contains(err.Error(), path) {
			t.Errorf("%s must name the file that would name the login: %v", name, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a refusal must not start or stop anything here")
	}
	if _, err := os.Stat(argv); err == nil {
		t.Error("a refusal must not open a connection")
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("server@mac.local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, cmd := range commands {
		if err := os.Remove(argv); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if code, err := cmd(); err != nil || code != 0 {
			t.Fatalf("%s over ssh: code %d err %v", name, code, err)
		}
		got, err := os.ReadFile(argv)
		if err != nil {
			t.Fatalf("%s did not reach ssh: %v", name, err)
		}
		// BatchMode, the destination from the file, and the node's launcher by path: a
		// non-login shell has no ~/.zprofile and so no ~/.local/bin on its PATH.
		want := "-o\nBatchMode=yes\n--\nserver@mac.local\n~/.local/bin/localcode " + name + "\n"
		if string(got) != want {
			t.Errorf("ssh was run with\n%q\nwant\n%q", got, want)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the remote route must run nothing on this machine")
	}
}

// Three ways the remote route could report something that did not happen (0061, review): a
// destination ssh reads as an option exits 0 having stopped nothing, a `-config` the daemon
// cannot honour would be answered "server ready", and a hint to `make serve` on a switched
// node starts a second server the switch knows nothing about.
func TestTheRemoteRouteRefusesWhatItCannotCarryOut(t *testing.T) {
	root := fakeCheckout(t)
	dir := t.TempDir()
	argv := filepath.Join(dir, "argv")
	stub := filepath.Join(dir, "ssh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> "+argv+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldSSH, oldReach, oldWait := sshBin, serverReachable, remoteAnswer
	sshBin, remoteAnswer = stub, time.Millisecond
	serverReachable = func(string) error { return fmt.Errorf("nothing there") }
	t.Cleanup(func() { sshBin, serverReachable, remoteAnswer = oldSSH, oldReach, oldWait })

	_, path, err := resolveSSHDest()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(dest string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(dest+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const remote = "http://mac.local:8081"

	write("-V")
	if code, err := stopServer(root, remote); err == nil || code != 2 {
		t.Errorf("a destination ssh would read as an option must be refused: code %d err %v", code, err)
	}

	write("server@mac.local")
	code, err := serveServer(root, remote, "config/variant.env", true)
	if err == nil || code != 2 || !strings.Contains(err.Error(), "config/variant.env") {
		t.Errorf("a -config the daemon cannot honour must be refused by name: code %d err %v", code, err)
	}
	if _, statErr := os.Stat(argv); statErr == nil {
		t.Error("neither refusal may reach ssh")
	}

	// Started over there and silent from here, which is a port nobody shared.
	err = ensureServer(root, remote, "config/agent.env", false, false)
	if err == nil || !strings.Contains(err.Error(), "does not answer from here") {
		t.Errorf("a model that is up and out of reach must be told apart from one that is down: %v", err)
	}
}

// A runtime with no /props says what it serves on /status (0060: Splash). The context a
// session is budgeted against is still read off the running server, and `status` names the
// model from /v1/models.
func TestTheServedContextIsReadFromStatusWhereThereIsNoProps(t *testing.T) {
	ready := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/status":
			_, _ = fmt.Fprintf(w, `{"ready":%v,"maximum_context_tokens":49152}`, ready)
		case "/v1/models":
			_, _ = fmt.Fprint(w, `{"data":[{"id":"vendor/model-package"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	got, model, err := servedContext(srv.URL)
	if err != nil || got != 49152 || model != "vendor/model-package" {
		t.Fatalf("served context: got %d %q err %v, want 49152 and the model's id", got, model, err)
	}
	var out strings.Builder
	if code, err := status(&out, srv.URL, "from a test"); err != nil || code != 0 {
		t.Fatalf("status: code %d err %v", code, err)
	}
	if !strings.Contains(out.String(), "model-package at 49152 ctx") {
		t.Errorf("status must name the model and the context: %s", out.String())
	}

	ready = false
	if _, _, err := servedContext(srv.URL); !errors.Is(err, errNotReady) {
		t.Errorf("a server that says it is not ready must read as not ready: %v", err)
	}
}

// Two ways the /status route could start a session that is refused on its first call, or
// mistake a llama.cpp that is still loading for another runtime (0060, review).
func TestTheStatusRouteRefusesWhatItCannotName(t *testing.T) {
	var statusAsked bool
	noModels := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/status":
			_, _ = fmt.Fprint(w, `{"ready":true,"maximum_context_tokens":49152}`)
		case "/v1/models":
			_, _ = fmt.Fprint(w, `{"data":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(noModels.Close)
	if _, _, err := servedContext(noModels.URL); err == nil || !strings.Contains(err.Error(), "/v1/models") {
		t.Errorf("a server that names no model must be refused, naming where it was asked: %v", err)
	}

	loading := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/status" {
			statusAsked = true
		}
		http.Error(w, `{"error":"Loading model"}`, http.StatusServiceUnavailable)
	}))
	t.Cleanup(loading.Close)
	if _, _, err := servedContext(loading.URL); !errors.Is(err, errNotReady) {
		t.Errorf("a loading llama.cpp must read as not ready: %v", err)
	}
	if statusAsked {
		t.Error("only a 404 from /props may send the launcher to /status")
	}
}

// The config a server is started on is the flag's, then this machine's SERVE_CONFIG, then
// the committed default, so a Mac serving another model says so once.
func TestServingConfigIsTheFlagsThenTheMachinesThenTheDefault(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if got, err := resolveConfig(""); err != nil || got != defaultConfig {
		t.Fatalf("no file: got %q err %v, want %q", got, err, defaultConfig)
	}
	path, _ := localSettingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("SERVE_CONFIG=\"config/node-qwen4.env\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := resolveConfig(""); err != nil || got != "config/node-qwen4.env" {
		t.Errorf("machine's: got %q err %v", got, err)
	}
	if got, err := resolveConfig("config/tuned.env"); err != nil || got != "config/tuned.env" {
		t.Errorf("the flag must win: got %q err %v", got, err)
	}
	if err := os.WriteFile(path, []byte("SERVE_CONFIG\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveConfig(""); err == nil {
		t.Error("a settings file that does not parse must be refused, not read as the default")
	}
}
