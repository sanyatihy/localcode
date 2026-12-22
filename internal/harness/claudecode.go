package harness

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// envFromFile builds a child environment from the committed file, dropping every
// ANTHROPIC_* and CLAUDE_* entry the parent carries. Dropping them is the point: a stray
// ANTHROPIC_API_KEY outranks the file's credential, and a session launched from inside
// Claude Code exports CLAUDE_CODE_* variables that change the tool set — one such
// environment produced 21 tools where a clean one produced 18.
//
// A machine's own settings come after the committed file's, from
// ~/.config/localcode/claude-code.env when it exists (0064's rule: the repository holds
// defaults, what one machine runs is its state). Same syntax, and a variable set in both
// takes the machine's value, since the harness reads the last entry of a name.
func envFromFile(path string, parent []string) ([]string, error) {
	vars, err := parseEnvFile(path)
	if err != nil {
		return nil, err
	}
	if local := LocalEnvFile(); local != "" {
		if _, statErr := os.Stat(local); statErr == nil {
			own, err := parseEnvFile(local)
			if err != nil {
				return nil, err
			}
			vars = append(vars, own...)
		}
	}
	var env []string
	for _, kv := range parent {
		if name, _, ok := strings.Cut(kv, "="); ok && isAgentVar(name) {
			continue
		}
		env = append(env, kv)
	}
	return append(env, vars...), nil
}

// LocalEnvFile is where this machine keeps what it runs the harness with that the
// committed file does not. Beside the endpoint and ssh files. Overridable for tests, and
// empty when there is no home to look in.
var LocalEnvFile = func() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "localcode", "claude-code.env")
}

func isAgentVar(name string) bool {
	return strings.HasPrefix(name, "ANTHROPIC_") ||
		strings.HasPrefix(name, "CLAUDE_") ||
		name == "CLAUDECODE"
}

// parseEnvFile reads the shell-sourceable KEY="value" form this repo's config files use.
// Strict on purpose: a silently dropped variable serves a different configuration under
// the same label.
func parseEnvFile(path string) ([]string, error) { return ParseEnvFile(path) }

// ParseEnvFile reads one of this repository's KEY="value" files into NAME=value entries.
// Exported for the launcher's own settings file, which uses the same form.
func ParseEnvFile(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("claude-code environment not readable: %w", err)
	}
	defer func() { _ = f.Close() }()

	var out []string
	scan := bufio.NewScanner(f)
	for line := 1; scan.Scan(); line++ {
		text := strings.TrimSpace(scan.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		name, value, ok := strings.Cut(text, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("%s:%d: not KEY=value: %q", path, line, text)
		}
		out = append(out, name+"="+unquote(value))
	}
	if err := scan.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s sets nothing", path)
	}
	return out, nil
}

func unquote(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
