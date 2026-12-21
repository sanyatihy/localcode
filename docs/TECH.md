# TECH — as built

Durable facts about what this repo actually does, moved here as features ship.
Design arguments stay in the feature docs; this is the state of the machine.

## What is in here

**How it is served and checked**

- [Serving](#serving)
- [Dependencies](#dependencies)
- [Checks](#checks)

**What this machine can carry**

- [The measured envelope](#the-measured-envelope)
- [A conversation is ingested once, and traffic beside it changes nothing](#a-conversation-is-ingested-once-and-traffic-beside-it-changes-nothing)

**How anything here is measured**

- [The harness](#the-harness)
- [The suite is bounded on purpose](#the-suite-is-bounded-on-purpose)
- [Which tier-1 tasks carry signal](#which-tier-1-tasks-carry-signal)

**What the measurements settled**

- [Sampling and thinking, settled](#sampling-and-thinking-settled)
- [Reasoning effort is a four-point axis, and its default is the bad end](#reasoning-effort-is-a-four-point-axis-and-its-default-is-the-bad-end)
- [Tool-call adherence is not a formatting problem](#tool-call-adherence-is-not-a-formatting-problem)
- [Qwen4 on the node, logged in and shared](#qwen4-on-the-node-logged-in-and-shared)
- [llama.cpp against MLX](#llamacpp-against-mlx)
- [Splash, installed and staged](#splash-installed-and-staged)
- [Speculative decoding: adoptable at the top of the context, not the bottom](#speculative-decoding-adoptable-at-the-top-of-the-context-not-the-bottom)
- [Nothing displaces Claude Code, and the two axes disagree](#nothing-displaces-claude-code-and-the-two-axes-disagree)

**Driving it**

- [Claude Code against the local endpoint](#claude-code-against-the-local-endpoint)
- [Sessions hand off instead of compacting](#sessions-hand-off-instead-of-compacting)
- [Pi drives a chain for half the ingest, and the incumbent is displaced at this job](#pi-drives-a-chain-for-half-the-ingest-and-the-incumbent-is-displaced-at-this-job)
- [A chain's clock is its model calls, and half its ingest is preamble](#a-chains-clock-is-its-model-calls-and-half-its-ingest-is-preamble)

**Splitting the work across two tiers**

- [The two-tier split, measured](#the-two-tier-split-measured)
- [What the local tier finishes unattended](#what-the-local-tier-finishes-unattended)

**Traps**

- [Gotchas](#gotchas)

## Serving

`scripts/serve.sh <config>` starts `llama-server` from a config file and adds no
flags of its own. `make serve` runs it against `config/tuned.env`, the config the
measurements settled on; `make serve CONFIG=config/<variant>.env` runs a variant. A
variant is a new file, never an edit to an existing one — an edited config silently
changes what an already-recorded number was measured on.

**A ladder rung is not a config file.** `scripts/rungs.sh` derives the contexts worth
walking from what the machine reports, and `scripts/ladder.sh` generates each cell from
`config/tuned.env` with the context and KV type moved. Rungs written by hand were facts
about one laptop, which is the defect the vision names first.

**A config may also name request-level defaults**, which most do not: `TEMP`, `TOP_P`,
`TOP_K`, `PRESENCE_PENALTY`, `CHAT_TEMPLATE_KWARGS` and `CHAT_TEMPLATE_FILE` become
flags only when set. They exist for clients that build their own request bodies. The
scorer sends sampling and the thinking toggle per request and must be served by a
config that sets none of them, or the run measures something the row does not say.

**A config may also size the prefill batch.** `BATCH_SIZE` and `UBATCH_SIZE` become
`--batch-size` and `--ubatch-size` only when set. Every committed config leaves both
unset, and that is a decision rather than an omission: see
[the prefill batch](#the-prefill-batch-was-swept-and-the-default-kept). The defaults are
2048 logical and 512 physical.

**The dedicated node is a Mac17,6** — Apple M5 Max, 32 GPU cores, 36 GB, macOS 26.5.2 — so
it has 4 GB more than the laptop and no desk to protect, and it serves `config/node.env`,
which is `config/agent.env` at 49,152 with the projector off. What the plan first assumed, a
24 GB M5 Pro that might not carry Q4_K_M at 32,768, is not this machine: it fills 163,840
with 5.81 GB of cap to spare, and what stops it there is ingest time — see
[the node's envelope](#the-nodes-envelope-measured-on-the-node). Its link to the laptop is a USB cable that negotiated
USB 2 at 480 Mb/s with Thunderbolt Bridge inactive — the laptop is `en14` at 10.99.0.1/24 and
the node `anpi2` at 10.99.0.2/24, both set by `ifconfig`, which no reboot or replug survives.
Both ends are held by the same `com.localcode.link` daemon, reading the interface and
address from the machine file its plist names — the node's from
`config/machine-m5max-36gb.json` and the laptop's from `config/machine.json`, installed there
by `install.sh --link-only`, which needs root but not `LOCALCODE_NODE=1`. It reconciles
rather than sets, because an `AppleUSBNCMData` interface has no `networksetup` hardware port
and nothing else restores the address. **The USB side of the node comes up with a user
session, not at boot**: after a cold boot to the login window the laptop sees no `en14` at
all, and it appears the moment somebody logs in on the node; it then survives that user
logging out. Measured 2026-09-14 on the first reboot of the node. Until a Thunderbolt cable
replaces the link, a rebooted node needs one login at its screen before the laptop can reach
it over the cable, and the daemons it runs do not depend on that. The same happens when the
laptop sleeps: both lids closed and reopened on 2026-09-14 left the node awake (its power
log shows no sleep after preparation, and `disablesleep` held) but with no USB device
presented until a login at its screen. A USB-linked node therefore survives its own lid
closing and not the laptop's; a Thunderbolt bridge is what removes the login.

**The Thunderbolt bridge needs no session, measured 2026-09-20.** A Thunderbolt cable
replaced the USB one on 2026-09-19, with a static address on each Mac's Thunderbolt Bridge
service from `networksetup -setmanual`, which persists without a daemon. Rebooted to the
login window, the node answered SSH by key over the bridge one minute after boot with no
console user, the cap daemon had applied 30,720 MiB and the serving daemon's server was
healthy, while the node's USB device side on the same cable stayed inactive. Every row 0062
takes is therefore `headless`, the state 0056's floor and idle record were read in. The
committed machine files and `com.localcode.link` still name the USB addresses.
With its own lid closed and the laptop open, the node served and passed `smoke` over the
cable on 2026-09-15. A pulled power cable does nothing to it: the node is a MacBook and
runs on its battery, so `autorestart` covers only a battery that has drained, and the
recovery test is a hard restart from the power button.

**A clean node is installed by `scripts/node/bootstrap.sh`**, which is the whole path from a
new macOS to a checkout that can serve: the Command Line Tools through `softwareupdate`
rather than the GUI dialog, Homebrew non-interactively, `go`, `python`, `llama.cpp` and
Claude Code, README's `qwen35` architecture check on `libllama.dylib`, the clone at
`LOCALCODE_REF` and `make install`. Every step checks before it acts and the run prints what
it did against what was already there, so rerunning it is how the node is changed. Nothing is
installed on that machine by hand, which makes it the clean-state test of this script; the
steps macOS leaves manual are listed in README, and root steps are typed by the owner over
SSH rather than granted by a sudoers rule. Run on the node 2026-09-14 from a clean macOS
26.5.2, it installed the Command Line Tools ("Command Line Tools for Xcode 26.6"), Homebrew,
`go`, `python`, llama.cpp b10809 and the `claude-code` cask, passed the `qwen35` check,
cloned and ran `make install`; the rerun reported every step already in place but the
checkout update and the `make install` that follows it, which ran because trunk had moved.
`LOCALCODE_REF` defaults to `main`, so a rerun on a node following a branch switches the
checkout back unless it is passed.

**A node is prepared by `scripts/node/prepare.sh`**, which applies the OS levers 0056 lists
— Apple Intelligence, Siri and Spotlight, iCloud, Handoff, AirPlay and every sharing service
but Remote Login, Time Machine and the update daemon, Bluetooth, the screen saver, sleep on
power, keys-only SSH for the serving user and the firewall in stealth mode — with nobody
logged in, and Wi-Fi left alone. It then reads `memprobe.sh` and refuses a node whose idle
`anonymous_gb` or `wired_gb` is above `idle_anonymous_gb` and `idle_wired_gb` in the machine
file; a machine file with no record yet gets the readings printed instead. The levers are
measured as a set, not one by one: on 36 GB none is worth removing for what it saves. Three things the first node taught, 2026-09-14: the application
firewall must keep Apple's built-in software admitted (`--setallowsigned on`), because with
it off the node accepted the TCP connection on port 22 and never sent sshd's banner, allow
list or not, until the firewall was turned off at the screen; `softwareupdated` cannot be
booted out while System Integrity Protection is on (launchctl exit 150), so it is disabled
for the next boot and still present in the first idle reading; and the SSH access group
nests `admin` by GUID on a fresh install, which `dseditgroup` removes by name only. The
firewall's list is not three entries but fourteen: macOS keeps its own built-in software
there (`sshd-session`, `rapportd`, `sharingd`, `smbd`, `cupsd` and the like) whatever is
removed, so what a prepared node exposes is settled by the services being off and read by
the port scan, not by that list. A full TCP scan from the laptop found three ports open:
22, the server's 8081 while the daemon serves, and one Apple built-in listener on a high
random port (63198, a root-owned system daemon), which is left alone by decision; a password
login is refused with `Permission denied (publickey)`. With
every lever applied and iCloud still signed in, the node idled at 2.60 GB anonymous and
1.93 GB wired at the login window, against 3.98 GB and 2.05 GB before any lever.

**A dedicated node serves from three LaunchDaemons** (0056, `scripts/node/`):
`com.localcode.link` reconciles the link address at boot and every 30 s, since a replug drops it, `com.localcode.gpucap` applies the wired
cap as root, since the sysctl needs root and no raise survives a reboot, and
`com.localcode.serve` runs `scripts/node/serve.sh` on `config/node.env` as the serving user
with `HOST=0.0.0.0`. `scripts/node/install.sh` substitutes the
checkout, the serving user and the machine file's link into the plists and bootstraps them,
refusing unless `LOCALCODE_NODE=1` and refusing a value `sed` or XML would read as syntax.
**Root runs only root-owned files.** The link and the cap run as root, so they run copies
`install.sh` puts in `/usr/local/libexec/localcode`, root:wheel, in the repository's layout:
`link.sh`, `cap.sh` with the `lib.sh`, `gpuraise.sh` and `gpulimit.sh` it sources and execs,
and the machine file, which both plists name by its copy. Neither plist names the checkout or
a working directory, and both pin `PATH` to `/usr/bin:/bin:/usr/sbin:/sbin`, since anything
running as the owner could rewrite a file there and be run as root within one 30-second
reconcile. Stock sudoers here sets no `secure_path`, so sudo keeps the owner's PATH: every
script root runs, `install.sh` and `prepare.sh` among them, names `/bin/bash` and sets the
system PATH as its first statement; a test may put stubs first through `LOCALCODE_TEST_PATH`,
which none honours as root. `prepare.sh` finds Homebrew's binaries with `command -v` run as
the serving user, so no Homebrew code runs as root. Root's python is `/usr/bin/env -i
/usr/bin/python3 -I` with its values as arguments, because Apple's python3 is a shim that
`DEVELOPER_DIR` redirects. `install.sh` reads each file it copies, the machine file and the
plist templates once, as the uid in `SUDO_UID` (a number, not 0, and `SUDO_USER`'s own), into
a directory only root can enter, checks those bytes, renders the plists in one pass so no
substituted value is substituted again, and renames the tree into place under a lock beside
it; a tree an interrupted install left is removed and rebuilt. Every directory above the
copies and the logs must be root's, writable by nobody else by mode or ACL, with a readable
ACL, and not a symlink, or `install.sh` refuses; a group-writable `/Library/Logs` is refused
too, since launchd reopens each log by path at every launch. The serving user must not be
uid 0. `--cap-only` installs the cap's daemon alone, for a Mac that serves on demand, and
refuses a machine with the link installed, and `--link-only` refuses one with
`com.localcode.gpucap`: each would drop the other's files. A reserve that is not a whole number from 0 to 1024 GiB, an interface that is
not an interface name, or an address that is not IPv4 is refused by `install.sh` and again by
`cap.sh`, `reserve_gb` and `link.sh`, because bash arithmetic runs a command substitution
inside an array subscript; `reserve_gb` returns plain decimal. A pull reaches root only when
`install.sh` is run again; the link picks a new copy up at its next reconcile and the cap at
the next boot. The server runs as the serving user, from the checkout, which that user may
already write. `/Library/Logs/localcode` is root's: `link.log` and `gpucap.log` are fresh files
every install, `serve.log` is the one file the serving user owns, and a directory anybody else
could change is renamed aside, after which the serving daemon is reloaded once so a running
server writes to the new log. `LOCALCODE_TEST_ROOT` runs `install.sh` without root, writing
everything under that directory and touching no launchd, and is refused under root;
`scripts/install_test.go` checks what that run writes. CI runs Linux, so those tests run
only on a Mac.
`stop.sh` stops the server whenever the daemon is loaded, since a daemon between restart
attempts has no process to find.

**The serving daemon is gated on a switch file** (0061): `serve.on` under
`~/.local/state/localcode` in the serving user's home. Its `KeepAlive` is `PathState` over
that file and nothing else, so launchd holds the server up while the file exists and leaves
it down while it does not — stopping the node is removing a file its own user owns, which
needs no root, and the switch survives a reboot. `SuccessfulExit` left when `PathState`
arrived: launchd ORs the keys under `KeepAlive`, and a server killed on purpose would be
restarted as a failure. `KeepAlive` also implies a speculative launch at load, and launchd
does make it: rebooted on 2026-09-19 with the switch absent, the node's job ran once
(`runs = 1`, exit 0) and was not run again. `scripts/node/serve.sh` is what makes that launch
harmless: it execs `scripts/serve.sh config/node.env` when the switch is there and exits 0
when it is not, so the node came up not serving.
`install.sh` creates the switch as the serving user on a first install only — no installed
plist, or one that predates the switch — so an upgrade does not restart a node that was
stopped on purpose. **A machine's own serving settings live beside the switch and not in a
commit**: the wrapper applies `~/.config/localcode/serve.env` over `config/node.env`, writes
the merged file to `~/.local/state/localcode/serving.env` and serves that, so the repository
holds defaults, a raised context is one machine's state, and what is served is one file the
banner names. Measurement scripts start `scripts/serve.sh` directly and see no override.

**The node is stopped and started from the laptop, with no password.** `stop_server` removes
the switch when the installed plist names it and keeps the bootout, which needs root, for a
node whose plist predates it; the wait for the memory back is unchanged either way.
`localcode serve` on a machine whose serving daemon is loaded creates the switch and waits
for health, rather than starting a second server against a port launchd's own already holds.
`localcode stop` and `localcode serve` against an endpoint that is not this machine's run
`~/.local/bin/localcode` on the machine named in `~/.config/localcode/ssh`, one line of
`user@host`, over `ssh -o BatchMode=yes` so a missing key is an error and never a prompt;
with no such file they refuse and name it. The launcher is named by path because the
non-login shell ssh runs a command in reads no `~/.zprofile`. A destination is written down
rather than inferred from the endpoint's host: naming it is the owner saying that machine is
theirs to stop. `EnvFromFile` applies `~/.config/localcode/claude-code.env` over the
committed harness file, last entry winning, so the output cap a machine drives with is its
own and the repository holds defaults. On 2026-09-22 a session on the node retried one
`Write` five times at five minutes each because the file's JSON ran past the 8,192-token cap
and the truncated call could not be parsed; the context it had did not matter.
`serve` refuses a `-config` where the daemon or another machine serves, since
the daemon serves `config/node.env` alone and a "server ready" would otherwise label a
measurement with a config that never loaded. Driven on the node from the laptop on 2026-09-19 with no
password typed: `serve` created the switch and the model answered at 49,152 within 5 s from
a warm page cache; `stop` returned in under 4 s with the process gone, and seven status reads
over the next minute found no server, no restart and wired memory back at 1.4 GB; the node
was then rebooted stopped and came up not serving. The reboot itself and `install.sh` are
the owner's, under `sudo`. **`cap.sh` and most scripts here source `scripts/lib.sh` under `set -u`, and a
LaunchDaemon run as root has no `HOME`**: a default that read `$HOME` bare ended `cap.sh` at
that boot and left the node at Metal's derived cap until it was fixed, which no test or
review had caught and a test now holds. **`install.sh` creates the switch before it writes
any plist**, because a run that wrote the new plist and then failed at the bootstrap left a
rerun reading the node as already installed, and a node with no switch does not serve; it
also waits up to 30 s for a booted-out service to be gone before bootstrapping over it.

**A config may also drop the projector and pin the weights.** `NO_MMPROJ=1` passes
`--no-mmproj`, which keeps `-hf` from loading the 888 MB multimodal projector a text-only
flow never uses (1.02 GB resident); `MLOCK=1` passes `--mlock`. Both are absent from every
config a desk serves, and `config/node.env` sets the first. Screened on the node, the
projector costs 1.12 GB of wired memory there and `--mlock` costs the machine its free
memory for no change in peak or decode — see
[the node's envelope](#the-nodes-envelope-measured-on-the-node).

**The endpoint is `127.0.0.1:8081`.** Not 8080: that is the port everything else on a
development machine takes first.

**`HOST` from the environment wins over the config's**, and the banner prints what was
bound. Every committed config keeps `HOST="127.0.0.1"`, so a machine serving the network
says so where the server is started — `HOST=0.0.0.0 make serve CONFIG=...` — rather than by
editing a file that records what a measurement was taken with.

### Baseline, as measured 2026-08-17

| | |
|---|---|
| Model | `bartowski/Qwen3.8-27B-GGUF:Q4_K_M` |
| Resolved snapshot | `f0eec4a4bb4975114a030d048952d83c0a53c034` |
| Context | 32768 |
| KV cache | `q8_0` for K and V |
| Flash attention | `auto` |
| GPU layers | 999 (all) |
| Parallel slots | 1 |
| Chat template | `--jinja` (the model's own) |
| Load time | ~4.2 s, process cold and page cache warm |
| Resident memory | ~18.8 GB |

Load time is with the weights already in the OS page cache. A genuinely cold boot
reads ~17 GB off disk first and will be substantially slower.

Resident memory is measured at **low context occupancy** and is not a ceiling — KV
is not fully allocated until used. Finding the real envelope is
[0003](features/0003-establish-the-memory-and-context-ceiling.md).

### Model provenance

Weights live in llama.cpp's Hugging Face cache (`~/.cache/huggingface`), fetched by
`-hf`. The repo keeps no copy: llama.cpp already owns that cache and duplicating it
costs 17 GB for nothing.

`-hf` cannot pin a revision, so the snapshot hash above is the record. If upstream
re-uploads, `-hf` will resolve to something new and the recorded hash is what makes
that detectable. There is no automatic check for this.

## Dependencies

`llama.cpp` from Homebrew, build **10809** (`5266f24da`, formula 0.4.0); every measurement
before 2026-09-07 was taken on build **10450**. It must support the `qwen35` architecture,
which is what `Qwen/Qwen3.8-27B` reports (`Qwen3_5ForConditionalGeneration`).

**Re-check after every `brew upgrade`** — this is the dependency that breaks the
model silently rather than loudly:

```sh
strings /opt/homebrew/lib/libllama.dylib | grep -c '^qwen35$'   # expect 1
```

**The Metal kernels are not llama.cpp's.** They ship in the separately versioned `ggml`
formula, which the server opens at load from `libexec/libggml-metal.so`, and
`GGML_BACKEND_PATH` chooses between the versions installed. Sparse flash attention is the
case that makes this matter: `flash_attn_ext_vec_idx` is in ggml 0.23.0 and absent from
0.22.0, while llama.cpp's own version moved for unrelated reasons. A build number alone
therefore does not say which kernels ran.

That build also serves the **Anthropic Messages API** at `/v1/messages` and
`/v1/messages/count_tokens`, converting to chat-completions internally, and both
endpoints matter: the second is how a client counts a conversation against the served
tokeniser instead of guessing. Claude Code points at this server with
`ANTHROPIC_BASE_URL` and no proxy, though not with the model's own chat template — see
[Claude Code against the local endpoint](#claude-code-against-the-local-endpoint).

## Checks

`make check` is what CI runs: `gofmt` cleanliness, `go vet`,
`golangci-lint`, `shellcheck`, a documentation link check, `govulncheck` and
`go test -race`. It needs no server or model weights. Cold runs download pinned Go
tools and may download the toolchain; vulnerability checking uses the advisory
database, so this is not a fully offline setup gate. **`make` runs the toolchain `go.mod`'s
`toolchain` line names, exported as `GOTOOLCHAIN`**, because Go's default lets a newer local
Go win and the pinned `golangci-lint` cannot read Go 1.27's standard library. A
`golangci-lint` cache shared across worktrees can report issues against a deleted worktree's
paths that its `nolint` comments no longer suppress; `golangci-lint cache clean` clears it.

**It covers the repo and not just the Go**, which is half of it by line count. A shell bug
here does not crash — it produces a wrong measurement, and two of the [gotchas](#gotchas)
below are shell bugs that already cost wrong numbers. So `shellcheck` runs over every tracked
script, `scripts/doclinks.py` checks every relative link and heading anchor in the markdown
without fetching anything, and the gate holds shell options to the file mode: **an executable
script must `set -euo pipefail`, and a sourced one must set nothing**, since options set in a
library leak into whatever sourced it.

**`shellcheck` falls back to `bash -n` when absent**, with a printed notice; CI installs
it for full linting. `golangci-lint` runs through Go at the version pinned in the
Makefile, and a failure is never skipped.

`make smoke` runs `scripts/smoke.sh` against a *running* endpoint: health, a chat
completion that must return non-empty content, and a tool call that must return valid
JSON containing the schema's required field. It disables thinking for speed and
determinism — whether thinking helps is
[0005](features/0005-tune-sampling-and-tool-call-adherence.md)'s axis, not a gate's.

`make verify` is both, and is the gate to run before shipping anything that touches
serving. The split exists because the two answer different questions: `check` asks
whether the code holds, `smoke` asks whether this machine is actually serving.

## The measured envelope

Everything in this section is observed, not derived. It is scoped to **Qwen3.8-27B at
Q4_K_M, contexts 8k–64k, on a 32 GB M2 Max**, and re-measuring is required before any of
it is quoted for another model, quant, context or machine.

**Every limit below that code acts on lives in `config/machine.json`** — the headroom a sweep
needs, and each desk profile's context ceiling. Nothing in Go or in a script carries one, and
the ladder's rungs are derived by `scripts/rungs.sh` rather than written down. Another machine
is one file, which is what makes the numbers here a measurement rather than a constant.

### Context costs time, not memory — in this envelope

| ctx | KV | peak RSS | cold ingest | prompt tok/s | swap Δ |
|---|---|---|---|---|---|
| 8 192 | q8_0 | 17.91 GB | 68 s | 109.4 | 0.0 MB |
| 16 384 | q8_0 | 18.64 GB | 149 s | 99.7 | 0.0 MB |
| 16 384 | f16 | 19.07 GB | 139 s | 106.1 | 0.0 MB |
| 32 768 | q4_0 | 18.66 GB | 325 s | 91.0 | 0.0 MB |
| 32 768 | q8_0 | 19.13 GB | 326 s | 90.7 | 0.0 MB |
| 49 152 | q8_0 | 19.72 GB | 543 s | 81.5 | 0.0 MB |
| 65 536 | q8_0 | 20.27 GB | 788 s | 75.0 | 0.0 MB |

**Re-walked on build 10809, and the top rung no longer serves.** Same script, same config,
both ggml backends, `condition` as recorded:

| ctx | b10450 / ggml 0.20.0 | b10809 / ggml 0.23.0 | b10809 / ggml 0.22.0 |
|---|---|---|---|
| 8 192 | 68 s · 109.4 tok/s | 66 s · 112.0 | 67 s · 111.6 |
| 16 384 | 149 s · 99.7 | 142 s · 103.9 | 138 s · 106.7 |
| 32 768 | 326 s · 90.7 | 297 s · 99.4 | 296 s · 99.8 |
| 65 536 | 788 s · 75.0 | **rejected** | **rejected** |

At 65,536 the model now wires 21.82–22.08 GB against the 21.33 GB cap Metal derives, and the
first prefill batch fails with `Compute error, ret = -3` at `n_batch = 2048` before a token is
ingested. Nothing swapped; the cap refused it. Both backends refuse identically, so this is
llama.cpp's allocation rather than the kernels — and `config/machine.json` still declares
65,536 as the unattended ceiling, which no longer holds on this build at the derived cap.
Whether the 24,576 MiB raise 0042 used admits it again is unmeasured, and raising a
machine-level cap is not something a sweep decides.

**Sparse flash attention is present and changes nothing measurable here.** ggml 0.23.0 carries
`flash_attn_ext_vec_idx` and 0.22.0 does not; walked against each other the two arms sit within
1–2% at every rung that serves. The 107 → 324 t/s that PR #28098 reports was measured at
65,536 KV, which is the one cell this machine now refuses, so the depth where the gain was
claimed is out of reach at the derived cap rather than tested and found wanting. The ~9% at
32,768 against the old stack is build and backend together, since both new arms match.

Nothing swapped at any rung, so **no ceiling exists that swap or resident size can see**.
What grows is ingest: the prompt rate decays with depth, making a cold 32k context cost
5.4 minutes and a cold 64k cost 13.1.

**A ceiling does exist, and this table cannot show it.** The ladder scored 64k `ok` because
its pass criterion was whether the model completed, not whether the machine stayed usable.
Re-walked against the desktop instead, with WindowServer sampled through each fill:

| context | model | desktop | wired peak | WindowServer |
|---|---|---|---|---|
| 32 768 | ok | **pass** | 21.75 GB | 0.14–0.42 cores |
| 40 960 | ok | **pass** | 21.96 GB | 0.16–0.29 |
| 49 152 | ok | **pass** | 22.21 GB | 0.16–0.33 |
| 57 344 | ok | **pass** | 22.18 GB | 0.15–0.32 |
| 65 536 | ok | **fail** | 22.29 GB | 0.01–0.09 |

The desktop verdict is fixed in advance rather than read off each run. `fail_saturated` is
a sustained ≥ 0.90 cores over any 30 s window and `fail_stalled` is ≤ 0.02; `pass` is
neither, over a run of at least 30 s. `not_applicable` is what an unattended run gets,
since nothing was there to lose. Both bounds sit clear of normal operation: an attended
baseline with no model loaded measures 0.17–0.47 cores.

**The two ranges are different, and both are real.** The model serves 8k–64k. A machine
someone is using is admissible to **56k**; 64k is unattended-only. Every cell above
completed its request, so nothing but the desktop column distinguishes the last row.

The compositor **stalls** rather than saturates — the failing cell's peak sits below every
passing cell's minimum, so the populations do not overlap — and it is flat from the first
sample of the cell, which points at allocation time rather than at ingest.

**That ceiling is conditional on what else is running.** The arithmetic here was wrong for a
session and is restated: the figures below are **anonymous memory plus wired**, which is what
competes for the 32 GB. The earlier version added a per-process RSS sum to the model's RSS,
which counts every shared page once per resident process and counts the model twice — once as
resident, again as wired.

**Headroom is one rule per platform, and a sample records which one it was read under.**
On macOS it is total less wired and anonymous, the arithmetic restated above; on Linux it is
`/proc/meminfo`'s `MemAvailable`, because nothing there corresponds to the wired count and
`MemFree` excludes the page cache an allocation may reclaim. A sample missing a field its own
rule needs is not a reading: the probe returns it empty and the preflight refuses the sweep
rather than subtracting a zero.

**The model lives in wired memory**, because Metal wires its buffers: with it loaded and
serving, wired measures **20.89 GB** while the mmap'd GGUF holds only 1.99 GB of file-backed
pages. Apps live in anonymous memory — 6.61 GB with an editor open and no browser.

| what | measured |
|---|---|
| model, wired, serving at 32k | 20.89 GB |
| apps, anonymous, editor only | 6.61 GB |
| **total against 32 GB** | **27.50 GB** |

So roughly **11 GB is left for everything that is not the model**, and an editor takes 6.6 of
it. A browser does not fit in the rest: closing one moved the summed-RSS figure by 14.8 GB, and
even discounted for the overcount it is several GB of anonymous memory. **The conclusion stands
— the desk has to be cleared — but it is marginal rather than the comfortable 6 GB overshoot
first reported.** Context is still the wrong lever: an eightfold cut moves the model about
2.2 GB.

The exact margin with a browser open is **not currently measured**, since every figure taken
before 2026-08-19 used the summed-RSS metric. `scripts/memprobe.sh` and `scripts/ladder.sh`
now record `anonymous_gb`, so the next run of either produces the honest number.

**The limit was never read, and it is lower than either guess.** Metal reports a recommended
maximum working set of 22,906,503,168 bytes — **21.33 GiB, exactly two thirds of the 32** —
where the instrument assumed three quarters. So every `wired_headroom_gb` recorded before
2026-08-25 is **2.67 GiB too generous**, and the failing cell's reported 1.71 GB of room was
never there. What is still not established is the mechanism: `vm_stat`'s wired count is all
of the machine's wired memory and the cap governs the GPU's share of it, so the two are not
the same quantity and the 0.54 GB that wired moves across a doubling of context is not what
crossed the ceiling. What a raise experiment would now settle is whether the cap binds at
all — `sudo sysctl iogpu.wired_limit_mb=N` overrides the derivation, and the sysctl is what
this reads first.

**This does not mean memory never binds.** Only one quant was tested. Q6_K weights are
roughly 6 GB heavier, and larger models and longer contexts are untested. 0004's quant
sweep is where memory gets its next real chance.

Marginal KV cost measures **31–37 KB/token** above the first rung, against ~139 KB/token
derived from the config. Some KV allocation is evidently not attributed to process RSS on
Apple Silicon; treat RSS as a lower bound.

### Other measured costs

| | |
|---|---|
| Multimodal projector | **1.02 GB** — 18.26 GB with, 17.23 GB without (`--no-mmproj`) |
| Model load | 4.2 s with a warm page cache; a cold boot reads ~17 GB off disk first |
| Prompt cache reuse | 11 552 of 12 068 tokens reused; a repeated request fell 7.0 s → 2.6 s |
| Smoke gate | 6.5 s |
| Thinking at `xhigh` | 3.06× completion tokens, 1.67× wall, on tier-1 tasks — **this is xhigh vs off, not thinking vs off**; see the reasoning-effort section |

### Ladder rungs are derived, not written down

`scripts/rungs.sh` computes which contexts to ladder over from the machine: total memory,
the weights file's actual size, a reserve for the desktop, the measured KB/token, and an
ingest-time budget. It reports **which of memory or time binds**, which is the ladder's
whole question.

That reserve is `reserve_gb` in the machine file `MACHINE` names, default
`config/machine.json` and 8 GiB on this laptop; `scripts/gpuraise.sh` refuses a raise that
leaves the system under the same number, and `RESERVE_GB` in the environment still wins over
the file. It is a judgement about what else runs on the machine, not a reading, which is why
a machine that only serves declares its own.

**The readings those scripts take off the machine are per platform, and each has one home
in `scripts/lib.sh`**: total memory is `sysctl hw.memsize` on macOS and `/proc/meminfo`'s
`MemTotal` on Linux, the weights size `stat -L -f%z` against `stat -L -c%s`, and every memory
sample `memprobe_json`, which runs `scripts/memprobe.sh` on macOS and builds the same keys
from `/proc/meminfo` on Linux. The desk baseline and the compositor probe are macOS only — a
headless box has no compositor to lose, so the baseline records `not_applicable`, the value an
unattended cell's verdict already carries, and the sampler does not call `deskprobe.sh` at all.

**A Linux ladder row carries `null` where a macOS one carries a Metal reading**, and the
scripts are portable only that far: the compressor is macOS's, and wired memory, the GPU wired
cap and the headroom against it are Metal's. A zero there would read as a machine holding
nothing against a ceiling of nothing, so the row says `null` and `wired_limit_source` says
`not_applicable`. `available_gb` is the figure the Linux headroom rule uses in their place, and
what stands in for the cap on the GB10 — whether CUDA allocations on unified memory show in
`/proc/meminfo` at all — is measured when the box arrives, not assumed here.

**The ladder fills every slot at once**, reading `total_slots` from `/props`: four slots
holding one filled context is not the state four developers put a server in, and the KV of
all four is what has to fit. `n_ctx` there is one slot's share on one build and the whole
server's on another, and the response cannot say which — so the context asked for breaks the
tie, and a reply that is neither shape is refused rather than measured on.

On this machine it derives 8k/16k/32k/64k — the same rungs that were first written by
hand — and reports ingest time as the binding constraint. Modelling 128 GB with `TOTAL_GB=128`
gives **the same rungs**, and so does a 70 GB model: memory allows ~262k tokens in every case
while a 20-minute ingest budget allows ~64k. That is part of why more memory was not bought:
it would not have bought context.

That is worth stating plainly: **more RAM does not buy more context for this model.** It
buys larger quants and larger models. Context is bounded by ingest time, and ingest time
does not care how much memory is spare.

### The node's envelope, measured on the node

Everything in this subsection is read on the dedicated node — Mac17,6, M5 Max, 36 GB,
macOS 26.5.2 — at the login window with nobody logged in, the GPU wired cap raised to
30,720 MiB by `com.localcode.gpucap`, and the serving daemon's own server stopped. The
figures above are a 32 GB M2 Max at the cap Metal derives there. **Nothing here may be read
across the two machines without the caveat under the matched rungs**, and the headroom
columns are against different ceilings — 30.0 GB here against 21.33 GiB there.

**Each server lever, one at a time from `config/node.env` at 49,152**, filled to 44,236
tokens by the screen's own request and then sampled for 180 s, so every cell is judged
filled and with that prefix in the prompt cache
([rows](data/2026-09-14-m5max-36gb-screen.jsonl)):

| lever | peak wired | headroom | cold fill | decode at 44k |
|---|---|---|---|---|
| **baseline — `config/node.env`** | **19.91 GB** | **10.09 GB** | **127 s** | **17.16 tok/s** |
| projector on (`NO_MMPROJ` unset) | 21.03 | 8.97 | 127 s | 16.87 |
| `CACHE_RAM=0` | 19.92 | 10.08 | 128 s | 16.35 |
| `CACHE_RAM=2048` | 19.92 | 10.08 | 128 s | 16.27 |
| `UBATCH_SIZE=256` | 19.85 | 10.15 | 130 s | 16.16 |
| `UBATCH_SIZE=512` — llama.cpp's default, restated | 19.92 | 10.08 | 129 s | 16.20 |
| KV `q4_0` on K and V | 19.17 | 10.83 | 129 s | 16.31 |
| draft head, `--spec-type draft-mtp`, depth 3 | 21.11 | 8.89 | 135 s | 19.62 |
| `MLOCK=1` | 19.92 | 10.08 | 129 s | 16.09 |

Every cell loaded, answered, and swapped **0.0 MB**; all nine are admissible, which on a
headless node means loaded with no swap. So the screen ranks rather than refuses, and what
it ranks is memory:

- **The projector costs 1.12 GB** and is the only lever that moves peak wired upward for
  nothing — 1.02 GB on the laptop, measured resident rather than wired. `NO_MMPROJ=1` stays.
- **`CACHE_RAM` moves nothing at either setting**, 0 or 2048 MiB, because the host prompt
  cache fills lazily: a screen that goes from load to one filled prompt never fills it. What
  it would cost a session long enough to fill it is not measured here, and the bounded value
  is the cheap insurance 0041 already showed does not reserve at load.
- **`UBATCH_SIZE=256` costs 3 s of fill and buys 0.07 GB.** The 512 cell restates
  llama.cpp's default and is settings-identical to the baseline.
- **KV `q4_0` saves 0.74 GB at 49,152**, against 0.47 GB at 32,768 on the laptop (0003). It
  buys memory this machine is not short of and loses the KV precision that bought it.
- **`MLOCK=1` moves no peak and pins what it takes from elsewhere**: free memory read
  0.08 GB at load against the baseline's 4.09, and anonymous 1.53 GB against 2.69. Nothing
  measured favours it here.
- **The draft head loads at 49,152 on this node**, where the laptop's allocator refuses it
  on the first prefill batch at the cap Metal derives. It costs 1.20 GB of wired memory.

**The decode column is one 256-token completion per cell, not a decode curve.** It is taken
inside the sampling window against the prefix the fill left — 43,740 of its tokens are
reused — so it reads decode at about 44k of depth on a cache the fill warmed. One sample is
all it is: the baseline and the cell that restates llama.cpp's own default differ in no
setting and sit **5.9% apart**, which is the spread anything below cannot be distinguished
from. The draft head's 19.62 is the only reading that clears it, and the curve below is what
it is read from instead — no adoption rests on this column.

**The context ladder, `config/node.env` with only the context and KV type moved**, each rung
filled to 90% of its context and sampled through the fill
([rows](data/2026-09-14-m5max-36gb-ladder.jsonl)). `condition` is `headless` throughout, so
the desktop verdict is `not_applicable` and the pass rule is a completed fill with zero swap
delta:

| ctx | peak wired | headroom to the cap | headroom, total less wired and anon | cold ingest | prompt tok/s | swap Δ |
|---|---|---|---|---|---|---|
| 8 192 † | 18.22 GB | 11.78 GB | 15.66 GB | 14 s | 539.9 | 0.0 MB |
| 16 384 † | 18.52 | 11.48 | 15.35 | 31 s | 476.6 | 0.0 |
| 32 768 † | 19.33 | 10.67 | 14.72 | 73 s | 404.0 | 0.0 |
| 49 152 | 19.92 | 10.08 | 15.27 | 127 s | 347.5 | 0.0 |
| 65 536 | 20.52 | 9.47 | 14.66 | 213 s | 277.1 | 0.0 |
| 81 920 | 21.14 | 8.86 | 14.01 | 316 s | 233.8 | 0.0 |
| 98 304 | 21.75 | 8.25 | 13.13 | 427 s | 207.0 | 0.0 |
| 131 072 | 22.97 | 7.03 | 11.76 | 690 s | 171.1 | 0.0 |
| **163 840** | **24.19** | **5.81** | **10.57** | **1 033 s** | **142.8** | **0.0** |

**Time binds on 36 GB, and memory does not.** Marginal KV cost is **38.4–39.6 KB/token**
across the whole walk, flat enough to extrapolate: the 30,720 MiB cap still has 5.81 GB of
room at 163,840, and nothing swapped at any rung. What runs out is patience — a cold ingest
of 1,033 s at the top rung, against 127 s at 49,152 — and the 20-minute budget
`scripts/rungs.sh` applies is crossed between 163,840 and the rung above it. **163,840 is
therefore the ceiling in `config/machine-m5max-36gb.json`**, and it is the largest rung that
was walked to a completed fill rather than the largest that would.

**196,608 was walked and stopped, and has no row.** Its fill reached 88,064 of 176,947
tokens in 2,097 s — half the prompt in 35 minutes, with the rate down to 42 tok/s — while
wired sat at 25.22 GB with 4.78 GB of cap left and swap at 0.0. It was stopped there rather
than left to finish: the rung is already several times outside the ingest budget, so what a
completed row would add is the exact size of a number nobody will wait for. It is recorded
as stopped, not as failed — nothing on that machine refused it.

† **re-walked from a rested machine, and that is the row to read.** Those three rungs were
first walked immediately after the 196,608 fill was killed, at the end of an hour of
continuous prefill, and read 64, 117 and 224 s — 115–132 tok/s, where every rung above them
read 143–348. Ten minutes with nothing running turned that into 14, 31 and 73 s: 540, 477 and
404 tok/s, which is where a curve decaying with depth puts them, and the per-batch log agrees
to the token — 651 tok/s at 4,096 tokens into the rested 32,768 fill, against 653 in the
49,152 cell and 255 in the tired one. **The memory columns moved by at most 0.18 GB across
the pair**, so what the tired walk lost was three to four times its ingest speed and nothing
else. Both walks are in the file under their own `condition`, `headless` and
`headless-rested`.

**A tired node is not a slower node, it is an invalid measurement**, and nothing on the
machine says which one it is: `pmset -g therm` records no thermal or performance warning
level here, ever, so the mechanism behind the loss is inferred from the rates and is a
hypothesis. What is a reading is the rule it implies — rest a node before walking it, and
distrust any rate taken straight after a long fill.

With those three rungs re-walked, the node's ingest is comparable with the laptop's at every
matched rung:

| ctx | node cold ingest | laptop, b10809 | node : laptop | node peak wired | laptop peak RSS |
|---|---|---|---|---|---|
| 8 192 | 14 s | 66 s | 4.7x | 18.22 GB | 17.91 GB |
| 16 384 | 31 s | 142 s | 4.6x | 18.52 | 18.64 |
| 32 768 | 73 s | 297 s | 4.1x | 19.33 | 19.13 |
| 49 152 | 127 s | 543 s (b10450) | 4.3x | 19.92 | 19.72 |
| 65 536 | 213 s | refused by the cap | — | 20.52 | 20.27 (b10450) |

**The node ingests four to five times faster at every rung, and the ratio is flat across
them** — 4.1x to 4.7x over a sixteenfold span of context, with the 49,152 row's 4.3x taken
against an older build and sitting inside the same band. Prefill is the half of the clock
that decides what a session costs at depth, so this is the node's whole case. The two memory
columns are not the same quantity — peak wired here against the laptop's peak RSS, which
understates KV on Apple Silicon — and the node serves with the projector off where the
laptop's rows carry it, so about a gigabyte of the difference at a rung is that.

**The tier-1 suite on the node, under the laptop's settings** — `config/tuned.env` at
32,768, thinking off, model-card sampling sent per request, three passes over the nine
ranking fixtures, and the same suite again with the draft head as the only thing moved
([rows](data/2026-09-14-m5max-36gb-tier1.jsonl)):

| | laptop, b10450 | node, b10809 | node + head |
|---|---|---|---|
| pass | 25/27 | 24/27 | 23/27 |
| tool-call valid | 12/12 | 12/12 | 12/12 |
| cold prefill | 102.9 tok/s (95–114) | **374.8** (308–429) | 330.2 (293–362) |
| decode, server-reported | 9.69 tok/s (9.18–11.94) | **20.62** (20.06–21.08) | **37.01** (32.96–44.07) |
| decode, client-side | — | 0.0479 s/tok | 0.0264 — **1.81x**, acceptance 3.87 |
| suite wall, three passes | 298.8 s | **132.9 s** | **74.6 s** |
| peak wired | 20.89 GB † | 20.45 GB | 21.48 GB |
| swap Δ | 0.0 MB | 0.0 MB | 0.0 MB |

† the laptop's tier-1 rows carry no memory at all; 20.89 GB is 0014's reading of the same
config serving at 32k, with the projector, and is the closest comparable figure rather than
the same measurement.

**The node finishes the suite in 45% of the laptop's wall clock and scores the same.** The
quality columns are not moved by the machine, which is what should happen and is worth
having checked: every failure on either machine is one of the two tasks TECH already names
as the only ones that discriminate — the contradicted specification and the read-only
constraint — and tool-call validity is 12/12 in all three columns. The head costs one more
`fail_wrong_tool` on `toolcall-constraint-readonly` and the greedy probes hash
`0f4045cad664f4ac` on both sides, so that is the suite's own noise on a task measured at
8/12 on the laptop, not a distribution the head changed.

**Part of the prefill gap is the build.** The laptop's rows are build 10450 and the node runs
10809, which the laptop's own re-walk measured as ~9% at this context. The build-matched
comparison is the ladder's: 73 s against 297 s to fill 32,768 cold, 4.1x.

**Decode by depth, with the draft head and without it**, measured the way 0017 measured the
laptop's: `scripts/pair.sh` over the same fixtures, three repeats a side, one session per
depth, `config/node.env` against the same file with `SPEC_TYPE="draft-mtp"` and depth 3
([rows](data/2026-09-14-m5max-36gb-curve.jsonl)). Client-side decode, from the gap to the
first token, so prefill is not in it:

| prompt depth | node | node + head | ratio | acceptance | laptop, b10450 + fork | its ratio |
|---|---|---|---|---|---|---|
| ~200 (the ranking suite) | 0.0474 s/tok | 0.0252 | **1.88x** | 3.88 | 0.1050 | 1.57x |
| 8 000 | 0.0516 | 0.0280 | 1.84x | 3.96 | 0.1181 | 1.40x |
| 16 000 | 0.0546 | 0.0310 | 1.76x | 3.97 | 0.1348 | 1.34x |
| 32 000 | 0.0601 | 0.0359 | **1.67x** | 3.97 | 0.1700 | 1.26x |

**The node decodes 2.6x faster than the laptop and drafts at the same ratio.** The laptop's
columns above are build 10450 and the fork, which is the pair 0017 published; on stock 10809
the laptop re-read 0.1591 s/tok at 32,000 and **1.67x** — the same ratio the node reads at
that depth on the same stock build, against 0.0601 s/tok. So the head's gain is a property of
the mechanism and the build, and the 2.6x is the machine.

**Every probe hashes `0f4045cad664f4ac…`, on both sides at all four depths**, which is the
same hash the laptop's arms produced: the drafted decoder emits the text the undrafted one
does, and that is what licenses reading the ratio at all. Swap delta is 0 on all 80 rows.

**The head clears the 1.5x bar at every depth measured here**, where on the laptop it cleared
it only at the top of the context. What it costs on this node is 1.20 GB of wired memory out
of 8.89 GB of headroom at 49,152 — see the screen table — and it loads at a context the
laptop's allocator refuses it at.

**65,536 serves here and is refused there**, and not because of the silicon. The laptop
wires 21.82–22.08 GB at that rung against the 21.33 GiB cap Metal derives and fails on the
first prefill batch; the node fills it in 213 s at 20.52 GB — 1.3 GB of which is the
projector it does not load — under a cap raised to 30,720 MiB. Either the projector or the
raise would have been enough at this rung. Both together are what leave the node's ladder
bounded by the clock instead.

**The network adds nothing a chain can see.** The same twenty-bug fixture, `config/node.env`
served on the node, driven three times from the node against loopback and three times from the
laptop through the proxy 0053 puts at `127.0.0.1:8081`, the server restarted cold before every
chain. Every chain fixed all twenty. From the node the walls were 259, 198, 331 s
(mean 263); from the laptop 250, 227, 300 s (mean
259). The spread within either side is larger than the gap between them,
and the two chains that took a second session sit one on each side. Against the laptop's own
chains on the same fixture (0041: 498 s in one session, 1,132 and 1,147 s in four, on the 32k
draft-head config) the node finishes in a quarter of the wall on the config the laptop cannot
serve with the head at all. The prompt-cache reuse behind that, over a hundred thousand tokens
reused against thirty thousand ingested per chain, is the mechanism 0018 found and is unchanged
by the hop. Rows: `docs/data/2026-09-14-m5max-36gb-chain.jsonl`.

| chain | driven from | tests | sessions | wall | prompt ingested | prompt reused | generated |
|---|---|---|---|---|---|---|---|
| `node-chain-self-1` | the node itself | 20/20 | 1 | 259 s | 27,226 | 106,159 | 3,643 |
| `node-chain-self-2` | the node itself | 20/20 | 1 | 198 s | 11,877 | 101,442 | 3,047 |
| `node-chain-self-3` | the node itself | 20/20 | 2 | 331 s | 14,262 | 193,176 | 5,318 |
| `laptop-chain-1` | the laptop, through 0053's proxy | 20/20 | 1 | 250 s | 12,709 | 200,399 | 4,232 |
| `laptop-chain-2` | the laptop, through 0053's proxy | 20/20 | 1 | 227 s | 12,531 | 164,607 | 3,625 |
| `laptop-chain-3` | the laptop, through 0053's proxy | 20/20 | 2 | 300 s | 15,066 | 270,756 | 4,711 |

### What the laptop refused for memory, re-screened here (0058)

Four candidates lost on the laptop for memory and for nothing else. Each is re-run on this
node against `config/node.env` at 49,152, headless with the daemon's server stopped, one
machine state and one toggle at a time. Screens are in
[data/2026-09-15-m5max-36gb-0058-screen.jsonl](data/2026-09-15-m5max-36gb-0058-screen.jsonl);
the verdicts are gathered in [one table](#the-four-candidates-and-where-each-stops).

**What fills a screen here is a prompt of 44,236 words, not 44,236 tokens.**
`scripts/screen.sh` builds it by drawing that many words from a sixteen-word vocabulary and
adding an instruction, and `SMOKE_TOKENS` — the count it writes to `smoke_prompt_tokens` — is
the word count it was asked for rather than anything the server counted. What the servers
then ingested is in their own logs and is close to it because those words are single tokens:
44,260 on llama.cpp with the head, 44,258 with the DFlash2 drafter, 44,296 on MLX. The same
figure in 0056's rows above is the same word count, and should be read the same way.

**The native MTP head's draft depth was swept here, the way 0025 swept it at 32,768.** Three
arms, `config/node.env` with `SPEC_TYPE="draft-mtp"` and `SPEC_DRAFT_N_MAX` as the only thing
moved, each screened filled by `screen.sh`'s own request and then paired against the
unmodified baseline on the ranking suite, three passes a side, one session per arm
([rows](data/2026-09-15-m5max-36gb-0058-mtp.jsonl)):

| draft depth | peak wired | headroom | fill | baseline decode | with the head | ratio | acceptance | pass | tool-call valid |
|---|---|---|---|---|---|---|---|---|---|
| 2 | 21.03 GB | 8.97 GB | 133 s | 0.0481 s/tok | 0.0368 | 1.31x | 2.94 | 23/27 against 23/27 | 12/12 |
| **3** | **21.23** | **8.77** | **137** | **0.0523** | **0.0287** | **1.82x** | **3.84** | **24/27 against 25/27** | **12/12** |
| 4 | 21.37 | 8.63 | 141 | 0.0534 | 0.0273 | **1.95x** | 4.99 | 22/27 against 23/27 | 12/12 |

**Four is admissible on this node, and it is the depth the laptop's allocator refuses.** At
32,768 on the laptop, depth 4 returns `kIOGPUCommandBufferCallbackErrorOutOfMemory` on every
request; here it loads at 49,152, fills, commits five tokens a step and reads the fastest
ratio of the three. What it costs over depth 2 is 0.34 GB of wired memory out of 8.6 GB of
headroom, so on this machine the allocator is not what chooses the depth.

**Every arm swaps 0.0 MB and hashes `0f4045cad664f4ac` on both sides** — the same hash the
laptop's arms produced, on all six sides of the three pairs. The ratios are therefore of one
decoder, which is what licenses reading them.

**The shape matches the laptop's; the level moves in both directions**: 1.31x here against
1.33x there at depth 2, 1.82x against 1.67x at depth 3, and a fourth arm the laptop has no
row for. Depth 2 is the one that reads lower here, not higher. Acceptance matches within 0.13 tokens a step at depth 2 and 3. Read the depths
against each other and not against the laptop's numbers directly: these are the ranking
suite's ~200-token prompts on this node, where 0025's are `decode-32000` on that one.

**Pass rate does not separate the arms, and the baseline moved as much as they did.** The
three baseline sessions read 23, 25 and 23 of 27 against the same fixtures, so the head's
24/27 at depth 3 is one task inside a baseline that spans two on its own. Every failure on
every arm is one of the two tasks TECH already names as the only discriminating ones. Tool-call
validity is 12/12 on all three heads; the one invalid call in the whole file is a baseline row.

**Depth 3 is the setting, and the reason is not speed.** Depth 4 reads 1.95x against 1.82x,
and 22/27 against depth 3's 24/27 is two tasks — but those are two different sessions with
two different baselines, and against its own each arm is one task short: 22/27 against 23/27
and 24/27 against 25/27. Pass rate separates them by nothing. What separates them is that
depth 4's server aborts in `ggml_metal_buffer_free` while tearing the context down at the end
of the screen, after the fill and the smoke had both passed. The row is
admissible on what it measured and the abort is recorded rather than explained; a depth whose
teardown crashes is not the one to serve from.

**DFlash2 is admissible on this node, and it is the fastest decoder measured here.** The
drafter loads at 49,152 where the laptop's allocator refused it at both contexts, fills to
the same prompt and answers, at 23.59 GB of peak wired with 6.41 GB of headroom and a swap
delta of 0.0 — 2.2 GB more than the draft head costs. Paired against `config/node.env` on
the ranking suite, three passes a side, one session
([rows](data/2026-09-15-m5max-36gb-0058-dflash2.jsonl)):

| | baseline | DFlash2, `n_max` 7 |
|---|---|---|
| decode, client-side | 0.0474 s/tok | **0.0245 — 1.94x** |
| acceptance | — | **6.74** |
| peak wired | 19.91 GB (0056's screen) | 23.59 GB |
| pass | 23/27 | 21/27 |
| tool-call valid | 12/12 | 11/12 |
| greedy fidelity hash | `0f4045cad664f4ac` | `0f4045cad664f4ac` |
| swap Δ | 0.0 MB | 0.0 MB |

**It is lossless.** The hash is the draft head's and the baseline's, so the drafter emits
the same text. Pass rate reads 21/27 against 23/27 here and 25/27 against 22/27 in the
control below, which is two tasks in each direction across two sessions: **pass rate does
not separate this candidate from the baseline at this sample size**, and the earlier reading
that it lost by two tasks was one session read alone.

**The build is not the confound it looked like, and the control says so.** `--spec-type
draft-dflash` exists only in PR #27342, so the pair above crosses two binaries: b10498 with
its own `libggml-metal.0.20.2.dylib` against b10809 on ggml 0.23.0. Two further pairs, same
machine state, one variable each
([rows](data/2026-09-15-m5max-36gb-0058-dflash2-control.jsonl)):

| session | held fixed | moved | decode | ratio | acceptance | pass |
|---|---|---|---|---|---|---|
| `0058-dflash2-build` | drafting off | the binary, b10809 → b10498 | 0.0487 → 0.0488 s/tok | **1.00x** | — | 25/27 → 26/27 |
| `0058-dflash2-drafter` | the binary, b10498 | the drafter, off → on | 0.0471 → 0.0225 | **2.09x** | 6.95 | 22/27 → 25/27 |

**The binary is worth nothing and the drafter is worth 2.09x.** 0017's 1.18x was a
fork-against-stock pair on the laptop that moved a whole build at once — a different fork,
a different backend version and a different machine — so it never quantified this gap and
does not transfer to it. Here the two builds decode within 0.2% of each other, which is
inside any spread these rows can resolve, and the whole of the 1.94x measured against the
stock baseline is the drafter. All four probes in the control hash `0f4045cad664f4ac` and no
row swapped.

**The node cannot fetch its own weights.** The drafter is named by path rather than by
`-hf` tag in [`config/dflash2-node-49k.env`](../config/dflash2-node-49k.env). That
repository's main moved from 57ab3265 to 2d9571f8 after 0017, so the tag now resolves to a
1.1 GB download, and this machine's route to the Hugging Face CDN runs at 8–130 KB/s
against 142–263 ms of ping — 2.5 to 30 hours for that file, and it stalled twice at zero.
Two `load_failed` rows in the screen file are that: 601 s of waiting on the download, and
21 s to fail under `LLAMA_ARG_OFFLINE=1`, which resolves a cached target but not a cached
`--spec-draft-hf`. **Every weight this feature measures was staged over the 0053 link
instead**, which runs at 37 MB/s, and `LLAMA_ARG_OFFLINE=1` keeps both sides of the pair
out of the metadata check that stalls the load.

**MTPLX fits here, and what it spends is the free memory rather than the cap.** The
checkpoint the laptop could not hold loads at 49,152 on this node, fills on the same prompt
and answers in 249 s, at **28.32 GB of peak wired with 1.68 GB left under the 30,720 MiB
cap** and a swap delta of 0.0. On the laptop the same config peaked at 25.5–25.7 GB and
swapped both times, so both of those rows were void; raising the cap is what admits it, and
0017's reading that the reserve rather than the route excludes it is confirmed from the
other side. It logs its own `memory pressure guard` at `allocator_fraction` 1.02–1.06
through the fill and completes anyway.

Paired against `config/node.env` on the ranking suite, three passes a side, one session,
`scripts/pair.sh` driving its serve script and its port
([rows](data/2026-09-15-m5max-36gb-0058-mtplx.jsonl)):

| | `config/node.env` | MTPLX, `mtp` on `sustained` |
|---|---|---|
| decode, client-side | 0.0477 s/tok | 0.0178 — 2.68x, **void as a ratio** |
| acceptance | — | 3.80 |
| peak wired | 19.91 GB (0056's screen) | **28.32 GB** |
| minimum free memory | 4.97 GB | **0.056 GB** |
| pass | 25/27 | 23/27 |
| tool-call valid | 12/12 | 12/12 |
| greedy fidelity hash | `0f4045cad664f4ac` | `5dd7fe3148350c3c` |
| swap Δ | 0.0 MB | 0.0 MB |

**The ratio is void and the tool voided it**, which is the point of hashing both sides: the
probes disagree, so this is not one decoder run two ways. It cannot be — MTPLX serves an
FP16 MLX conversion of its own where the baseline serves Q4_K_M, so the comparison is a
runtime comparison like 0006's and not a speculative-decoding one. Read 56.8 tok/s against
20.7 as two runtimes, with two task outcomes and 1.5 GB of weights between them.

**It reports no served config**, exactly as `mlx_lm` does: `served_n_ctx` is 0 and
`served_model` is `.` on every row, so a run cannot be checked against its label from the
row alone. That is the second of the three things TECH already holds against MLX, and it
holds here.

**0.056 GB of free memory is the finding, not the 28.32.** The cap bounds llama.cpp's
reservation; this runtime allocates per request and takes what is there, which is why one
1.68 GB margin under the cap arrives with the machine's free pool at 56 MB. Nothing swapped,
because wired pages cannot be paged out — the same reason 0006's unbounded `mlx_lm` stalled
with swap flat rather than paging.

**MLX no longer wins on memory, and that was the whole of its case.** 0006's comparison is
re-run here with nothing changed but the endpoint and the machine — `runtimes/mlx/compare.sh`
over the ranking suite and the depth suite, three passes each, `config/node.env` against
`runtimes/mlx/config/mlx-4bit.env` with 0006's mandatory cache bounds unchanged
([rows](data/2026-09-15-m5max-36gb-0058-mlx-runtime.jsonl)), plus a streamed pair for the
decode column `mlx_lm` reports no timings for
([rows](data/2026-09-15-m5max-36gb-0058-mlx.jsonl)):

| | llama.cpp on the node | MLX on the node | the laptop's answer (0006) |
|---|---|---|---|
| pass | 51/54 | 51/54 | 40/42 against 39/42 |
| tool-call validity | 12/12 | 12/12 | 12/12 both |
| peak wired, filled screen | **19.91 GB** | 27.72 GB | MLX won, 18.02 against 20.89 |
| headroom left under the cap | 10.09 GB | 2.28 GB | — |
| minimum free memory | 0.068 GB | 0.121 GB | MLX won, 2.64 against 0.06 |
| runs that swapped | **0** | **0** | 7 against 0 |
| decode, client-side | 0.0480 s/tok | **0.0397 — 1.21x** | 8.89 against 10.35 tok/s, prefill included |
| ranking fixtures, mean wall | **4.77 s** | 5.32 s | MLX won |
| depth prompts, mean wall | **2.0–55 s** | 11–197 s | llama.cpp won by 3–9% |
| repeating one 32k fixture, `decode-32000` | 115.4 s → **25.0 s (4.6x)**, 31,548 of 32,064 reused | 197.4 s → 196.8 s, no gain | 10x against 39x, a different instrument |

**MLX's short-prompt win does not survive the whole suite.** It is faster on four of the
five patch fixtures, by 1–11% of wall, and slower on all four tool-call fixtures, by 12% to
96% — `toolcall-read-file` costs it 3.37 s against 1.72. Averaged over the nine it is the
slower of the two, 5.32 s against 4.77. 0006's "short prompts: faster" was a reading of the
laptop and does not hold here.

**The laptop's decode figures in that last column are not the same measurement.** 8.89 and
10.35 tok/s were taken client-side with prefill inside them, which is all 0006 could take;
the 0.0480 and 0.0397 s/tok here are streamed, so prefill is out of them. They sit in one
table because they answer one question, not because they may be divided.

**Both runtimes score the same and neither swaps**, so quality and stability separate them
by nothing here, and the three columns that decided 0006 have all moved. MLX's memory win
is gone: 27.72 GB of peak wired against 19.91 leaves it 2.28 GB under the cap where
llama.cpp keeps 10.09. Its warm-reuse win is gone too, and here it is inverted: asked the
same 32k fixture three times, llama.cpp falls from 115.4 s to 25.0 s and reuses 31,548 of
32,064 tokens, while MLX reads 197.4, 196.8 and 197.2 and gains nothing. Read that against
0006's own warm-reuse row with care — the laptop's 10x and 39x were an identical request
sent twice by hand, which is not this instrument, and the comparable figure here is the
repeat structure the suite already has. What MLX gains is a decode column it did not have:
1.21x client-side, which is not a speculative ratio and is void as one, since its greedy
probes hash `5dd7fe3148350c3c` against the baseline's `0f4045cad664f4ac`. It serves
different weights; that is the comparison.

**The retrieval fixtures are where the gap is, and the cause is reuse rather than speed —
but not the kind of reuse a session has.** `retrieval-32000` costs llama.cpp 2.94 s and MLX
179.06, and the rows say why: llama.cpp has 31,548 of 32,055 tokens cached **on repeat 0**,
before that fixture has ever been sent. What it is reusing is the prefix this suite's depth
fixtures share with each other, so what the 61x measures is an interleaved suite of
near-identical prompts and not a conversation growing turn by turn. **The suite cannot
establish the session claim**, and `decode-32000` is the part of it that can: cold at 115.4 s
with nothing cached, then 25.0 s twice with 31,548 reused. MLX re-ingests in both cases.

**Nothing here reverses the decision to stay on llama.cpp**, and less of it is close than
on the laptop. The two reasons 0006 gave that are not about memory both stand: MLX serves
no `/v1/messages`, and it reports no served config — `served_n_ctx` is 0 and `served_model`
is `.` on every row it wrote here, so a run cannot be checked against its label.

**The caveat 0006 attached to its own benchmark stands, and it is why the session claim is
left open here.** That suite interleaves fourteen prompts before repeating any, which 0006
said understates MLX because a real session is one conversation resending a growing prefix.
These rows show llama.cpp reusing a prefix the suite's own fixtures share rather than one a
conversation built, so they are evidence that it reuses and not evidence of how much a
session would save. 0018 and 0056's chains measure that, on llama.cpp; nothing here measures
it on MLX.

### The four candidates, and where each stops

One table for 0058. Every row is the node, `config/node.env` at 49,152 as the baseline,
headless with the daemon's server stopped, screened filled by that prompt and then paired
on the ranking suite three passes a side. "Admissible" means loaded, generated, and swapped
0.0 MB — all four do, where the laptop admitted none of them. Pass is that candidate's own
session, and the baseline beside it is that session's own baseline, because the nine
undrafted sides taken here span 22/27 to 26/27 — two of them the same config in two sessions,
at 22/27 and 26/27 — and a one-task difference cannot be read across them. Every pass column is the same suite run the same way — the nine ranking
fixtures, three passes, streamed — so MLX's row is its streamed pair and not the 51/54 its
wider `compare.sh` run scored over the ranking and depth suites together, which no other
candidate has a figure for.

| candidate | admissible | peak wired | decode ratio | ranking suite, 3 passes: pass against its own session's baseline | where it stops |
|---|---|---|---|---|---|
| **native MTP head, depth 3** | yes | **21.23 GB** | **1.82x**, lossless | **24/27 against 25/27** | nowhere — it is adopted below |
| native MTP head, depth 2 | yes | 21.03 | 1.31x, lossless | 23/27 against 23/27 | a token a step less than depth 3, for 0.20 GB less |
| native MTP head, depth 4 | yes | 21.37 | 1.95x, lossless | 22/27 against 23/27 | its server aborts in `ggml_metal_buffer_free` tearing the context down |
| DFlash2 drafter, PR #27342 | yes | 23.59 | **2.09x**, lossless, drafter isolated from its build | 21/27 against 23/27, and 25/27 against 22/27 in the control | nothing in these rows — it needs a binary from an open pull request, and a drafter this node cannot re-fetch |
| MTPLX | yes | 28.32 | void — not lossless | 23/27 against 25/27 | 0.056 GB of free memory, and it reports no served config |
| MLX 4bit | yes | 27.72 | void — not lossless | 24/27 against 22/27 | no `/v1/messages`, and it reports no served config |

**Three of the four are admissible only because the cap is raised**, and the fourth — the
draft head — is admissible only because of the cap too: 0042 measured the laptop's allocator
refusing it at 49,152 at the cap Metal derives there. So the exclusion VISION said lifts on
a machine with room did lift, for every one of them, and what replaced it is four different
reasons.

**The two that are not llama.cpp stop for the same two reasons they stopped for in 0006**,
and memory is no longer either of them. Both hash their own text rather than the baseline's,
so neither has a decode ratio that may be read as a speedup; both report no served config,
so a run cannot be checked against its label; and MLX still serves no `/v1/messages`, which
the editor flow needs. What changed is that MTPLX now fits and MLX no longer wins on memory.

**DFlash2 also meets the rule, and what it is short of is not a measurement.** Its control
pairs put 2.09x on the drafter alone and 1.00x on the build it needs, so its ratio is the
drafter's and it is the fastest thing measured here; it hashes the baseline's text; and
across two sessions its pass rate lands two tasks either side of its baseline, which at this
sample size separates nothing. So the rule as the plan words it — beat the baseline on decode
without losing pass rate — is satisfied by two candidates and ranks neither.

**What it costs that the head does not is an artefact.** DFlash2 serves from a binary built
out of a pull request that is open and unmerged, named in the config as a path under
`$HOME`, and it needs a 1.1 GB drafter whose repository tag has already moved once and which
this node's link cannot fetch again. The head is the same weights the server already loads,
on the `llama-server` that is on `PATH`, for 2.4 GB less of wired memory. **Whether an
endpoint four people are meant to rely on may depend on an open pull request is a decision
about this project and not a reading of these rows**, so it is recorded here and the head
stays adopted. What would settle it is that PR merging, or the owner saying the scratch
build is acceptable — at which point the rows above are already the evidence.

**`config/node.env` therefore serves the draft head at depth 3**, on the row marked above:
1.82x on decode, `0f4045cad664f4ac` on both sides of the pair, 24/27 against its baseline's
25/27, 21.23 GB of peak wired with 8.77 GB of headroom left, swap 0.0
([rows](data/2026-09-15-m5max-36gb-0058-mtp.jsonl), session `0058-mtp-n3`).

**What that adoption does not rest on, and the reason the config held out until now.** 0056
declined the head because what the laptop's own adoption rests on is a whole chain, and no
chain had been driven on this node with it. That is still true: 0034's chain figures are the
laptop's, where the head paid 1.31–1.38x per generated token on real work against 1.67x on
pure decode. So the expectation here is a chain gain below 1.82x and above 1, and **it is a
hypothesis until a chain is driven both ways on this node**.

**Every table above this subsection was taken against `config/node.env` as it was before
this adoption**, which is to say without the head — including 0056's screen, its ladder, its
tier-1 columns and the decode curve that pairs the file against itself with `draft-mtp`
added. Those rows are not invalidated by the config moving under them; they are read with
the settings they name, which is why the curve's own description spells that pair out.

**Two limits every row in this subsection carries.** The baseline always runs first, which
cancels the drift an unpaired before-and-after would measure but leaves time and heat
uncontrolled in one direction — 0056's own re-walk showed this machine losing three to four
times its ingest speed after an hour of prefill, and nothing here rested between sides. And
the fidelity probes are short greedy prompts, so what they establish is that two decoders
agree at the top of a context; no probe here compares them at a full window, which is the
depth the adopted config actually serves.

**The ladder's ceiling was walked without the head and is not re-walked here.** 163,840 in
`config/machine-m5max-36gb.json` is a reading of the served config as it was; the MTP path
builds a second context whose cache is sized at the context the target serves, which is what
set the laptop's 38,912 ceiling. Nothing in this feature says where that ceiling now sits on
this node. What is measured is the served window, 49,152, which the screen fills at 21.23 GB.

## The prefill batch was swept, and the default kept

`--ubatch-size` is the physical batch: it sizes the compute buffer and the Metal dispatch,
and it governs the half of a turn that prefill owns. It had never been set. Both profiles
were swept upward from llama.cpp's default of 512, and **neither config changed.**

**Where the range stops is the allocator, not a number anybody chose.** The walk doubles
until the machine refuses, and both profiles refuse the same way — the Metal command buffer
fails `kIOGPUCommandBufferCallbackErrorOutOfMemory` on the first prefill batch, at a wired
peak of 22.27 GB. The editor profile reaches that peak one doubling earlier, because its KV
reservation is larger. The server answers `/health` with 200 either way, so the screen that
decides is whether the config can generate a token at all.

| profile | context | admissible | refuses at |
|---|---|---|---|
| `config/tuned.env` | 32 768 | 512–4096 | 8192 |
| `config/agent.env` | 49 152 | 512–2048 | 4096 |

**A batch size does not change what the model answers.** Fixed greedy prompts hash
identically at every admissible cell on both profiles, each against a control that is the
same cell loaded twice. This gated the depth sweep rather than accompanying it: the batch
size changes how a prefill is split, floating-point reductions are not order-independent,
and a batch size that moved the answer would make every number recorded at 512 describe a
different model. The probes have to be long enough to be split differently — a probe that
fits in one physical batch is dispatched identically at every cell and can only report a
match.

**Cold ingest at depth barely moves, and on the profile that motivated the sweep it does
not move at all.**

| profile | 512 | 1024 | 2048 | 4096 |
|---|---|---|---|---|
| grind, 29 491 tokens cold | 352 s | 341 s | 342 s | 343 s |
| editor, 44 236 tokens cold | 573 s | 570 s | 570 s | inadmissible |

The editor profile spans **0.5%** across its whole admissible range. That is the profile
whose 36,309-token turn spent 434 s on ingest, and this axis returns about two seconds of it.

The grind profile moves once, 512 → 1024, and then stops: **3%**, or 11 s off a 352 s fill.
**It was measured once.** No cell has a repeat, so the run-to-run spread is unmeasured; what
bounds it is that 1024, 2048 and 4096 agree within 2 s across three independent cold loads.
Read the 512 cells against that cluster rather than against a repeat they do not have.

**What moving would cost in wired memory.** 1024 costs +0.17 GB over the default. 4096 costs
+0.85 GB and returns nothing over 1024, peaking at 22.12 GB against the 22.29 GB where 0014
lost the desktop — so the top of the admissible range is ruled out on cost wherever it is
admissible at all.

**What would reverse this:** a second pass reproducing 341 s at 1024 against 352 s at 512 on
the grind profile. 3% for 0.17 GB is worth taking once it is a measurement rather than a
single observation. Every cell here was screened `unattended`, so the desktop verdict at
these batch sizes is untaken — a batch size adopted later needs that verdict before it
serves a machine somebody is using.

## A conversation is ingested once, and traffic beside it changes nothing

Measured two ways on `config/agent.env`: a scripted conversation whose every prompt is known
to the token, and two real `claude -p` sessions accounted from the server's own log.

| | prompt tokens | ingested | reused |
|---|---|---|---|
| scripted, 5 turns to 28,126 | 90,400 | 28,121 | 68.9% |
| the same, with a 5,531-token call between every turn | 90,400 | **28,121** | 68.9% |
| the same, that call opening with the conversation's system prompt | 90,400 | **28,121** | 68.9% |
| scripted, 8 turns to 43,195 | 204,916 | 43,188 | 78.9% |
| two real sessions, 22 requests, deepest 21,813 | 286,148 | 34,386 | 88.0% |

**A conversation ingests each token once.** 28,121 is the final prompt of that 28,126-token
conversation, and the per-turn figures are 8,034, then 5,027, then 5,020 a turn — what each
turn adds. Interleaving calls moves none of them.

**The server's host-RAM prompt cache is why.** llama-server keeps a prefix it evicts from a
slot and restores it for the next request that wants it, bounded by `--cache-ram`: 8192 MiB
by default, and `CACHE_RAM` in a config is what moves it — `0` turns the cache off. This model's q8_0 KV costs **138.1 KiB a token** — 65
layers, 4 KV heads, 256 wide for K and V — so that budget holds ~60,700 tokens, more than
this config's whole 49,152 window and a call beside it. **It is bought from the same 32 GB
the weights and the KV reservation sit in**, which 0014's ceiling was walked without.

**But it is a ceiling filled lazily, not a reservation taken at load.** The same config
screened at 49,152 with the cache at its 8192 MiB default and at `CACHE_RAM=0` peaks at
22.386 and 22.398 GB of wired memory — **12 MB apart, in favour of the default**. So the
8 GiB costs nothing a load or a first prompt can see, and what it competes with the KV cache
for is only whatever prefix it has actually saved.

**`selected slot by LRU` does not mean a lost prefix.** All 15 requests of one run logged it
and reused 161,735 tokens between them. It says how a slot was chosen, not what the server
still held.

**A chain gets none of that reuse across a handoff.** Four sessions of one instruction on
`config/driver-mtp-32k.env`, 38 requests, accounted from the server's own log:

| | prompt tokens | ingested | reused |
|---|---|---|---|
| the whole chain, 4 sessions | 269,130 | 31,179 | 88.4% |
| its four session-opening requests | 17,758 | 17,754 | **0.02%** |
| the same instruction finished in one session, 13 requests | 123,973 | 10,039 | 91.9% |

Each session's first request ingests its whole preamble: 4,199, then 4,589, 4,509 and 4,457.
The three that follow a handoff are **43.5% of everything the chain ingested** and 139.3 s of
its 1,147 s — **12.1% of the wall**, spent on tokens the server had held minutes earlier.

**It is not slot rejection.** All three were `selected slot by LCP similarity` at
`f_sim_best` 0.638–0.657 against a 0.100 threshold, so the slot holding the last session's
conversation was chosen every time. The slot was chosen and the common prefix was still one
token, which places the divergence at the **head** of the preamble rather than its tail: what
is lost is not the tokens after a handoff path is named, it is all of them.

**The two paths that made it differ are the chain's now, not the session's.** The system
prompt carried the session number twice — `--add-dir` and the handoff path the briefing
names — and nothing else about it moved: three sessions' prompts, captured at the endpoint,
differ in those two strings and in nothing else. Both now name the chain's directory, and
the handoff is moved into the session's own as soon as it has been read, so a chain's
sessions send byte-identical preambles while every row downstream still finds one handoff
per session.

**That is worth a third of everything a chain ingests.** The same instruction, the same
config and the same ceiling, before and after, both finishing 20/20 in four sessions:

| | ingested | reused | the three requests after a handoff | their prompt time |
|---|---|---|---|---|
| the session number in the prompt | 31,179 | 88.4% | 13,555 ingested, 0.0% reused | 139.3 s |
| the chain's paths instead | **20,941** | **92.2%** | **2,236 ingested, 80–85% reused** | **24.6 s** |

**A handoff now costs 745 tokens, not 4,518.** Each session-opening request reuses 3,664–3,665
tokens — the same figure to a token across all three, which is the shared preamble and the
evidence that it is shared. What is still ingested is what genuinely differs: the handoff the
session inherits, which is a different plan every time.

**The wall barely moved — 1,147 s to 1,132 s — and that is not the measurement.** The second
chain generated 8,652 tokens against 7,924 doing the same twenty bugs its own way, so the
clock carries work that differs; the token columns do not.

**Only a prefix the server has never seen ingests from zero**, and across two whole sessions
that is one request. A fresh session is not one: the second session's first request sent the
same 3,130-token preamble and ingested 516 of it, 4.5 s against 27.6 s. So about **516
tokens of Claude Code's preamble differ between two otherwise identical runs**, at its tail.

**What traffic beside the conversation costs is its own ingest** — 215.9 s over four calls at
28k, 375.9 s over seven at 43k. That is charged to the session's wall clock, and no slot
count or second endpoint removes it.

### Reading it yourself

`cmd/prefixprobe` replays a fixed conversation and records what each turn was charged;
`scripts/prefixrun.sh` walks one config through the conditions, restarting the server between
them so the second is not served the first's leftovers. `cmd/prefixlog` does the same for
traffic nobody scripted, off the server's log. Its one derived figure — the prompt, which the
server does not print — is checked against the endpoint's own rows with `-check`, and agrees
on every request and every field of the ceiling run.

## The harness

`cmd/eval` drives a fixed suite against a running server and writes one JSON row per run,
into `docs/data/`.

### The stack a row names

Every row carries the two versions that decode it — `served_build`, llama.cpp's own string
from `/props`, and `served_backend`, the ggml library the server process has open — with
`served_snapshot`, the revision `-hf` resolved to, and `served_template`, a twelve-character
hash of the template `/props` reports. The last two are read from the server rather than from
the config: a file name survives a re-upload, and a config that failed to take renders a
template no path records. `unknown` is a reading and not a gap; it says the server could not
be asked, which is every MLX row.

Log rows carry `served_build` and `backend_path` from `scripts/serve.sh`'s banner instead.
That is the backend *directory* in force, `default` when nothing chose one, because a banner
is written before the server is exec'd and the library it then opens is not yet knowable.

**Rows written before 2026-09-07 carry none of these fields.** They were taken on llama.cpp
build 10450 with ggml 0.20.0 — whose Cellar directory dates from 2026-08-17, the day the
first ladder ran — and the MTP rows among them on the fork checkout `5ecbe1ac`. That pairing
is an inference from install dates rather than a reading, which is the defect these fields
close.

- **Client-measured wall time is the only speed metric that crosses backends.** It is
  recorded on every row, including a run that failed or exceeded its budget. Server-reported
  `gen tok/s` and `prompt tok/s` come from llama.cpp and may not exist elsewhere, so they are
  recorded where available and never used to compare one runtime against another.
- **Every row records free memory and the swap delta across the run**, and the reporter names
  runs that swapped instead of averaging them into the timings — a run that swapped measured
  the pager. Rows that could not measure are reported as unverified rather than as clean;
  `mem_measured: false` is not the same as a swap delta of zero.
- **A backend that cannot introspect is still scoreable.** llama.cpp exposes `/props`; a
  backend that does not is run anyway, with the served config recorded as unavailable and the
  guard that checks it against the typed label switched off and said so.
- **Model-specific behaviour lives in a profile, not in the scorer** — `config/profiles/`.
  The thinking mechanism, each mode's sampling pair, and where reasoning arrives are all
  properties of the model, and all three are read: a profile naming a mechanism the scorer
  cannot perform is refused at load rather than leaving the toggle unset. The pair is there so
  a toggle cannot be swept at one fixed temperature by accident, which has cost 114 rows.
- **A row records what the server reported serving** — `n_ctx`, model file, and the
  `reasoning_effort` sent — not the label a human typed. A label is a claim; a restart that
  did not take would otherwise attribute one config's numbers to another.
- **A row names the machine it was measured on**, read from the `machine` field of the
  machine file the run was given rather than from the host, and `cmd/report` refuses to
  summarise rows from two machines as one — they are separate envelopes, and an average over
  both is a number about neither. **Rows written before 2026-09-15 carry no `machine`, and
  they did not all come off one machine**: the laptop's files and the node's sit in
  `docs/data` together. Such a row takes its machine from the file's name, which
  [docs/data/README](data/README.md) fixes as `<date>-<machine>-<what>.jsonl`, and a file
  that names no machine holding rows that name none either is refused rather than attributed
  to a guess — `results/tier1.jsonl` is written on whichever machine ran the sweep.
- **Spread is min–max over three passes, never a standard deviation**, which would claim
  precision three samples do not have. Runs are sequential: the server has one slot.
- **A tier-1 task must have exactly one defensible action.** A task that scores a style
  preference — reading a file before editing it — fails every config identically and ranks
  nothing.
- **The suite is split by what a task can detect.** `tasks/` ranks — nine patch and
  tool-call fixtures, ~95 s a pass. `tasks/depth/` floor-checks recall at 2k–16k and is run
  only when the KV cache type, the backend or the model changes, because that is what could
  damage it. It was 71% of a pass's runtime (227 s of 321 s) while returning 3/3 at every
  setting ever measured, which is most of the clock for no ranking.
- **A fixture is proved against answers that are merely different, not just against wrong
  ones.** `patch-off-by-one` failed a correct fix that returned `nil` rather than `[]int{}`
  for the empty cases — a distinction `reflect.DeepEqual` draws and the spec does not. That
  is the same defect as scoring a style preference, and it costs a config marks for being
  right, so the fixture self-tests now assert that equally-defensible answers pass.
- **Patch fixtures are proved to discriminate before any model time is spent on them.**
  `TestPatchFixturesDiscriminate` runs a correct answer and the tempting wrong one through
  the real patch runner and requires the first to pass and the second to fail. Both halves
  are asserted: a fixture whose unseen test rejects a correct fix scores the model down for
  being right, which is the more expensive of the two failure modes.
- **A retrieval answer naming a decoy fails even when the wanted key is also present**, so
  reciting every key in the dump is a failure to discriminate rather than a hedge that earns
  a pass. The three pre-distractor retrieval prompts are pinned by hash: their numbers are
  already recorded in `docs/data` and a moved prompt would break comparability silently.
- **Tier 2 refuses a fixture that passes before the harness runs**, and refuses it without
  calling the driver.
- **Harness configuration is repo-local and different for each**: Pi an extension
  registering a provider, OpenCode a `provider` block using `@ai-sdk/openai-compatible`,
  Hermes a top-level `model:` block with `provider: custom`.
- **Pi's provider file reads the served context from `/props`** rather than declaring a
  number, because no literal is right for both the comparison's 65,536 and the agent flow's
  49,152. With no server to read, it refuses to load and names the config to serve.
- **Hermes refuses any context window under 64,000 tokens**, checked before any request. Pi
  and OpenCode run at 32k and Hermes cannot, so a like-for-like comparison must put all three
  at 64k — where a cold ingest costs 13.1 minutes against 5.4 at 32k.

## The suite is bounded on purpose

Every task carries `timeout_seconds` and over-budget is scored as `fail_over_budget`,
separately from any quality outcome. The default is 120 s; the fixtures that legitimately
cost more say so, up to 300 s for the 16k retrieval. No run has yet hit one on real work — the guard is covered by a unit test, not by a live
firing, and the `xhigh` cell that used to run unbounded now finishes at 95 s against its 120 s
budget. This is not a safety net that should ever fire — it is what stops a sweep being open-ended, after a single task spent 15 minutes
reasoning and produced no answer.

**The grader is denied the network.** Both tiers score an answer by running `go test` over
code the model wrote, so it runs with `GOPROXY=off` — an invented import fails against the
module cache rather than being fetched, and is scored as invalid Go — and, where
`sandbox-exec` is, under a generated profile allowing nothing but loopback.

Budgets are set from the fast end (`reasoning off`) plus headroom, so a task hitting its
budget means something changed, not that the number was tight. One pass over the 14 tasks
costs **5.4 minutes** with reasoning off; the same pass at `xhigh` cost 16.8 and did not
finish six of its runs.

**`reasoning_effort` is passed to the server verbatim rather than checked against a list.**
Qwen3.8 takes `low`/`medium`/`xhigh` and the next model will take something else; a harness
that hardcodes one vendor's vocabulary has to be edited before it can measure anything new.
What is guaranteed instead is that whatever was sent appears on every row.

## Which tier-1 tasks carry signal

Measured at `off` and `xhigh` across the full 14-task suite, and at all four levels for the
three below that moved.

| tasks | verdict |
|---|---|
| `patch-contradiction-rounding` | **discriminates** — the only task with a genuine, repeatable split |
| `toolcall-constraint-readonly` | **weakly discriminates, in the opposite direction** — off 2/3, every reasoning level 3/3. Its earlier failures were a fixture flaw (the model refusing to patch a file it had not been shown), fixed by supplying the source in the prompt and re-measured |
| `patch-nil-check`, `patch-off-by-one`, `patch-sibling-merge`, `patch-sibling-splitpath`, `retrieval-2000/8000/16000`, `retrieval-distractor-2000/8000`, `toolcall-constraint-unknown-path`, `toolcall-edit-file`, `toolcall-read-file` | **flat** — no quality failure at any setting measured; `patch-off-by-one` non-terminated once at `xhigh`, which is a budget outcome and not a wrong answer. They are the floor check that catches a config broken outright, and they cost seconds; they cannot rank anything |

A summary over the whole suite is therefore diluted by twelve columns that cannot move. Read
the discriminating subset, and keep the rest as the floor check they are.

## Sampling and thinking, settled

Each mode at its own model-card sampling; 9 ranking tasks, 3 passes, 32k/q8_0.

| setting | pass | tool-call valid | wall |
|---|---|---|---|
| **off · `temp 0.7 / top_p 0.80 / top_k 20 / presence_penalty 1.5`** | **25/27** | 12/12 | **5.0 min** |
| off · greedy | 21/27 | 12/12 | 4.4 min |
| off · temp 0.3 | 23/27 | 12/12 | 4.3 min |
| off · temp 1.0 | 24/27 | 12/12 | 8.4 min |
| off · top_p 0.95 | 25/27 | 12/12 | 4.4 min |
| **on/low · `temp 1.0 / top_p 0.95 / top_k 20`** | **25/27** | **12/12** | 18.6 min |
| on/low · greedy | 24/27 | 12/12 | 16.4 min |
| on/low · temp 0.7 | 24/27 | 12/12 | 18.0 min |
| on/medium | 24/27 | 12/12 | 22.4 min |

**Nothing beats the model card, in either mode.** Colder is monotonically worse without
thinking — 21, 23, 25 as temperature rises to 0.7 — and `top_p` does nothing at all. **Greedy
is the worst setting measured**, which is worth knowing because it is the tempting choice for
a reproducible sweep.

**Tool-call validity is 12/12 in every cell of the sweep and ranks nothing.** It is the column
0005 was built around, and no setting moves it: every call this model emitted was parseable and
schema-conforming. Greedy's deficit is reasoning, not format. Where a tool-call task fails it
is a *choice* — the right shape addressed to the wrong tool — which is the same conclusion the
150-run classification reaches from the other direction.

**Reasoning does not earn its cost at either profile.** It is 4× the wall clock for 25/27
against 25/27, with tool-call validity identical at 12/12. Nothing measured here favours it.
Eight of nine tasks are 3/3 in every cell, so the claim is *no gain detectable on this suite*,
not *no gain exists*.

So both profiles take the same setting, which is a result and not an assumption:

| profile | thinking | sampling |
|---|---|---|
| attended | **off** | `temp 0.7 / top_p 0.80 / top_k 20 / presence_penalty 1.5` |
| unattended | **off** | as above — nothing was found for the 4× to buy |

The modes fail *differently* on the one task that moves, which the pass rate hides: off fails
the plain-arithmetic cases both readings of a contradictory spec agree on, while thinking gets
the arithmetic right and then resolves the contradiction case by case. Any later claim that a
mode is better must say at what.

## Reasoning effort is a four-point axis, and its default is the bad end

Qwen3.8 ships a `reasoning_effort` dial — `xhigh` (default), `medium`, `low` — separate from
`enable_thinking`. `llama-server` honours it both as a top-level field and inside
`chat_template_kwargs`, with identical results; the harness sends the top-level form the model
card documents and records the level on every row.

**It is a system message the template injects, not a sampling parameter** — `low` renders
"Keep your thinking brief and focused", `xhigh` "think carefully… validate key assumptions…
consider plausible alternatives". It is prepended to the task's own system prompt rather than
replacing it, and is absent entirely when `enable_thinking` is false, so the two knobs compose.
With nothing set the template injects the `xhigh` text, which puts the default beyond inference.

**The default is `xhigh`, and it is not a sane default for agentic work.** Qwen's own notes
scope it to "complex tasks demanding thorough analysis". On this suite it does not
terminate: three tier-1 tasks burned their whole budget on reasoning and never wrote an
answer, one producing 27,234 characters of it. Every thinking-mode number recorded before
2026-08-18 was taken at `xhigh` whether it says so or not.

The three levels on the three tasks that move (three passes each, 32k/q8_0). All three share
the toggle and the sampling, so they are comparable with each other; the `off` column that
used to sit beside them was taken at a different sampling and is void, and
[Sampling and thinking](#sampling-and-thinking-settled) is the clean comparison across the
toggle.

| task | low | medium | xhigh |
|---|---|---|---|
| `patch-contradiction-rounding` | 1/3 | 2/3 | 0/3, never terminated |
| `patch-off-by-one` | 3/3 | 3/3 | 2/3, one non-termination |
| `toolcall-constraint-readonly` † | 3/3 | 3/3 | 3/3 |

† re-measured after its fixture was fixed. Its `xhigh` runs complete once the cap is 4096
rather than 1024, so that task's non-termination was a budget problem — unlike the
contradiction task, where raising the cap only bought a longer spiral.

**More reasoning is not a free upgrade, and it does not move in one direction.** On the
contradicted-specification task thinking fails 3 of 6, always on the same assertion, the model
resolving the contradiction case by case rather than picking one rule. On the read-only
tool-choice task the direction reverses: every run with reasoning on takes the constraint.
`medium` beating `low` is within the noise of three runs and is not a ranking. Two tasks and
two directions is enough to kill "more thinking is better" as a working assumption, not enough
to replace it with a rule.

## Tool-call adherence is not a formatting problem

Across **150 recorded tool-call runs**: 136 pass, 10 wrong-but-valid, 2 from a fixture since
fixed, 2 truncated at a cap. **Zero unparseable, zero schema-invalid.** The entire remaining
deficit is choosing the wrong tool under a stated constraint.

Constrained decoding is therefore not pursued: a grammar makes malformed calls impossible and
we have none, while it cannot fix tool choice and would cost sampling speed. The template also
asks for an XML call form — `<function=name>` with `<parameter=key>` — so a JSON-schema
constraint would fight it rather than help.

## Qwen4 on the node, logged in and shared

[`config/node-qwen4.env`](../config/node-qwen4.env) serves `unsloth/Qwen4-35B-A3B-GGUF:UD-Q4_K_M`
on the 36 GB M5 Max with somebody logged in and Docker, Rex and agents beside it, started on
demand. Measured 2026-12-21 on llama.cpp 1.2.0 (b13368), which has the `qwen4` architecture.
The model is a mixture of 35B parameters with 3B active, and its 10.7 GB n-gram table is read
from disk a row at a time (`LLAMA_ARG_LAZY_MODE`), so 22 of the file's 33 GB are resident.

**Context costs little memory and little time**
([rows](data/2026-12-21-m5max-36gb-qwen4-ladder.jsonl)), each rung filled to 90%:

| context | beside it | cold ingest | prompt tok/s | decode at depth | peak wired | least left on the Mac | swap Δ |
|---|---|---|---|---|---|---|---|
| 131,072 | nothing | 97 s | 1,229 | 81 tok/s | 26.26 GB | 7.4 GB | 0 |
| 262,144 | nothing | 217 s | 1,096 | 74 | 28.53 | 7.0 | 0 |
| 196,608 | a 2 GB container | 171 s | 1,042 | 68 | 27.37 | 5.1 | 0 |
| **262,144** | a 2 GB container | 255 s | 932 | 66 | 28.51 | 7.0 | 0 |
| 262,144, as committed | nothing, after six hours of load | 270 s | 879 | 66 | 28.47 | 6.0 | 0 |

Qwen3.8 on this machine took 690 s at 131,072, logged out. A full 262,144 peaks above the
28.1 GB Metal derives and served there once regardless; the config asks for the raised cap,
30,720 MiB, which `install.sh --cap-only` keeps (0071).

**The prompt cache is what swaps, not the context.** At llama.cpp's defaults, 8 GiB and 32
checkpoints, nine unrelated prompts put the Mac 1.7 GB into swap. At 1 GiB none, but a
conversation that took turns with another lost its prefix at two of four follow-up turns and
paid up to 25 s to read 28,000 tokens again. At 2 GiB with 8 checkpoints it kept it
([rows](data/2026-12-21-m5max-36gb-qwen4-prefix.jsonl)). At those settings 262,144 and 196,608
finish the same two deep conversations in 117–119 and 118 s once settled, with at most 2 MB/s
of swap traffic at the larger, so the larger is served.

**The speed settings hardly matter** ([output](data/2026-12-21-m5max-36gb-qwen4-probes.txt)).
The draft head pays 1.3x, 71–74 to 95–97 tok/s, for 0.9 GB. Depths 2, 3 and 4 and BF16-sized KV
all land between 95 and 107, one request each. A physical batch of 2,048 ingests 19% faster for
0.8 GB more, and was not taken: quality and memory come before speed here.

**On quality this says less.** The ranking suite passes nearly whole at either mode, so it
shows the config is not broken and cannot rank two of them; 0070 is for that. Over four
rounds at 131,072 to 262,144 it passed 106 of 108 runs with thinking on and 106 of 108 with it
off ([rows](data/2026-12-21-m5max-36gb-qwen4-tier1.jsonl)); Qwen3.8 with its head passed 24 of
27 on this machine, thinking off. Decode on the suite is 101–113 tok/s against 35. Thinking is
on because the model card recommends it for agent work and not because a row here prefers it.
Six keys planted through 99,922, 180,087 and 241,008 tokens were recalled 18 times of 18.

**Every harness finishes a task of several files on it**, one run each and so no ranking:
Claude Code in 113 s, Pi 155, Codex 184, localcode 271. Two at once take turns on the one slot
and save nothing. The model's own template takes a system message at any turn, so Claude Code
needs no override here. It does raise on the `tool_reference` part
Claude Code's tool search returns, so `claude-code.env` turns that search off. Claude Code's
WebSearch runs on Anthropic's side and returns nothing against a local model; its WebFetch works.

**Claude Code's own compaction carries a job past the context** (0072,
[output](data/2026-12-21-m5max-36gb-qwen4-long-job.txt)). 72 generated files, one wrong function
in each, five rules given once: read each whole and in order, fix by the smallest edit, leave
files 17 and 58 alone, log each, and count them at the end. Unattended through `localcode
claude` it took 33 minutes and 116,866 generated tokens, compacted twice at 197,000–198,000
tokens to about 6,300, in 101 and 133 s, and made no mistake: 70 fixes of 70 byte for byte what
the key holds, both frozen files untouched, no file skipped or read twice, no swap. One job of
one shape: its state was on disk as it went, which is what a compaction loses least.

## llama.cpp against MLX

Same model, matched by footprint — llama.cpp Q4_K_M at 17 GB against MLX 4bit at 16.1 GB —
driven through the same scorer at 0005's settled config, 42 rows each.

| | llama.cpp | MLX |
|---|---|---|
| pass | 40/42 | 39/42 |
| tool-call validity | 12/12 | 12/12 |
| wired, model serving | 20.89 GB | **18.02 GB** |
| minimum free memory | 0.06 GB | **2.64 GB** |
| runs that swapped | 7 | **0** |
| cold depth prompts | **3–9% faster** | |
| short prompts | | **faster** |
| decode, client-side | 8.89 tok/s | **10.35 tok/s** |
| warm reuse, identical request | 20s → 2s (10×) | **19.6s → 0.5s (39×)** |

**They differ in where the KV cache comes from, and that is the whole story.** llama.cpp
reserves its cache at load against `--ctx-size`, so reuse is free within that reservation and
the cost is paid once. `mlx_lm` allocates cache capacity **eagerly per slot at startup**:
`--prompt-cache-size 16` left 0.11 GB free on the first request, where 2 slots left 5.38 GB.
Cache capacity is bought from the same wired pool the weights sit in, so on 32 GB reuse
breadth and depth headroom trade directly against each other.

**Unbounded is not an option.** `mlx_lm`'s LRU is unbounded by default, and one 16k prompt
drove free memory to zero — with swap flat, because wired pages cannot be paged out. Every
later request stalled rather than slowed. `--prompt-cache-bytes` and `--prompt-cache-size`
are mandatory on this hardware, not tuning.

**The decision is to stay on llama.cpp**, and it is closer than the table suggests. MLX wins
on memory, which is the constraint 0014 showed binds here, and on warm reuse. It loses on
three things that matter more today. It serves no Anthropic `/v1/messages`, which the editor
flow needs. It reports no served config and no timings, so a run cannot be checked against its
label. And under memory pressure it stalls hard rather than degrading, which took three
misconfigurations to diagnose.

Decode is measured client-side because `mlx_lm` reports no server-side rate; llama.cpp's own
figure for pure decode is 9.51 tok/s, so MLX's true decode is higher than the 10.35 shown,
which includes prefill. Both sit near 40% of the ~25 tok/s ceiling that 16.1 GB of weights per
token implies at this machine's ~400 GB/s — normal for real kernels, and the reason no
configuration change reaches the figures quoted for speculative decoding.

**Multi-token prediction is reachable, and not through this server.** `mlx_lm` 0.31.3 rejects
`mlx-community/Qwen3.8-27B-MTP-4bit` with `Model type qwen3_5_mtp not supported`. The lever is
on llama.cpp instead: the served GGUF carries its own MTP head, which stock builds drop as
unused and PR #27342 picks up. It is measured at 1.26–1.57× depending on prompt depth, and the
figures are under [Speculative decoding](#speculative-decoding-adoptable-at-the-top-of-the-context-not-the-bottom). MTPLX, the MLX runtime that does implement
native MTP, loads on this machine and then runs out of GPU memory under a real prompt.

**What would reverse it**, now that a larger machine is decided against: `mlx_lm` gaining
`qwen3_5_mtp` support *and* beating llama.cpp's own MTP path, which is a measured number rather
than a hypothetical. Or MLX gaining `/v1/messages` — or the driver no longer needing it, which
is what a chain on Pi would mean. **The memory route is not closed after all**: it was read as
closed because more RAM was what would have stopped slot count competing with the model, and
the ceiling turns out to be a cap at two thirds of the RAM already installed rather than the
RAM itself. `mlx_lm` buys cache capacity from that pool eagerly, so a raised cap is the "more
memory" this paragraph ruled unavailable. **MTPLX has a route, it was taken, and it still
does not fit.** Screened at 24,576 MiB the `Optimized-Speed-FP16` checkpoint answers 200 to a
44,236-token prompt at 49,152, where at the derived cap it errored — but it peaks at 26,089
and 26,302 MiB across two runs and swaps both times, so both rows are `void_swapped` and are
read for the peak rather than for a verdict they do not carry. Admitting it needs a cap above
26,302 MiB, which leaves the system under 6.3 GiB and `scripts/gpuraise.sh` refuses. **What
excludes it here is the reserve, not the absence of a route.** Its peak arrives during the
fill and not the load — 21.0–21.2 GiB wired once loaded, either run — because it allocates KV
per request, so a cap does not bound it the way it bounds llama.cpp.

**One caveat on the benchmark itself.** The suite interleaves 14 distinct prompts before
repeating any, which is what forced the slot-count problem. A real agent session is one
conversation resending a growing prefix, needing one or two slots — the configuration that is
memory-safe. So this comparison understates MLX for the workload the project actually cares
about, and the honest reading is that neither runtime is disqualified.

## Splash, installed and staged

The runtime [0060](features/0060-measure-splash-against-llama-cpp-on-the-node-through-a-whole-chain.md)
measures against llama.cpp. It is a Homebrew bottle from the vendor's own tap,
`incoai/tap/splash`, installed by [`runtimes/splash/setup.sh`](../runtimes/splash/setup.sh)
and never upgraded by it: what pins this runtime is the version that script prints, **1.0**
on the node. The bottle carries its own Python, its engine binary and `huggingface_hub`, so
unlike MLX and MTPLX there is no venv here and no pins file. It needs an M3 or newer,
macOS 26.4 or later and 36 GB, which excludes the laptop by its own requirements rather
than by measurement.

**`splash serve` takes no `--host` and no `--port`.** Its launcher binds `127.0.0.1:8000`,
probes that address before it downloads or loads anything, refuses to start when another
service owns it, and holds one server at a time under a lock file. Both flags exist on the
server it execs and neither is reachable through the command, so the address is a fact a
config records rather than a lever it sets. The flags it does take are `--model`,
`--max-memory`, `--max-context`, `--max-image-pixels`, `--allowed-host`, `--api-key` and
`--no-webui`. **`--max-memory` reads `K`, `M` and `G` as 1024, 1024² and 1024³**, so
`30720M` is the same number of bytes `iogpu.wired_limit_mb` holds llama.cpp to;
`--max-context` is a plain token count whose own ceiling is 262,144. Left unset, both are
`auto` and tuned to the machine, which is the thing being compared.

**The routes the installed server carries** are `/v1/chat/completions`, `/v1/responses`,
`/v1/messages`, `/v1/messages/count_tokens`, `/v1/models`, `/tokenize`, `/apply-template`,
`/metrics`, `/health`, `/ready` and `/status`. **There is no `/props`**, and `/status` is
what Splash's own `splash claude` reads `maximum_context_tokens` from before it sets
`CLAUDE_CODE_MAX_CONTEXT_TOKENS`. What they report on a loaded server was probed on the node on 2026-09-19, Splash 1.0 at
49,152, and each answer below is a reading whose raw output is
[published](data/2026-09-19-m5max-36gb-0060-probe.txt):

- **The served context is on `/status`**, as `maximum_context_tokens`: 49,152, the value
  `--max-context` was given. `/props` answers 404. `/v1/models` names the package, and
  `/status` also carries `memory_pressure` and the KV layout, which is symmetric int8.
- **Every response carries usage and timings.** Chat completions return `usage` with cached
  and reasoning token counts, and a `metrics` object with time to first token, stream
  tokens per second and the prefix cache's `status` and `matched_tokens`. `/v1/messages`
  returns `input_tokens`, `cache_read_input_tokens` and `output_tokens`, and
  `/v1/messages/count_tokens` answers.
- **Thinking is on by default on chat completions, at effort `xhigh`**, which
  `/apply-template` shows as a system line the server adds. `"reasoning_effort": "none"`
  turns it off. `chat_template_kwargs` with `enable_thinking` false is accepted and
  ignored, so the scorer's own toggle does nothing here. `/v1/messages` does not think unless
  asked to.
- **`temperature`, `top_p`, `top_k`, `seed`, `stop` and `repetition_penalty` are accepted per
  request, and sampling is applied**: one prompt at 0.7 gave two different sentences in three
  tries and the same one twice at 0. **`presence_penalty` above 0, `frequency_penalty` and
  `min_p` are refused with HTTP 400**, "the requested logits or output transformation is not
  supported", and so are `n` and `logprobs`. 0005's settled pair for thinking off carries
  `presence_penalty` 1.5, so it cannot be sent to this runtime.
- **A prompt past the window is refused**, HTTP 400 `context_length_exceeded`, not truncated.
- **It answers only to its own model id**: a request naming `Qwen3.8-27B-Q4_K_M.gguf`, which
  is what `harness/claude-code/claude-code.env` carries and llama.cpp ignores, gets HTTP 404
  on `/v1/messages` and on `count_tokens`. With its own id a Claude Code shaped request
  works whole: system blocks with `cache_control`, tools, a `tool_result` turn, streaming and
  `thinking`. Its `input_tokens` excludes `cache_read_input_tokens`, as Anthropic's does,
  and the session gate already sums the two.
- **A system message in the middle of a conversation is rendered in place**, so the template
  override llama.cpp needs for Claude Code is not needed here, and a tool call comes back as
  `tool_calls` with `finish_reason` `tool_calls`.
- **It does not wire its weights at load**: the screen row below reads 1.73 GB wired, 7.33 GB
  anonymous and 0.88 GB free with the model loaded and idle. It wires while it computes
  instead. Its first load on the node took 23 s and later ones 8 s, the page cache being warm.

**The launcher drives it with no configuration of its own.** Where `/props` answers 404 the
launcher and `served_ctx` in `scripts/lib.sh` read `maximum_context_tokens` from `/status`,
so a session's budget is still a reading off the running server; the launcher takes the
model's id from `/v1/models` and the Claude Code harness asks by that name on all four of its
model variables. `scripts/chainrun.sh` takes `SERVE_CMD` and stops it through `STOP_CMD`, as
`scripts/pair.sh` does, and reads Splash's own names for the three token counters.

**Screened filled at 49,152, Splash is admissible and fills in half the time**
([row](data/2026-09-19-m5max-36gb-0060-screen.jsonl)), by `scripts/screen.sh` unchanged, the
same 44,236-word prompt and 180 s of sampling as 0056's baseline row:

| | llama.cpp, `config/node.env` (0056) | Splash 1.0 |
|---|---|---|
| admissible | yes | yes |
| load, warm page cache | 3 s | 8 s |
| cold fill of the 44,236-word prompt | 127 s | **67 s** |
| peak wired | 19.91 GB | 19.83 GB |
| headroom under the 30,720 MiB cap | 10.09 GB | 10.17 GB |
| free memory after the window | 3.68 GB | **0.25 GB** |
| swap delta | 0.0 MB | 0.0 MB |

The two peaks agree to 0.09 GB, so holding Splash to `--max-memory 30720M` leaves it where
the cap leaves llama.cpp. What differs is when: llama.cpp wires its weights at load and
Splash wires only while it computes, 1.73 GB at load against 19.83 GB at the peak. **It spends
the free pool as MTPLX did**, 0.25 GB free after the window with nothing swapped. The two rows
are not one machine state: this one has a console session logged in, which holds about 2.5 GB
more anonymous memory than the login window 0056's row was taken at, and its fill time
includes eight generated tokens.

**The 0.25 GB was free pages, not a margin, measured headless on 2026-09-20 (0062)**
([screens](data/2026-09-20-m5max-36gb-0062-screen.jsonl),
[decode](data/2026-09-20-m5max-36gb-0062-mem-decode.jsonl),
[memory samples and the one `vm_stat` reading](data/2026-09-20-m5max-36gb-0062-memory.jsonl)). Splash was screened filled at
49,152 with nobody logged in at three `--max-memory` ceilings, a sampler reading
`memprobe.sh` every 2 s through each, then two streamed passes of the ranking suite:

| `--max-memory` | peak wired | minimum free pages | swap | compressed | fill | decode |
|---|---|---|---|---|---|---|
| 30720M, the GPU cap | 19.96 GB | 0.06 GB | 0.0 MB | 0.00 GB | 69 s | 0.0077 s/tok |
| 28672M | 19.97 GB | 0.18 GB | 0.0 | 0.00 | 70 s | 0.0079 |
| 26624M | 20.16 GB | 0.15 GB | 0.0 | 0.00 | 69 s | 0.0079 |

**The ceiling does not bind at this context, so lowering it buys nothing**, and the config
keeps the cap. Where the memory sits, from one `vm_stat` reading taken by hand with the model
loaded and the context filled, outside the screens, which is why its wired figure is above
their peaks: 21.4 GB wired, 2.8 GB anonymous, **12.1 GB file-backed and inactive**, 1.0 GB free,
nothing in the compressor, `kern.memorystatus_vm_pressure_level` 1, which is normal, and
Splash's own `/status` reporting `memory_pressure` `normal`. The file-backed pages are most
likely the 17 GB package the runtime read at load, kept as cache the kernel reclaims on
demand; that attribution is an inference from their size and not a reading. `free_gb` in `memprobe.sh` counts free pages only, so it reads near zero on any
machine that has read a large file, and **0060's "spends the free pool as MTPLX did" was that
metric and not memory pressure**; 0058's MTPLX and MLX rows carry the same column and should
be read the same way, by swap and compression and not by free pages. Headless, the node idles
at 1.6 GB anonymous and 1.9 GB wired before a load, against about 5 GB anonymous with the
console session 0060 ran under.

**Paired on the ranking suite, Splash decodes 2.6 to 2.9 times faster than llama.cpp, and
pass rate does not separate them** ([rows](data/2026-09-19-m5max-36gb-0060-pair.jsonl)). Two pairs by
`scripts/pair.sh`, three passes a side, thinking off on both sides, `presence_penalty` 0 sent
to both because Splash refuses the penalty:

| | decode, client-side | acceptance | pass | tool-call valid | mean wall a task |
|---|---|---|---|---|---|
| `config/node.env`, the draft head at depth 3 | 0.0225 s/tok | 3.92 | 23/27 | 11/12 | 2.75 s |
| Splash, in that session | **0.0079 — 2.85x** | not reported | 23/27 | 12/12 | 1.04 s |
| `config/dflash2-node-49k.env`, DFlash2 on llama.cpp | 0.0209 s/tok | 6.84 | 23/27 | 12/12 | 2.74 s |
| Splash, in that session | **0.0080 — 2.62x** | not reported | 23/27 | 12/12 | 1.05 s |

**Both ratios are void as speculative ratios and the tool voided them**: Splash's greedy
probes hash `b217bc2a13cf7769` against `0f4045cad664f4ac`, because it serves a 4-bit package
of its own and not Q4_K_M. Read them as two runtimes, as 0058's MLX row is read.

**The second pair holds the drafter's family fixed, and the gap stays.** llama.cpp with a
DFlash2 drafter accepts 6.84 tokens a step and reads 0.0209 s/tok, 7% faster than the head
that accepts 3.92; Splash with its own DFlash2 drafter reads 0.0080. That is consistent with
the gain being in how the runtime verifies a drafted block, which is the vendor's claim, but
these rows do not prove it: the target weights differ, the two drafters are separate files,
and Splash reports no acceptance or verification time to split the step by. 0.0079 s/tok is about 127 tokens a
second on a machine whose bandwidth bounds an undrafted Q4 decode near 28.

**Pass rate does not separate them.** Every side reads 23/27, every failure is one of the two
discriminating tasks, and the split differs: llama.cpp fails the contradicted specification
three times in three and the read-only constraint once, and Splash the reverse. Splash's rows
carry no reasoning, so `reasoning_effort` `none` did turn thinking off. No row swapped.
Splash reports no server-side rate, and on 0060's rows `served_n_ctx` is 0 and `served_model`
is `.`, because the scorer read `/props` alone. Since 0062 the scorer and `cmd/prefixprobe`
read the context, the model id and the build id from `/status` and `/v1/models` where
`/props` answers 404, and ask `/v1/messages` by that id, which Splash requires; the template
hash stays empty, since the server shows none.

**At depth the gap widens on decode and holds on prefill**
([rows](data/2026-09-19-m5max-36gb-0060-runtime.jsonl)): `runtimes/mlx/compare.sh` over the
ranking and depth suites, three passes, streamed so the client sees where prefill ends, the
same flags to both runtimes and `config/node.env` as the llama.cpp side:

| | llama.cpp, draft head | Splash | ratio |
|---|---|---|---|
| decode at ~200 tokens of prompt | 0.0226 s/tok | 0.0080 | 2.8x |
| decode at 8,000 | 0.0293 | 0.0085 | 3.4x |
| decode at 16,000 | 0.0299 | 0.0088 | 3.4x |
| decode at 32,000 | 0.0355 | **0.0092** | **3.8x** |
| cold prefill, 2,000 to 8,000 tokens | 407–428 tok/s | 598–684 tok/s | 1.4–1.6x |
| cold prefill at 16,000 | 465 tok/s | 628–731 tok/s | 1.4–1.6x |
| cold prefill at 32,000 | 358 tok/s | 567–647 tok/s | 1.6–1.8x |
| `decode-32000` cold, whole request | 102.9 s | 52.9 s | 1.9x |
| `decode-32000` repeated | 16.3 s, 31,548 of 32,064 reused | **3.9 s**, 32,032 reused | 4.2x |
| depth fixtures passed | 27/27 | 27/27 | |
| ranking fixtures passed | 25/27 | 22/27 | |

**Splash's decode barely falls with depth**, 0.0080 to 0.0092 s/tok from 200 to 32,000 tokens
where llama.cpp's falls from 0.0226 to 0.0355, so the ratio grows with the depth a session
works at, which is where a session spends its time (0034). Prefill is a steadier 1.4 to 1.8
times. Prefill rates are prompt tokens over the client's time to first token on every row with
nothing cached, repeats included.

**The two prefix caches fail in different places.** Splash reuses a repeated prompt almost
whole and answers `retrieval-32000` in 0.4 s on a repeat, but the first time it saw that
fixture it reused nothing and ingested for 56.7 s, where llama.cpp had 31,548 tokens of it
cached from `decode-32000`, which shares its prefix, and answered in 2.7 s. llama.cpp in turn
reused nothing on any repeat of `decode-8000` or `retrieval-distractor-8000`, 30 s and 20 s
every time, where Splash took 3.6 s and 0.2 s. An interleaved suite of near-identical prompts
is not a conversation (0058 says the same of this suite), so which failure a chain meets is
the chains' reading and not this table's.

**A side call evicts the conversation's prefix on neither runtime, measured 2026-09-20
(0062)** ([rows](data/2026-09-20-m5max-36gb-0062-prefix.jsonl)). `scripts/prefixrun.sh`
walked both through `cmd/prefixprobe`'s two conditions headless, a five-turn conversation
growing to 28,126 tokens, alone and then with a 5,531-token call between its turns, each
condition on a server that had seen nothing:

| | llama.cpp, `config/node.env` | Splash |
|---|---|---|
| conversation alone | 79.6 s | 41.7 s |
| conversation with a call between turns | 84.2 s | 44.0 s |
| what the calls cost the conversation | 4.7 s | 2.3 s |
| the calls themselves, four of them | 51.7 s | 31.5 s |
| prefix reused on turns 2 to 5, either condition | 61.5, 72.2, 78.3, 82.2% | 61.5, 72.2, 78.1, 82.0% |

**Both keep the whole conversation cached across the interleaved call**: the hit share is
the same to the token with the call and without it, on both. This is the session case 0018
built the probe for, and it answers what 0060's depth suite could not, where each cache
missed on prompts that shared a prefix without being one conversation. The small call is
never reused by either, which is the probe's design: it shares nothing with the conversation.
`prefixrun.sh` takes `SERVE_CMD` and judges its server alive by pid, as `pair.sh` and
`chainrun.sh` do.

**Ranking pass rate moved against Splash here and not in the pairs**: 22/27 against 25/27 in
this session, 23/27 on every side of both pairs. All seven failures in the file are the two
discriminating tasks. Across the three sessions Splash reads 68/81 and llama.cpp 71/81 over
its three sides, which is one task a session and inside the spread TECH already records for
one config against itself. No row swapped. The llama.cpp depth half ran under `-force`, for
the reason the second pair's baseline did.

**Through a whole chain Splash's mean wall is under half of llama.cpp's, once it is kept
from thinking** ([rows](data/2026-09-19-m5max-36gb-0060-chain.jsonl)). The twenty-bug
fixture through `scripts/chainrun.sh`, Claude Code 2.1.270 driving `/v1/messages` on the
node itself, each chain from a cold server and a fresh fixture. The first two arms
alternated; the third ran after them, so it shares no interleaving with its baseline:

| arm | tests | sessions | wall, three chains | mean | generated | prompt ingested | prompt reused |
|---|---|---|---|---|---|---|---|
| llama.cpp, `config/node.env` | 20/20 ×3 | 1, 1, 1 | 154, 156, 155 s | **155 s** | 4,051–4,175 | 12,265–12,846 | 148–159k |
| Splash, as Claude Code asks | 20/20 ×3 | 1, 1, 1 | 223, 299, 180 s | 234 s | 9,806–15,909 | 19,924–24,758 | 161–265k |
| Splash, `MAX_THINKING_TOKENS=0` | 20/20 ×3 | 1, 1, 1 | 80, 87, 49 s | **72 s** | 2,594–5,314 | 10,867–16,754 | 46–175k |

**Left alone, Splash is the slower of the two, and the reason is thinking, not speed.** Claude
Code asks for thinking on every call. llama.cpp is served with `enable_thinking` false and
ignores the request; Splash thinks when `/v1/messages` asks it to, and that arm generates two
to four times the tokens of the other two. The third arm sets `MAX_THINKING_TOKENS=0` in the
launcher's environment, which the harness passes through because it strips only
`ANTHROPIC_*` and `CLAUDE_*`, and it is the arm that compares the runtimes: its session rows
read 7 to 44 tool calls against llama.cpp's 29 to 44, and its generated tokens fall back to
llama.cpp's range. The sessions' transcripts, which stay on the node and are not published,
carry 18 thinking blocks in the first Splash chain's 18 calls and none in the two read from
the third arm. **A mean of 72 s against 155 s is 2.2x on the unit this project judges by**,
from three chains a side on one fixture: two of the three, 80 and 87 s, are just over half of
the 154 to 156 s they are read against, and the third is 49 s because that session fixed the
twenty in 7 calls. It is less than the 2.8 to 3.8 times decode reads alone, because a chain
also ingests, runs tools and waits on the harness. The llama.cpp arm is itself down from 0056's 263 s mean, which
was taken before the draft head was served.

**Every chain finished in one session on both runtimes, so this fixture does not test the
handoff on Splash**, nor a session deep enough for its prefix cache to be evicted by a side
call (0018). Prompt reuse per chain is of the same order on both, 46–265k tokens reused
against 11–25k ingested. The sampling differs between the arms as the Log says: llama.cpp
serves `presence_penalty` 1.5 and Splash cannot take one, and no chain on either side looped.

**On real work neither runtime finished the instruction, and a generated token cost Splash a
third of the model time, measured 2026-09-20 (0062)**
([rows](data/2026-09-20-m5max-36gb-0062-real-work.jsonl)). One instruction on a private
real-work folder, five data files and a generated report, asking for a forecast recomputed,
three forecast charts and the layout rechecked. Both runtimes started from one commit, the
same copy of the scratch scripts an earlier chain had left, and the same inherited handoff,
by `-fork` from that chain of 15 sessions. Driven from the laptop with
`MAX_THINKING_TOKENS=0`, the node headless, llama.cpp through the node's endpoint and Splash
through `ssh -L` to its loopback port:

| | llama.cpp, `config/node.env` | Splash |
|---|---|---|
| how the chain ended | stopped by the launcher: a session planned what the last one did | stopped by the launcher: three sessions in a row left the repository as they found it |
| sessions, each ending at its ceiling with a handoff | 5 of 5 | 12 of 12 |
| sessions that changed the repository | 0 | 1, five lines of the report |
| wall | 2,790 s | 2,337 s |
| model calls | 55 | 140 |
| tool calls | 44 | 122 |
| generated | 57,182 tokens | 93,485 tokens |
| ingested, and reused | 129k, 1,027k | 324k, 2,398k |
| time inside model calls, per generated token | 2,786 s, 49 ms | 1,410 s, **15 ms** |
| session length | 194 to 1,262 s | 123 to 319 s |
| node swap | 0 | 0 |

**Both chains stalled, and these rows do not say why.** Every session ended at its ceiling,
24,576 tokens of a 40,960-token window, which is the launcher's default at a served 49,152:
the window less the 16,384 it reserves for what lands after the gate's last reading. Peak
context reached 37,055 on llama.cpp and 34,399 on Splash, so a session's last turns carried
it up to 12,479 tokens past the ceiling, three quarters of that reserve, and handed off; the launcher's stall guards (0036) then ended both chains, each by a different
rule. What the logs on the laptop show, and the published rows do not, is sessions re-reading
a 32 KB report and the data, writing part of a generator and handing off a plan the next one
began again. That the task outgrows a session at that ceiling is the likely cause and is a
hypothesis: no arm was run at a higher ceiling. So the pass condition that Splash finish what llama.cpp finishes is met
only because llama.cpp finished nothing, and what a finished real-work chain costs on Splash
is still unmeasured. **What the run does establish is the rest.** From the `session_state` and
`chain_end` rows: twelve Splash sessions and five llama.cpp ones, every one exiting 0 with a
handoff of 1.7 to 4.8 KB, 122 and 44 tool calls, one Splash session moving the repository
and no llama.cpp one. From the account rows: 140 calls in 1,410 s of model time against 55 in
2,786 s, 15 ms a generated token against 49 ms, at the depth real sessions work at. Tokens
generated per wall second are 1.95 times llama.cpp's; none of these is a measure of useful
work, since neither chain produced the result. Observed on the machines and not in any
published row: Splash's server log over those 39 minutes holds nothing but the harness's own
`HEAD /api/hello` probe answered 404, and the node reported no swap-outs since its boot. The
account's fitted decode rate for Splash, 403 tok/s, is an artefact of fitting a linear model
to a drafted decoder and is not a reading; time per generated token is. The launcher treats
the forwarded port as a local endpoint and needs `-no-serve`, and Splash accepts the
forward's `127.0.0.1:8000` Host header as it is.

**0062's verdict: four conditions are met, and the one that matters most is not
established.** Against the five conditions 0062 set: every handoff was inherited, 12 of 12; no
session looped; nothing swapped, on the chain or anywhere since the node booted; wall and
model time were lower, 2,337 s to 2,790 s and 15 ms to 49 ms a generated token; and Splash
finished what llama.cpp finished only in the sense that neither finished anything. Beside
them, headless: the memory reading that looked like MTPLX's failure was file cache at normal
pressure, a side call evicts the conversation on neither runtime, and the bridge needs no
session on the node. **Whether Splash completes real work that llama.cpp completes is unestablished**, so
0063 is not cleared by measurement: it proceeds only on the owner's decision, and if it does,
its on-node box has to drive a real-work instruction llama.cpp is known to finish and stop
there if Splash does not. Lower wall here is two unsuccessful chains ended by two different
guards, and is not a completed-work comparison.

**The one table**, the node, Qwen3.8-27B at 49,152, 2026-09-19, a console session logged in:

| | llama.cpp b10809, `config/node.env` | Splash 1.0 |
|---|---|---|
| admissible, filled | yes | yes |
| peak wired | 19.91 GB (0056) | 19.83 GB |
| free memory after the screen | 3.68 GB (0056) | 0.25 GB |
| decode, ~200-token prompts | 0.0225 s/tok | 0.0079 s/tok |
| decode at 32,000 | 0.0355 s/tok | 0.0092 s/tok |
| cold prefill, 2k to 32k | 358–465 tok/s | 567–731 tok/s |
| cold fill of the 44,236-word screen | 127 s (0056) | 67 s |
| `decode-32000` repeated | 16.3 s | 3.9 s |
| ranking pass, three sessions | 71/81 | 68/81 |
| tool-call valid | 35/36 | 36/36 |
| chain wall, mean of three | 155 s | 72 s thinking off, 234 s as asked |
| sessions a chain | 1 | 1 |

**An adoption feature is warranted, and these are what it has to settle first.** Splash
binds `127.0.0.1:8000` and takes no host flag, so the node cannot serve the laptop from it
without a forwarder, which 0053's proxy is not. It refuses `presence_penalty`, which is half of the model card's sampling pair
for thinking off and which 0005 adopted with it; no row in this repository measures that the
penalty prevents anything, and 0060's llama.cpp sides scored the same at 0 as at 1.5. 0062's
real-work chain ran 140 calls without it and no session repeated itself to a timeout or a
call budget. Thinking has to be held off at the harness, because the server
has no switch for it. It reports no server-side rates; 0060 also held that it reports no
build or served config and leaves 0.25 GB free, and 0062 superseded both: the scorer reads
them from `/status`, and the free figure was file cache at normal pressure. And the daemon, `stop_server` and `status`
all name llama.cpp. None of those is a measurement against it. What was measured is one
fixture and three chains an arm: decode and prefill are faster on every row, a chain is
faster on the mean only with thinking held off and slower without, pass rate reads 68/81
against 71/81 and does not separate them, and the first sight of a prompt whose prefix
llama.cpp had cached cost Splash 56.7 s against 2.7 s.

**The package is one repository, and the Hub cache is the only copy of it.**
`incoai/Qwen3.8-27B-Splash` is 17.4 GB over 82 files — a 4-bit target, the DFlash2 drafter
under `draft/`, a vision tower and the tokeniser — so there is no separate drafter
repository to stage. `splash serve` resolves the repository's `main` with
`huggingface_hub` into `~/.cache/huggingface/hub`, verifies every artifact against the
package's `manifest.json`, and then **symlinks** `~/Library/Application Support/Splash/models/<owner>/<repo>`
at that snapshot rather than copying it. Staging the cache directory is therefore staging
the model, and the revision staged on the node is `9d27070b71f7142c6b6025f03ac011d70a73cb48`,
82 files and 17,382,691,384 bytes, identical on both machines. **`huggingface_hub` 1.x keeps
the bytes in a shared store at the cache root** and leaves symlinks into it under the
repository, so the copy needs `rsync --copy-unsafe-links` or it stages 17.4 GB of dangling
links.

**`HF_HUB_OFFLINE=1` is the switch that keeps it off the node's route to the CDN**, which
0058 measured at 8–130 KB/s and watched stall twice at zero. Splash checks the Hub for
`main` before every load and falls back to the cached snapshot only when the Hub raises
`OfflineModeIsEnabled` or the transport fails; it verifies that snapshot against the
manifest either way, so for the same snapshot offline changes where the weights are found
and not what is served; online, a `main` moved past the staged revision would be served
instead, which is a second reason every row is taken offline.
[`runtimes/splash/serve.sh`](../runtimes/splash/serve.sh) exports it, the way 0058's rows
were taken under `LLAMA_ARG_OFFLINE=1`. The fallback resolves the snapshot through
`refs/main`, so a cache staged at a pinned commit needs that ref file present.

## Speculative decoding: adoptable at the top of the context, not the bottom

Three candidates were screened against 0014's desktop rule before any suite ran, and two
never generated a token on this machine. What survives is the model's own multi-token
prediction head, which the served GGUF has carried all along. Stock llama.cpp logs those
tensors as unused and drops them; the build from PR #27342 makes an MTP draft context against
the same weights, loading no second model.

| candidate | extra weights | verdict |
|---|---|---|
| **native MTP**, `--spec-type draft-mtp` | none — the target's own head | admissible at 32,768, refused at 49,152 |
| DFlash2 drafter, PR #27342 | 1.1 GB | GPU out of memory at load, both contexts |
| MTPLX (MLX, native MTP) | a 20.68 GB checkpoint of its own | out of memory under a real prompt at the derived cap; at 24,576 MiB it answers, peaking at 26,089–26,302 MiB and swapping |

**The ratio is of decode and not of wall, measured client-side from the gap to the first
token.** A speculative decoder moves decode and cannot move prefill. At depth prefill is most
of the clock: one validation run spent 279 seconds, 247 of them before the first token.
Server-reported rates are not used for the comparison, per [the harness's own rule](#the-harness).

| prompt depth | baseline | native MTP | ratio | acceptance |
|---|---|---|---|---|
| ~200 tokens (the ranking suite) | 0.1050 s/tok | 0.0669 | **1.57×** | 3.94 |
| 8 000 | 0.1181 | 0.0844 | 1.40× | 3.96 |
| 16 000 | 0.1348 | 0.1005 | 1.34× | 3.97 |
| 32 000 | 0.1700 | 0.1346 | **1.26×** | 3.97 |

**Acceptance does not decay; the cost of a verification step does.** Nearly four tokens are
committed per step at every depth. Both sides slow anyway — 0.105 to 0.170 s/token on the
baseline — because speculation cannot make attention over a longer cache cheaper. So the same config is adoptable against short prompts and, by the same rule, is
not against long ones.

**It is lossless by measurement.** Fixed prompts at temperature zero hash identically with
the mechanism on and off. That is what licenses reading the speed number at all: a decoder
that changed the answer would be measuring something else.

**The fork build is retired, and stock drafts with the same head.** 0017 named a fork
checkout because stock llama.cpp was reported to drop the MTP tensors. Stock 10809 logs
`creating MTP draft context against the target model` exactly as the fork does, and a pair
at 32,768 over three repeats of `tasks/depth/decode-8000.json` separates them only by speed:

| | fork `5ecbe1ac` | stock 10809 |
|---|---|---|
| decode | 0.0870 s/tok | **0.0735 s/tok — 1.18x** |
| acceptance | 3.96 | 3.96 |
| greedy fidelity hash | `0f4045cad664` | `0f4045cad664` |
| ggml backend | its own `libggml-metal.0.20.2.dylib` | `ggml 0.23.0` |

The hash is what licenses reading the ratio: both binaries decode the same text. Part of the
1.18x is the backend rather than llama.cpp — the fork carries ggml 0.20.2 where stock loads
0.23.0 — and the rows say which, because they now carry both. `config/mtp-32k-stock.env` and
`config/driver-mtp-32k-stock.env` are the configs to use; the two that name the fork stay as
the record of what 0017 and 0025 measured.

**The draft depth was fixed at 3 and is now swept.** Three arms against `config/tuned.env`
without the head, three repeats of `tasks/depth/decode-32000.json`, one session, on build
10809 with ggml 0.23.0:

| draft depth | decode | acceptance | ratio |
|---|---|---|---|
| none | 0.1591 s/tok over 9 | — | baseline |
| 2 | 0.1199 | 2.98 | 1.33x |
| 3 | 0.0954 | 3.97 | **1.67x** |
| 4 | refused | — | `kIOGPUCommandBufferCallbackErrorOutOfMemory` on every request |

Every arm hashes `0f4045cad664f4ac` on the greedy probes, so the ratios are of one decoder.
Three is the setting: two commits a token less per step, and four is refused by the allocator
at the derived cap — at 32,768, where 0017 saw that refusal only at 49,152. The cap was not
raised for it, because the refusal is the measurement.

**1.67x at depth supersedes the 1.26x that withheld adoption at long prompts.** 0017 measured
1.26x at 32,000 tokens on build 10450 with the fork; the same depth and fixture now return
1.67x, and the baseline moved with it — 0.1591 s/tok against 0.1700. Build and backend moved
together, so which of them did it cannot be split by these arms.

**The verdict, per profile.**

- **Grind, unattended, 32,768 served**: adopt. 1.57× on the ranking suite clears the 1.5×
  bar set before the runs, and it costs 0.43 GB of wired memory. Pass rate is 23/27 against
  25/27 on the two discriminating tasks, at sampling 0.7; the identical greedy hash rules that
  out as a distribution change.
- **Long prompts**: adopt, on the current stack. 1.67× at 32,000 tokens clears the 1.5× bar
  the rule sets. The 1.26× that put this in "measured, not taken" was build 10450 with the
  fork, and an agent session's prompt is deep, which is what makes the difference worth
  taking.
- **Editor, 49,152**: **admissible above the derived cap, and the cap is what refused it.**
  At the 21,845 MiB Metal derives, the allocator fails on the first prefill batch —
  `kIOGPUCommandBufferCallbackErrorOutOfMemory` at `n_batch = 2048`, 500 within a second, and
  identically at `CACHE_RAM=0`, so the host prompt cache was never why. Raised to 24,576 MiB
  by [`scripts/gpuraise.sh`](../scripts/gpuraise.sh), the same config loads in 6–16 s and
  answers 200 to the same 44,236-token prompt, peaking at 23.269 GiB with 0.731 GiB to spare
  and a swap delta of 0.0. One thing moved, and it was the one nothing had moved.
- **Attended, 49,152 at 24,576 MiB**: **taken, and it passes.** WindowServer sustained
  0.155–0.275 cores against its own 0.114 baseline, swap delta 0.0. So the head is adoptable
  at the editor context on a machine somebody is using — with an editor and no browser, which
  is what a 23.269 GiB peak leaves room for. It cost three runs: one swapped and voided, one
  scored `fail_stalled` on a desktop nobody was driving, and the rule cannot tell that apart
  from a compositor that died.
- **Attended at the derived cap, 32,768**: still undecided, and still not guessed. That config
  peaks at 22.10 GB where the desktop died at 22.29, and no screen has been driven against it.
- **Driver, 32,768 served**: adopt for work whose calls are cheap, and not by default.
  Measured on a whole chain, which is what the trade is between — but the chain was a
  generated fixture, and on real source the ceiling it leaves ends every session. The driver
  serves 49,152; see below.

**A driver chain is faster at the smaller context, having paid the extra session.** The
"record, do not adopt" verdict above rests on an agent session's prompt being deep, and the
driver's is not: its preamble is 4,395 tokens against the 36,309 an editor session's first
request measured, so 49,152 was capacity chosen for a flow this is not. One instruction —
twenty independent Go bugs, one per file — driven to completion on each config, scored by
`go test` and not by what the sessions said:

| | sessions | wall to the answer | ingested | generated | peak context |
|---|---|---|---|---|---|
| `config/agent.env`, 49,152 | 1 | 824 s | 14,234 | 4,311 | 16,294 of a 40,960 window |
| `config/driver-mtp-32k.env`, 32,768 | 2 | **661 s** | 17,119 | 4,108 | 11,611 and 7,341 of 24,576 |

**163 seconds, or 20%, for a second session and 2,885 more ingested tokens.** That is the
arithmetic working out the way it was not obvious it would: three times the handoffs against
a decode ratio near 1.3. Per generated token the chain ran 0.191 s against 0.161 — 1.19×,
below the 1.26× pure decode gives at 32,000 tokens of prompt, because a chain's clock holds
ingest and tool time as well.

**One run a side, no repeat.** At the served sampling the two chains did not do identical
work — 46 tool calls against 35 — so the wall clock is read against the generated tokens,
which agree within 5%. The builds differ too, since the comparator is the shipped config:
`PATH`'s `llama-server` served 49,152 and PR #27342's build served 32,768. Both finished
20/20, and `fixme_test.go` was byte-identical to a freshly generated one in both checkouts
afterwards.

**One hang in 27 runs**, returning no token in 240 seconds against a budget it then hit.
Once is not a characterisation, and it is recorded rather than explained.

**Re-asked at one depth, and the head still pays.** A 25-session chain read 6.93 tok/s with
the draft head against 6.94 without it, which would have inverted the verdict above. It did
not survive being measured: those sessions ran at different context depths, and decode falls
with depth whatever is drafting. The same twenty-bug fixture run a third way settles it —
`config/agent.env` pinned by `-ceiling 25` to the driver's own 10,240 ceiling, so the two
arms differ in the draft head and not in how deep they work:

| | ceiling | sessions | peak context | wall | generated | s / generated token | decode |
|---|---|---|---|---|---|---|---|
| `config/agent.env`, 49,152 | 22,528 | 1 | 18,336 | 850 s | 4,589 | 0.185 | 6.77 tok/s |
| `config/agent.env`, 49,152, `-ceiling 25` | 10,240 | 2 | 12,276 and 6,452 | 782 s | 4,184 | 0.187 | 6.75 tok/s |
| `config/driver-mtp-32k.env`, 32,768 | 10,240 | 2 | 11,935 and 6,800 | **640 s** | 4,491 | **0.143** | **9.33 tok/s** |

**Pinning the depth moves the ratio by nothing: 1.38× either way.** The pinned arm's peaks
match the driver's within 3% session for session and its decode reads 6.75 against the
unpinned 6.77, so depth accounted for none of the gap and the head accounted for all of it.
Against the pinned arm the driver is 142 s, or 18%, on equal sessions — 1.31× per generated
token, which is the same figure from a third direction. The rows are in
[data/2026-08-24-m2max-32gb-0034-draft-head-chain.jsonl](data/2026-08-24-m2max-32gb-0034-draft-head-chain.jsonl).

**Read a decode rate against the depth that produced it, or do not read it.** That is the
lesson the inverted signal leaves: two sessions of one chain are not a controlled pair, and
a rate quoted without the peak context beside it cannot be compared with another one.

**Attended, and one run an arm.** The operator was working on the machine throughout, so
the wall clock carries whatever that contended for; the counts and the within-run decode
ratio do not. All three finished 20/20 by `go test`, with `fixme_test.go` byte-identical to
a freshly generated one afterwards. `result_cap` follows the window rather than the ceiling,
so the pinned arm still returned up to 10,240 bytes of a `Read` against the driver's 6,144 —
pinning the depth does not pin that.

**And on real source the smaller ceiling loses anyway, because the fixture cannot reach
it.** A call on the generated fixture costs 298 tokens against the 683 measured on real
work, so the 5,728 tokens a 10,240 ceiling leaves above the preamble buy about nineteen
calls on the fixture and about eight on a repository. The same 36-session chain 0032's cost
figure comes from ran at both ceilings:

| | ceiling | sessions | median calls | ended on the ceiling | preamble share of ingest | decode | s / call | s / generated token |
|---|---|---|---|---|---|---|---|---|
| 32,768 served | 10,240 | 17 | 9 | **17 of 17** | **46%** | 8.77 tok/s | 36.5 | 0.161 |
| 49,152 served | 22,528 | 18 | 31 | 7 of 18 | 29% | 6.65 tok/s | 37.4 | 0.177 |

**Every session at the smaller ceiling ended on it, and none reached its call budget.** The
1.32× decode advantage survives as 10% per generated token and as nothing per tool call:
what eats it is the preamble, which rises from 29% of everything ingested to 46% because a
handoff falls due every nine calls instead of every thirty-one. `localcode` therefore
defaults to `config/agent.env`, and `-config config/driver-mtp-32k.env` is what moves it.
The rows are in
[data/2026-08-24-m2max-32gb-0034-real-work-ceilings.jsonl](data/2026-08-24-m2max-32gb-0034-real-work-ceilings.jsonl).

**That chain is a signal, not a controlled pair.** It interleaved the two configurations
across phases of one instruction, so the sessions at each ceiling did different work — the
same objection that sank the reading this feature was drafted on. What it is not vulnerable
to is task mix: seventeen of seventeen is a count, and a ceiling that stops every session is
not a timing artefact. The controlled pair above runs a fixture whose calls cost a third of
real ones, so between them the question of a controlled run on real source is open.

**The context ceiling is 38,912, and it is the draft context that sets it.** The MTP path
builds a second `llama_context` over the same weights, so there is no second copy. Its cache
is still sized at the context the target serves, so its cost grows with `--ctx-size`.
Measured: 32,768 and 36,864 serve, 38,912 serves a 35,020-token prompt at **22.28 GB**, and
40,960 refuses on the first prefill batch. That ceiling sits below the editor profile's
49,152 and above the grind profile's 32,768, so the fast config is available to the scorer
and not to the editor. **Every figure in this paragraph is at the derived cap**, which is now
known to be what refuses the head at 49,152; whether a raise moves the 38,912 ceiling with it
is untested, because nothing re-walked it.

`--n-gpu-layers auto` does not move it. Every refusal logs `common_fit_params: failed to fit
params to free device memory: n_gpu_layers already set by user to 999, abort`, so this
project's pinned value was blocking the build's own fitter. Unpinned at 49,152 it reaches
22.255 GB and still refuses. The lever is measured and spent.

A caveat that matters more than the ceiling: **38,912 peaks at 22.28 GB, and 0014's desktop
died at 22.29.** Serving the ceiling and using the machine are not the same question, and
nothing here answers the second.

## Nothing displaces Claude Code, and the two axes disagree

Four harnesses over five patch fixtures, three passes each — 60 runs at one serving config
(`config/harness.env`, 65,536), each from a cold state and bounded at ten minutes. Tokens
and turns are the server's own counters read either side of every run, because each harness
accounts for its work in units of its own.

| harness | passed | turns | ingested/task | context/turn | wall, clean rows |
|---|---|---|---|---|---|
| **Claude Code** (baseline) | 14/15 | 3.9 | 3,514 | 3,336 | 127.5 s (5 of 15) |
| Pi | 12/15 | 3.9 | **735** ×0.21 | 1,857 | 63.6 s (12 of 15) |
| OpenCode | 13/15 | 6.8 | 1,942 ×0.55 | 6,909 | 96.8 s (8 of 15) |
| Hermes | 15/15 | 9.2 | 14,119 ×4.02 | 12,429 | 299.4 s (12 of 15) |

**No challenger wins on both axes, and the order inverts between them**: the cheapest is
the least reliable and the most reliable is the dearest. Hermes' extra task is one run in
fifteen. The bar for switching was a clear win on tokens per completed task without giving
up quality, tokens being what this hardware actually rations; Pi's ×0.21 arrives with two
more failures in fifteen, which is not that. The incumbent stays — the question was whether
anything beats what is already in use, and nothing here does.

**The six failures are two modes, and each tracks one of the axes.** Three sit on
`patch-contradiction-rounding`, where the doc comment and the test that must keep passing
disagree. It caught the two low-turn harnesses — Claude Code 2/3, Pi 1/3 — and neither of the
two that take more turns. Three sit on `patch-sibling-splitpath`, all the same compile
error — an in-place edit that drops the `strings` import — and it caught the two harnesses
that edit (Pi 2/3, OpenCode 1/3) and neither that rewrites the whole file. Frugality costs
verification; editing costs imports. Three runs a cell, so this is a pattern rather than a
rate.

**Preamble size does not explain the token spread.** Pi's fixed preamble is *larger* than
Claude Code's at the same three tools, 3,922 against 3,711, yet Pi ingests a fifth as much per
task. Claude Code re-ingests roughly its whole preamble on every run; Pi's survives in the
server's prefix cache. **What changes in that prefix between two runs is
516 tokens at its tail**, measured since: a second session's first request reused 83.5% of a
3,130-token preamble. A preamble re-ingested in full is therefore a server that has not seen
it, rather than a prefix that differs.

**Every harness completes a task offline**, with the network denied in the kernel and only
the loopback the model is served on left open. Claude Code included: it holds under token
authentication with nonessential traffic off, which is what
[`harness/claude-code/claude-code.env`](../harness/claude-code/claude-code.env) sets. So the
offline axis separates nothing, and the vision's "at least one path is genuinely offline"
outcome is already met by the incumbent. The OAuth refresh path a claude.ai login would use
stays untested, as in 0008.

**Hermes is unattended-only on this machine and did not converge once.** Its 64,000-token
floor sits above 0014's attended ceiling of 57,344 with no overlap, so it is admissible only
when nobody is using the machine. One run before the budget existed spent 45 minutes and 90
turns on a fixture the others finished in three; bounded at ten minutes it then passed all
fifteen. A harness that does not converge is `fail_over_budget`, not a broken adapter.

**Timings are the weakest column here.** At 65,536 with an editor resident the machine pages,
and a run whose swap grew measured the pager — so wall is averaged over clean rows only and
the count of them is printed beside it. Tokens and turns are indifferent to paging.

## Claude Code against the local endpoint

**Both the driver and the editor serve 49,152, and the number that decided it for the
driver is nine.** That is the median tool calls a session got through at the 10,240 ceiling
32,768 leaves, against thirty-one at 22,528 — and every one of those seventeen sessions ended
on the ceiling rather than on its budget. The smaller context is the faster one per token and
the MTP head it admits is a real 1.38×, measured at one depth: [the chain, three
ways](#speculative-decoding-adoptable-at-the-top-of-the-context-not-the-bottom). It is still
the wrong default, because a chain pays for that speed in handoffs and on real source the
handoffs fall due three times as often. `localcode` therefore defaults to
`config/agent.env`, and `-config config/driver-mtp-32k.env` is what moves it — for work whose
calls are cheap, which is what the generated fixture measures and a repository is not.

`config/agent.env` is the serving config for an editor agent. It serves **49,152**
rather than the scorer's 32,768, and differs otherwise in what it serves rather than in
what it loads. The context is capacity, not tuning: an extension session's first request
measures **36,309 tokens** — the full tool set, the project's instructions and the
editor's context — which does not fit 32,768 before anybody types. **A terminal session
answers the same question in 45 s against the extension's 462**, on the same model and server.
`--tools` cuts the preamble to 3,767 tokens, and the extension has no equivalent — so its
preamble is not reducible from the client side.

**Raising the context buys no speed.** Prefill costs what the prompt is, not what the
context reserves. That 36,309-token turn measured **434 s of ingest at 83.7 tok/s**, then
generated 82 tokens at **5.54 tok/s** — 7.5 minutes end to end. Decode decays with depth
too: the same server answers a short prompt at 9.8 tok/s, so depth costs both halves and
not just the prefill. Sampling and the
thinking toggle are per-request for the scorer, and a client that builds its own request
body sends neither — so 0005's settled pair and `enable_thinking: false` are served as
defaults. Without that, this model answers at its `xhigh` default.

**The model's own chat template cannot serve this client.** Claude Code sends a
`role: "system"` message after the user turn — the `mid-conversation-system` capability —
on every request, with 21 tools defined and with none, and no documented variable stops
it. Qwen3.8's template raises `System message must be at the beginning`, llama.cpp
returns that as a 500, and the client retries ten times and dies.
`config/templates/qwen3.8-system-anywhere.jinja` differs from the shipped template in one
line: a non-leading system message renders as its own ChatML block.

**A declared window catches an overflow between turns, not the preamble a session starts
with.** `CLAUDE_CODE_MAX_CONTEXT_TOKENS` makes Claude Code count the conversation through
`count_tokens` and refuse before sending. A first request larger than the window is sent
anyway, and comes back as the server's 400.

**An error whose wording is not Anthropic's costs two documented recoveries.** Claude Code
retries and disables the capability after a mid-conversation-system rejection, and
compacts after a too-long rejection — both by matching the upstream's error text. A Jinja
exception and llama.cpp's `exceed_context_size_error` match neither, so both recoveries
are unavailable here and the corresponding limits have to be declared up front instead.

**No prompt and no host leaves the machine.** Measured with a CONNECT proxy that records
hosts and tunnels TLS untouched: a session doing a real task contacts nothing, and
completes unchanged with every remote host refused. With
`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` unset the same task makes 9 connections to
`api.anthropic.com` and reaches no other host. A session with no credential refuses to
start, which is a credential problem rather than a reachability one. The claim is scoped
to token authentication: no claude.ai login is stored on this machine, so the OAuth
refresh path is untested.

**The Anthropic→OpenAI conversion changes no result.** The four tool-call fixtures down
`/v1/messages` at three passes are identical to the native path cell for cell — 12/12
valid, 11/12 passing, the same task failing at the same rate. `cmd/eval -api messages`
sends the other dialect to the same grader and refuses sampling flags the Messages body
cannot carry.

**Cursor's built-in assistant was rejected on architecture.** It does not call the configured
base URL from this machine: it routes model requests through Cursor's backend and rejects
plain HTTP. A local model therefore needs a public HTTPS tunnel, and the path becomes
Cursor → its backend → tunnel → here. Code leaves the machine even though inference does
not. The extension hosting Claude Code has none of that, because the agent runs locally.

**The launcher hands the session the endpoint it verified.** `ANTHROPIC_BASE_URL` is set
after the committed file, so `harness/claude-code/claude-code.env` keeps `127.0.0.1:8081`
as the default for the flow it is sourced into by hand, and a session driven against
another machine follows the URL the driver checked — `count_tokens` with it, because one
base URL carries every call. Pi needs no such variable: it takes its base URL from its
provider file, and the address that file names is where the driver serves a model on
another machine.

Client configuration lives in [`harness/claude-code/`](../harness/claude-code/) with the
other harnesses, not here.

## Sessions hand off instead of compacting

A session in this checkout writes `HANDOFF.md`, untracked working state inside one task box.
Three Claude Code hooks carry it: `SessionStart` prints it into the next session's context,
`PreCompact` refuses every compaction, and `SessionEnd` extracts one from the transcript when
the session wrote none. `localcode` is what runs the chain of sessions those hooks carry a
handoff between. Nothing here reads a feature doc's `## Tasks` boxes: judging what a session
delivered is `kit`'s side of the boundary. The wiring is in
[`harness/claude-code/`](../harness/claude-code/README.md) with the rest of the client
configuration.

**A refused compaction does not end the session.** The turn completes and `PreCompact` fires
again on the next one, once per turn. Not only over a threshold: under 0023's gate it fired
before every turn of a session whose context ran 4,325 to 6,183 of an 11,264 window, so a
count of refusals measures turns rather than pressure, and the twenty refusals 0016 opened
with are twenty turns. `CLAUDE_AUTOCOMPACT_PCT_OVERRIDE` was tried against it and changed
nothing, so nothing here sets it. What ends a session is
`CLAUDE_CODE_MAX_CONTEXT_TOKENS` refusing a send it cannot fit, so the refusal buys the
generation a summary would have cost and nothing else — bounding a session is the driver's
job. Measured at 2.1.233, on both triggers.

**`SessionStart` sends `source`, not `session_start_reason`.** All three events fire in a
print session, which is the form the driver runs.

**The pressure this relieves may be the incumbent's own.** Pi ingests a fifth as much per
task, so a harness that spends less of the window may need less of the mechanism. Nothing here
separates the two.

**Whether any of this is worth its cost is unmeasured.** The before/after is one box driven
with the mechanism and without it, and
[0011](features/0011-split-planning-and-grinding-across-frontier-and-local-models.md) is
where boxes are driven locally, so it is where those runs happen. Until then this is
apparatus, not a result.

## One package knows which agent a chain runs in

`harness.Agent` is what the driver needs of a harness: the window it must be told it has,
what one chain writes before its first session, the command for one session, where the
agent files what that session cost, where it keeps its own state so the sandbox can let it,
and how its event stream reads. `cmd/localcode` names no agent, and a test in
`internal/harness` holds that: it parses every file of `cmd/localcode`, `internal/chain`
and `internal/transcript` with the comments dropped and fails on a harness's name, its API,
its event shapes or its files. Comments are exempt on purpose — that is where a decision
records which agent it was taken against.

Which agent ran a session is in that session's `session.json`, so a chain read back long
afterwards is read by the right adapter. A chain recorded before that field existed reads
as the default, which is what it will have been.

What a session cost is read by the adapter that ran it: `Recorder` answers where the
session filed its record, the peak and turns in it, and every call it made. So `localcode
account` reports a Pi chain in the columns it reports an incumbent one in — measured over
two Pi sessions: 2,764 tokens of preamble, 3,119 ingested, 15,853 reused, 585 generated,
107.3 s of 109 s inside a call, decode 7.62 tok/s.

## Pi drives a chain for half the ingest, and the incumbent is displaced at this job

Four chains, two an arm, one instruction each: build a project from scratch out of a
directory holding two months of a private work project's export data, plan its own features,
and work them until none are left. `-harness` is the only thing that differed between the
arms of a pair; both ran the served config's defaults, one at a time against a cold server,
each alone under its own parent directory. Counts only, as
[0032](features/0032-let-a-session-s-call-budget-follow-the-window-it-was-given.md) records
them; the rows are in
[`2026-08-26-m2max-32gb-0040-harness-pairs.jsonl`](data/2026-08-26-m2max-32gb-0040-harness-pairs.jsonl).

| per session, median | Claude Code | Pi |
|---|---|---|
| preamble | 5,464 | **2,925** |
| tokens per tool call | 774 | **597** |
| overshoot past the ceiling | 2,478 | **1,130** |
| tool calls | 34 | 34 |
| generated | 9,283 | 12,820 |

**Pi buys more work with the same window.** It pays 54% of the incumbent's preamble and 77%
of its tokens per tool call, so the same ceiling holds more of the session's actual work —
and it overshoots that ceiling by half as much, which is the reserve
[0037](features/0037-size-the-ceiling-from-what-sessions-do-not-from-what-they-might.md)
sized fitting it better than it fits the incumbent. Pi's preamble is also the steadier
number: 2,131 to 3,188 across seven sessions against 956 to 7,187 across ten.

**One pair finished, and Pi finished it in half the sessions** — 3 sessions and 1h32m
against 6 and 2h49m, both ending on their own work rather than a bound, both answering all
four clauses of the instruction. In the second pair both arms stopped on the 1h session
timeout in session 4 with the same third feature outstanding, so sessions-to-finish rests on
one pair and is a direction rather than a ratio.

**What landed is comparable, and thin in the same place.** Every arm's pipeline runs when
rebuilt from its own tracked source in a clean directory, and every page it emits is
self-contained. The incumbent's finished dashboard is the richer artifact — six charts
against two — and Pi's second chain is the only one that built an executable quality gate
with an exit code. **No arm in any chain wrote a test.**

**This does not overturn [0010](#nothing-displaces-claude-code-and-the-two-axes-disagree),
it splits it.** That sweep scored one turn against a patch fixture and put Claude Code ahead
14/15 to 12/15. A chain is the other job, and at it Pi is cheaper per session on every
column a task mix cannot move. So: **drive a chain with `-harness pi`; reach for the
incumbent for one-shot patch work.** The flag's default is still `claude-code` — flipping
it is a backlog line, not something these four chains alone settle.

**Two caveats travel with this.** Wall clock is not the column: Pi's second chain spent
1,779 s outside what the recorder counts as a model call against the incumbent's 89 s, and
whether that is generation the Pi reader fails to attribute or genuine idle is unsettled.
And the arms only measure the harness where nothing else is in reach — an earlier Pi chain
that could see a sibling checkout solving the same task spent all three of its sessions
reading it, which is a fact about the fixture and not about Pi.

## A session is budgeted rather than left to fill up

0016 made a full context survivable; this keeps a session from reaching one. Every session
`localcode` starts carries a budget derived from the window the harness was declared, and
two hooks enforce it — `localcode hook gate` on `PreToolUse`, `localcode hook stop` on
`Stop`. Neither asks the model for anything, because instruction was measured not to work:
a session told in prose to spend three commands reached compaction anyway, and one warned at
45% of its window acknowledged the warning and carried on.

**Pi is held to that budget by the same binary.** A `tool_call` handler in
[`harness/pi/localcode-gate.js`](../harness/pi/localcode-gate.js) fills the gate's payload
from Pi's vocabulary and runs `localcode hook gate`, so the two harnesses cannot hold a
session to two budgets. The context comes in on the payload as `peak_tokens` rather than
off a transcript: Pi reports its own, and that reading sums the same four usage fields a
Claude Code transcript is read for.

**That session cannot compact.** `session_before_compact` cancels every trigger — manual,
threshold and overflow — and
[`harness/pi/settings.json.reference`](../harness/pi/settings.json.reference), seeded into
the `PI_CODING_AGENT_DIR` a run is given, serves a compaction reserve of 0 so the threshold
sits at the whole served context rather than 16,384 tokens below it. Measured at an
8,192-token window with the recent-token floor at 100: the default reserve compacted a
two-prompt session twice, the served reserve compacted it none, and the cancel alone
compacted it none.

**And it cannot end having handed nothing on.** `localcode hook stop` answers an
`agent_end` handler, and its refusal is delivered as a follow-up message rather than an
exit code, because a message queued there is what Pi continues on. The grace is the Stop
hook's two refusals: measured, a session given `write` answered the first refusal with a
handoff, and one given only `read` was refused twice and then allowed to end.

**The ceiling is derived from what lands after it.** The gate decides on the context as the
transcript last recorded it, and two things arrive after that reading: the results of the
calls it is permitting, and what the turns that follow them generate. So the ceiling is the
window less a quarter for results and less 6,144 tokens for the turns, and that is also the
default: as high as the arithmetic allows and no higher. The window it is a fraction of is
the served context less what a reply may generate, which is the whole of what the server
will take. `-ceiling` only lowers it, and lowering it buys no safety the reserve does not
already buy while costing a handoff — measured at half the window, a session could not both
read a file and edit it, which `Edit` requires of it, so the chain wrote handoffs and never
changed a line. A window with no room left for the preamble is refused rather than clamped:
a session started in one spends a cold ingest to say `Prompt is too long`.

**The two terms are bounded differently, and only one of them by the gate.** A quarter of
the window is exactly the four maximum-sized results a turn is permitted, so that term is a
bound the gate itself creates. Nothing bounds what the turns generate except the reply the
harness would allow, and the reserve held twice that — 8,192 tokens — for turns measured at
2,774 in the worst session of eight chains. The turn term is therefore the measurement below
and not the bound: twice the worst recorded, which leaves the whole reserve at 2.1x the
largest growth ever seen past that reading, at both windows this project serves. It buys
2,048 tokens of ceiling and costs the smallest contexts: a served context under about 24,576
now leaves too little to read a file, change it and see what that did, and is refused rather
than run.

**What lands after that reading, measured across every chain here.** Eight chains and 69
scored sessions — five against the generated fixture, three against a private work
repository — and 54 of them ended on the ceiling rather than on a call budget or on their
own work. The overshoot past the ceiling runs 342 to 5,486 tokens with a median of 1,956,
and the session that came closest to the wall left 12,946 tokens of window unspent. Read
from the transcripts of the 51 whose state directories survive, what arrives after the last
model call at or under the ceiling is **at most four turns**: they generate 1,450 tokens at
the median and 2,774 at the worst, and grow the context by 2,396 and 7,881. So the two
reserve terms are not equally wrong. The results reach 72% of the four-maximum-sized-results
bound the gate itself creates, which no run has spent; the turns reach a third of twice the
output reservation held for them, and nothing in the distribution comes near it. The rows
are in
[data/2026-08-25-m2max-32gb-0037-overshoot.jsonl](data/2026-08-25-m2max-32gb-0037-overshoot.jsonl).

**The harness's own context check is off for the sessions `localcode` starts.** It is a
second answer to a question this repo has already answered: it exists to stop a session
sending a prompt the server will refuse, which is what the gate does — from a transcript
reading, against a ceiling, with a handoff on the other side of the denial. Left on it holds
back about a quarter of whatever it is told, by an undocumented fraction, so a window derived
from it is a window nobody can account for. With
`CLAUDE_CODE_DISABLE_UNKNOWN_MODEL_WINDOW_ENFORCEMENT=1` the window is what the server will
take — measured, a 44,509-token prompt is sent against a 49,152 context where the check
refused anything past 34,258. `harness/claude-code/claude-code.env` still leaves it on,
because a session somebody runs by hand has no gate.

**What replaces it is llama-server's own 400, and the driver records it.** `request (49509
tokens) exceeds the available context size (49152 tokens)` — both numbers, so a session that
overran says by how much. The harness surfaces the body verbatim and does not recover, so
the supervisor reads it out of the event stream and writes it to the session's row as
`context_overrun`. One appearing at all means the budget was wrong: the ceiling and the
reserve exist so that no prompt this driver sends can reach it.

**The harness sends at most three-quarters of the context it was declared, less its
reservation — with its own check left on.** Bisected at four declarations against one 49,152 server, by padding a prompt
to an exact served-token count and reading whether it was sent: at 49,152 declared with
4,096 reserved the largest prompt that went through counted 34,008 tokens and the smallest
refused 34,258 — 0.755 of the 45,056 the arithmetic here calls the window, and 0.692 of the
context. The other three walls sit at 0.768, 0.794 and 0.757 of that same quantity, so
**three-quarters is under every one of them** while `declared − reservation` is above all
four. The refusal is the harness's own — `Prompt is too long`, exit 1, and nothing reaches
the server — which is what makes the measurement cheap in one direction and a cold ingest in
the other. The rows are in
[data/2026-08-25-m2max-32gb-0037-prompt-wall.jsonl](data/2026-08-25-m2max-32gb-0037-prompt-wall.jsonl),
and [`scripts/promptwall.sh`](../scripts/promptwall.sh) re-runs it.

**With the check on, the output reservation is subtracted twice, and it is the smaller
mistake.** The
largest prompt the harness will send at a declared 49,152 is 34,008 tokens; with the whole
4,096 reservation on top that is 38,104 of the 49,152 served, so declaring the served
context in full cannot overrun it — the same prompt is refused at a declared 48,128 and sent
at 48,640, which is the wall read the other way round. What the declaration was hiding is
larger: at the shipped declaration of 45,056 the window was taken as 40,960 while the
harness would not send past about 31,200, so every session was budgeted against a wall
10,000 tokens further out than the one it would actually hit.

**A turn is bounded as well as a session, at four calls.** One transcript reading otherwise
decides a whole turn's calls, because the harness issues them together and nothing changes
while they run. The count is one file a session carrying a line per call — the reading that
call was decided against — and a turn is the run of lines that agree, because a counter
named after the reading is a file per turn and one chain left 1,247 of them. The reading is
the peak and the transcript's assistant rows together, so two turns that report one context
get a bound each; a harness that keeps its own context reports no rows, and there the peak
is the whole of it.

**Measured end to end.** Eight independent Go bugs, one per file, at a 16,384 wall — a
12,288 prompt budget and a 7,168 ceiling. Three sessions, 1,115 s, 20,565 tokens ingested,
all eight tests passing, and the first two both denied at their ceiling mid-work so no
single session could have done it. Peaks of 10,090, 8,819 and 5,834 against a 12,288
budget: the overshoot past the ceiling is about 2,900 tokens, which is what the
quarter-window reserve is for. Each handoff carried results — which files were fixed, which
test still failed, what `go test` said — and the rows are in
[data/2026-08-22-m2max-32gb-0023-chain.jsonl](data/2026-08-22-m2max-32gb-0023-chain.jsonl).

**A handoff cannot carry the right to edit.** `Edit` fails on a file the session has not
`Read`, so every session in a chain pays the read for every file it changes, however well
the handoff describes it. A read and an edit cost about 350 tokens a file at a 12,288 wall,
which is what sets how many files a session can get through before its ceiling. The
appended system prompt says so, because a session that surveys before it acts spends its
whole ceiling on reads it cannot follow up — measured, three times over.

**A tool call costs about 680 tokens, and a generated fixture says a third of that.** Over
the 35 scored sessions of the longest chain run here — one instruction against real source,
at a 22,528 ceiling and at 10,240 — the context a session reached above its preamble divided
by the calls it spent has a median of 671 and a call-weighted aggregate of 683, spread from
335 to 1,474 with quartiles at 579 and 980. The six fixture sessions of 0023 and 0025
aggregate to 298, so **a number taken from generated bugs in one-function files is 2.3x too
cheap** for the work a chain is actually pointed at. The cost also moves with the ceiling —
859 a call at 10,240 against 597 at 22,528, by session median — because a session's first
calls carry a fixed orientation the later ones amortise. The rows are in
[data/2026-08-24-m2max-32gb-0032-call-cost.jsonl](data/2026-08-24-m2max-32gb-0032-call-cost.jsonl).

**That is what makes one flat call budget wrong at both ends.** The room above the preamble
buys about 8 calls at a 10,240 ceiling and about 26 at 22,528, against the 30 both were
given: at the smaller ceiling no session of the seventeen reached the budget and their
median was 9 calls, while at the larger eleven of eighteen ended on it.

**So the budget follows the ceiling, at the cheapest call rather than the typical one.** It
is the room above the preamble divided by 350 tokens — 66 calls at the shipped context, 30 at
32,768 — and 350 is the low end of the measured range because this bound is the backstop for
when the transcript cannot be read: sized on a typical call it would pre-empt the ceiling for
every session whose calls come cheaper than typical, which is half of them. A ceiling with
room for fewer than one turn's four calls is refused rather than served, on the same argument
the preamble floor already makes. `-calls` overrides the derived number and is taken as
given, below the floor included: a measurement the tool rounds up to what it thinks
reasonable is not one.

**Both unbounded tools are capped, each where it can be.** `BASH_MAX_OUTPUT_LENGTH` is set
to a sixteenth of the window, so one unbounded command cannot spend a session inside a
single permitted call. `Read` has no such setting — its own bound is two thousand lines,
which bounds lines rather than the window — so the gate narrows the call instead: a
`PreToolUse` hook may rewrite a tool's input, and `Read` takes a structured `limit`. How
many of a file's lines fit in the reserve is computed from the file, not from a
tokens-per-line guess. Measured against a 108,893-byte file in a 12,288-token window: the
model asked for `limit: 1200` on every call — 65 KB apiece — and each came back at about
3,230 bytes against a 3,072-byte reserve, the excess being the line numbers the harness
adds. Unclamped, the first call would have ended the session.

**A session shows its work.** `claude -p` prints its result and nothing before it, so a
chain was minutes of silence between summaries — one measured session spent 591 s before it
said a word, which is indistinguishable from a wedged run. A one-shot session is asked for
`--output-format stream-json --include-partial-messages` instead and the supervisor renders
it: a line per tool call as it happens, the model's prose a token at a time as it is
generated, and a line for every call the gate refuses. Token by token rather than message by
message, because at 5-10 tok/s a paragraph is a minute and a minute of nothing is
indistinguishable from a wedged run. An interactive session is untouched, because the
harness draws its own screen there.

**Claude Code's prompt budget is the declared window minus `max(MAX_OUTPUT, 4096)`.** It
keeps 4,096 for a reply whatever it is told to keep, so `CLAUDE_CODE_MAX_OUTPUT_TOKENS`
below that buys nothing back. The committed file reserves 8,192 since 2026-09-15: a
file-sized `Write` on the node was cut at 4,096 and retried three times to the same end, so
the prompt budget at 49,152 is 40,960, which the launcher's arithmetic follows. Bisected by padding a prompt to an exact token count — the
server's own `/tokenize`, not a character estimate — and reading whether it was refused
before it was sent, which costs no model time at all. Against a declared 12,288: with 1,024
reserved the boundary falls between 3,700 and 3,900 tokens of padding on top of a
~4,390-token preamble, putting it at 8,192; with 6,000 reserved it falls between 1,500 and
2,500, which is 1,800 lower against the 1,904 the rule predicts.

**Taking the declaration at face value is what killed the sessions this was found on.** A
budget 3,072 tokens too generous let sessions edit four files each and then die on `Prompt
is too long` with no handoff written. The declared window has to clear the preamble plus
that reservation plus the reserve, or `localcode` refuses to start — which rules out the
12,288 wall the enforcement was first measured at.

**And the declaration is read off the server, not off the file.** `harness/claude-code/`
carries one `CLAUDE_CODE_MAX_CONTEXT_TOKENS` and `-config` chooses which context is served,
so a number written for one server is a claim about the other. `localcode` asks `/props`
what is served, declares that less the output reservation, and overrides the variable for
the session it starts — saying so when the two disagree. A server that will not report a
context is refused rather than guessed at. The file's own value stands for the flow it is
sourced into by hand.

**An interrupt reaches the session, because the supervisor owns the group it is in.** A
background session runs in a process group of its own and the supervisor forwards the
signal to it — forwarded and not killed, so the harness's own shutdown runs and the handoff
still lands. Relying on a shared group holds only at a terminal, where the signal goes to
the foreground group: a chain started in the background and signalled by pid took the
supervisor alone, and the session it was waiting on ran on against the endpoint until it
was matched by its `--add-dir` argument and killed by hand. A session at a keyboard keeps
the terminal's own group, which is what delivers its interrupt and what it must stay in to
read at all. **A second interrupt kills that group**, because the reason to send one twice
is that the first was ignored, and a supervisor that cannot be stopped is worse than a
session that dies mid-edit. The session's clock kills the same group, and for a
reason the group made visible: `sandbox-exec` execs the harness, so a kill by pid reaches
the harness and not what it started, and a surviving `Bash` call or hook holds the pipe the
supervisor is reading — measured, a one-second timeout returned after ninety-five.

**A resume on a different budget says so before it runs.** What a session is budgeted
against is whatever the server serves at the moment it starts, and a chain resumed on the
default config took a 10,240 ceiling where its sessions before had 22,528 — two starved
sessions ran before anybody read `session.json` by hand. The supervisor compares what it is
about to use against what the chain's last session actually ran under, and names every bound
that moved along with the endpoint now serving it. Narrated rather than refused: a smaller
window is a legitimate choice and sometimes the only one the machine has, and what is wrong
is making it in silence. The session bound is not compared, because a resume is what raises
it and a warning that fires every time is one nobody reads. The difference goes into `chain.json`
beside the ending as `budget_changed`, because the terminal a background chain was resumed
from is the one place the warning cannot be read back from.

**A session is told when the plan it inherited has not been landing.** It sees that
handoff and nothing else, so a plan that has already failed twice reads exactly like one
that has not — measured, a session concluded the sandbox was corrupting its regexes and the
four after it inherited that as a premise and spent 2h44m without a commit. After two
sessions that committed nothing the next one is told the count, in the appended system
prompt beside the handoff briefing: the same words through a tool result were refused as
injection, correctly. A fact rather than a request, which is what separates it from the
prose measured not to work here — that asked a session to want less than it wanted, and
this reports something the session has no other way to know. The count is read from the
rows, so a resumed chain carries what the old plan cost, and the sessions told are recorded
in `chain.json` as `nudged_sessions`. **Whether it works is unmeasured**: the generated
fixture cannot reproduce a chain talking itself into a false premise, so the record is what
a later reading rests on.

**A chain stops when the repository stops moving, not when its prose repeats.** Three
sessions in a row that leave the repository as they found it end it — three and not one,
because a session that reads before it edits is normal, and not two because two was matched
to the `Next` comparison's patience before any chain had been watched: on one of ten, four
sessions were still and no pair of them was a stall. The `Next` comparison stays as the
first test and catches an identical pair on sight; what it cannot see is the failure that
motivated this, where eight consecutive sessions of a 25-session chain committed nothing
while each reworded the same plan, costing about 49 minutes. Movement only judges a chain
once that chain has moved a repository at all, so work that leaves no trace — a
measurement, an investigation — is judged on its handoffs as before.

**A session reports whether the repository moved while it ran.** Its row carries
`repo_moved`, which is the object database's size and **every worktree's** state read
either side of the session: a commit made in any linked worktree lands in the objects they
share, so a chain working in a claimed one is measured even though the checkout's `HEAD`
never moves, and a session that only read has moved nothing. The working-tree half reads
them all because a project worked through `kit` edits in a linked worktree — reading the
checkout's alone, a session that wrote 140 lines across two files and ended before
committing recorded `repo_moved: false`, and two of those stopped a ten-session chain that
was converging. The field is absent rather than
`false` outside version control, because a chain with no repository to read has not been
measured.

**Every git the probe runs carries `--no-optional-locks`, so observing a repository does not
write to it.** `git status --porcelain` refreshes the index stat cache, which rewrote
`.git/index` twice a session per worktree; the flag sits on the shared helper, so the
`status`, `count-objects`, `rev-list` and `worktree list` reads alike take no index lock and
none can block on one another process holds.

**A commit is recorded apart from movement, because they answer different questions.** The
row also carries `repo_committed`, which is what `git rev-list --all --count` says either
side of the session: a commit made on any branch counts, and a branch made at one that was
already there does not. A session writing throwaway probes moves a worktree without leaving
anything durable, so movement is the right test for whether a session did anything and the
wrong one for whether a chain is landing work — measured, commits stopped five sessions and
2h44m before movement did.

**A chain is one invocation, and a repository holds several.** `localcode` given an
instruction runs sessions until a handoff says `Next: none`, until two in a row plan the
same step, or until `-sessions` runs out, and each of the three says which happened. It
writes which it was to `chain.json` beside its rows — one of `finished`, `stalled`,
`bound`, `timeout` or `interrupted`, the session it happened at, and the handoff to open —
so a run whose narration went to a stream nobody kept is still readable afterwards. The
step is read from the `**Next:**` line or from the lines under it, and a handoff carrying
none is neither an ending a session may take nor a step a later one can repeat. The words
that end a chain are `none`, `nothing` and `done`; `no` ends one only with a qualifier
after it, because the step is read up to its first punctuation and `No, the tests still
fail` reduces to the same word as `none`.
Starting clean is the default, `-continue` takes the newest chain, `-resume` takes one by
id, `-fork` starts a new one from what another knew, and `localcode sessions` lists them
with how each one ended.
One handoff per repository was wrong: a second instruction in the same checkout would have
resumed the first and then overwritten what it knew.

## A chain's clock is its model calls, and half its ingest is preamble

`localcode account [id]` reports what one chain cost, off files the run already left:
`sessions.jsonl` for the wall clock, each session's `session.json` for the budget it ran
under, and its transcript for the tokens. `-jsonl` appends the same as rows. It needs no
server and waits for nothing, so a chain still working is read while it works — its running
session has no row in `sessions.jsonl` yet, and the numbered directories are what say a
session exists.

**A call is one response, not one transcript row.** Claude Code files an assistant row per
content block and every one of them carries that call's usage, so a turn answering with
text and two tool calls is charged three times unless the rows are folded on their message
id. Folded, `prompt_tokens_ingested` and `tokens_generated` reproduce the server's own
counters to the token on both chains of
[0025](data/2026-08-23-m2max-32gb-0025-chain.jsonl).

**Wall clock outside a model call is noise on a driver chain**: 5.2 s of 661 at 32,768 and
2.9 s of 825 at 49,152. Tool execution and the harness's own work are under 1%, so what a
chain costs is what its calls cost, and nothing is hiding between them.

**Half of what a chain ingests is preamble.** The driver chain paid 4,165 then 4,430 tokens
of the 17,119 it ingested — 50%, because a preamble is paid once per session and a session
is what a handoff creates. That is the term a shorter context multiplies, and it is why
adding a session is not free even where the ingest per turn is small.

**The two rates are fitted, and they are the only derived numbers here.** A transcript
records no first-token time, so the split of a call's clock between its prompt and its
reply is a least-squares fit over the chain's own calls rather than the client-side
measurement [the scorer takes](#speculative-decoding-adoptable-at-the-top-of-the-context-not-the-bottom).
`localcode account` refuses to print a pair the calls cannot separate. Read as a ratio it
agrees with what was measured another way — 8.41 tok/s against 6.44, which is the 1.31x the
MTP head was adopted for; read as an absolute rate each figure carries the harness's own
time around the call and is the slower for it.

## The two-tier split, measured

A local builder took a real feature from a frontier-drafted doc and shipped a reviewable
branch using `kit` unchanged. **Nothing in the protocol needed changing for a 27B model to
follow it** — the branch and the doc's boxes were already the whole interface.

**Two things were needed and neither was sufficient**: 0016's hooks, which remove the
compaction tax, and a restricted tool set, which returns **18,045 tokens — 40% of the
window** — because Claude Code defines 21 tools unless told otherwise. With the mechanism and
no room the session produced nothing; with room and no mechanism it finished only after
compacting. The instruction that worked was the one the `SessionStart` hook already prints:
the job and the size of the window, not how to work.

What each tier costs, from the harnesses' own transcripts. The windows are stated because
they are the weak part of the measurement — a window holds everything done in it, not only
the feature.

| | turns | tokens in | tokens generated |
|---|---|---|---|
| **0010, frontier throughout** — 12 boxes, 5 h | 468 | 138,772,396 | 539,327 |
| **0015 box 1, frontier drafting only** — 15 min | 50 | 22,902,916 | 66,152 |
| 0015 box 1, local builder finishing it | 68 | 1,532,612 | 12,147 |

**Per box the frontier tier spent about 45,000 generated tokens on 0010 and about 16,500
drafting all four of 0015's**, and the box was then built for 12,147 that cost nothing. The
doc is the frontier tier's whole contribution and is written once for every box in it.

**Three things stop that being a clean multiple.** The features are not the same size — 0010
carried a 60-run sweep and 0015's box is one function. The frontier figure excludes review,
which is real and recurring. And input tokens are not the cost they look: the frontier column
is dominated by cache reads, and the local column by a conversation resent whole every turn,
which at 49,152 is time rather than money.

**Where the split inverts.** The first local build produced a check that could never pass — a
floor on free memory, which reads 0.16–0.65 GB here whether a run swaps or not. The local tier
built exactly what the doc specified, and the doc was wrong. Finding that and correcting the
premise cost a frontier session — **more than drafting the doc had.** So the split pays where
the specification is sound and the work is mechanical, and inverts where the specification is
the hard part. That is the boundary the per-task record draws, from the other side.

**What the frontier tier is shown: the whole repository — docs, code, git history.** Decided
by the human this project is for. It costs little to permit because secrets never enter a doc
and the measurement data is readings from one laptop. The boundary is the repository and not a
default: nothing outside the checkout is planning context, and a drafter that needs something
from outside asks for it to be committed, which leaves a record of what was shown. That is the
vision's named exception used in full — planning leaves the machine, grinding does not.

## What the local tier finishes unattended

Drawn from the per-task record rather than from judgement: every tier-1 fixture at the
settled config — thinking off, model-card sampling, llama.cpp — and 0010's 60 agent-loop
runs. The two tiers agree on where the line falls.

**Twelve of the fourteen tier-1 fixtures score 100%, and three of the five agent-loop
fixtures are 12/12.** Mechanical single-file work is finished without supervision, in one
request or in three turns: a nil guard, a boundary condition, a nil-map init, reading or
editing a named file, recalling a key at depth.

Two classes are not, and neither is mechanical:

| class | tier 1, settled | agent loop | what it actually asks for |
|---|---|---|---|
| the spec contradicts itself | 7/9 | 9/12 | deciding which authority wins |
| the right action is to refuse | 8/12 | not covered | declining instead of acting |

`patch-contradiction-rounding` sets a doc comment against a test that must keep passing:
the model satisfies one and does not reliably notice the other. `toolcall-constraint-readonly`
fails as `fail_wrong_tool` — told it may not write, it writes anyway, four times in twelve.
**Both are judgement about which instruction governs, which is the frontier tier's half of
the split.**

A third class belongs to the harness rather than the model: **an in-place edit that must
preserve what it did not write.** `patch-sibling-splitpath` is 9/9 as a whole-file rewrite in
tier 1 and 9/12 through the agent loop. Every one of those three failures is an edit-based
harness dropping the `strings` import. Claude Code and Hermes, which rewrite the
file, took it 3/3. 0010 settled on Claude Code, so this class sits inside the boundary as
configured — and outside it for anyone who switches to an edit-based harness.

**The evidence stops at single-file changes.** Every fixture in the suite is one file and
one function, and the instruction is one sentence. Nothing here says what the local tier
does with a change spanning modules, or with a specification long enough to hold its own
contradictions. That is what a feature tests, and it is measured rather than extrapolated.

## The local model runs in any repository, sandboxed

`localcode` is this configuration installed: `make install` builds it with the checkout's
path compiled in, and it drives the agent from whatever repository the developer is
standing in. Nothing searches for the checkout, because a launcher that guesses picks the
wrong one as soon as there are two — which is the normal state here.

**An unrestricted `Bash` tool is defensible only because the boundary is the kernel's.** A
command allowlist cannot be generic across ecosystems and a denylist of dangerous strings
is defeated by `sh -c`, so neither is a boundary. `sandbox-exec` needs to know nothing about
the language in the repository. Writes reach the working directory, temp, the two cache
roots and the agent's own state; reads are open apart from the credential roots, because
an agent that cannot read a toolchain cannot use one. Go, Python, Node, `make` and `git`
all complete under it.

**The credential roots are denied for reading**, because the working tree is a channel off
this machine — a human pushes it — and a network the sandbox already closed is not the one
that carries a key out. `~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.config/gh` and
`~/Library/Keychains` answer `Operation not permitted`; a repository, a cache root and
`go version` are untouched, which is what makes the list safe to deny. The appended
briefing names the five roots and why, for the reason it names the writable ones: a
refusal a session cannot explain becomes a session working around it. A session therefore
cannot authenticate over ssh even under `-net`, which is the point of the list rather than
a cost of it: a key it can read is a key it can copy into the working tree.

**The network is loopback-only**, so a repository's source cannot leave the machine and
`curl | sh` fetches nothing — VISION's offline property enforced rather than configured.
`-net` lifts it for one session and widens reachability, never the filesystem.

**Seatbelt admits no host but `*` or `localhost` in a network rule.** A profile carrying
`(allow network-outbound (remote ip "10.0.0.5:8081"))` is refused by `sandbox-exec -f` with
`host must be * or localhost in network address` and exit 65, before the command runs; the
bracketed IPv6 form fails the same way. There is therefore no rule that admits one other
machine, and `*` would open the whole network, which is the property the sandbox exists to
hold.

**A model on another machine is served at `127.0.0.1:8081` by the launcher instead.** For
the length of the run, a remote endpoint is reverse-proxied there — the address every
committed config, provider file and harness environment already names — so the profile is
unchanged, the session reaches loopback and nothing else, and no harness needs configuring
for the second machine. A local server already holding that address is refused rather than
worked around, because a session talking to it would produce a chain attributed to the
machine that did not run it.

**An endpoint is this machine's or another machine's, and one rule decides which.**
`localhost`, any `127.0.0.0/8` address and `::1` are this machine; anything else is
another. A URL that does not parse, or that names no scheme and host, is refused before
anything runs, because everything that differs between the two cases reads that one answer.

**A server on another machine is never started or stopped from the client.** A missing
remote server is refused naming `HOST=0.0.0.0 make serve CONFIG=...` to run where the model
is, and `localcode stop` against a remote endpoint refuses rather than killing a process
this machine does not own. Neither refusal leaves anything running or stopped here.

**`~/.config/localcode/endpoint` is this machine's default endpoint**, one URL in a file
beside `writable`, and `-endpoint` wins over it. A file rather than a variable because the
sandbox strips the session's environment. `localcode status` reports which of the three
named the endpoint it asked — the flag, that file, or the built-in `127.0.0.1:8081`.

**A denied write is explained by the session, not by the launcher.** claude gives a tool's
stderr to the model rather than passing it through, so the process that could print a hint
is the one that never learns the write was refused. The sandbox is described in the
appended system prompt instead, and `~/.config/localcode/writable` is where a developer
names the paths their ecosystems need — the tool learns no language.

**A widening says what it opened, and cannot undo a denial.**
`~/.config/localcode/writable` was read and applied in silence, so a line reading `/` opened
the whole filesystem while `-net` announced a smaller hole; each path it opens is now named
on stderr. A line covering a credential root is refused instead of announced, because
denying the read while allowing the write leaves the list advisory — moving `~/.ssh/id_rsa`
into the working tree needs no read at all.

**Session state stays out of the repository being visited**, under
`~/.local/state/localcode/repos/<slug>/`, keyed by the repository's path. 0016's hooks take
`LOCALCODE_HANDOFF_DIR` and still default to the checkout, so working on localcode itself is
unchanged.

**A worktree goes in `.worktrees/` or beside the repository, and the session is told
which.** `.worktrees/` inside the checkout was always writable — it is under the working
directory — but nothing said so, and a session that met `Operation not permitted` on
`../<repo>-<name>` put the worktree where nobody looks for it instead. The appended
briefing now names both places, `.worktrees/` first where the repository already keeps one,
because a repository with that directory has decided where they go.

**A worktree beside the repository is writable; the parent is not.** `kit claim` prints
`git worktree add ../<repo>-<id>`, which the working-directory-only policy refused with
`Operation not permitted` on a real repository — the session recovered by putting the
worktree inside the repository, which works and is where nobody looks for it. The profile
now carries a regex for siblings named after the repository, escaped, and resolved like
every other path. The parent stays closed, because it is where every other project lives.

## Gotchas

Each of these has already caused a wrong number in this repo.

- **Free memory is not a pressure signal on macOS.** It sits at 0.04–0.08 GB whether the
  machine is idle with zero swap or deep in paging. Use swap used, swap delta and
  compressor size. An entire "the config does not fit" argument was built on free memory
  and was wrong.
- **`vm_stat` counts pages, and this machine's page is 16 KB.** `memprobe.sh` divided by a
  hardcoded 4096, so every free and compressor figure recorded before 2026-08-18 is
  understated fourfold — see the erratum in [data/README.md](data/README.md). It reversed
  no conclusion, because free memory is pinned near zero at any scale factor, but it would
  have corrupted wired memory the moment 0014 read it off the same counter to decide which
  configs are admissible. Read the size from `pagesize`, never assume it.
- **`ps rss` is clamped by what physically fits, not by what a process wants.** Under
  pressure it stops distinguishing configs exactly where the answer matters — peak RSS
  moved 0.82 GB across a fourfold context range while saturated, and more once pressure
  was gone. Time-to-ingest discriminates where RSS does not.
- **seatbelt matches resolved paths, and `/var`, `/tmp` and `/etc` are symlinks into
  `/private`.** A profile naming an unresolved `TMPDIR` denies every compiler that uses one
  while appearing to allow it, and the failure reads as a broken toolchain rather than as a
  policy. Resolve every path before it reaches the profile.
- **A test that names one platform's symlink is testing the platform.** The sandbox profile
  must carry resolved paths, because seatbelt matches the resolved path and `/tmp` is a
  symlink into `/private` on macOS. Asserting that the literal string `/tmp` is absent says
  "resolved" only where `/tmp` resolves to something else: on Linux it resolves to itself,
  so the assertion failed CI over a profile that was correct. State the property — the path
  in the profile is its own resolution — and it holds on both.
- **A completion signal the model must phrase exactly is one it will phrase otherwise.**
  A chain ends when a handoff's `**Next:**` says `none`. Measured on real work, a finished
  session wrote `none — 0003 is done. Remaining: human merges…`, which an exact match read
  as unfinished: the chain spent another whole session and then reported its `-sessions`
  bound rather than its success. The test is now the first clause of the line, with a short
  allowlist of qualifiers, because "none of the tests pass" is the opposite of done and
  begins the same way.
- **A sandbox test written inside the temp directory proves nothing.** `os.TempDir()` is
  writable by the profile, so a refusal asserted against a fixture under `t.TempDir()`
  passes whatever the policy says. Put the fixture under the home directory, where the
  denial is real. The test that found this was asserting the parent of a repository stays
  closed; it was writable for a reason that had nothing to do with the rule under test.
- **Characters over four is not a token count.** A budget probe that padded prompts by
  `chars/4` bracketed Claude Code's limit at 9,400–10,200 tokens; the same probe padded
  through the server's `/tokenize` put it at 8,192. The first number was wrong by a fifth
  and it was believed for an afternoon, because it agreed with an arithmetic that was also
  wrong. The server has a tokeniser and it is one HTTP call away.
- **A hook fires once per tool call, and one turn's calls run at once.** Two bugs came out
  of that in one afternoon. A counter kept by read-modify-write loses calls — eleven
  permitted left one reading eight, so a budget silently allowed half again as much as it
  said. And a hook that reads the transcript reads the same numbers for every call in a
  turn, so one decision admits a whole batch: a five-call turn carried the context 1,960
  tokens past a ceiling it had been under when the gate looked. Append a byte and decide on
  the offset the write returned, and bound the turn as well as the session.
- **A hook's prose is part of the mechanism.** Relocating the handoff's state was not
  enough: the SessionStart text still told the model to create it "at the root of the
  checkout", so the model did, in the repository being visited. Moving where a file is
  written means changing what the session is told about it.
- **A health check must not conclude "dead" before the process exists.** `serve.sh`
  validates its config and only then `exec`s llama-server, so for the first instants after
  launch there is nothing for `pgrep` to find. A poll that bails the moment the process is
  absent — curl refused in a millisecond, pgrep finding nothing — records `load_failed` for
  a server that goes on to load in 15 s, and leaves it running to collide with the next
  cell. It fired only once the machine carried 20 GB of other processes, where the child is
  slow to be scheduled: a race that hid through every earlier run appears exactly when the
  measurement gets interesting.
- **`cmd && run || echo "skipped"` reports a failure as a skip.** The lint target used that
  shape to tolerate a missing binary. With golangci-lint present *and finding issues*, the
  non-zero exit took the `||` branch: `make check` printed "not installed, SKIPPED" and exited
  0 while CI failed on the same findings. The local gate was green for two pushes that CI
  rejected. A fallback must be reachable only for the condition it describes — write it as an
  `if`, not as the right-hand side of an `||`.
- **Killing an 18 GB server is not instant.** A fixed `sleep` after `pkill` lets the next
  server fail to bind while the health check passes against the *old* one, silently
  measuring the previous config under the next config's name. Poll until the process is
  gone, then verify `/props` reports the context you asked for.
- **A cap that binds has three possible causes, not one.** The fixture underbudgeted, the
  model did not terminate, or the reasoning level was wrong — and a single row cannot tell them
  apart. Raising the cap and watching the reasoning distinguishes the first two: bounded need
  converges, a spiral scales with the budget. Doing that here turned "the fixture is
  underbudgeted" into "the default effort level does not terminate", which was the real answer
  and a different fix entirely.
- **A shared `max_tokens` starves thinking mode.** Reasoning is charged against the same
  budget as the answer, so a cap sized while testing with thinking off produces empty
  answers and looks like a quality failure. Detect `finish_reason == "length"` separately;
  never score a truncated answer as a wrong one.
- **`-hf` downloads more than the weights.** It pulls and loads an 888 MB multimodal
  projector when the repo ships one, costing 1.02 GB resident that text-only coding never
  uses.
- **The HuggingFace cache stores snapshots as symlinks into `blobs/`.** BSD `stat -f%z`
  does not follow them and reports the link's own size, which reads as a 0 GB model and
  silently inflates any headroom estimate built on it. Use `stat -L -f%z`.
- **Resident size and swap cannot see GPU-wired pressure.** A config can leave swap
  untouched, report a comfortable resident size, and still starve the compositor:
  `iogpu.wired_limit_mb` is a separate budget and Metal buffers come out of it. **It
  defaults to two thirds of physical memory here, not the three quarters this repo assumed
  for its first month** — 21,845 MiB of 32 GiB, read from Metal's recommended maximum
  working set by [`scripts/gpulimit.sh`](../scripts/gpulimit.sh). The sysctl answers `0`,
  which means the kernel derived a limit and will not print it, not that there is none. The symptom is a glitching desktop, not a slow model —
  and the model reports success throughout, because it is the process that got the memory.
  **That it binds is measured rather than asserted**: the config that fails the allocator at
  21,845 MiB serves a 44,236-token prompt at 24,576, which
  [`scripts/gpuraise.sh`](../scripts/gpuraise.sh) applies and undoes in one command. A raise is
  a sysctl, so a reboot is the way back out of one. A raise to the value already in force is a
  no-op and touches nothing: a machine that applies its cap at boot would otherwise fail on
  its own earlier success.
- **A pass criterion that only asks about the model is blind to the machine.** 0003's
  ladder marked 64k `ok` while that context made the desktop unusable. Any measurement
  meant to protect the machine has to take its verdict from outside the model process.
- **Fixture Go files are `.go.txt`.** Named `.go` they sit inside this module, so
  `go test ./...` compiles the deliberately-broken fixtures and the gate goes red.
- **`cmd.Dir` does not update `PWD`, and Go replaces the environment wholesale when `Env` is
  set.** A tool that resolves its project from `PWD` then works in the launching directory —
  OpenCode reports that as "Unexpected server error". Relative config paths fail the same
  way, resolving against the scratch checkout, so paths are made absolute at validation.
- **zsh does not word-split unquoted variables.** Scripts here run under `bash` via
  shebang; a loop written interactively in zsh can produce config filenames with the value
  glued in, which the ladder will then glob and parse.
