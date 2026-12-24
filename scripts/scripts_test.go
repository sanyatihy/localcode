package scripts

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// serveConfig writes a config with the fields serve.sh requires, plus whatever a case adds.
func serveConfig(t *testing.T, dir, extra string) string {
	t.Helper()
	path := filepath.Join(dir, "stub.env")
	base := `MODEL_HF="stub/model:Q4_K_M"
HOST="127.0.0.1"
PORT="8081"
CTX_SIZE="32768"
CACHE_TYPE_K="q8_0"
CACHE_TYPE_V="q8_0"
FLASH_ATTN="auto"
N_GPU_LAYERS="999"
PARALLEL="1"
`
	if err := os.WriteFile(path, []byte(base+extra), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// serve runs serve.sh against a stub server that prints the arguments it was execed with and
// loads nothing. The banner is on stderr and the arguments on stdout, so both are returned
// together: what was bound is a claim the banner makes and the arguments have to agree with.
func serve(t *testing.T, extra string, env ...string) string {
	t.Helper()
	dir := t.TempDir()
	stub := filepath.Join(dir, "stub-server")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("serve.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, serveConfig(t, dir, extra))
	cmd.Dir = ".." // serve.sh resolves a config and a template against the caller's directory
	cmd.Env = append(append(os.Environ(), "SERVER_BIN="+stub), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("serve.sh: %v: %s", err, out)
	}
	return string(out)
}

func TestServeOptionalFlagsFollowTheConfig(t *testing.T) {
	for _, c := range []struct {
		name, extra, flag string
		want              bool
	}{
		{"projector loaded by default", "", "--no-mmproj", false},
		{"projector dropped when the config says so", "NO_MMPROJ=\"1\"\n", "--no-mmproj", true},
		{"weights unpinned by default", "", "--mlock", false},
		{"weights pinned when the config says so", "MLOCK=\"1\"\n", "--mlock", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := serve(t, c.extra)
			if got := strings.Contains(out, c.flag); got != c.want {
				t.Errorf("%s present = %v, want %v: %s", c.flag, got, c.want, out)
			}
		})
	}
}

func TestServeHostFromTheEnvironmentWinsOverTheConfig(t *testing.T) {
	// 0053's override: the committed config keeps loopback and the environment is where a
	// machine says it serves the network. The banner is read as well as the arguments,
	// because a run's only record of what was bound is that line.
	out := serve(t, "", "HOST=0.0.0.0")
	if !strings.Contains(out, "--host 0.0.0.0") {
		t.Errorf("the server was not given the environment's host: %s", out)
	}
	if strings.Contains(out, "--host 127.0.0.1") {
		t.Errorf("the config's host reached the server anyway: %s", out)
	}
	if !strings.Contains(out, "on 0.0.0.0:8081") {
		t.Errorf("the banner does not say what was bound: %s", out)
	}
}

// propsEndpoint serves one /props body and nothing else, which is all the slot readings ask
// of a server.
func propsEndpoint(t *testing.T, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/props") {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// lib calls one function from scripts/lib.sh against that endpoint and returns what it
// printed. Sourced rather than executed, which is how every script here uses it.
func lib(t *testing.T, endpoint, call string) string {
	t.Helper()
	cmd := exec.Command("bash", "-c", ". ./lib.sh; "+call)
	cmd.Env = append(os.Environ(), "ENDPOINT="+endpoint)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", call, err)
	}
	return strings.TrimSpace(string(out))
}

// llama-server reports n_ctx as one slot's share on one build and as the whole server's on
// another, and both sit beside the same total_slots. A ladder that reads the wrong one fills
// a quarter of the context it believes it is measuring, or refuses a server that is serving
// exactly what it was asked for — so the request breaks the tie, and a reply that is neither
// shape is refused rather than guessed at.
func TestPerSlotContextResolvesBothPropsShapes(t *testing.T) {
	for _, c := range []struct{ name, props, want string }{
		{"a per-slot n_ctx beside four slots",
			`{"default_generation_settings":{"n_ctx":12288},"total_slots":4}`, "12288"},
		{"a total n_ctx beside four slots",
			`{"default_generation_settings":{"n_ctx":49152},"total_slots":4}`, "12288"},
		{"one slot, where the two shapes are the same number",
			`{"default_generation_settings":{"n_ctx":49152},"total_slots":1}`, "49152"},
		{"a server that does not say how many slots it has",
			`{"default_generation_settings":{"n_ctx":49152}}`, "49152"},
		{"a served context that is neither shape",
			`{"default_generation_settings":{"n_ctx":32768},"total_slots":4}`, "ambiguous"},
		{"one slot serving something else, which the caller compares for itself",
			`{"default_generation_settings":{"n_ctx":8192},"total_slots":1}`, "8192"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := lib(t, propsEndpoint(t, c.props), "per_slot_ctx 49152"); got != c.want {
				t.Errorf("per_slot_ctx 49152 = %s, want %s", got, c.want)
			}
		})
	}

	// The slot count is read off the same response, and a backend that does not report one
	// is not a backend serving none.
	four := propsEndpoint(t, `{"default_generation_settings":{"n_ctx":12288},"total_slots":4}`)
	if got := lib(t, four, "served_slots"); got != "4" {
		t.Errorf("served_slots = %s, want 4", got)
	}
	silent := propsEndpoint(t, `{"default_generation_settings":{"n_ctx":49152}}`)
	if got := lib(t, silent, "served_slots"); got != "null" {
		t.Errorf("served_slots = %s, want null", got)
	}
	// An endpoint nothing answers on is not a server serving zero context.
	if got := lib(t, "http://127.0.0.1:1", "per_slot_ctx 49152"); got != "null" {
		t.Errorf("an unanswered endpoint resolved to %s, want null", got)
	}
}

// ladderStub is the server a ladder cell talks to: health, /props reporting two slots, and a
// completions endpoint that holds each request until both have arrived. Holding them is the
// assertion — a ladder that filled one slot at a time could never get past it. The second
// request to arrive is answered with an empty HTTP 500, which is the failure a check for the
// word "error" cannot see.
type ladderStub struct {
	mu      sync.Mutex
	prompts []string
	both    chan struct{}
	arrived int
}

func (s *ladderStub) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/health"):
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/props"):
			_, _ = io.WriteString(w, `{"model_path":"/m/Qwen.gguf","total_slots":2,`+
				`"default_generation_settings":{"n_ctx":2048}}`)
		case strings.HasSuffix(r.URL.Path, "/tokenize"):
			// One token a word, so the fill's size can be read back off the prompt.
			var req struct{ Content string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string][]string{"tokens": strings.Fields(req.Content)})
		default:
			body, _ := io.ReadAll(r.Body)
			var req struct {
				Messages []struct{ Content string } `json:"messages"`
			}
			if err := json.Unmarshal(body, &req); err != nil || len(req.Messages) == 0 {
				t.Errorf("a fill request that is not one: %v", err)
				return
			}
			s.mu.Lock()
			s.prompts = append(s.prompts, req.Messages[0].Content)
			s.arrived++
			mine := s.arrived
			if s.arrived == 2 {
				close(s.both)
			}
			s.mu.Unlock()

			select {
			case <-s.both:
			case <-time.After(30 * time.Second):
				t.Error("only one request was ever in flight: the slots were not filled at once")
			}
			if mine == 2 {
				// No body at all, which is what a server out of memory answers with.
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"OK"}}],`+
				`"usage":{"prompt_tokens":1850},`+
				`"timings":{"prompt_per_second":42.5,"predicted_per_second":17.5}}`)
		}
	}
}

// One ladder cell against that stub. What is under test is the fill loop and the pass rule:
// a server reporting two slots is filled at both at once, each from its own prompt, and one
// slot that did not fill is the whole rung's answer.
func TestLadderFillsEverySlotAtOnceAndOneFailureFailsTheRung(t *testing.T) {
	stub := &ladderStub{both: make(chan struct{})}
	srv := httptest.NewServer(stub.handler(t))
	defer srv.Close()

	dir := t.TempDir()
	// A server process that stays up and is not llama-server: stop_server and the liveness
	// check go through PROC, so nothing on the machine running this can be killed by it.
	proc := "ladder-stub-server"
	stubBin := filepath.Join(dir, proc)
	// No `exec`: the shell has to stay in the process table under its own name, which is
	// what PROC matches and what the liveness check asks about.
	if err := os.WriteFile(stubBin, []byte("#!/bin/sh\nsleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = exec.Command("pkill", "-f", proc).Run() })

	out := filepath.Join(dir, "ceiling.jsonl")
	script, err := filepath.Abs("ladder.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script)
	cmd.Env = append(os.Environ(),
		"CELLS=4096:q8_0", "BASE="+serveConfig(t, dir, ""), "OUT="+out,
		"ENDPOINT="+srv.URL, "SERVER_BIN="+stubBin, "PROC="+proc,
		"CONDITION=unattended", "HEALTH_GRACE=60")
	if got, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ladder.sh: %v\n%s", err, got)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.prompts) != 2 {
		t.Fatalf("%d slots were filled, want 2", len(stub.prompts))
	}
	if stub.prompts[0] == stub.prompts[1] {
		t.Error("both slots were sent the same prompt: one could be served from what the other ingested")
	}
	// 2,048 per slot at the default fill fraction. A ladder sizing the fill against the
	// config's 4,096 would send twice this.
	for i, p := range stub.prompts {
		if words := len(strings.Fields(p)); words < 1800 || words > 1900 {
			t.Errorf("slot %d was sent %d words, want ~1,843 — one slot's share of 4,096", i+1, words)
		}
		distinct := map[string]bool{}
		for _, w := range strings.Fields(p) {
			distinct[w] = true
		}
		if len(distinct) < 300 {
			t.Errorf("slot %d was filled with %d distinct words: a repeated fill never reads an n-gram table from disk", i+1, len(distinct))
		}
	}
	if err := exec.Command("pgrep", "-f", proc).Run(); err == nil {
		t.Error("the walk ended and left its server running")
	}

	rows, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var row struct {
		Outcome      string   `json:"outcome"`
		Slots        int      `json:"slots"`
		PerSlotCtx   int      `json:"per_slot_ctx"`
		SlotOutcomes []string `json:"slot_outcomes"`
		Available    *float64 `json:"available_min_gb"`
	}
	cell := ""
	for _, line := range strings.Split(strings.TrimSpace(string(rows)), "\n") {
		if strings.Contains(line, `"cell"`) {
			cell = line
		}
	}
	if cell == "" {
		t.Fatalf("no cell row was written:\n%s", rows)
	}
	if err := json.Unmarshal([]byte(cell), &row); err != nil {
		t.Fatalf("cell row: %v\n%s", err, cell)
	}
	if row.Slots != 2 || row.PerSlotCtx != 2048 {
		t.Errorf("row says %d slots at %d per slot, want 2 at 2048", row.Slots, row.PerSlotCtx)
	}
	if row.Available == nil {
		t.Error("the row does not say how much memory the machine had left")
	}
	if row.Outcome != "http_500" {
		t.Errorf("outcome is %q; one slot that did not fill is the whole rung's answer", row.Outcome)
	}
	// Which slot the stub failed is a race it does not control, so the row is read for one
	// of each rather than for an order.
	ok, failed := 0, 0
	for _, o := range row.SlotOutcomes {
		switch o {
		case "ok":
			ok++
		case "http_500":
			failed++
		}
	}
	if ok != 1 || failed != 1 {
		t.Errorf("slot outcomes %v do not say which slot filled and which did not", row.SlotOutcomes)
	}
}

// A RESERVE_GB override goes into rungs.sh's arithmetic like the machine file's value, so it
// is held to the same whole number from 0 to 1024 and comes back in plain decimal: no leading
// zero for bash to read as octal, and nothing it would evaluate.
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

// served_ctx reads llama.cpp's /props, and /status for a runtime that has no /props (0060).
// Only a 404 may send it there: a llama.cpp still loading answers 503, and a context read off
// another route then would label a run with a server that was not serving it.
func TestServedCtxReadsStatusOnlyWhereThereIsNoProps(t *testing.T) {
	cases := []struct {
		name        string
		propsCode   int
		propsBody   string
		statusBody  string
		want        string
		statusAsked bool
	}{
		{"llama.cpp", 200, `{"default_generation_settings":{"n_ctx":32768}}`, `{"ready":true,"maximum_context_tokens":1}`, "32768", false},
		{"no props, ready", 404, ``, `{"ready":true,"maximum_context_tokens":49152}`, "49152", true},
		{"no props, not ready", 404, ``, `{"ready":false,"maximum_context_tokens":49152}`, "null", true},
		{"props still loading", 503, ``, `{"ready":true,"maximum_context_tokens":49152}`, "null", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var asked bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/props":
					w.WriteHeader(c.propsCode)
					_, _ = io.WriteString(w, c.propsBody)
				case "/status":
					asked = true
					_, _ = io.WriteString(w, c.statusBody)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			cmd := exec.Command("bash", "-c", ". ./lib.sh; served_ctx")
			cmd.Env = append(os.Environ(), "ENDPOINT="+srv.URL, "no_proxy=*", "NO_PROXY=*")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("served_ctx: %v", err)
			}
			if got := strings.TrimSpace(string(out)); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if asked != c.statusAsked {
				t.Errorf("/status asked: %v, want %v", asked, c.statusAsked)
			}
		})
	}
}

// What a public repository should not hold is refused wherever it would be published from: a
// tracked file or the message of a commit not yet on the trunk. Each stand-in is put together
// here, so that this file does not hold one.
func TestPrivateRefusesWhatAPublicRepositoryShouldNotHold(t *testing.T) {
	script, err := filepath.Abs("private.py")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run := func() (string, bool) {
		cmd := exec.Command("python3", script)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		return string(out), err == nil
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("Serve on 127.0.0.1:8081 or 10.99.0.2, as `<user>@<node>`, from ~/src. Build 1.2.3.4, 8.8.8.8, /home/runner/x, 192.168.0.0/16.\n")
	git("add", ".")
	git("commit", "-qm", "clean")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	if out, ok := run(); !ok {
		t.Fatalf("clean text was refused:\n%s", out)
	}

	secret := "sk-" + "ant-" + strings.Repeat("a1B2", 8)
	for what, text := range map[string]string{
		"a key":              secret,
		"a home directory":   "/Users/" + "somebody/src",
		"a private address":  "192." + "168.1.20",
		"a private address ": "192." + "168.1.20/24",
		"a tailnet name":     "node.tail0000." + "ts.net",
	} {
		write("see " + text + "\n")
		out, ok := run()
		if ok || !strings.Contains(out, "notes.md:1: "+strings.TrimSpace(what)) {
			t.Errorf("%s in a file: refused %v\n%s", what, !ok, out)
		}
		if strings.Contains(out, text) {
			t.Errorf("%s was printed whole", what)
		}
	}

	write("clean again\n")
	git("commit", "-qam", "Tried it with "+secret)
	if out, ok := run(); ok || !strings.Contains(out, "commit ") || strings.Contains(out, secret) {
		t.Errorf("a key in a commit message: refused %v\n%s", !ok, out)
	}
}
