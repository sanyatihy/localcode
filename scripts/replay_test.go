package scripts

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// replayServer is a server that exists only once the replay has started it, which is what
// lets the replay refuse an endpoint something already holds. It reports the context its
// arguments asked for, so what was really served can be read back.
const replayServer = `#!/usr/bin/env python3
import http.server, json, sys
if "--version" in sys.argv:
    print("version: 1 (stub)")
    sys.exit()
ctx = int(sys.argv[sys.argv.index("--ctx-size") + 1])

class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def reply(self, body):
        body = json.dumps(body).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    def do_GET(self):
        self.reply({"model_path": "/m/Stub.gguf", "build_info": "b1",
                    "default_generation_settings": {"n_ctx": ctx}})
    def do_POST(self):
        text = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.path == "/tokenize":
            return self.reply({"tokens": [0] * (len(text["content"]) // 4)})
        prompt = len(text["messages"][0]["content"]) // 4
        self.reply({"usage": {"prompt_tokens": prompt},
                    "timings": {"prompt_per_second": 1000.0, "predicted_per_second": 80.0}})

http.server.ThreadingHTTPServer(("127.0.0.1", int(sys.argv[sys.argv.index("--port") + 1])), H).serve_forever()
`

// replayProbe stands in for cmd/prefixprobe: a conversation of two turns, the second reused,
// and another conversation's row, which must not be counted as this one's.
const replayProbe = `#!/bin/sh
while [ $# -gt 0 ]; do [ "$1" = -results ] && out=$2; shift; done
cat > "$out" <<'R'
{"kind":"conversation","prompt_tokens":100,"ingested_tokens":100,"cached_tokens":0,"wall_seconds":9}
{"kind":"small","prompt_tokens":7,"ingested_tokens":7,"cached_tokens":0,"wall_seconds":50}
{"kind":"conversation","prompt_tokens":200,"ingested_tokens":40,"cached_tokens":160,"wall_seconds":2}
R
`

func TestReplayServesTheConfigWithItsChangesAndRowsEveryPhase(t *testing.T) {
	dir := t.TempDir()
	server, probe := filepath.Join(dir, "replay-stub"), filepath.Join(dir, "probe")
	for path, body := range map[string]string{server: replayServer, probe: replayProbe} {
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(free.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_ = free.Close()

	out := filepath.Join(dir, "replay.jsonl")
	cmd := exec.Command("python3", "replay.py", serveConfig(t, dir, ""), "--out", out, "--label", "stub",
		"--set", "PORT="+port, "--set", "CTX_SIZE=4096")
	cmd.Env = append(os.Environ(), "ENDPOINT=http://127.0.0.1:"+port, "SERVER_BIN="+server, "PREFIXPROBE="+probe)
	if got, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("replay.py: %v\n%s", err, got)
	}

	type row struct {
		Phase    string
		Outcome  string
		Prompt   int     `json:"prompt_tokens"`
		Ingested int     `json:"ingested_tokens"`
		Reused   int     `json:"turns_reused"`
		Slowest  float64 `json:"slowest_turn_s"`
		Context  int     `json:"served_n_ctx"`
	}
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]row{}
	var order []string
	for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n") {
		var r row
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		if r.Outcome != "ok" || r.Context != 4096 {
			t.Errorf("%s: outcome %q at %d, want ok at the 4,096 --set asked for", r.Phase, r.Outcome, r.Context)
		}
		rows[r.Phase], order = r, append(order, r.Phase)
	}
	if got, want := strings.Join(order, " "), "grow turns turns-again answer full"; got != want {
		t.Fatalf("phases ran as %q, want %q", got, want)
	}
	if g := rows["grow"]; g.Prompt != 300 || g.Ingested != 140 || g.Reused != 1 || g.Slowest != 2 {
		t.Errorf("a conversation's row is not the sum of its own turns: %+v", g)
	}
	if got := rows["full"].Prompt; got < 3600 || got > 3760 {
		t.Errorf("a full context asked for %d tokens, want nine tenths of 4,096", got)
	}
	if err := exec.Command("pgrep", "-f", server).Run(); err == nil {
		t.Error("the replay left its server running")
	}
}

// Starting a second server beside one in use, or stopping the first, would both be wrong: on
// a shared machine it may be answering somebody. One still loading answers 503.
func TestReplayRefusesAnEndpointAlreadyServed(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		dir := t.TempDir()
		cmd := exec.Command("python3", "replay.py", serveConfig(t, dir, ""), "--out", filepath.Join(dir, "out.jsonl"))
		cmd.Env = append(os.Environ(), "ENDPOINT="+srv.URL, "SERVER_BIN=/usr/bin/false", "PREFIXPROBE=/usr/bin/true")
		got, err := cmd.CombinedOutput()
		srv.Close()
		if err == nil || !strings.Contains(string(got), "already served") {
			t.Errorf("an endpoint answering %d was not refused: %v\n%s", status, err, got)
		}
	}
}
