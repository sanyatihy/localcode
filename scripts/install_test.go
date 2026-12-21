package scripts

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// systemPATH is the macOS system's own directories, which only root can write.
const systemPATH = "/usr/bin:/bin:/usr/sbin:/sbin"

// installVar reads a fixed assignment out of scripts/node/install.sh — LIBEXEC, LABELS and the
// lists of files root's daemons run — so a test checks the script's own values rather than a
// copy. The assignment has to be a literal: a value the environment could override is no
// guarantee.
func installVar(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("node", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^` + name + `="?([^"$\n]*)"?$`).FindSubmatch(body)
	if m == nil {
		t.Fatalf("install.sh assigns no literal %s", name)
	}
	return string(m[1])
}

// installed is one run of scripts/node/install.sh under LOCALCODE_TEST_ROOT: the script
// itself, writing what a real install writes under root instead of the system's paths.
type installed struct {
	root, out string
	err       error
}

func runInstall(t *testing.T, root string, args []string, env ...string) installed {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("install.sh installs LaunchDaemons, and reads users and plists through macOS tools")
	}
	script, err := filepath.Abs(filepath.Join("node", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, args...)
	cmd.Env = append(os.Environ(), "LOCALCODE_TEST_ROOT="+root, "LOCALCODE_NODE=1",
		"SERVE_USER="+me.Username)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	return installed{root, string(out), err}
}

// testRoot is a fresh directory with no symlink above it that install.sh would walk into.
func testRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// install runs a full install and fails the test when it does not succeed.
func install(t *testing.T, args ...string) installed {
	t.Helper()
	in := runInstall(t, testRoot(t), args)
	if in.err != nil {
		t.Fatalf("install.sh %v: %v\n%s", args, in.err, in.out)
	}
	return in
}

// plist reads an installed plist through plutil, which is what launchd's own parse is
// closest to: a file it cannot read is a daemon that never starts.
func (in installed) plist(t *testing.T, label string) map[string]any {
	t.Helper()
	path := filepath.Join(in.root, "Library", "LaunchDaemons", label+".plist")
	if out, err := exec.Command("plutil", "-lint", path).CombinedOutput(); err != nil {
		t.Fatalf("%s does not lint: %v\n%s", label, err, out)
	}
	out, err := exec.Command("plutil", "-convert", "json", "-o", "-", path).Output()
	if err != nil {
		t.Fatalf("reading %s: %v", label, err)
	}
	var p map[string]any
	if err := json.Unmarshal(out, &p); err != nil {
		t.Fatalf("%s: %v\n%s", label, err, out)
	}
	return p
}

// plistPaths collects every absolute path a plist names, keys included: PathState's are.
func plistPaths(v any, into *[]string) {
	switch v := v.(type) {
	case string:
		if strings.HasPrefix(v, "/") {
			*into = append(*into, v)
		}
	case []any:
		for _, e := range v {
			plistPaths(e, into)
		}
	case map[string]any:
		for k, e := range v {
			plistPaths(k, into)
			plistPaths(e, into)
		}
	}
}

// Root runs only root-owned files. A daemon with no UserName runs as root, and a path it names
// in the checkout — its program, a working directory, a machine file — is one the owner and
// every process running as the owner can rewrite, which is root to anything that can write a
// file there within one StartInterval. So each root daemon install.sh writes runs its copy
// under LIBEXEC on the system PATH, reads the machine file's copy there, logs to its own log
// and names nothing else.
func TestInstallPointsRootDaemonsAtRootOwnedCopiesAlone(t *testing.T) {
	in := install(t)
	libexec := installVar(t, "LIBEXEC")
	machine := libexec + "/config/machine-m5max-36gb.json"

	for _, c := range []struct{ label, program, log string }{
		{"com.localcode.link", libexec + "/scripts/node/link.sh", "/Library/Logs/localcode/link.log"},
		{"com.localcode.gpucap", libexec + "/scripts/node/cap.sh", "/Library/Logs/localcode/gpucap.log"},
	} {
		p := in.plist(t, c.label)
		if _, ok := p["UserName"]; ok {
			t.Errorf("%s names a user; it is the root daemon this test is about", c.label)
		}
		if args, _ := p["ProgramArguments"].([]any); len(args) != 1 || args[0] != c.program {
			t.Errorf("%s runs %v, want [%s]", c.label, p["ProgramArguments"], c.program)
		}
		if _, ok := p["WorkingDirectory"]; ok {
			t.Errorf("%s sets a working directory, %v; its script finds its own", c.label, p["WorkingDirectory"])
		}
		env, _ := p["EnvironmentVariables"].(map[string]any)
		if env["MACHINE"] != machine {
			t.Errorf("%s reads MACHINE=%v, want %s", c.label, env["MACHINE"], machine)
		}
		if env["PATH"] != systemPATH {
			t.Errorf("%s runs on PATH %v, want %s", c.label, env["PATH"], systemPATH)
		}
		if p["StandardOutPath"] != c.log || p["StandardErrorPath"] != c.log {
			t.Errorf("%s logs to %v and %v, want %s", c.label, p["StandardOutPath"], p["StandardErrorPath"], c.log)
		}
		delete(env, "PATH")
		var paths []string
		plistPaths(p, &paths)
		for _, path := range paths {
			if filepath.Clean(path) != path || strings.Contains(path, "..") {
				t.Errorf("%s names %s, which is not a clean path", c.label, path)
			}
			if path != c.log && !strings.HasPrefix(path, libexec+"/") {
				t.Errorf("%s runs as root and names %s, outside %s", c.label, path, libexec)
			}
		}
	}

	// Every daemon install.sh writes is one of these or names a user who is not root.
	for _, label := range strings.Fields(installVar(t, "LABELS")) {
		p := in.plist(t, label)
		if label == "com.localcode.link" || label == "com.localcode.gpucap" {
			continue
		}
		if user, _ := p["UserName"].(string); user == "" || user == "root" {
			t.Errorf("%s runs as root, and no test holds what it runs", label)
		}
	}

	// LIBEXEC sits under directories only root can write, on the machine running this too: a
	// /usr/local an Intel-era Homebrew took is the owner's, and install.sh refuses it.
	for dir := filepath.Dir(libexec); ; dir = filepath.Dir(dir) {
		if fi, err := os.Lstat(dir); err == nil {
			st, _ := fi.Sys().(*syscall.Stat_t)
			if fi.Mode()&os.ModeSymlink != 0 || st == nil || st.Uid != 0 || fi.Mode().Perm()&0o022 != 0 {
				t.Errorf("%s, above LIBEXEC, is not root's alone: %v", dir, fi.Mode())
			}
		}
		if dir == "/" {
			break
		}
	}
}

// The copies are what root runs, so they are exactly the files install.sh lists and the
// machine file, byte for byte what the checkout holds, and nothing else.
func TestInstallCopiesExactlyWhatRootRuns(t *testing.T) {
	for _, c := range []struct {
		name  string
		args  []string
		env   []string
		lists []string
		mach  string
	}{
		{"node", nil, nil, []string{"LINK_FILES", "CAP_FILES"}, "config/machine-m5max-36gb.json"},
		{"laptop", []string{"--link-only"}, []string{"MACHINE=config/machine.json"}, []string{"LINK_FILES"}, "config/machine.json"},
		{"cap only", []string{"--cap-only"}, nil, []string{"CAP_FILES"}, "config/machine-m5max-36gb.json"},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := runInstall(t, testRoot(t), c.args, c.env...)
			if in.err != nil {
				t.Fatalf("install.sh: %v\n%s", in.err, in.out)
			}
			want := []string{c.mach}
			for _, list := range c.lists {
				want = append(want, strings.Fields(installVar(t, list))...)
			}
			libexec := filepath.Join(in.root, installVar(t, "LIBEXEC"))
			var got []string
			err := filepath.WalkDir(libexec, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.Type()&fs.ModeSymlink != 0 {
					t.Errorf("%s is a symlink", path)
				}
				if d.Type().IsRegular() {
					rel, _ := filepath.Rel(libexec, path)
					got = append(got, rel)
					copied, _ := os.ReadFile(path)
					src, _ := os.ReadFile(filepath.Join("..", rel))
					if !bytes.Equal(copied, src) {
						t.Errorf("%s is not the checkout's bytes", rel)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("LIBEXEC holds %v, want %v", got, want)
			}
		})
	}
}

// The copies are only safe if they are whole: a root daemon that sourced or execed a script
// install.sh did not copy would fail at boot — or, with a path into the checkout, run the
// owner's file after all. So each daemon is run from what install.sh installed, on the
// machine file the plist names, from a directory that is not the checkout.
func TestRootDaemonsRunFromTheirInstalledCopiesAlone(t *testing.T) {
	in := install(t)
	// 32 GiB, no cap set, and Metal's derived 21,845 MiB: the cap raises to 32 GiB less the
	// node machine file's reserve of 6.
	stubs, sudoLog := stubPATH(t, "34359738368", "0")
	ifconfigLog := filepath.Join(stubs, "ifconfig.log")
	for name, body := range map[string]string{
		"ifconfig": "#!/bin/sh\n[ $# -gt 1 ] && echo \"$@\" >> \"" + ifconfigLog + "\"\nexit 0\n",
		"swift":    "#!/bin/sh\ncat >/dev/null\necho 22906503168\n",
	} {
		if err := os.WriteFile(filepath.Join(stubs, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(label string) string {
		t.Helper()
		p := in.plist(t, label)
		args, _ := p["ProgramArguments"].([]any)
		program, _ := args[0].(string)
		env, _ := p["EnvironmentVariables"].(map[string]any)
		machine, _ := env["MACHINE"].(string)
		cmd := exec.Command(filepath.Join(in.root, program))
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), "LOCALCODE_TEST_PATH="+stubs, "MACHINE="+filepath.Join(in.root, machine))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s from its copy: %v\n%s", label, err, out)
		}
		return string(out)
	}

	run("com.localcode.link")
	if log, _ := os.ReadFile(ifconfigLog); !strings.Contains(string(log), "anpi2 inet 10.99.0.2 netmask") {
		t.Errorf("the link's copy did not set the node machine file's address: %q", log)
	}
	out := run("com.localcode.gpucap")
	if log, _ := os.ReadFile(sudoLog); !strings.Contains(string(log), "iogpu.wired_limit_mb=26624") {
		t.Errorf("the cap's copy did not raise to 32 GiB less the reserve: %q\n%s", log, out)
	}
	// Read through the copied gpulimit.sh: gpuraise.sh goes on to raise when that read fails,
	// so the raise alone does not prove the copy was whole.
	if !strings.Contains(out, "was 21845 MiB (metal)") {
		t.Errorf("the cap's copy did not read the derived cap through its own gpulimit.sh:\n%s", out)
	}
}

// The serving daemon runs as the serving user, from the checkout, and is gated on the switch.
// launchd ORs the keys under KeepAlive, so SuccessfulExit left beside PathState would restart
// a server that was stopped on purpose.
func TestInstallGatesTheServerOnTheSwitchAlone(t *testing.T) {
	in := install(t)
	p := in.plist(t, "com.localcode.serve")
	checkout, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	me, _ := user.Current()
	if p["UserName"] != me.Username {
		t.Errorf("the server runs as %v, want the serving user %s", p["UserName"], me.Username)
	}
	if args, _ := p["ProgramArguments"].([]any); len(args) == 0 || args[0] != checkout+"/scripts/node/serve.sh" {
		t.Errorf("the daemon must run the switched wrapper, not the serving script: %v", p["ProgramArguments"])
	}
	keepAlive, _ := p["KeepAlive"].(map[string]any)
	if _, ok := keepAlive["SuccessfulExit"]; ok {
		t.Error("SuccessfulExit beside PathState: launchd ORs them, so a stopped server would be restarted")
	}
	env, _ := p["EnvironmentVariables"].(map[string]any)
	home, _ := env["HOME"].(string)
	state, ok := keepAlive["PathState"].(map[string]any)
	if !ok {
		t.Fatalf("KeepAlive is not gated on a path: %v", keepAlive)
	}
	if alive, ok := state[home+"/.local/state/localcode/serve.on"]; !ok || alive != true {
		t.Errorf("KeepAlive watches %v, not the serving user's switch under %s", state, home)
	}
	if _, err := os.Stat(filepath.Join(in.root, home, ".local/state/localcode/serve.on")); err != nil {
		t.Errorf("a first install made no switch: %v", err)
	}
}

// An interpreter found through PATH is found through the caller's PATH, which under sudo is
// the owner's: install.sh and each script root runs name bash by its path.
func TestRootRunsBashByItsPath(t *testing.T) {
	// prepare.sh is the other script the owner runs under sudo.
	for _, f := range append(strings.Fields(installVar(t, "LINK_FILES")+" "+installVar(t, "CAP_FILES")),
		"scripts/node/install.sh", "scripts/node/prepare.sh") {
		body, err := os.ReadFile(filepath.Join("..", f))
		if err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(filepath.Join("..", f))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode()&0o111 == 0 {
			continue // sourced, so its first line is never read as an interpreter
		}
		if !strings.HasPrefix(string(body), "#!/bin/bash\n") {
			t.Errorf("%s runs as root and does not start with #!/bin/bash", f)
		}
		// Homebrew's shellenv is Homebrew's code, which root never evaluates.
		if regexp.MustCompile(`(?m)^[^#\n]*brew shellenv`).Match(body) {
			t.Errorf("%s evaluates brew shellenv as root", f)
		}
		// And its first statement is the system PATH, before anything is looked up.
		for _, line := range strings.Split(string(body), "\n")[1:] {
			if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if line != "PATH="+systemPATH {
				t.Errorf("%s runs as root and its first statement is %q, not the system PATH", f, line)
			}
			break
		}
	}
}

// What the scripts root runs look up is found on the system's PATH whatever PATH they were
// started with: an ifconfig first on an inherited PATH is never the one link.sh runs.
func TestRootScriptsIgnoreAnInheritedPath(t *testing.T) {
	in := install(t)
	stubs := t.TempDir()
	ran := filepath.Join(stubs, "ran")
	for _, name := range []string{"ifconfig", "python3"} {
		if err := os.WriteFile(filepath.Join(stubs, name), []byte("#!/bin/sh\necho "+name+" >> \""+ran+"\"\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// An interface no Mac has, so the system's ifconfig finds nothing and link.sh exits quietly.
	machine := filepath.Join(stubs, "machine.json")
	if err := os.WriteFile(machine, []byte(`{"link_interface": "zz9", "link_address": "10.99.0.201"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(in.root, installVar(t, "LIBEXEC"), "scripts/node/link.sh"))
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"), "MACHINE="+machine)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("link.sh: %v\n%s", err, out)
	}
	if log, err := os.ReadFile(ran); err == nil {
		t.Errorf("link.sh ran a command from an inherited PATH: %s", log)
	}
}

// refused runs install.sh into a fresh root, prepared by setup, and wants it to refuse with
// a message naming why — and to have written no plist, so a refusal never half-installs.
func refused(t *testing.T, setup func(root string), want string, args []string, env ...string) {
	t.Helper()
	root := testRoot(t)
	if setup != nil {
		setup(root)
	}
	in := runInstall(t, root, args, env...)
	if in.err == nil {
		t.Fatalf("install.sh succeeded, want a refusal naming %q:\n%s", want, in.out)
	}
	if !strings.Contains(in.out, want) {
		t.Errorf("install.sh refused without naming %q:\n%s", want, in.out)
	}
	if plists, _ := filepath.Glob(filepath.Join(root, "Library", "LaunchDaemons", "*.plist")); len(plists) > 0 {
		t.Errorf("a refused install wrote %v", plists)
	}
}

// The server runs as the serving user so that what it runs from the checkout is that user's
// and nobody else's; root under any name would undo that.
func TestInstallRefusesARootServingUser(t *testing.T) {
	refused(t, nil, "is uid 0", nil, "SERVE_USER=root")
	refused(t, nil, "no such user", nil, "SERVE_USER=nobody-localcode-test")
}

// A directory above root's copies that anybody but root can change is one that can swap
// them, whether it is writable by its mode, by an ACL entry — which macOS stat does not show
// — or a symlink to somewhere nobody checked.
func TestInstallRefusesADirectoryAboveTheCopiesThatIsNotRootsAlone(t *testing.T) {
	mkdir := func(dir string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	refused(t, func(root string) {
		mkdir(filepath.Join(root, "usr", "local"))
		if err := os.Chmod(filepath.Join(root, "usr"), 0o775); err != nil {
			t.Fatal(err)
		}
	}, "is not root's alone", nil)
	refused(t, func(root string) {
		mkdir(filepath.Join(root, "usr", "local"))
		if out, err := exec.Command("chmod", "+a", "everyone allow add_file", filepath.Join(root, "usr", "local")).CombinedOutput(); err != nil {
			t.Fatalf("chmod +a: %v\n%s", err, out)
		}
	}, "has an ACL", nil)
	refused(t, func(root string) {
		mkdir(filepath.Join(root, "usr"))
		mkdir(filepath.Join(root, "elsewhere"))
		if err := os.Symlink(filepath.Join(root, "elsewhere"), filepath.Join(root, "usr", "local")); err != nil {
			t.Fatal(err)
		}
	}, "is a symlink", nil)
}

// What a LIBEXEC already holds is never trusted: a reinstall builds the tree afresh and
// renames it into place, so a stray file or a symlink left there is gone, what a symlink
// pointed at is untouched, and no half-built tree is left beside it.
func TestInstallReplacesAnExistingLibexecRatherThanKeepingIt(t *testing.T) {
	root := testRoot(t)
	libexec := filepath.Join(root, installVar(t, "LIBEXEC"))
	if err := os.MkdirAll(filepath.Join(libexec, "scripts", "node"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "owners-file")
	if err := os.WriteFile(target, []byte("the owner's\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(libexec, "scripts", "node", "link.sh")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(libexec, "stray.sh"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if in := runInstall(t, root, nil); in.err != nil {
			t.Fatalf("install.sh: %v\n%s", in.err, in.out)
		}
	}
	if _, err := os.Lstat(filepath.Join(libexec, "stray.sh")); !os.IsNotExist(err) {
		t.Errorf("a file the install did not put there survived it: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(libexec, "scripts", "node", "link.sh")); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("link.sh is not a plain file after the install: %v", err)
	}
	if body, _ := os.ReadFile(target); string(body) != "the owner's\n" {
		t.Errorf("the install wrote through a symlink: %q", body)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(libexec), ".localcode.*")); len(left) > 0 {
		t.Errorf("the install left %v beside LIBEXEC", left)
	}
}

// launchd opens each log by its path at every launch, as root for the link and the cap, so
// the log directory is root's alone and root's logs are fresh files: a symlink or hard link
// left there would have root's output appended to whatever it named.
func TestInstallGivesRootsLogsFreshFilesInADirectoryOnlyRootCanChange(t *testing.T) {
	root := testRoot(t)
	logs := filepath.Join(root, "Library", "Logs", "localcode")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(root, "secret")
	if err := os.WriteFile(secret, []byte("root's\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(logs, "link.log")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(secret, filepath.Join(logs, "serve.log")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logs, "gpucap.log"), []byte("an old run\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Stat(filepath.Join(logs, "gpucap.log"))

	if in := runInstall(t, root, nil); in.err != nil {
		t.Fatalf("install.sh: %v\n%s", in.err, in.out)
	}
	for _, log := range []string{"link.log", "gpucap.log", "serve.log"} {
		fi, err := os.Lstat(filepath.Join(logs, log))
		if err != nil {
			t.Fatal(err)
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); !ok || !fi.Mode().IsRegular() || st.Nlink != 1 {
			t.Errorf("%s is not a plain file with one link after the install: %v", log, err)
		}
	}
	if now, _ := os.Stat(filepath.Join(logs, "gpucap.log")); os.SameFile(old, now) {
		t.Error("gpucap.log is the file that was there before, not a fresh one")
	}
	if body, _ := os.ReadFile(secret); string(body) != "root's\n" {
		t.Errorf("the install wrote through a link: %q", body)
	}

	refused(t, func(root string) {
		if err := os.MkdirAll(filepath.Join(root, "Library", "Logs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(root, filepath.Join(root, "Library", "Logs", "localcode")); err != nil {
			t.Fatal(err)
		}
	}, "is a symlink", nil)
	refused(t, func(root string) {
		if err := os.MkdirAll(filepath.Join(root, "Library", "Logs"), 0o775); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(root, "Library", "Logs"), 0o775); err != nil {
			t.Fatal(err)
		}
	}, "is not root's alone", nil)
}

// Root never reads the machine file on its own account: it is read once, as the caller, and
// those bytes are what is checked and installed. A file the caller cannot read — standing in
// for one only root may, behind a symlink swapped into the checkout — is refused, and a
// refused install leaves no copy behind.
func TestInstallReadsTheMachineFileAsTheCallerAndInstallsWhatItChecked(t *testing.T) {
	private := func(root string) string {
		path := filepath.Join(root, "private.json")
		if err := os.WriteFile(path, []byte(`{"link_interface": "en0", "link_address": "10.99.0.200"}`), 0o000); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, "machine.json")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		return link
	}
	root := testRoot(t)
	in := runInstall(t, root, []string{"--link-only"}, "MACHINE="+private(root))
	if in.err == nil || !strings.Contains(in.out, "Permission denied") {
		t.Errorf("install.sh read a file its caller cannot: %v\n%s", in.err, in.out)
	}
	if copies, _ := filepath.Glob(filepath.Join(root, "usr", "local", "libexec", "*")); len(copies) > 0 {
		t.Errorf("a refused install left %v", copies)
	}

	refused(t, nil, "not a .json file", []string{"--link-only"}, "MACHINE=config/node.env")
	refused(t, nil, "not a plain file name", []string{"--link-only"}, "MACHINE=config/.json")
	nolink := filepath.Join(testRoot(t), "machine.json")
	if err := os.WriteFile(nolink, []byte(`{"reserve_gb": 6}`), 0o644); err != nil {
		t.Fatal(err)
	}
	refused(t, nil, "refused ('link_interface')", []string{"--link-only"}, "MACHINE="+nolink)
}

// A machine-file value root does arithmetic with, or hands to ifconfig, is checked first: bash
// arithmetic runs a command substitution in an array subscript, so a reserve_gb of
// "PPID[$(cmd)]" would be cmd run as root, and an interface of "-a" an option. install.sh refuses
// such a file, and link.sh and cap.sh refuse one that reached them another way.
func TestRootRefusesAMachineFileValueThatIsNotWhatItClaims(t *testing.T) {
	dir := testRoot(t)
	marker := filepath.Join(dir, "ran")
	// PPID because it is set: under set -u an unset name stops bash before the subscript runs.
	inject := `PPID[$(touch ` + marker + `)]`
	machine := func(name, iface, addr, reserve string) string {
		path := filepath.Join(dir, name+".json")
		body := `{"link_interface": ` + iface + `, "link_address": ` + addr + `, "reserve_gb": ` + reserve + `}`
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	quoted, _ := json.Marshal(inject)
	bad := []struct{ name, iface, addr, reserve, want string }{
		{"reserve-injected", `"anpi2"`, `"10.99.0.2"`, string(quoted), "reserve_gb"},
		{"reserve-bool", `"anpi2"`, `"10.99.0.2"`, `true`, "reserve_gb"},
		{"reserve-huge", `"anpi2"`, `"10.99.0.2"`, `100000`, "reserve_gb"},
		{"iface-option", `"-a"`, `"10.99.0.2"`, `6`, "link_interface"},
		{"iface-two-words", `"anpi2 down"`, `"10.99.0.2"`, `6`, "link_interface"},
		{"addr-two-words", `"anpi2"`, `"10.99.0.2 netmask"`, `6`, "10.99.0.2 netmask"},
		{"addr-number", `"anpi2"`, `167772161`, `6`, "link_address"},
	}
	for _, c := range bad {
		refused(t, nil, c.want, nil, "MACHINE="+machine(c.name, c.iface, c.addr, c.reserve))
	}

	// The installed copies, handed a file that bypassed install.sh.
	in := install(t)
	stubs, sudoLog := stubPATH(t, "34359738368", "0")
	ifconfigLog := filepath.Join(stubs, "ifconfig.log")
	if err := os.WriteFile(filepath.Join(stubs, "ifconfig"),
		[]byte("#!/bin/sh\n[ $# -gt 1 ] && echo \"$@\" >> \""+ifconfigLog+"\"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	libexec := filepath.Join(in.root, installVar(t, "LIBEXEC"))
	run := func(script string, env ...string) error {
		cmd := exec.Command(filepath.Join(libexec, script))
		cmd.Dir = t.TempDir()
		cmd.Env = append(append(os.Environ(), "LOCALCODE_TEST_PATH="+stubs), env...)
		return cmd.Run()
	}
	for _, env := range [][]string{
		{"MACHINE=" + machine("cap-injected", `"anpi2"`, `"10.99.0.2"`, string(quoted))},
		{"MACHINE=" + machine("cap-env", `"anpi2"`, `"10.99.0.2"`, `6`), "RESERVE_GB=" + inject},
	} {
		if err := run("scripts/node/cap.sh", env...); err == nil {
			t.Errorf("cap.sh ran with %v", env)
		}
	}
	for _, name := range []string{"iface-option", "iface-two-words", "addr-two-words"} {
		if err := run("scripts/node/link.sh", "MACHINE="+filepath.Join(dir, name+".json")); err == nil {
			t.Errorf("link.sh ran on %s", name)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a reserve_gb ran a command")
	}
	if log, err := os.ReadFile(sudoLog); err == nil {
		t.Errorf("cap.sh set a cap from a value it should have refused: %s", log)
	}
	if log, err := os.ReadFile(ifconfigLog); err == nil {
		t.Errorf("link.sh configured an interface from a value it should have refused: %s", log)
	}
}

// A refusal over the logs comes before anything is installed, so it leaves no copies either.
func TestInstallRefusesOverTheLogsBeforeCopyingAnything(t *testing.T) {
	root := testRoot(t)
	if err := os.MkdirAll(filepath.Join(root, "Library", "Logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "Library", "Logs"), 0o775); err != nil {
		t.Fatal(err)
	}
	if in := runInstall(t, root, nil); in.err == nil {
		t.Fatalf("install.sh wrote logs under a group-writable /Library/Logs:\n%s", in.out)
	}
	if copies, _ := filepath.Glob(filepath.Join(root, "usr", "local", "libexec", "*")); len(copies) > 0 {
		t.Errorf("a refused install left %v", copies)
	}
}

// Root reads the owner's files as the uid sudo recorded, so that record is checked first: a
// number, not root's, and the uid of the name sudo recorded beside it.
func TestInstallChecksWhoRanSudo(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	refused(t, nil, "SUDO_UID is", nil, "SUDO_UID=5o1", "SUDO_USER="+me.Username)
	refused(t, nil, "not as root", nil, "SUDO_UID=0", "SUDO_USER=root")
	refused(t, nil, "is not uid", nil, "SUDO_UID="+me.Uid, "SUDO_USER=root")
	refused(t, nil, "is not uid", nil, "SUDO_UID=0"+me.Uid, "SUDO_USER="+me.Username)
	if in := runInstall(t, testRoot(t), nil, "SUDO_UID="+me.Uid, "SUDO_USER="+me.Username); in.err != nil {
		t.Errorf("install.sh refused its own caller: %v\n%s", in.err, in.out)
	}
}

// Apple's /usr/bin/python3 is a shim that DEVELOPER_DIR redirects, so root's python runs under
// env -i: a DEVELOPER_DIR inherited by install.sh or a daemon's script changes nothing.
func TestRootsPythonIgnoresAnInheritedDeveloperDir(t *testing.T) {
	redirect := "DEVELOPER_DIR=" + filepath.Join(t.TempDir(), "not-a-developer-dir")
	in := runInstall(t, testRoot(t), nil, redirect)
	if in.err != nil {
		t.Fatalf("install.sh under an inherited DEVELOPER_DIR: %v\n%s", in.err, in.out)
	}
	stubs, sudoLog := stubPATH(t, "34359738368", "0")
	if err := os.WriteFile(filepath.Join(stubs, "swift"), []byte("#!/bin/sh\ncat >/dev/null\necho 22906503168\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	machine := filepath.Join(stubs, "machine.json")
	if err := os.WriteFile(machine, []byte(`{"link_interface": "zz9", "link_address": "10.99.0.201", "reserve_gb": 6}`), 0o644); err != nil {
		t.Fatal(err)
	}
	libexec := filepath.Join(in.root, installVar(t, "LIBEXEC"))
	for _, script := range []string{"scripts/node/link.sh", "scripts/node/cap.sh"} {
		cmd := exec.Command(filepath.Join(libexec, script))
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), "LOCALCODE_TEST_PATH="+stubs, "MACHINE="+machine, redirect)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s under an inherited DEVELOPER_DIR: %v\n%s", script, err, out)
		}
	}
	if log, _ := os.ReadFile(sudoLog); !strings.Contains(string(log), "iogpu.wired_limit_mb=26624") {
		t.Errorf("the cap did not read its reserve under an inherited DEVELOPER_DIR: %q", log)
	}
}

// The ACL is read with ls, and a listing that fails is a refusal, not a directory with no ACL.
func TestInstallRefusesADirectoryWhoseACLCannotBeRead(t *testing.T) {
	stubs := t.TempDir()
	stub := "#!/bin/sh\ncase \"$*\" in *-led*/usr/local) exit 1 ;; esac\nexec /bin/ls \"$@\"\n"
	if err := os.WriteFile(filepath.Join(stubs, "ls"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	refused(t, nil, "could not be read", nil, "LOCALCODE_TEST_PATH="+stubs)
}

// The plists are rendered in one pass over their placeholders, so a value substituted in is
// never substituted again: a machine file named after another placeholder keeps its name.
func TestInstallRendersAValueThatLooksLikeAPlaceholderAsItself(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "config", "machine-m5max-36gb.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"__PATH__.json", "__HOME__.json", "__LIBEXEC__.json"} {
		machine := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(machine, body, 0o644); err != nil {
			t.Fatal(err)
		}
		in := runInstall(t, testRoot(t), nil, "MACHINE="+machine)
		if in.err != nil {
			t.Fatalf("install.sh: %v\n%s", in.err, in.out)
		}
		want := installVar(t, "LIBEXEC") + "/config/" + name
		for _, label := range []string{"com.localcode.link", "com.localcode.gpucap"} {
			env, _ := in.plist(t, label)["EnvironmentVariables"].(map[string]any)
			if env["MACHINE"] != want {
				t.Errorf("%s names MACHINE=%v, want %s", label, env["MACHINE"], want)
			}
		}
		if _, err := os.Stat(filepath.Join(in.root, want)); err != nil {
			t.Errorf("no copy at %s: %v", want, err)
		}
	}
}

// --link-only builds LIBEXEC with the link's files alone, so over a full install it would
// delete the cap's script from under its daemon; it refuses instead and leaves the copies.
func TestInstallLinkOnlyRefusesAMachineWithTheCapInstalled(t *testing.T) {
	in := install(t)
	again := runInstall(t, in.root, []string{"--link-only"}, "MACHINE=config/machine.json")
	if again.err == nil || !strings.Contains(again.out, "com.localcode.gpucap is installed here") {
		t.Fatalf("--link-only over a full install: %v\n%s", again.err, again.out)
	}
	for _, f := range strings.Fields(installVar(t, "CAP_FILES")) {
		if _, err := os.Stat(filepath.Join(in.root, installVar(t, "LIBEXEC"), f)); err != nil {
			t.Errorf("the cap's %s is gone after a refused --link-only: %v", f, err)
		}
	}
}

// --cap-only is for a Mac that serves on demand, so what it must not do matters as much as
// what it does: no serving daemon, no switch that would start one, and no link.
func TestInstallCapOnlyInstallsNothingThatServes(t *testing.T) {
	in := install(t, "--cap-only")
	got, err := filepath.Glob(filepath.Join(in.root, "Library", "LaunchDaemons", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(in.root, "Library", "LaunchDaemons", "com.localcode.gpucap.plist"); !slices.Equal(got, []string{want}) {
		t.Errorf("--cap-only installed %v, want the cap's daemon alone", got)
	}
	in.plist(t, "com.localcode.gpucap")
	err = filepath.WalkDir(in.root, func(path string, _ fs.DirEntry, err error) error {
		if name := filepath.Base(path); name == "serve.on" || name == "serve.log" || name == "link.log" {
			t.Errorf("--cap-only made %s", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if again := runInstall(t, in.root, []string{"--cap-only"}); again.err != nil {
		t.Errorf("a second --cap-only: %v\n%s", again.err, again.out)
	}
}

// It raises the cap to a node's reserve, so it asks what the full install asks; and over an
// installed link it would drop that daemon's script, so it refuses and leaves it.
func TestInstallCapOnlyRefuses(t *testing.T) {
	if in := runInstall(t, testRoot(t), []string{"--cap-only"}, "LOCALCODE_NODE="); in.err == nil {
		t.Errorf("--cap-only ran without LOCALCODE_NODE=1:\n%s", in.out)
	}
	in := install(t)
	again := runInstall(t, in.root, []string{"--cap-only"})
	if again.err == nil || !strings.Contains(again.out, "com.localcode.link is installed here") {
		t.Fatalf("--cap-only over a full install: %v\n%s", again.err, again.out)
	}
	for _, f := range strings.Fields(installVar(t, "LINK_FILES")) {
		if _, err := os.Stat(filepath.Join(in.root, installVar(t, "LIBEXEC"), f)); err != nil {
			t.Errorf("the link's %s is gone after a refused --cap-only: %v", f, err)
		}
	}
}

// One install at a time: a second finds the first's lock and refuses, leaving it in place.
// What an install killed mid-swap leaves — LIBEXEC renamed aside and the new tree never
// renamed in — is removed, LIBEXEC rebuilt whole, and the lock released.
func TestInstallHoldsALockAndRecoversAnInterruptedSwap(t *testing.T) {
	parent := func(root string) string { return filepath.Dir(filepath.Join(root, installVar(t, "LIBEXEC"))) }
	mkdir := func(dir string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	refused(t, func(root string) { mkdir(filepath.Join(parent(root), ".localcode.lock")) }, "held by another install", nil)
	held := testRoot(t)
	mkdir(filepath.Join(parent(held), ".localcode.lock"))
	runInstall(t, held, nil)
	if _, err := os.Stat(filepath.Join(parent(held), ".localcode.lock")); err != nil {
		t.Errorf("a refused install removed the lock it did not hold: %v", err)
	}

	root := testRoot(t)
	old := filepath.Join(parent(root), ".localcode.abc123.old")
	staged := filepath.Join(parent(root), ".localcode.def456")
	mkdir(filepath.Join(old, "scripts", "node"))
	mkdir(filepath.Join(staged, "scripts"))
	in := runInstall(t, root, nil)
	if in.err != nil {
		t.Fatalf("install.sh after an interrupted swap: %v\n%s", in.err, in.out)
	}
	if !strings.Contains(in.out, "an install was interrupted") {
		t.Errorf("the recovery was not named:\n%s", in.out)
	}
	for _, left := range []string{old, staged, filepath.Join(parent(root), ".localcode.lock")} {
		if _, err := os.Lstat(left); !os.IsNotExist(err) {
			t.Errorf("%s is still there after the install: %v", left, err)
		}
	}
	for _, f := range strings.Fields(installVar(t, "LINK_FILES") + " " + installVar(t, "CAP_FILES")) {
		if _, err := os.Stat(filepath.Join(root, installVar(t, "LIBEXEC"), f)); err != nil {
			t.Errorf("LIBEXEC was not rebuilt whole: %v", err)
		}
	}
}

// A log directory anybody but root could change is renamed aside whole. A running server
// still writes to the serve.log it opened there, so a full install reloads the serving daemon
// once; a test root touches no launchd and says it would. Nothing else reloads it.
func TestInstallReloadsTheServerOnceWhenItsLogMoves(t *testing.T) {
	writable := func(root string) {
		logs := filepath.Join(root, "Library", "Logs", "localcode")
		if err := os.MkdirAll(logs, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(logs, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(logs, "serve.log"), []byte("the old server's\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const reload = "reloading com.localcode.serve"
	root := testRoot(t)
	writable(root)
	in := runInstall(t, root, nil)
	if in.err != nil {
		t.Fatalf("install.sh: %v\n%s", in.err, in.out)
	}
	if strings.Count(in.out, reload) != 1 {
		t.Errorf("the serving daemon was not reloaded exactly once after its log moved:\n%s", in.out)
	}
	moved, _ := filepath.Glob(filepath.Join(root, "Library", "Logs", "localcode.before-*", "serve.log"))
	if len(moved) != 1 {
		t.Errorf("the old log directory was not moved aside whole: %v", moved)
	}
	if again := runInstall(t, root, nil); again.err != nil || strings.Contains(again.out, reload) {
		t.Errorf("a second install, with the log in place, reloaded the server: %v\n%s", again.err, again.out)
	}
	laptop := testRoot(t)
	writable(laptop)
	if in := runInstall(t, laptop, []string{"--link-only"}, "MACHINE=config/machine.json"); in.err != nil || strings.Contains(in.out, reload) {
		t.Errorf("--link-only, which installs no server, reloaded one: %v\n%s", in.err, in.out)
	}
}

// A RESERVE_GB override goes into the cap's arithmetic as root like the machine file's value,
// so it is held to the same whole number from 0 to 1024 and comes back in plain decimal: no
// leading zero for bash to read as octal, and nothing it would evaluate.
func TestReserveOverrideIsABoundedPlainDecimal(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	reserve := func(value string) (string, error) {
		cmd := exec.Command("bash", "-c", "set -euo pipefail; . ./lib.sh; reserve_gb")
		cmd.Env = append(os.Environ(), "RESERVE_GB="+value)
		out, err := cmd.Output()
		return string(out), err
	}
	for value, want := range map[string]string{"6": "6", "0006": "6", "0010": "10", "0": "0", "000": "0", "1024": "1024"} {
		if got, err := reserve(value); err != nil || got != want {
			t.Errorf("RESERVE_GB=%s gave %q (%v), want %s", value, got, err, want)
		}
	}
	for _, value := range []string{"1025", "99999999999999999999", "6a", "-1", " 6", "6.5", "PPID[$(touch " + marker + ")]"} {
		if got, err := reserve(value); err == nil {
			t.Errorf("RESERVE_GB=%q was taken as %q", value, got)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a RESERVE_GB ran a command")
	}
}
