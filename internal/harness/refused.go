package harness

import (
	"path/filepath"
	"slices"
	"strings"
)

// refusal is one destructive form a sandboxed session may not run: what it is called, the
// command and the subcommand words it starts with, and whatever else in the arguments makes
// it that form. A form whose subcommand alone is the whole of it has no match.
type refusal struct {
	form  string
	cmd   string
	sub   []string
	match func(rest []string) bool
	// The prefixes Claude Code's own rules can say it with. None where they cannot: a rule
	// for `git restore` would refuse `git restore --staged` too, since a deny rule wins over
	// every allow.
	claude []string
}

// refusals is the one list. Each form loses work the repository has no other copy of, or
// reaches past it: to the remote, to root, to the machine's services or to processes it did
// not start. Docker is not on it: the owner's agents run containers.
var refusals = []refusal{
	{form: "git push", cmd: "git", sub: []string{"push"}, claude: []string{"git push"}},
	{form: "git reset --hard", cmd: "git", sub: []string{"reset"}, match: hasOption("--hard"), claude: []string{"git reset --hard"}},
	{form: "git clean", cmd: "git", sub: []string{"clean"}, claude: []string{"git clean"}},
	{form: "git checkout --", cmd: "git", sub: []string{"checkout"}, match: hasWord("--"), claude: []string{"git checkout --"}},
	{form: "git restore without --staged", cmd: "git", sub: []string{"restore"}, match: restoresWorktree},
	{form: "git stash drop", cmd: "git", sub: []string{"stash", "drop"}, claude: []string{"git stash drop"}},
	{form: "git stash clear", cmd: "git", sub: []string{"stash", "clear"}, claude: []string{"git stash clear"}},
	{form: "git worktree remove", cmd: "git", sub: []string{"worktree", "remove"}, claude: []string{"git worktree remove"}},
	{form: "sudo", cmd: "sudo", claude: []string{"sudo"}},
	{form: "launchctl", cmd: "launchctl", claude: []string{"launchctl"}},
	{form: "rm, recursive and forced", cmd: "rm", match: recursiveAndForced,
		claude: []string{"rm -rf", "rm -fr", "rm -Rf", "rm -fR", "rm -r -f", "rm -f -r", "rm -R -f", "rm -f -R"}},
	// kill is also a shell builtin, which no wrapper on PATH sees: Claude Code's rule stops it
	// there, and elsewhere the wrapper stops only /bin/kill, as `xargs kill` runs it.
	{form: "kill", cmd: "kill", claude: []string{"kill"}},
	{form: "pkill", cmd: "pkill", claude: []string{"pkill"}},
	{form: "killall", cmd: "killall", claude: []string{"killall"}},
}

// Guarded reports whether name is a command a sandboxed session reaches through a wrapper.
func Guarded(name string) bool { return slices.Contains(GuardedCommands(), name) }

// GuardedCommands lists them, each once.
func GuardedCommands() []string {
	var out []string
	for _, r := range refusals {
		if !slices.Contains(out, r.cmd) {
			out = append(out, r.cmd)
		}
	}
	return out
}

// RefusedForms names every listed form, for a session's briefing.
func RefusedForms() []string {
	out := make([]string, 0, len(refusals))
	for _, r := range refusals {
		out = append(out, r.form)
	}
	return out
}

// Refused names the listed form argv is, and "" when it is none. argv[0] is the command,
// by name or by path. Global options before a subcommand are read past, so `git -C dir
// push` is `git push`; an alias, or a path to the real binary, is not seen at all, and the
// sandbox is what holds against those.
func Refused(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	cmd := filepath.Base(argv[0])
	words := subcommand(cmd, argv[1:])
	for _, r := range refusals {
		if r.cmd != cmd {
			continue
		}
		rest, ok := startsWith(words, r.sub)
		if ok && (r.match == nil || r.match(rest)) {
			return r.form
		}
	}
	return ""
}

// startsWith reports whether the words begin with sub, the first word being the subcommand
// and each after it the first word that is not an option, and returns what follows.
func startsWith(words, sub []string) ([]string, bool) {
	for _, s := range sub {
		i := slices.IndexFunc(words, func(w string) bool { return !strings.HasPrefix(w, "-") })
		if i < 0 || words[i] != s {
			return nil, false
		}
		words = words[i+1:]
	}
	return words, true
}

// valueOptions are the global options that take the next word as their value, for each
// command whose subcommand comes after them.
var valueOptions = map[string][]string{
	"git": {"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--config-env", "--super-prefix"},
}

// subcommand drops the global options in front of a command's subcommand.
func subcommand(cmd string, args []string) []string {
	takes := valueOptions[cmd]
	if takes == nil {
		return args
	}
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if slices.Contains(takes, args[0]) && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	return args
}

// options is the arguments up to `--`, after which everything is a path.
func options(rest []string) []string {
	if i := slices.Index(rest, "--"); i >= 0 {
		return rest[:i]
	}
	return rest
}

func hasOption(name string) func([]string) bool {
	return func(rest []string) bool { return slices.ContainsFunc(options(rest), longOption(name)) }
}

// longOption matches a long option as written or abbreviated, since git takes any prefix of
// one that no other option shares: `--har` is `--hard`. Four characters and up, which is where
// the options this list reads stop sharing one.
func longOption(name string) func(string) bool {
	return func(a string) bool {
		a, _, _ = strings.Cut(a, "=")
		return a == name || (len(a) >= 4 && strings.HasPrefix(a, "--") && strings.HasPrefix(name, a))
	}
}

func hasWord(word string) func([]string) bool {
	return func(rest []string) bool { return slices.Contains(rest, word) }
}

// recursiveAndForced reports whether an rm both recurses and forces, however the options are
// spelt: -rf, -fR, -r -f, --recursive --force, before any `--`. Of -f and -i the later wins, as
// rm reads them, so `rm -rfi` asks and is not refused. GNU's long options are taken from three
// characters, where they stop sharing a prefix.
func recursiveAndForced(rest []string) bool {
	recursive, forced := false, false
	long := func(a, name string) bool { return len(a) >= 3 && strings.HasPrefix(name, a) }
	for _, a := range options(rest) {
		switch {
		case strings.HasPrefix(a, "--"):
			a, _, _ = strings.Cut(a, "=")
			switch {
			case long(a, "--recursive"):
				recursive = true
			case long(a, "--force"):
				forced = true
			case long(a, "--interactive"):
				forced = false
			}
		case strings.HasPrefix(a, "-"):
			for _, c := range a[1:] {
				switch c {
				case 'r', 'R':
					recursive = true
				case 'f':
					forced = true
				case 'i':
					forced = false
				}
			}
		}
	}
	return recursive && forced
}

// restoresWorktree reports whether a `git restore` writes the working tree: always without
// --staged, and with it when --worktree is named too.
func restoresWorktree(rest []string) bool {
	staged, worktree := false, false
	opts := options(rest)
	for i := 0; i < len(opts); i++ {
		a := opts[i]
		switch {
		case longOption("--staged")(a):
			staged = true
		case longOption("--worktree")(a):
			worktree = true
		case longOption("--source")(a):
			if !strings.Contains(a, "=") {
				i++ // its value
			}
		case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--"):
			// A cluster of short options, as in -SW. An s takes the rest, or the next word,
			// as the tree to restore from.
			for j, c := range a[1:] {
				if c == 's' {
					if j == len(a)-2 {
						i++
					}
					break
				}
				staged = staged || c == 'S'
				worktree = worktree || c == 'W'
			}
		}
	}
	return !staged || worktree
}

// claudeDenyRules is the list as Claude Code's own permission rules, for the forms its rule
// syntax can say. Each prefix is denied alone and with arguments after it.
func claudeDenyRules() []string {
	var out []string
	for _, r := range refusals {
		for _, p := range r.claude {
			out = append(out, "Bash("+p+")", "Bash("+p+" *)")
		}
	}
	return out
}
