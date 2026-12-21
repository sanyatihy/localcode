package harness

import (
	"encoding/json"
	"fmt"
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
}

// Opening is how one harness is opened. Briefing is text for its system prompt, empty for
// none, and Confined says a sandbox is already around it.
type Opening struct {
	Served
	Root     string // the localcode checkout its configuration is read from
	Search   bool
	Briefing string
	Confined bool
}

var openers = map[string]func(Opening) (Opened, error){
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
func Open(name string, s Opening, args []string) (Opened, error) {
	open := openers[name]
	if open == nil {
		return Opened{}, fmt.Errorf("%q is not a harness localcode opens", name)
	}
	bin, err := exec.LookPath(name)
	if err != nil {
		return Opened{}, fmt.Errorf("%s is not on PATH: %w", name, err)
	}
	o, err := open(s)
	if err != nil {
		return Opened{}, err
	}
	o.Bin, o.Args = bin, append(o.Args, args...)
	return o, nil
}

func openClaude(s Opening) (Opened, error) {
	env, err := EnvFromFile(ClaudeCodeEnvFile(s.Root))
	if err != nil {
		return Opened{}, err
	}
	_, output, err := declared(env)
	if err != nil {
		return Opened{}, err
	}
	if output >= s.Context {
		return Opened{}, fmt.Errorf("CLAUDE_CODE_MAX_OUTPUT_TOKENS is %d and the server serves %d: "+
			"a reply that long leaves no room for a prompt", output, s.Context)
	}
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
	return Opened{Args: args, Env: env, Writable: homeDirs(".claude")}, nil
}

func openPi(s Opening) (Opened, error) {
	env := append(piEnv(), "LOCALCODE_ENDPOINT="+s.Endpoint, "LOCALCODE_MODEL="+s.Model,
		"LOCALCODE_CONTEXT="+strconv.Itoa(s.Context))
	if s.Search {
		env = append(env, "LOCALCODE_SEARCH="+SearchURL)
	}
	args := []string{"-e", filepath.Join(s.Root, "harness", "pi", "served.js"),
		"--provider", "localcode", "--model", s.Model}
	if s.Briefing != "" {
		args = append(args, "--append-system-prompt", s.Briefing)
	}
	return Opened{Args: args, Env: env, Writable: homeDirs(".pi")}, nil
}

func openCodex(s Opening) (Opened, error) {
	set := func(key, toml string) []string { return []string{"-c", key + "=" + toml} }
	args := set("model", strconv.Quote(s.Model))
	args = append(args, set("model_provider", `"localcode"`)...)
	args = append(args, set("model_providers.localcode", fmt.Sprintf(
		`{name="localcode", base_url=%s, wire_api="responses"}`, strconv.Quote(s.Endpoint+"/v1")))...)
	args = append(args, set("model_context_window", strconv.Itoa(s.Context))...)
	if s.Search {
		args = append(args, set("mcp_servers.exa", fmt.Sprintf(`{url=%s}`, strconv.Quote(SearchURL)))...)
	}
	if s.Briefing != "" {
		args = append(args, set("developer_instructions", strconv.Quote(s.Briefing))...)
	}
	if s.Confined {
		// Codex confines its own commands with the same mechanism, and macOS refuses one
		// sandbox inside another: every command would fail. The outer one holds it instead.
		args = append(args, set("sandbox_mode", `"danger-full-access"`)...)
	}
	return Opened{Args: args, Env: os.Environ(), Writable: homeDirs(".codex")}, nil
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
