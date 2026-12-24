// Command localcode drives the local model from whatever repository the developer is
// standing in. It is the only thing here meant to be installed rather than run from this
// checkout, which is why it carries that checkout's path instead of looking for one.
//
// It serves the model and opens a harness on it. It runs no session of its own, and writes
// nothing to the repository it is run in or to any harness's settings.
//
// Exit codes are the contract:
//
//	0  the subcommand answered yes
//	1  the subcommand answered no
//	2  the command could not be carried out (no checkout, no server, bad flags)
//
// A harness's own exit code is passed through as it is.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/sanyatihy/localcode/internal/build"
	"github.com/sanyatihy/localcode/internal/harness"
)

// checkout is the localcode checkout this binary was built from, stamped in by
// `make install`. Nothing searches for it: a launcher that guesses which checkout it
// belongs to picks the wrong one as soon as there are two.
var checkout = ""

const usage = `localcode — serve the local model, and open a coding harness on it

usage:
  localcode [flags] <harness> [args]   start the model if it is down and open a harness on
                                       it: %s. args are the harness's own
  localcode [flags] serve              start the model and keep it in this terminal
  localcode start                      start it in the background and return when it answers
  localcode stop                       stop it, waiting for the memory back
  localcode status                     what is being served, if anything
  localcode --help

flags, before the command:
  -unconfined        run a harness outside the sandbox it otherwise runs in
  -offline           close the sandbox's network to all but loopback
  -no-search         give a harness no web search; it otherwise uses Exa, a third party
  -config file       the serving config to start (default SERVE_CONFIG in
                     ~/.config/localcode/localcode.env, else config/agent.env)
  -endpoint url      the server to use (default ~/.config/localcode/endpoint, else
                     http://127.0.0.1:8081)
  -no-serve          refuse if no server is running, rather than starting one
  -checkout dir      the localcode checkout to read configuration from
  -version           print which build this is
`

// opts is what the flags settled, for the commands that open something.
type opts struct {
	checkout string
	endpoint string
	config   string
	// configGiven is whether -config was typed, and not filled in by the machine's default.
	configGiven bool
	noServe     bool
	unconfined  bool
	offline     bool
	noSearch    bool
}

func main() {
	// Linked under a guarded command's name, this binary is that command's wrapper.
	if name := filepath.Base(os.Args[0]); harness.Guarded(name) {
		os.Exit(guard(name, os.Args[1:], os.Stderr))
	}
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "localcode: "+err.Error())
	}
	os.Exit(code)
}

func run(argv []string) (int, error) {
	if err := retired(argv); err != nil {
		return 2, err
	}
	fs := flag.NewFlagSet("localcode", flag.ContinueOnError)
	var o opts
	fs.StringVar(&o.checkout, "checkout", "", "the localcode checkout to read configuration from")
	endpoint := fs.String("endpoint", "", "the server to use")
	config := fs.String("config", "", "the serving config to start")
	fs.BoolVar(&o.unconfined, "unconfined", false, "run a harness outside the sandbox")
	fs.BoolVar(&o.offline, "offline", false, "close the sandbox's network to all but loopback")
	fs.BoolVar(&o.noSearch, "no-search", false, "give a harness no web search")
	fs.BoolVar(&o.noServe, "no-serve", false, "refuse if no server is running")
	version := fs.Bool("version", false, "print which build this is, and exit")
	// Its own printing off: it follows one line of error with every flag it knows.
	fs.SetOutput(io.Discard)
	help := func() { fmt.Fprintf(os.Stderr, usage, harness.OpenNames()) }
	if err := fs.Parse(argv); errors.Is(err, flag.ErrHelp) {
		help()
		return 0, nil
	} else if err != nil {
		return 2, fmt.Errorf("%w: `localcode -h` lists what there is", err)
	}
	if *version {
		fmt.Println(build.Version("localcode"))
		return 0, nil
	}

	// Before the checkout, the server and the sandbox: every rule below turns on what kind
	// of endpoint this is, so one nothing can classify is refused before anything runs.
	server, from, err := resolveEndpoint(*endpoint)
	if err != nil {
		return 2, err
	}
	if _, err := loopback(server); err != nil {
		return 2, err
	}
	o.endpoint, o.configGiven = server, *config != ""
	if o.config, err = resolveConfig(*config); err != nil {
		return 2, err
	}

	args := fs.Args()
	if len(args) == 0 {
		help()
		return 2, nil
	}
	if misplaced(args) {
		return 2, fmt.Errorf("%q takes nothing after it: options come first, as in `localcode %s %s`",
			args[0], strings.Join(args[1:], " "), args[0])
	}
	switch name := args[0]; {
	case harness.Openable(name):
		return openHarness(o, name, args[1:])
	case name == "status":
		return status(os.Stdout, server, from)
	case name == "serve":
		// Whether -config was typed, and not what the machine's own default filled in: the
		// serving daemon refuses a config somebody asked for, not one always run here.
		return serveServer(o.checkout, server, o.config, o.configGiven)
	case name == "start":
		return startServer(o.checkout, server, o.config, o.configGiven)
	case name == "stop":
		return stopServer(o.checkout, server)
	default:
		return 2, fmt.Errorf("%q is not a command: the commands are %s, serve, start, status and stop. "+
			"An instruction goes to a harness, as in `localcode <harness> \"%s\"`",
			name, harness.OpenNames(), strings.Join(args, " "))
	}
}

// retiredFlags and retiredCommands belonged to the sessions localcode ran itself until 0072,
// and -sandbox and -net to the opt-in sandbox 0078 made the default. They are named rather
// than left to `flag provided but not defined`, because each was typed for a reason
// something else now answers. -sandbox is refused rather than accepted as a no-op: alone it
// closed the network, which the default no longer does.
var retiredFlags = map[string]string{
	"sandbox":         "a harness is sandboxed by default: `-offline` also closes its network, and `-unconfined` runs it outside",
	"net":             "a sandboxed harness has the network by default: `-offline` closes it",
	"continue":        "the harness keeps its own sessions: `localcode <harness> --continue`, in its own spelling",
	"resume":          "the harness keeps its own sessions: pass its own option after its name",
	"fork":            "the harness keeps its own sessions: pass its own option after its name",
	"harness":         "name the harness instead: `localcode <harness>`",
	"sessions":        "a session is no longer cut into several: the harness compacts its own context",
	"session-timeout": "a session is no longer cut into several: the harness compacts its own context",
	"ceiling":         "a session has no budget: the harness compacts its own context",
	"calls":           "a session has no budget: the harness compacts its own context",
	"jsonl":           "there is no session account to append: the harness keeps its own",
}

var retiredCommands = map[string]string{
	"sessions": "the harness lists its own sessions",
	"account":  "the harness reports its own usage",
	"hook":     "localcode installs no hooks; remove it from the settings that call it",
}

// retired refuses what 0072 removed. It reads only as far as the command, since everything
// after a harness's name is that harness's own.
func retired(argv []string) error {
	for _, a := range argv {
		if name, isFlag := strings.CutPrefix(a, "-"); isFlag {
			name, _, _ = strings.Cut(strings.TrimPrefix(name, "-"), "=")
			if why, gone := retiredFlags[name]; gone {
				return fmt.Errorf("-%s is gone: %s", name, why)
			}
			continue
		}
		if why, gone := retiredCommands[a]; gone {
			return fmt.Errorf("%q is gone: %s", a, why)
		}
		if harness.Openable(a) {
			return nil
		}
	}
	return nil
}

// misplaced reports a command that takes no arguments and was given some. Flags end at the
// first word, so `localcode serve -config other.env` parsed as `serve` and served the default,
// saying nothing: it began downloading a model nobody had asked for.
func misplaced(args []string) bool {
	return len(args) > 1 && slices.Contains([]string{"serve", "start", "status", "stop"}, args[0])
}

// resolveCheckout prefers the flag, then the stamped path. It refuses rather than
// searching: the error names the one command that fixes it, which a guess cannot.
func resolveCheckout(flagValue string) (string, error) {
	for _, candidate := range []string{flagValue, checkout} {
		if candidate == "" {
			continue
		}
		// The server script rather than any harness's configuration: which agent a chain
		// runs in is a choice, and a checkout is a checkout before that choice is made.
		marker := filepath.Join(candidate, "scripts", "serve.sh")
		if _, err := os.Stat(marker); err != nil {
			return "", fmt.Errorf("%s is not a localcode checkout: no %s", candidate, marker)
		}
		return candidate, nil
	}
	return "", errors.New("no localcode checkout: install with `make install`, or pass -checkout")
}

// loopback reports whether the endpoint is this machine's own: `localhost`, any
// 127.0.0.0/8 address, or `::1`. Anything else is another machine, and everything that
// differs turns on this one answer — what the sandbox admits, whether a missing server may
// be started from here, and which harnesses can be pointed at it.
func loopback(endpoint string) (bool, error) {
	u, err := parseEndpoint(endpoint)
	if err != nil {
		return false, err
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true, nil
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback(), nil
	}
	return false, nil
}

// parseEndpoint refuses a URL nothing here can act on. A scheme and a host are both
// required rather than accepted from url.Parse: it reads `mac.local:8081` as a scheme and
// an opaque path, which would leave another machine classified as this one.
func parseEndpoint(endpoint string) (*url.URL, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("endpoint %q is not a URL: %w", endpoint, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, fmt.Errorf("endpoint %q is not a URL a server can be reached at: "+
			"it needs a scheme and a host, as in http://127.0.0.1:8081", endpoint)
	}
	return u, nil
}

// serverUp reports whether the endpoint can serve, rather than whether something is
// listening. llama-server answers 503 while it loads a model, and a session started then
// spends its first turn on an error instead of the work.
func serverUp(endpoint string) error {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(endpoint + "/health")
	if err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return fmt.Errorf("no answer from %s: start one with `make serve CONFIG=config/agent.env`", endpoint)
		}
		return fmt.Errorf("no server at %s: start one with `make serve CONFIG=config/agent.env`", endpoint)
	}
	defer resp.Body.Close() //nolint:errcheck // reading the code is the whole check
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server at %s is not ready: HTTP %d", endpoint, resp.StatusCode)
	}
	return nil
}

// serverReachable is the health check `ensureServer` decides on. A var so a test can
// answer without a network: a probe of an address nothing answers still leaves the machine,
// and an environment naming an HTTP proxy answers for it — which is not this machine's
// answer about the endpoint.
var serverReachable = serverUp

// props is what the endpoint says it is serving. The served context is the number that
// matters: it is the one limit a session hits without warning, and it is a property of the
// running server rather than of a config file that may not be the one that started it.
type props struct {
	ModelPath string `json:"model_path"`
	// ModelID is set only for a server that refuses any model name but its own (0060).
	// llama.cpp answers to whatever name it is sent, so it is left empty there and the
	// harness keeps the name its committed file carries.
	ModelID  string `json:"-"`
	Settings struct {
		NCtx int `json:"n_ctx"`
	} `json:"default_generation_settings"`
}

// readProps asks the endpoint. A server that is not there is `nil, nil`: `status` answers
// that as "no", and `run` never sees it because `ensureServer` has already been past.
func readProps(endpoint string) (*props, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(endpoint + "/props")
	if err != nil {
		return nil, nil
	}
	defer resp.Body.Close() //nolint:errcheck // the body is decoded below or the call failed
	// A runtime with no /props at all, as opposed to one still loading: Splash answers 404
	// here and says what it serves on /status (0060).
	if resp.StatusCode == http.StatusNotFound {
		return readStatus(client, endpoint)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: server at %s answered HTTP %d", errNotReady, endpoint, resp.StatusCode)
	}
	var p props
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return nil, fmt.Errorf("could not read %s/props: %w", endpoint, err)
	}
	return &p, nil
}

// readStatus is the same reading off a server that reports it on /status instead. Still a
// reading: the number comes from the running server, never from a flag or a file, which is
// the rule servedContext exists to hold. The model's id is on /v1/models and is not optional:
// a server that reports itself this way answers 404 to any other name, so a session started
// without it would spend a launch to be refused on its first call.
func readStatus(client *http.Client, endpoint string) (*props, error) {
	resp, err := client.Get(endpoint + "/status")
	if err != nil {
		return nil, nil
	}
	defer resp.Body.Close() //nolint:errcheck // the body is decoded below or the call failed
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: server at %s answers neither /props nor /status (HTTP %d)",
			errNotReady, endpoint, resp.StatusCode)
	}
	var st struct {
		Ready bool `json:"ready"`
		NCtx  int  `json:"maximum_context_tokens"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return nil, fmt.Errorf("could not read %s/status: %w", endpoint, err)
	}
	if !st.Ready {
		return nil, fmt.Errorf("%w: server at %s is not ready", errNotReady, endpoint)
	}
	var p props
	p.Settings.NCtx = st.NCtx
	models, err := client.Get(endpoint + "/v1/models")
	if err != nil {
		return nil, fmt.Errorf("could not read %s/v1/models: %w", endpoint, err)
	}
	defer models.Body.Close() //nolint:errcheck // the body is decoded below or the call failed
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if models.StatusCode != http.StatusOK || json.NewDecoder(models.Body).Decode(&list) != nil ||
		len(list.Data) == 0 || list.Data[0].ID == "" {
		return nil, fmt.Errorf("%s reports itself on /status and names no model on /v1/models "+
			"(HTTP %d): it would refuse a request by any other name", endpoint, models.StatusCode)
	}
	p.ModelPath, p.ModelID = list.Data[0].ID, list.Data[0].ID
	return &p, nil
}

// errNotReady separates a server that is still loading from one whose answer could not be
// read: the first is a state to report and wait out, the second is a command that could
// not be carried out.
var errNotReady = errors.New("not ready")

// status reports what the endpoint is actually serving, rather than that something is
// listening.
func status(w io.Writer, endpoint, from string) (int, error) {
	p, err := readProps(endpoint)
	switch {
	case errors.Is(err, errNotReady):
		_, _ = fmt.Fprintf(w, "%s (%s)\n", err, from)
		return 1, nil
	case err != nil:
		return 2, err
	case p == nil:
		_, _ = fmt.Fprintf(w, "no server at %s (%s)\n", endpoint, from)
		return 1, nil
	}
	_, _ = fmt.Fprintf(w, "serving %s at %d ctx on %s (%s)\n",
		filepath.Base(p.ModelPath), p.Settings.NCtx, endpoint, from)
	return 0, nil
}

// remoteAnswer is how long a model another machine says is up may take to answer from here.
var remoteAnswer = 30 * time.Second

// ensureServer starts one when nothing is serving, because requiring a second terminal is
// the headache this command exists to remove. What it costs is printed before it is spent
// rather than discovered afterwards: twenty seconds and most of the machine's memory are
// not something to find out about by waiting.
func ensureServer(root, endpoint, config string, noServe, here bool) error {
	if serverReachable(endpoint) == nil {
		return nil
	}
	if noServe {
		return fmt.Errorf("no server at %s, and -no-serve was given", endpoint)
	}
	// Another machine's model is started there and never here: this one was asked for that
	// machine's memory. Only where a login is named, which is the owner saying it is theirs.
	if !here {
		if dest, path, err := resolveSSHDest(); err != nil {
			return err
		} else if dest == "" {
			return fmt.Errorf("no server at %s, and it is not this machine's to start: write "+
				"`user@host` in %s to start it from here, or run `HOST=0.0.0.0 make serve CONFIG=%s` "+
				"on the machine that serves it", endpoint, path, config)
		}
		if code, err := remoteControl(endpoint, "start"); err != nil {
			return err
		} else if code != 0 {
			return fmt.Errorf("the machine that serves %s could not start its model (exit %d)", endpoint, code)
		}
		if err := waitHealthy(endpoint, remoteAnswer, nil); err != nil {
			return fmt.Errorf("the model was started where it is served and %s does not answer from "+
				"here: that machine serves on its own loopback unless the port is shared: %w", endpoint, err)
		}
		return nil
	}
	fmt.Fprintf(os.Stderr, "no server at %s\n", endpoint)
	fmt.Fprintf(os.Stderr, "starting %s; the first run downloads the model\n", config)

	logPath, err := serverLog()
	if err != nil {
		return err
	}
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("could not open %s: %w", logPath, err)
	}
	defer log.Close() //nolint:errcheck // the child holds its own descriptor

	cmd := exec.Command(filepath.Join(root, "scripts", "serve.sh"), config)
	// serve.sh resolves a relative chat-template path against its working directory, so
	// this has to be the checkout or the server loads the model's own template instead.
	cmd.Dir = root
	cmd.Env = withHomebrew(os.Environ())
	cmd.Stdout, cmd.Stderr = log, log
	// Its own session, so the terminal's Ctrl-C reaches the agent and not the server the
	// next session will want. It outlives this process deliberately; `localcode stop` ends it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not start the server: %w", err)
	}
	// serve.sh validates the config and then execs the server, so this process is the
	// server and its death is the config being refused. Watched rather than waited out: the
	// default config names a build that is not the binary on PATH, and a machine without it
	// would otherwise poll a health endpoint for twenty minutes before saying so.
	died := make(chan error, 1)
	go func() { died <- cmd.Wait() }()
	if err := waitHealthy(endpoint, 20*time.Minute, died); err != nil {
		return fmt.Errorf("%w — see %s", err, logPath)
	}
	fmt.Fprintln(os.Stderr, "server ready")
	return nil
}

// withHomebrew adds Homebrew's directories to the end of PATH, where they shadow nothing.
// `localcode start` runs over ssh from another machine, and the shell ssh gives it reads no
// ~/.zprofile, which is where they come from everywhere else.
func withHomebrew(env []string) []string {
	out := slices.Clone(env)
	for i, kv := range out {
		if path, ok := strings.CutPrefix(kv, "PATH="); ok {
			out[i] = "PATH=" + path + ":/opt/homebrew/bin:/usr/local/bin"
			return out
		}
	}
	return append(out, "PATH=/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin:/usr/local/bin")
}

func waitHealthy(endpoint string, limit time.Duration, died <-chan error) error {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if serverReachable(endpoint) == nil {
			return nil
		}
		select {
		case err := <-died:
			return fmt.Errorf("the server exited before it was ready: %w", err)
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("the server did not become ready within %s", limit)
}

// serverLog is under the state directory rather than in the repository being worked in,
// for the same reason everything else here is.
func serverLog() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "serve.log"), nil
}

func stateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("no home directory: %w", err)
	}
	return filepath.Join(home, ".local", "state", "localcode"), nil
}

// script runs one of the checkout's own scripts and passes its exit code through. serve
// and stop are the same two `make serve` and `make stop` reach: the wait for the memory
// back is a fact with one home, and a launcher that re-solved it would be the fifth.
func script(checkoutFlag, name string, args ...string) (int, error) {
	root, err := resolveCheckout(checkoutFlag)
	if err != nil {
		return 2, err
	}
	cmd := exec.Command(filepath.Join(root, "scripts", name), args...)
	cmd.Dir = root // serve.sh resolves a relative chat-template path against its own $PWD
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 2, fmt.Errorf("could not run %s: %w", name, err)
	}
	return 0, nil
}

// serveSwitch is the file the node's serving daemon is gated on (0061). Its directory is
// the state directory this binary already owns, which is the one scripts/node/install.sh
// writes into the plist as the serving user's home.
func serveSwitch() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "serve.on"), nil
}

// serveDaemonLoaded reports whether launchd holds this machine's server (0056). A var so a
// test can answer without launchctl, which answers about the machine the test runs on.
var serveDaemonLoaded = func() bool {
	return exec.Command("launchctl", "print", "system/com.localcode.serve").Run() == nil
}

// remoteConfigRefused refuses a config for a model another machine serves: that machine's own
// SERVE_CONFIG decides, and a flag typed here would be dropped on the way without a word.
func remoteConfigRefused(config string) error {
	return fmt.Errorf("-config %s cannot be honoured: the machine that serves the endpoint picks "+
		"its own, from SERVE_CONFIG in its ~/.config/localcode/localcode.env", config)
}

// serveServer starts the server the endpoint is served by. Where the serving daemon is
// loaded the server is launchd's to start: a second one from here would find the port taken
// and load 17 GB for nothing, so what this does is create the switch and wait for the
// daemon's own server to answer. A remote endpoint is started where it serves.
func serveServer(checkoutFlag, endpoint, config string, configGiven bool) (int, error) {
	here, err := loopback(endpoint)
	if err != nil {
		return 2, err
	}
	if here && !serveDaemonLoaded() {
		return script(checkoutFlag, "serve.sh", config)
	}
	return startServer(checkoutFlag, endpoint, config, configGiven)
}

// startServer brings the model up in the background and returns once it answers, wherever
// it is served. It is what another machine runs here, so it must not need a terminal.
func startServer(checkoutFlag, endpoint, config string, configGiven bool) (int, error) {
	here, err := loopback(endpoint)
	if err != nil {
		return 2, err
	}
	if here && !serveDaemonLoaded() {
		root, err := resolveCheckout(checkoutFlag)
		if err != nil {
			return 2, err
		}
		if err := ensureServer(root, endpoint, config, false, true); err != nil {
			return 2, err
		}
		return 0, nil
	}
	if !here {
		if configGiven {
			return 2, remoteConfigRefused(config)
		}
		if err := ensureServer("", endpoint, config, false, false); err != nil {
			return 2, err
		}
		return 0, nil
	}
	// The daemon serves the one config its plist names. Refused rather than ignored: a
	// "server ready" after `-config` reads as that config serving, and a measurement would
	// carry the wrong label.
	if configGiven {
		return 2, fmt.Errorf("-config %s cannot be honoured: the serving daemon serves "+
			"config/node.env and nothing else. Stop it and run scripts/serve.sh there to serve another", config)
	}
	path, err := serveSwitch()
	if err != nil {
		return 2, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 2, fmt.Errorf("could not make %s: %w", filepath.Dir(path), err)
	}
	// Empty: launchd's PathState asks whether the file is there and reads nothing in it.
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		return 2, fmt.Errorf("could not create %s: %w", path, err)
	}
	fmt.Fprintf(os.Stderr, "the serving daemon has this machine: created %s\n", path)
	if err := waitHealthy(endpoint, 20*time.Minute, nil); err != nil {
		return 2, err
	}
	fmt.Fprintln(os.Stderr, "server ready")
	return 0, nil
}

// stopServer ends the server this machine is running, or the one the machine named in the
// ssh file is. An endpoint with no destination named for it is still refused: the process is
// not this machine's, and stopping it would take the model from whoever else is driving it.
func stopServer(checkoutFlag, endpoint string) (int, error) {
	here, err := loopback(endpoint)
	if err != nil {
		return 2, err
	}
	if !here {
		return remoteControl(endpoint, "stop")
	}
	return script(checkoutFlag, "stop.sh")
}

// remoteLauncher is the node's own launcher, named by path because ssh runs a command in a
// non-login shell: it reads no ~/.zprofile, so ~/.local/bin is nowhere on its PATH.
const remoteLauncher = "~/.local/bin/localcode"

// sshBin is the client the remote route runs. A var so a test can put a recording stub in
// its place rather than opening a connection.
var sshBin = "ssh"

// remoteControl runs one of this binary's own commands on the machine that serves the
// endpoint, and streams what it says. The destination is one the owner wrote down rather
// than the endpoint's own host: naming it is the owner saying that machine is theirs to
// stop, where inferring it would let anyone who can log in take the model from everyone
// else sharing it.
func remoteControl(endpoint, command string) (int, error) {
	dest, path, err := resolveSSHDest()
	if err != nil {
		return 2, err
	}
	if dest == "" {
		return 2, fmt.Errorf("%s is served by another machine and %s names no login for it: "+
			"write `user@host` there to drive it from here, or run `localcode %s` on that machine",
			endpoint, path, command)
	}
	// ssh reads a leading dash as an option: `-V` there prints a version and exits 0, which
	// would report a stop that never happened.
	if strings.HasPrefix(dest, "-") {
		return 2, fmt.Errorf("%s names %q, which ssh would read as an option, not a login", path, dest)
	}
	// BatchMode: a missing or locked key is an error rather than a password prompt nobody
	// is watching for.
	cmd := exec.Command(sshBin, "-o", "BatchMode=yes", "--", dest, remoteLauncher+" "+command)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 2, fmt.Errorf("could not run %s on %s: %w", command, dest, err)
	}
	return 0, nil
}

// serveRemote puts a remote endpoint on this machine's loopback for the length of the run,
// and returns the URL to hand the harness and the function that ends it.
//
// A proxy rather than a sandbox rule, because there is no such rule to write: seatbelt
// refuses a profile naming any host but `*` or `localhost` in a network address, exiting 65
// before the session starts. Admitting `*` would open the whole network, which is the one
// property the sandbox exists to hold, so the address the session may reach stays loopback
// and this is what crosses.
func serveRemote(endpoint string) (string, func(), error) {
	u, err := parseEndpoint(endpoint)
	if err != nil {
		return "", nil, err
	}
	// Any free port: the harness is told the address, so nothing has to know it beforehand.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("no loopback port to serve %s on: %w", endpoint, err)
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(u)
			// The other machine's own name, not this one's loopback: a server that routes
			// or logs by Host would otherwise see a request nobody sent it.
			r.Out.Host = u.Host
		},
		// A reply arrives token by token over minutes on this model. Buffered, the session
		// would see nothing until the turn ended.
		FlushInterval: -1,
	}
	srv := &http.Server{Handler: proxy, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	return "http://" + ln.Addr().String(), func() { _ = srv.Close() }, nil
}

// repoState is where one repository's sandbox policy is written. Keyed
// by the repository's path rather than its name, since two checkouts of one project are
// the normal case here and they are not the same box of work.
func repoState(repo string) (string, error) {
	base, err := stateDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(repo))
	slug := filepath.Base(repo) + "-" + hex.EncodeToString(sum[:4])
	dir := filepath.Join(base, "repos", slug)
	return dir, os.MkdirAll(dir, 0o755)
}

// sandboxExec is macOS's own. A var so a test can substitute a pass-through: the CI that
// runs `make check` is Linux, and the launcher's argument assembly is worth testing there
// even though the boundary itself can only be exercised on the machine VISION fixes.
var sandboxExec = "/usr/bin/sandbox-exec"

// credentialRoots are what a session may not read, relative to the home directory. The
// directories hold credentials and nothing else, which is what makes denying them safe: one a
// build also reads configuration from is not a candidate. ~/.zshrc is the exception, because
// it is where a shell's exported keys are written down; the environment a session inherits
// already has what that file set.
var credentialRoots = []string{".ssh", ".aws", ".gnupg", ".config/gh", "Library/Keychains", ".zshrc"}

// deniedSockets are the unix sockets a session may not connect to: the ssh agent's, which
// signs with a key the session cannot read and so would push without it. Resolved where it
// exists, for the reason every path in the profile is. Docker's socket stays open: the owner's
// agents run containers, and a container mounts what it is told, which the sandbox does not hold.
func deniedSockets(agent string) []string {
	if agent == "" {
		return nil
	}
	out := []string{agent}
	if target, err := filepath.EvalSymlinks(agent); err == nil && target != agent {
		out = append(out, target)
	}
	return out
}

// deniedRead resolves the credential roots against home. Home is resolved once and the
// roots built from it, rather than each root resolved in turn: a root this machine has not
// created yet still has to be denied for the day it is. One that is a link is denied where
// it leads as well, since seatbelt matches the path it resolves to and a dotfile is often a
// link into a repository.
func deniedRead(home string) []string {
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	out := make([]string, 0, len(credentialRoots))
	for _, r := range credentialRoots {
		p := filepath.Join(home, filepath.FromSlash(r))
		out = append(out, p)
		if target, err := filepath.EvalSymlinks(p); err == nil && target != p {
			out = append(out, target)
		}
	}
	return out
}

// writeSandboxProfile renders the policy: writes confined, reads open but for the
// credential roots. Reads stay open because an agent that cannot read a toolchain cannot
// use one; the roots are the exception, because the working tree is a channel off this
// machine — a human pushes it — and reading a key is the first half of sending it.
//
// Every path is resolved first. On macOS /var, /tmp and /etc are symlinks into /private
// and seatbelt matches the resolved path, so an unresolved TMPDIR denies every compiler
// that uses one while appearing to allow it.
func writeSandboxProfile(state, cwd string, net bool, agentState, onPath []string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("no home directory: %w", err)
	}
	writable := []string{
		cwd,   // the repository being worked in
		state, // where this policy itself is written
		os.TempDir(),
		"/private/tmp",
		filepath.Join(home, "Library", "Caches"), // where macOS toolchains cache
		filepath.Join(home, ".cache"),            // where XDG ones do
	}
	// Where the agent files its own state, which only the agent knows. Made here, because
	// the loop below drops a path that does not resolve and an absent one never resolves:
	// on a machine where the agent has never run, its state directory does not exist yet,
	// and dropped from the profile the kernel denies the transcript the session would have
	// written there. A chain then reads every session as costing nothing — measured on the
	// node, a 1,506-second session recorded 0 turns and 0 peak tokens and ran into the
	// server's own 400. An absent cache root is still not an error; this one is.
	for _, p := range agentState {
		if err := os.MkdirAll(p, 0o700); err != nil {
			return "", fmt.Errorf("could not make %s, where the agent files its own state: %w", p, err)
		}
	}
	writable = append(writable, agentState...)
	// Whatever this developer's ecosystems need, named once by them rather than guessed
	// once by us.
	writable = append(writable, extraWritable(os.Stderr)...)

	var b strings.Builder
	b.WriteString("(version 1)\n(allow default)\n")
	// After the allow, because the last matching rule is the one seatbelt applies.
	b.WriteString("(deny file-read*\n")
	for _, p := range deniedRead(home) {
		fmt.Fprintf(&b, "  (subpath %s)\n", sbplString(p))
	}
	b.WriteString(")\n")
	b.WriteString("(deny file-write*)\n(allow file-write*\n")
	for _, p := range writable {
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue // absent is not an error: not every machine has every cache root
		}
		fmt.Fprintf(&b, "  (subpath %s)\n", sbplString(resolved))
	}
	// Writing to a terminal is not writing to the filesystem, and a shell needs these.
	b.WriteString("  (literal \"/dev/null\") (literal \"/dev/stdout\") (literal \"/dev/stderr\")\n")
	b.WriteString("  (literal \"/dev/dtracehelper\") (literal \"/dev/tty\"))\n")

	// A worktree beside the repository, and nothing else beside it. `git worktree add
	// ../<repo>-<name>` is the common form and it failed with `Operation not permitted`,
	// because writes stopped at the working directory: the session recovered by putting the
	// worktree inside the repository, which works and is where nobody looks for it.
	//
	// Named after the repository rather than the parent opened up, because the parent is
	// where every other project of this developer's lives.
	if siblings := siblingWorktrees(cwd); siblings != "" {
		fmt.Fprintf(&b, "(allow file-write* (regex #\"%s\"))\n", siblings)
	}

	// With -offline, loopback reaches the model and nothing else reaches anywhere, so the
	// repository's source cannot leave the machine. Open by default, because search and
	// dependency fetches need it and the keys it could carry are not in the environment.
	if !net {
		b.WriteString("(deny network*)\n")
		b.WriteString("(allow network-outbound (remote ip \"localhost:*\"))\n")
		b.WriteString("(allow network-inbound (local ip \"localhost:*\"))\n")
		b.WriteString("(allow network* (remote unix-socket))\n")
	}

	// No agent that signs outside the sandbox on the session's behalf, whether or not the
	// network is open: after the network rules, since -offline admits every unix socket.
	b.WriteString("(deny network-outbound\n")
	for _, p := range deniedSockets(os.Getenv("SSH_AUTH_SOCK")) {
		fmt.Fprintf(&b, "  (remote unix-socket (subpath %s))\n", sbplString(p))
	}
	b.WriteString("  (remote unix-socket (path-regex #\"^/private/tmp/com\\.apple\\.launchd\\.[^/]+/Listeners$\")))\n")

	// Last, so no writable root above them and no line of the writable file reopens them:
	// the wrappers, and this binary they are links to, are what stands between a session and
	// the listed commands.
	guard, err := guardDir()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(guard); err == nil {
		guard = resolved
	}
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("could not find this binary: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	fmt.Fprintf(&b, "(deny file-write* (subpath %s) (literal %s))\n", sbplString(guard), sbplString(self))
	// And the folders the harness itself puts first on PATH, where a command written would run
	// before the guard's.
	for _, p := range onPath {
		fmt.Fprintf(&b, "(deny file-write* (subpath %s))\n", sbplString(resolvedOrSelf(p)))
	}

	// A file of this launch's own: two sessions in one repository at once, one -offline, would
	// otherwise read each other's network rule. Profiles a day old are no session's any more.
	if old, err := filepath.Glob(filepath.Join(state, "sandbox-*.sb")); err == nil {
		for _, p := range old {
			if info, err := os.Stat(p); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
				_ = os.Remove(p)
			}
		}
	}
	f, err := os.CreateTemp(state, "sandbox-*.sb")
	if err != nil {
		return "", fmt.Errorf("could not write a sandbox profile in %s: %w", state, err)
	}
	path := f.Name()
	if _, err := f.WriteString(b.String()); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("could not write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("could not write %s: %w", path, err)
	}
	return path, nil
}

// siblingWorktrees is the pattern matching directories beside the repository and named
// after it — `repo-0001` next to `repo` — and "" when there is no such place to name.
//
// Resolved first, for the reason every other path here is: seatbelt matches the resolved
// path, and a pattern built from an unresolved one denies what it appears to allow.
func siblingWorktrees(cwd string) string {
	resolved, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return ""
	}
	parent, base := filepath.Dir(resolved), filepath.Base(resolved)
	if parent == resolved || parent == "/" || base == "" {
		return ""
	}
	return "^" + sbplRegex(filepath.Join(parent, base)) + "-[^/]+"
}

// sbplRegex escapes a literal path for use inside a seatbelt regex. The path comes from
// the filesystem rather than from a person, and a repository called `foo.bar` would
// otherwise match `fooxbar` — and a `+` or a `(` would change the pattern outright.
func sbplRegex(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`\.+*?()[]{}^$|`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return sbplEscape(b.String())
}

// sbplEscape makes a string safe inside the profile's double quotes, as sbplString does
// for a path.
func sbplEscape(s string) string {
	return strings.NewReplacer(`"`, `\"`).Replace(s)
}

// sbplString quotes a path for the profile. A path is attacker-adjacent here only in the
// sense that it comes from the filesystem, but an unescaped quote would end the string and
// change the policy, which is the one bug a sandbox must not have.
func sbplString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}

// defaultEndpoint is what every committed config serves, and what this machine falls back
// to when nothing names another.
const defaultEndpoint = "http://127.0.0.1:8081"

// endpointConfigPath is where this machine says which server it drives. A file rather than
// a variable, and beside `writable` for the same reason: the sandbox strips the session's
// environment, so a variable would not survive into the one place it matters.
func endpointConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("no home directory: %w", err)
	}
	return filepath.Join(home, ".config", "localcode", "endpoint"), nil
}

// resolveEndpoint settles which server this invocation talks to, and says where that came
// from: the flag, the machine's file, or the default. `status` reports it, because an
// endpoint nobody typed is one nobody can account for afterwards.
func resolveEndpoint(flagValue string) (endpoint, from string, err error) {
	if flagValue != "" {
		return flagValue, "from -endpoint", nil
	}
	path, err := endpointConfigPath()
	if err != nil {
		return "", "", err
	}
	// Absent is the normal case, and so is a file holding nothing but a newline.
	line := ""
	if body, readErr := os.ReadFile(path); readErr == nil {
		line = strings.TrimSpace(string(body))
	}
	if line != "" {
		return line, "from " + path, nil
	}
	return defaultEndpoint, "from the built-in default", nil
}

// localSettingsPath is this machine's own launcher settings, KEY="value" lines beside the
// endpoint and ssh files. The repository holds defaults; what one machine runs with is its
// state. SERVE_CONFIG is the key read.
func localSettingsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("no home directory: %w", err)
	}
	return filepath.Join(home, ".config", "localcode", "localcode.env"), nil
}

// localSetting reads one key from that file: "" with no file or no such key, and the last
// line's value when a key is written twice, as a shell sourcing the file would have it.
func localSetting(name string) (value, path string, err error) {
	path, err = localSettingsPath()
	if err != nil {
		return "", "", err
	}
	vars, err := harness.ParseEnvFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", path, nil // no file is the default
	}
	if err != nil {
		return "", path, err
	}
	for _, kv := range vars {
		if key, v, _ := strings.Cut(kv, "="); key == name {
			value = v
		}
	}
	return value, path, nil
}

// defaultConfig is what a machine that names no config of its own serves.
const defaultConfig = "config/agent.env"

// resolveConfig settles which serving config a server started here gets: the flag, this
// machine's SERVE_CONFIG, or the default. A relative path is read from the checkout, as the
// flag's is, because serve.sh runs there.
func resolveConfig(flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	value, _, err := localSetting("SERVE_CONFIG")
	if err != nil {
		return "", err
	}
	if value != "" {
		return value, nil
	}
	return defaultConfig, nil
}

// sshConfigPath is where this machine says which login drives the server at its endpoint.
// Beside the endpoint file, because the two are one machine's answer to where its model is
// and how it is reached.
func sshConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("no home directory: %w", err)
	}
	return filepath.Join(home, ".config", "localcode", "ssh"), nil
}

// resolveSSHDest reads that file and says where it looked. An absent or empty one is the
// normal case rather than an error: it is this machine saying no server elsewhere is its to
// start or stop. One line — a second would be a second machine, and which of them a stop
// reached would be unsaid.
func resolveSSHDest() (dest, path string, err error) {
	path, err = sshConfigPath()
	if err != nil {
		return "", "", err
	}
	if body, readErr := os.ReadFile(path); readErr == nil {
		dest = strings.TrimSpace(strings.SplitN(string(body), "\n", 2)[0])
	}
	return dest, path, nil
}

// writableConfigPath is the one place a developer widens the policy. It is a list of
// paths rather than a language: the tool learns no ecosystem, and the repository that
// needs ~/.cargo says so once.
func writableConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("no home directory: %w", err)
	}
	return filepath.Join(home, ".config", "localcode", "writable"), nil
}

// extraWritable reads that config and says what it opened. A line reading `/` widens the
// policy nearly as far as -unconfined does, and -unconfined is the one that announces
// itself, so each path this file opens is named on the way past.
//
// A line covering a credential root is refused instead. Denying the read while allowing
// the write leaves the deny-list advisory: moving ~/.ssh/id_rsa into the repository needs
// no read at all.
func extraWritable(w io.Writer) []string {
	path, err := writableConfigPath()
	if err != nil {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	// Resolved, so a `~/.ssh` here and the denied root compare as the same path.
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return nil // absent is the normal case
	}
	denied := deniedRead(home)
	var out []string
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "~/") {
			line = filepath.Join(home, line[2:])
		}
		line = filepath.Clean(line)
		if root := coversDeniedRoot(line, denied); root != "" {
			_, _ = fmt.Fprintf(w, "writable: refused %s — it opens %s, which holds credentials\n", line, root)
			continue
		}
		out = append(out, line)
	}
	if len(out) > 0 {
		_, _ = fmt.Fprintf(w, "writable: %s opened %s\n", path, strings.Join(out, ", "))
	}
	return out
}

// coversDeniedRoot names the credential root a writable path would reach, and "" when it
// reaches none. Either direction counts: a path inside a root and a path above one both
// hand the session the files the deny-list took away.
//
// Symlinks are resolved first where the path exists, because a link into a credential root
// is the same widening spelled differently.
func coversDeniedRoot(path string, denied []string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	for _, root := range denied {
		if within(path, root) || within(root, path) {
			return root
		}
	}
	return ""
}

// within reports whether child is parent or sits under it.
func within(child, parent string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// worktreeBriefing names where a git worktree may go, because the session cannot find out
// except by being refused, and the one that was refused put it somewhere nobody looks for
// it. `.worktrees/` is named first where the repository already keeps one, since a
// repository with that directory has decided where they go.
//
// The rule is the repository's own name, not any tool's convention. That it matches what
// `kit claim` prints is why the gap was found and not what the policy is for.
func worktreeBriefing(cwd string) string {
	where := "beside it, named after it — `../" + filepath.Base(cwd) + "-<name>`"
	if info, err := os.Stat(filepath.Join(cwd, ".worktrees")); err == nil && info.IsDir() {
		where = "`.worktrees/<name>` inside it, or " + where
	}
	return "A git worktree may go in " + where + ", and nowhere else. "
}

// sandboxBriefing tells the session what it is inside, so a refusal comes back as an
// explanation with a fix rather than as a puzzle. Kept to a few lines: it is paid for on
// every request in a context this small.
func sandboxBriefing(cwd string) string {
	cfg, err := writableConfigPath()
	if err != nil {
		cfg = "~/.config/localcode/writable"
	}
	// Named in the tilde form, which is shorter than five absolute paths in a context
	// this small and is how a developer writes them back.
	denied := make([]string, 0, len(credentialRoots))
	for _, r := range credentialRoots {
		denied = append(denied, "~/"+r)
	}
	return "You are running in a sandbox that confines writes to " + cwd +
		", temp directories and cache roots. Reading is allowed everywhere except " +
		strings.Join(denied, ", ") + ", which hold credentials this work does not need: " +
		"a refusal there is final, so report it rather than routing around it. " +
		worktreeBriefing(cwd) +
		strings.Join(harness.RefusedForms(), ", ") + " are refused here: say one is needed rather than " +
		"working around it. " +
		"If a write fails with `operation not permitted` on a path outside those, " +
		"do not work around it: report the path, and tell the user it is allowed by " +
		"adding that path to " + cfg + "."
}

// resolvedOrSelf is a path with its links resolved, or as given where it does not exist yet:
// seatbelt matches the path a write resolves to.
func resolvedOrSelf(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}
