#!/usr/bin/env python3
"""Replay the same work on one serving config and record what it cost this Mac.

For the settings that cannot change an answer: context, prompt cache, checkpoints, the GPU
cap, speculation, batch size. The work is fixed in tokens, so two configs are compared on the
same thing, and the server is started cold for each. In order:

  grow    one conversation getting deeper, each turn sent whole as an agent sends it
  turns   the same with another conversation between its turns, which the prompt cache has to
          survive; twice, and the second pass is the one to read, since the first also pays
          for what the config pushes out of memory once
  answer  a reply long enough to time, on a short prompt and at 24,000 tokens
  full    a prompt filling 90% of what the config serves, so this one differs by config

  scripts/replay.py config/node-qwen4.env [--hold 2] [--out results/replay.jsonl]
                    [--skip full] [--label NAME] [--set CTX_SIZE=196608 ...]

--hold keeps that many GiB of incompressible memory in use beside the server, standing in for
the containers and builds an agent runs. --set changes one setting without a file for it.

Read swap_in_mb and swap_out_mb, which are what moved during a phase, and not how much swap is
used: pages that left once and stay out cost nothing.
"""

import argparse
import datetime
import json
import os
import pathlib
import re
import signal
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))
import ladderfill  # noqa: E402

ENDPOINT = os.environ.get("ENDPOINT", "http://127.0.0.1:8081")
CODE = ("Write a Go LRU cache with generics, Get, Put, Len and Delete, then a table-driven "
        "test for it.")
DEEP = "\n\nWrite Go code for a small parser of the KEY=value files described above, with tests."

# Holds random bytes, which macOS cannot compress away, and touches every page now and then,
# as something in use would.
HOLD = """
import os, sys, time
blocks = [bytearray(os.urandom(1 << 20)) for _ in range(int(float(sys.argv[1]) * 1024))]
print("held", flush=True)
while True:
    for b in blocks:
        for i in range(0, len(b), 16384):
            b[i] = (b[i] + 1) % 256
    time.sleep(5)
"""


def sh(*args, **kw):
    return subprocess.run(args, cwd=ROOT, capture_output=True, text=True, **kw)


def swapped_mb():
    """MB read from and written to swap since boot. macOS only; None elsewhere."""
    out = sh("vm_stat").stdout if sys.platform == "darwin" else ""
    page = re.search(r"page size of (\d+)", out)
    if not page:
        return None
    count = {k: int(re.search(rf"^{k}:\s+(\d+)", out, re.M).group(1)) for k in ("Swapins", "Swapouts")}
    return [count[k] * int(page.group(1)) / 2**20 for k in ("Swapins", "Swapouts")]


class Memory(threading.Thread):
    """Samples memprobe.sh through a phase, because Metal's peak comes and goes inside one."""

    def __init__(self, total_gb):
        super().__init__(daemon=True)
        self.total, self.over, self.wired, self.left = total_gb, threading.Event(), [], []

    def run(self):
        while not self.over.is_set():
            try:
                p = json.loads(sh("./scripts/memprobe.sh").stdout)
                self.wired.append(p["wired_gb"])
                self.left.append(self.total - p["wired_gb"] - p["anonymous_gb"])
            except (ValueError, KeyError):
                pass  # one missed sample; a phase with none reports none
            self.over.wait(1.5)


def ask(content, max_tokens):
    body = {"messages": [{"role": "user", "content": content}], "max_tokens": max_tokens,
            "temperature": 0, "cache_prompt": False}
    req = urllib.request.Request(ENDPOINT + "/v1/chat/completions", json.dumps(body).encode(),
                                 {"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=3600) as r:
        return json.load(r)


def conversation(probe, label, interleave, turn_words):
    """cmd/prefixprobe's rows for one conversation, summed over its own turns."""
    rows = ROOT / "results" / f".replay-{os.getpid()}.jsonl"
    rows.unlink(missing_ok=True)
    args = [probe, "-config", label, "-endpoint", ENDPOINT, "-turns", "5", "-turn-words", str(turn_words),
            "-results", str(rows)]
    if interleave:
        args += ["-interleave", "-small-words", str(turn_words)]
    done = subprocess.run(args, cwd=ROOT, capture_output=True, text=True)
    if done.returncode != 0:
        raise RuntimeError(done.stderr.strip()[-300:])
    mine = [r for r in map(json.loads, rows.read_text().splitlines()) if r["kind"] == "conversation"]
    rows.unlink()
    return {"prompt_tokens": sum(r["prompt_tokens"] for r in mine),
            "ingested_tokens": sum(r["ingested_tokens"] for r in mine),
            "turns": len(mine), "turns_reused": sum(r["cached_tokens"] > 0 for r in mine),
            "slowest_turn_s": round(max(r["wall_seconds"] for r in mine[1:]), 1)}


def answer():
    short = ask(CODE, 900)["timings"]
    text = ladderfill.fill(ENDPOINT, 24000, 1, ladderfill.corpus(ROOT))
    deep = ask(text + DEEP, 500)["timings"]
    return {"decode_per_second": round(short["predicted_per_second"], 1),
            "decode_per_second_24k": round(deep["predicted_per_second"], 1),
            "prompt_per_second_24k": round(deep["prompt_per_second"], 1)}


def full(context):
    text = ladderfill.fill(ENDPOINT, int(context * 0.9), 1, ladderfill.corpus(ROOT))
    reply = ask(text + ladderfill.ASK, 128)
    return {"prompt_tokens": reply["usage"]["prompt_tokens"],
            "prompt_per_second": round(reply["timings"]["prompt_per_second"], 1),
            "decode_per_second": round(reply["timings"]["predicted_per_second"], 1)}


def answering():
    """Whether anything holds the endpoint, a server still loading included."""
    try:
        urllib.request.urlopen(ENDPOINT + "/health", timeout=2).close()
    except urllib.error.HTTPError:
        return True
    except OSError:
        return False
    return True


def props():
    with urllib.request.urlopen(ENDPOINT + "/props", timeout=5) as r:
        return json.load(r)


def main():
    # A terminated replay still stops what it started: the finally below runs on SystemExit.
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("config")
    ap.add_argument("--hold", type=float, default=0, metavar="GIB")
    ap.add_argument("--out", default="results/replay.jsonl")
    ap.add_argument("--label")
    ap.add_argument("--skip", action="append", default=[], choices=["grow", "turns", "answer", "full"])
    ap.add_argument("--set", action="append", default=[], metavar="KEY=VALUE")
    ap.add_argument("--turn-words", type=int, default=14000)
    a = ap.parse_args()
    if bad := [s for s in a.set if not re.fullmatch(r"[A-Z_0-9]+=[^\"$`\\]*", s)]:
        ap.error(f"--set wants KEY=VALUE, not {bad[0]}")
    label = a.label or " ".join([pathlib.Path(a.config).stem, *a.set])

    (ROOT / "results").mkdir(exist_ok=True)
    probe = os.environ.get("PREFIXPROBE") or str(ROOT / ".bin" / "prefixprobe")
    if "PREFIXPROBE" not in os.environ:
        subprocess.run(["go", "build", "-o", probe, "./cmd/prefixprobe"], cwd=ROOT, check=True)

    # The config with the changes after it, since the last assignment of a name is what counts.
    served = ROOT / "results" / ".replay.env"
    served.write_text((ROOT / a.config).read_text() + "\n" + "".join(
        '{}="{}"\n'.format(*s.split("=", 1)) for s in a.set))

    total = float(sh("bash", "-c", ". scripts/lib.sh; total_memory_gb").stdout)
    if answering():
        sys.exit(f"replay: a model is already served at {ENDPOINT}, perhaps to someone; stop it first")
    holder = server = None
    try:
        if a.hold:
            holder = subprocess.Popen([sys.executable, "-c", HOLD, str(a.hold)], stdout=subprocess.PIPE, text=True)
            if holder.stdout.readline().strip() != "held":
                sys.exit(f"replay: could not hold {a.hold} GiB")
        started = time.time()
        with open(ROOT / "results" / ".replay-serve.log", "w") as log:
            server = subprocess.Popen(["./scripts/serve.sh", str(served)], cwd=ROOT, stdout=log, stderr=log)
        while True:
            try:
                urllib.request.urlopen(ENDPOINT + "/health", timeout=2).close()
                break
            except OSError:
                if server.poll() is not None or time.time() - started > 900:
                    sys.exit("replay: the server did not come up; see results/.replay-serve.log")
                time.sleep(1)
        what = props()
        context = what["default_generation_settings"]["n_ctx"]
        ask("Say hi.", 8)

        def turns():
            return conversation(probe, label, True, a.turn_words)

        phases = [("grow", lambda: conversation(probe, label, False, a.turn_words)),
                  ("turns", turns), ("turns-again", turns), ("answer", answer), ("full", lambda: full(context))]
        failed = False
        for name, work in phases:
            if name.split("-")[0] in a.skip:
                continue
            memory, before, start = Memory(total), swapped_mb(), time.time()
            memory.start()
            try:
                result, outcome = work(), "ok"
            except Exception as e:  # a phase that failed is a result, and the next may still run
                result, outcome, failed = {"detail": str(e)[-300:]}, "failed", True
            seconds, after = time.time() - start, swapped_mb()
            memory.over.set()
            memory.join()
            moved = [round(y - x, 1) for x, y in zip(before, after)] if before and after else [None, None]
            row = {"run_at": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
                   "config": label, "phase": name, "outcome": outcome, "seconds": round(seconds, 1), **result,
                   "wired_peak_gb": max(memory.wired, default=None),
                   "available_min_gb": round(min(memory.left), 2) if memory.left else None,
                   "swap_in_mb": moved[0], "swap_out_mb": moved[1], "held_gb": a.hold,
                   "turn_words": a.turn_words, "served_n_ctx": context,
                   "served_model": os.path.basename(what["model_path"]), "served_build": what.get("build_info")}
            with open(ROOT / a.out, "a") as f:
                f.write(json.dumps(row) + "\n")
            shown = " ".join(f"{k}={v}" for k, v in result.items())
            print(f"{name:12} {seconds:6.0f}s  wired {row['wired_peak_gb']} left {row['available_min_gb']} "
                  f"swap in/out {moved[0]}/{moved[1]} MB  {shown}", flush=True)
            if server.poll() is not None:
                sys.exit(f"replay: the server died in {name}; see results/.replay-serve.log")
        sys.exit(1 if failed else 0)
    finally:
        # Waited for, so the next run does not start while this one's memory is still going.
        for p in (holder, server):
            if p and p.poll() is None:
                p.terminate()
                p.wait()


if __name__ == "__main__":
    main()
