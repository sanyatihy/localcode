# Scripts

The shell around a measurement: starting a server, walking a sweep, reading the machine.
Anything that has to be reasoned about is Go, under [`cmd/`](../cmd); these are the parts
that are genuinely shell — process lifecycle, `sysctl`, `vm_stat`, `curl`.

All run under `bash` via shebang, from the repo root, and write their rows to
`results/*.jsonl`.

| script | what it does |
|---|---|
| [`lib.sh`](lib.sh) | sourced by every script below that starts a server: stopping it, waiting for it, and the traps neither may re-solve |
| [`serve.sh`](serve.sh) | start `llama-server` from a config file, adding no flags of its own |
| [`smoke.sh`](smoke.sh) | assert a running endpoint answers and round-trips a tool call — `make smoke` |
| [`rungs.sh`](rungs.sh) | derive which contexts to ladder over from this machine, and report which of memory or time binds |
| [`ladder.sh`](ladder.sh) | walk each **derived** rung to a genuinely full context and record what it cost |
| [`ladderfill.py`](ladderfill.py) | the text a rung is filled with: this repository's own, cut to size by the served tokeniser |
| [`replay.py`](replay.py) | replay the same agent-shaped work on one config, started cold, and record time, reuse, memory and swap traffic for each phase |
| [`screen.sh`](screen.sh) | judge one config admissible or not for the price of a load, instead of a full ladder cell |
| [`batchsweep.sh`](batchsweep.sh) | walk `--ubatch-size` up from llama.cpp's default until this machine refuses, screening each cell |
| [`batchfidelity.sh`](batchfidelity.sh) | hash fixed greedy prompts at every admissible `--ubatch-size`, and refuse the depth sweep if the batch size moves the answer |
| [`batchdepth.sh`](batchdepth.sh) | score cold ingest at depth for each admissible `--ubatch-size`, at the profile's own context |
| [`pair.sh`](pair.sh) | run a candidate and its baseline back to back on one machine state, then report the ratio; `CANDIDATE_SERVE` and `CANDIDATE_PORT` pair a runtime that is not llama.cpp |
| [`prefixrun.sh`](prefixrun.sh) | walk one config through the prefix-cache conditions, restarting the server between them |
| [`gpulimit.sh`](gpulimit.sh) | the ceiling on what the GPU may wire, read from Metal rather than assumed — the sysctl answers 0 and 0 is not unlimited |
| [`gpuraise.sh`](gpuraise.sh) | apply or undo a raise of that cap by one command, refusing a lowering and one the system side cannot survive, and doing nothing when that cap is already in force |
| [`memprobe.sh`](memprobe.sh) | one JSON object of the memory facts that decide whether a config is viable |
| [`deskprobe.sh`](deskprobe.sh) | one JSON object of the compositor's state, so the desktop is judged from outside the model process |
| [`deskverdict.py`](deskverdict.py) | the desktop rule itself, in one place because `ladder.sh` and `screen.sh` both apply it |
| [`private.py`](private.py) | refuse a key, a home directory or a private address in a tracked file or an unpushed commit message; part of `make check` |
| [`doclinks.py`](doclinks.py) | every relative link and heading anchor in tracked markdown resolves — `make docs` |
| [`promptwall.sh`](promptwall.sh) | find where Claude Code refuses a prompt against the context it was declared, by padding one to an exact token count and reading whether it was sent |
| [`claude-code-settings.sh`](claude-code-settings.sh) | generate the project-scoped settings file the editor extension reads |

## The node

[`node/`](node/) is the dedicated 36 GB serving node (0056) and runs nowhere else: both
scripts refuse unless `LOCALCODE_NODE=1` says the machine is one.

| script | what it does |
|---|---|
| [`node/bootstrap.sh`](node/bootstrap.sh) | take a clean macOS to an installed checkout: Command Line Tools, Homebrew, go, python, llama.cpp, Claude Code, the `qwen35` check, the clone and `make install` — every step skipped when it is already done |
| [`node/prepare.sh`](node/prepare.sh) | apply every OS lever the node serves under, then read what macOS keeps idle and check it against the machine file's record |
| [`node/link.sh`](node/link.sh) | hold the node's end of the USB link: set the machine file's interface to its address when it is not already there, and say nothing when it is |
| [`node/cap.sh`](node/cap.sh) | apply the GPU wired cap as root at boot: total memory less the node machine file's `reserve_gb` |
| [`node/install.sh`](node/install.sh) | copy what the root daemons run, and the machine file they read, into root-owned `/usr/local/libexec/localcode`; write those copies, this checkout's path and the serving user into the three plists, install them in `/Library/LaunchDaemons` and bootstrap them |

`com.localcode.link` runs `link.sh` at boot and every 30 s, because `ifconfig` survives
neither a reboot nor a replug and a job that exits at boot cannot notice either — and
`install.sh --link-only` installs that one on the laptop, which holds the other end; `com.localcode.gpucap` runs `cap.sh` as root, because the
sysctl needs root and does not survive a reboot either. Both run as root, so both run the
root-owned copies `install.sh` makes rather than this checkout, and an edit to either reaches
them only when `install.sh` is run again. `com.localcode.serve` runs `serve.sh` on `config/node.env` as the
serving user with `HOST=0.0.0.0` and restarts it when it fails. `stop_server` boots that
service out before stopping the process, or KeepAlive starts another one — under `sudo`,
since booting a system service out needs root.

Three of them take the machine's own answer rather than a list somebody typed:

    ./scripts/ladder.sh                                  # every rung rungs.sh derives, at the base KV type
    CELLS="40960:q8_0 57344:q8_0" ./scripts/ladder.sh     # one band, when that is the question
    BASE=config/agent.env ./scripts/ladder.sh             # ladder a different serving config
    BASE=config/agent.env ./scripts/batchsweep.sh        # walk --ubatch-size until the allocator refuses

Two traps neither may re-solve locally — stopping an 18 GB server, and not calling a server
dead before it exists — live in [`lib.sh`](lib.sh), and the desktop verdict in
[`deskverdict.py`](deskverdict.py). `make check` holds the shell-options half of that, and
[docs/TECH.md](../docs/TECH.md#gotchas) says what each already cost.
