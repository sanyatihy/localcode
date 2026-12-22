package harness

import (
	"context"
	"errors"
	"fmt"

	"github.com/sanyatihy/localcode/internal/eval"
)

// Launched scores a harness as `localcode <name>` opens it: the same configuration, its own
// default tools with a shell among them, and none of the owner's keys. What differs from a
// person's session is that nobody answers its prompts and that it keeps its state in the
// run's own directory, so no run learns from the last.
type Launched struct {
	name    string
	session Session
}

// headless is what each needs to work through one instruction with nobody there, given the
// directory its state goes in. Permission prompts are off in all three.
var headless = map[string]struct {
	open string
	env  string // the variable naming the state directory, for one that has no flag for it
	args func(state string) []string
}{
	"claude-code": {"claude", "CLAUDE_CONFIG_DIR", func(string) []string {
		return []string{"-p", "--permission-mode", "bypassPermissions"}
	}},
	"pi": {"pi", "", func(state string) []string {
		return []string{"-p", "--agent-dir", state, "--session-dir", state}
	}},
	"codex": {"codex", "CODEX_HOME", func(string) []string {
		return []string{"exec", "--skip-git-repo-check"}
	}},
}

// NewLaunched returns the driver for a harness the launcher opens, or false for another name.
func NewLaunched(name string, s Session) (*Launched, bool) {
	_, ok := headless[name]
	// The run's sandbox closes the network, and the search goes with it.
	s.Search, s.Confined = false, true
	return &Launched{name: name, session: s}, ok
}

func (l *Launched) Name() string { return l.name }

func (l *Launched) Drive(ctx context.Context, r eval.Run) error {
	if r.SandboxProfile == "" {
		return errors.New("runs with its permission prompts off, so only inside a sandbox: pass -offline")
	}
	if l.session.Context <= 0 {
		return fmt.Errorf("%s does not say what context it serves, and %s has to be told",
			l.session.Endpoint, l.name)
	}
	h := headless[l.name]
	o, err := Open(h.open, l.session, append(h.args(r.StateDir), r.Instruction))
	if err != nil {
		return err
	}
	if h.env != "" {
		o.Env = setEnv(o.Env, h.env, r.StateDir)
	}
	return run(ctx, r, o.Bin, o.Env, o.Args...)
}
