package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// SearchURL is the web search a session is given. A local model has none of its own: Claude
// Code's runs on Anthropic's side and answers empty here. Exa's takes no account.
const SearchURL = "https://mcp.exa.ai/mcp"

// Served is what a running server says about itself, and what a harness opened on it needs.
type Served struct {
	Endpoint string
	Model    string
	Context  int
}

// Opened is a harness ready to run: its binary, arguments and whole environment, and the
// directories it keeps its own state in, which a sandbox has to leave writable.
type Opened struct {
	Bin      string
	Args     []string
	Env      []string
	Writable []string
	// OnPath are folders under Writable the harness puts first on its commands' PATH, which a
	// sandbox has to keep unwritable, or a command placed there would run before the guard's.
	OnPath []string
	Hidden []string // names of the owner's variables the harness is not given
}

// Session is how one harness is opened. Briefing is text for its system prompt, empty for
// none, and Confined says a sandbox is already around it.
type Session struct {
	Served
	Root     string // the localcode checkout its configuration is read from
	Search   bool
	Briefing string
	Confined bool

	parent []string // the owner's environment less what looks like a credential
	own    []string // the user's own arguments, which an opener reads and never changes
}

var openers = map[string]func(Session) (Opened, error){
	"claude": openClaude,
	"pi":     openPi,
	"codex":  openCodex,
}

// Openable reports whether name is a harness Open knows.
func Openable(name string) bool { return openers[name] != nil }

// OpenNames lists them for a usage text.
func OpenNames() string {
	return strings.Join(slices.Sorted(maps.Keys(openers)), ", ")
}

// Open configures a harness for one process and changes none of its settings: a plain run
// of it still goes where the user sent it. args are the user's own and pass through last.
func Open(name string, s Session, args []string) (Opened, error) {
	open := openers[name]
	if open == nil {
		return Opened{}, fmt.Errorf("%q is not a harness localcode opens", name)
	}
	bin, err := exec.LookPath(name)
	if err != nil {
		return Opened{}, fmt.Errorf("%s is not on PATH: %w", name, err)
	}
	var hidden []string
	s.parent, hidden = WithoutSecrets(os.Environ())
	s.own = args
	o, err := open(s)
	if err != nil {
		return Opened{}, err
	}
	o.Hidden = hidden
	o.Bin, o.Args = bin, append(o.Args, args...)
	return o, nil
}

func openClaude(s Session) (Opened, error) {
	env, err := envFromFile(ClaudeCodeEnvFile(s.Root), s.parent)
	if err != nil {
		return Opened{}, err
	}
	output, err := replyLimit(s.Context)
	if err != nil {
		return Opened{}, err
	}
	if output >= s.Context {
		return Opened{}, fmt.Errorf("CLAUDE_CODE_MAX_OUTPUT_TOKENS is %d and the server serves %d: "+
			"a reply that long leaves no room for a prompt", output, s.Context)
	}
	env = setEnv(env, "CLAUDE_CODE_MAX_OUTPUT_TOKENS", strconv.Itoa(output))
	env = setEnv(env, "ANTHROPIC_BASE_URL", s.Endpoint)
	// Prompt and reply share the served context, and Claude Code compacts against this one.
	env = setEnv(env, "CLAUDE_CODE_MAX_CONTEXT_TOKENS", strconv.Itoa(s.Context-output))
	for _, name := range []string{"ANTHROPIC_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL",
		"ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL"} {
		env = setEnv(env, name, s.Model)
	}
	// Joined with `=`, because both take a list and would swallow the user's prompt as part
	// of it.
	args := []string{"--disallowedTools=WebSearch"}
	if s.Confined {
		// Ahead of the wrappers on its PATH, so a listed form is refused before it runs, with
		// Claude Code's own message.
		for _, rule := range claudeDenyRules() {
			args = append(args, "--disallowedTools="+rule)
		}
	}
	if isQwen4(s.Model) {
		// Claude Code sends its own effort level, from the user's settings, and the server takes
		// it as Qwen4's. Its medium and max are levels Qwen4 refuses with HTTP 400.
		args = append(args, "--effort="+qwen4Effort)
	}
	if s.Search {
		servers, err := json.Marshal(map[string]any{"mcpServers": map[string]any{
			"exa": map[string]string{"type": "http", "url": SearchURL}}})
		if err != nil {
			return Opened{}, err
		}
		args = append(args, "--mcp-config="+string(servers))
	}
	if s.Briefing != "" {
		args = append(args, "--append-system-prompt="+s.Briefing)
	}
	if !namesPermissionMode(s.own) {
		// Auto mode's check runs on Anthropic's side and never reaches a local model, so it
		// refuses every action, and the default mode asks before every edit.
		args = append(args, "--permission-mode=acceptEdits")
	}
	return Opened{Args: args, Env: env, Writable: homeDirs(".claude")}, nil
}

// namesPermissionMode reports whether the user chose Claude Code's mode themselves, in
// either spelling of the flag or by skipping permissions, which is a mode of its own.
func namesPermissionMode(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool {
		return a == "--permission-mode" || strings.HasPrefix(a, "--permission-mode=") ||
			a == "--dangerously-skip-permissions"
	})
}

// qwen4Effort is the reasoning effort every harness asks Qwen4 for, the one the node serves by
// default too (config/node-qwen4.env). The owner chose xhigh over high in 0076: 70% of the
// graded cases against 60%, and fewer collapsed answers, for about 30% more time.
const qwen4Effort = "xhigh"

func isQwen4(model string) bool { return strings.Contains(strings.ToLower(model), "qwen4") }

func openPi(s Session) (Opened, error) {
	env := append(piEnv(s.parent), "LOCALCODE_ENDPOINT="+s.Endpoint, "LOCALCODE_MODEL="+s.Model,
		"LOCALCODE_CONTEXT="+strconv.Itoa(s.Context))
	if s.Search {
		env = append(env, "LOCALCODE_SEARCH="+SearchURL)
	}
	args := []string{"-e", filepath.Join(s.Root, "harness", "pi", "served.js"),
		"--provider", "localcode", "--model", s.Model}
	if isQwen4(s.Model) {
		// Pi asks for its own default, high, which the server's default does not override. A
		// --thinking the user passes comes after this one, and is the one Pi takes.
		args = append(args, "--thinking", qwen4Effort)
	}
	if s.Briefing != "" {
		args = append(args, "--append-system-prompt", s.Briefing)
	}
	// Pi puts ~/.pi/agent/bin first on its shell's PATH (1.11.0).
	return Opened{Args: args, Env: env, Writable: homeDirs(".pi"), OnPath: homeDirs(".pi/agent/bin")}, nil
}

func openCodex(s Session) (Opened, error) {
	set := func(key, toml string) []string { return []string{"-c", key + "=" + toml} }
	args := set("model", strconv.Quote(s.Model))
	args = append(args, set("model_provider", `"localcode"`)...)
	args = append(args, set("model_providers.localcode", fmt.Sprintf(
		`{name="localcode", base_url=%s, wire_api="responses"}`, strconv.Quote(s.Endpoint+"/v1")))...)
	args = append(args, set("model_context_window", strconv.Itoa(s.Context))...)
	if isQwen4(s.Model) {
		// The user's own default is often `medium`, and Qwen4 answers that with HTTP 400: it
		// takes low, high and xhigh.
		args = append(args, set("model_reasoning_effort", strconv.Quote(qwen4Effort))...)
	}
	// Its shell snapshot runs ~/.zshrc and hands every command what that exports, which brings
	// back the keys the environment above was cleared of.
	args = append(args, set("features.shell_snapshot", "false")...)
	// No search: on 0.177 and 0.179 a session given Exa's server never called it, and one asked
	// to by name said its tools could not be called and went through the machine for another way.
	if s.Briefing != "" {
		args = append(args, set("developer_instructions", strconv.Quote(s.Briefing))...)
	}
	if s.Confined {
		// Codex confines its own commands with the same mechanism, and macOS refuses one
		// sandbox inside another: every command would fail. The outer one holds it instead.
		args = append(args, set("sandbox_mode", `"danger-full-access"`)...)
		// Its commands otherwise run in a login shell, whose startup puts /usr/bin and
		// Homebrew back ahead of the wrappers the launcher put first on PATH.
		args = append(args, set("allow_login_shell", "false")...)
	}
	return Opened{Args: args, Env: s.parent, Writable: homeDirs(".codex")}, nil
}

func homeDirs(names ...string) []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, filepath.Join(home, n))
	}
	return out
}

// ClaudeCodeEnvFile is the committed environment inside a checkout. Exported because it is
// also what says a directory is a localcode checkout at all.
func ClaudeCodeEnvFile(root string) string {
	return filepath.Join(root, "harness", "claude-code", "claude-code.env")
}

// replyLimit is how long one reply may be: a quarter of the served context, as Pi is given,
// unless this machine's own claude-code.env names a limit. The committed file's is for the flow
// that sources it by hand. A thinking model's reasoning counts against it, and Qwen4 at high
// effort spent all of 32,768 planning a task of five packages, which ended the session.
func replyLimit(context int) (int, error) {
	local := LocalEnvFile()
	if local == "" {
		return context / 4, nil
	}
	if _, err := os.Stat(local); errors.Is(err, fs.ErrNotExist) {
		return context / 4, nil
	}
	vars, err := ParseEnvFile(local)
	if err != nil {
		return 0, err
	}
	limit := context / 4
	for _, kv := range vars {
		if value, ok := strings.CutPrefix(kv, "CLAUDE_CODE_MAX_OUTPUT_TOKENS="); ok {
			if limit, err = strconv.Atoi(value); err != nil || limit <= 0 {
				return 0, fmt.Errorf("%s: CLAUDE_CODE_MAX_OUTPUT_TOKENS is not a number of tokens: %q", local, value)
			}
		}
	}
	return limit, nil
}

// setEnv replaces a variable rather than appending a second one. Two entries for one name
// leave which of them the harness reads to the C library.
func setEnv(env []string, name, value string) []string {
	entry := name + "=" + value
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); k == name {
			if replaced {
				continue
			}
			kv, replaced = entry, true
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, entry)
	}
	return out
}

// piEnv is the parent's environment with pi's own variables dropped. A session launched
// from inside pi inherits its session id and its provider, which would point this one at
// another session's file.
func piEnv(parent []string) []string {
	var env []string
	for _, kv := range parent {
		if name, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(name, "PI_") {
			continue
		}
		env = append(env, kv)
	}
	return env
}
