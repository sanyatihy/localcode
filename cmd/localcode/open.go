package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/sanyatihy/localcode/internal/harness"
)

// openHarness starts the model where nothing serves it and runs one harness on it, with the
// user's arguments untouched and nothing written to that harness's own settings.
func openHarness(o opts, name string, args []string) (int, error) {
	here, err := loopback(o.endpoint)
	if err != nil {
		return 2, err
	}
	root, err := resolveCheckout(o.checkout)
	if err != nil {
		return 2, err
	}
	// Before the server: a harness that is not installed, or a sandbox that cannot be
	// honoured, should not cost a model load.
	if _, err := exec.LookPath(name); err != nil {
		return 2, fmt.Errorf("%s is not on PATH: %w", name, err)
	}
	if o.unconfined && o.offline {
		return 2, errors.New("-offline closes the sandbox's network, and -unconfined runs no sandbox: give one of them")
	}
	if !o.unconfined {
		if _, err := os.Stat(sandboxExec); err != nil {
			return 2, fmt.Errorf("no %s, so %s cannot be sandboxed: -unconfined runs it without one", sandboxExec, name)
		}
	}
	if !here && o.configGiven {
		return 2, remoteConfigRefused(o.config)
	}
	if err := ensureServer(root, o.endpoint, o.config, o.noServe, here); err != nil {
		return 2, err
	}
	context, model, err := servedContext(o.endpoint)
	if err != nil {
		return 2, err
	}
	endpoint := o.endpoint
	// Only a sandbox without the network needs the model on loopback. Everything else goes
	// to it directly.
	if !here && o.offline {
		proxied, stop, err := serveRemote(o.endpoint)
		if err != nil {
			return 2, err
		}
		defer stop()
		endpoint = proxied
	}
	s := harness.Session{
		Served: harness.Served{Endpoint: endpoint, Model: model, Context: context},
		Root:   root,
		// A sandbox that closes the network closes the search with it.
		Search:   !o.noSearch && !o.offline,
		Confined: !o.unconfined,
	}
	cwd, err := os.Getwd()
	if err != nil {
		return 2, fmt.Errorf("no working directory: %w", err)
	}
	if s.Confined {
		s.Briefing = sandboxBriefing(cwd)
	}
	h, err := harness.Open(name, s, args)
	if err != nil {
		return 2, err
	}
	if n := len(h.Hidden); n > 0 {
		fmt.Fprintf(os.Stderr, "not given to %s: %d variable(s) that look like keys. Name one in %s to pass it\n",
			name, n, harness.PassFile())
	}
	if o.unconfined {
		fmt.Fprintf(os.Stderr, "%s runs unconfined: it can write anywhere you can, read your credential "+
			"directories and run any command\n", name)
	} else if h, err = confine(h, cwd, !o.offline); err != nil {
		return 2, err
	}
	return runForeground(h)
}

// servedContext is what the endpoint says it serves: its context, which `-config` moves and
// no file here can know, and the name to ask for the model by.
func servedContext(endpoint string) (int, string, error) {
	p, err := readProps(endpoint)
	if err != nil {
		return 0, "", err
	}
	if p == nil || p.Settings.NCtx <= 0 {
		return 0, "", fmt.Errorf("%s does not say what context it serves", endpoint)
	}
	if p.ModelID != "" {
		return p.Settings.NCtx, p.ModelID, nil
	}
	return p.Settings.NCtx, filepath.Base(p.ModelPath), nil
}

// confine puts a harness inside the seatbelt policy below, with the network open unless net
// is false and the wrappers for the listed commands first on its PATH.
func confine(h harness.Opened, cwd string, net bool) (harness.Opened, error) {
	state, err := repoState(cwd)
	if err != nil {
		return h, err
	}
	guard, err := writeGuard()
	if err != nil {
		return h, err
	}
	h.Env = withPathFirst(h.Env, guard)
	profile, err := writeSandboxProfile(state, cwd, net, h.Writable, h.OnPath)
	if err != nil {
		return h, err
	}
	h.Args = append([]string{"-f", profile, h.Bin}, h.Args...)
	h.Bin = sandboxExec
	return h, nil
}

// agentGrace is how long a harness told to end may take to save its session. A var so a test
// need not wait it out.
var agentGrace = 5 * time.Second

// runForeground gives the harness this terminal and passes its exit code through. Interrupts
// are the harness's: it shares the terminal's foreground group and gets each one itself, so
// this process only has to outlive them. Caught rather than ignored, because an ignored
// signal stays ignored in a child. A signal that ends this process ends the harness first,
// which would otherwise run on and hold the server's slot.
func runForeground(h harness.Opened) (int, error) {
	held := make(chan os.Signal, 1)
	signal.Notify(held, os.Interrupt, syscall.SIGQUIT)
	defer signal.Stop(held)
	ending := make(chan os.Signal, 1)
	signal.Notify(ending, syscall.SIGTERM)
	// Under nohup it arrives ignored, and asking for it would undo that.
	if !signal.Ignored(syscall.SIGHUP) {
		signal.Notify(ending, syscall.SIGHUP)
	}
	defer signal.Stop(ending)

	cmd := exec.Command(h.Bin, h.Args...)
	cmd.Env = h.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return 2, fmt.Errorf("could not run %s: %w", h.Bin, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var err error
	select {
	case err = <-done:
	case sig := <-ending:
		endAgent(cmd.Process, done)
		if s, ok := sig.(syscall.Signal); ok {
			return 128 + int(s), nil
		}
		return 1, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if code := exit.ExitCode(); code >= 0 {
			return code, nil
		}
		return 1, nil // ended by a signal
	}
	if err != nil {
		return 2, fmt.Errorf("could not run %s: %w", h.Bin, err)
	}
	return 0, nil
}

// endAgent asks a harness to end, and kills one that has not within agentGrace. Only the
// harness: its group is this process's and may be the calling script's too.
func endAgent(p *os.Process, done <-chan error) {
	_ = p.Signal(syscall.SIGTERM) // it may have ended already, and done says so
	select {
	case <-done: //nolint:errcheck // how it ended is not this process's exit code any more
	case <-time.After(agentGrace):
		_ = p.Kill()
		<-done //nolint:errcheck // the same
	}
}
