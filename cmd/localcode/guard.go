package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/sanyatihy/localcode/internal/harness"
)

// guardDir is where the wrappers a sandboxed harness finds first on its PATH are linked:
// readable inside the sandbox and, by the profile's last rule, never writable, so a session
// cannot replace one. Beside the repositories' state rather than in it, because that is
// writable.
func guardDir() (string, error) {
	base, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "guard"), nil
}

// writeGuard links this binary into the guard directory under each guarded command's name,
// and returns the directory. Run under one of those names, it is the wrapper (guard below).
// Each link is replaced whole, since another session may be starting beside this one.
func writeGuard() (string, error) {
	dir, err := guardDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("could not make %s: %w", dir, err)
	}
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("could not find this binary to link the wrappers to: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	for _, name := range harness.GuardedCommands() {
		link := filepath.Join(dir, name)
		tmp := link + ".tmp" + strconv.Itoa(os.Getpid())
		_ = os.Remove(tmp)
		if err := os.Symlink(self, tmp); err != nil {
			return "", fmt.Errorf("could not link the %s wrapper: %w", name, err)
		}
		if err := os.Rename(tmp, link); err != nil {
			_ = os.Remove(tmp)
			return "", fmt.Errorf("could not link the %s wrapper: %w", name, err)
		}
	}
	return dir, nil
}

// withPathFirst puts dir at the front of the environment's PATH.
func withPathFirst(env []string, dir string) []string {
	out := make([]string, 0, len(env)+1)
	found := false
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok && !found {
			kv, found = "PATH="+dir+string(os.PathListSeparator)+v, true
		} else if ok {
			continue
		}
		out = append(out, kv)
	}
	if !found {
		out = append(out, "PATH="+dir)
	}
	return out
}

// guard is this binary run as one of the wrappers: a listed form is refused with a message
// naming it, and anything else is the real command, found further down PATH, exec'd in this
// process's place.
func guard(name string, args []string, stderr io.Writer) int {
	if form := harness.Refused(append([]string{name}, args...)); form != "" {
		_, _ = fmt.Fprintf(stderr, "localcode: `%s` is refused in this sandboxed session. Do not work around it: "+
			"say that it is needed, and the user runs it or opens the session with -unconfined.\n", form)
		return 1
	}
	real, err := realCommand(name)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "localcode: "+err.Error())
		return 127
	}
	err = syscall.Exec(real, append([]string{name}, args...), os.Environ())
	_, _ = fmt.Fprintf(stderr, "localcode: could not run %s: %v\n", real, err)
	return 126
}

// realCommand is the first executable of that name on PATH that is not this binary.
func realCommand(name string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	me, err := os.Stat(self)
	if err != nil {
		return "", err
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, name)
		info, err := os.Stat(p)
		// Access, not the mode bits: an executable bit this user does not hold is one exec
		// would fail on, where the next on PATH may run.
		if err != nil || info.IsDir() || syscall.Access(p, 1) != nil || os.SameFile(info, me) {
			continue
		}
		return p, nil
	}
	return "", errors.New("no " + name + " on PATH besides this wrapper")
}
