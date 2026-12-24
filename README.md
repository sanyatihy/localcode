# localcode

Run a coding agent on your MacBook: **Qwen3.8-27B Q4_K_M**, served by llama.cpp
and driven by Claude Code by default. Model inference stays local. Measurements
come from one **M2 Max with 32 GB**, not Apple Silicon generally.

## Getting started

Use an **Apple Silicon Mac with at least 32 GB unified memory** for this walkthrough;
smaller-memory and Intel Macs are untested. Budget **25 GB of free disk space**
for roughly 17 GB of weights plus tools and caches. Stay online through installation
and the first download, and close memory-heavy apps before loading the model.

### 1. Install dependencies

In **Terminal** (zsh), install Apple's Command Line Tools and finish the dialog
before continuing. Skip this if already installed:

```sh
xcode-select --install
```

Install [Homebrew](https://brew.sh/) if needed, then enable it in this and future
terminals and install the dependencies:

```sh
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
echo 'eval "$(/opt/homebrew/bin/brew shellenv)"' >> ~/.zprofile
eval "$(/opt/homebrew/bin/brew shellenv)"
brew install go python llama.cpp
brew install --cask claude-code@latest
```

[Claude Code's native package](https://code.claude.com/docs/en/quickstart) needs no
Node.js. Go may download the toolchain specified in [go.mod](go.mod) on first build.
Homebrew versions can differ from the [measured versions](docs/TECH.md#dependencies);
after installing or upgrading llama.cpp, check for a nonzero architecture count:

```sh
strings "$(brew --prefix)/lib/libllama.dylib" | grep -c '^qwen35$'
```

### 2. Install Localcode

```sh
mkdir -p ~/Developer
cd ~/Developer
git clone https://github.com/sanyatihy/localcode.git
cd localcode
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zprofile
export PATH="$HOME/.local/bin:$PATH"
make install
```

This builds `~/.local/bin/localcode` with the checkout's path compiled in.
Keep the checkout; rerun `make install` after moving or updating it.

### 3. Download and test

From the checkout, start the first download in the foreground to see progress:

```sh
make serve CONFIG=config/agent.env
```

Keep that terminal open while roughly 17 GB downloads from Hugging Face and loads.
In a **second Terminal**, run:

```sh
cd ~/Developer/localcode
curl -fsS http://127.0.0.1:8081/health
```

Once health returns `{"status":"ok"}`, check a reply and tool call:

```sh
make smoke
localcode status
```

Expect `smoke passed` and the Qwen model at **49152 ctx**. Then try a small task:

```sh
mkdir -p ~/Developer/localcode-tryout
cd ~/Developer/localcode-tryout
git init
localcode claude --tools Bash,Edit,Read,Write -p --permission-mode acceptEdits \
  --allowedTools "Bash(python3 hello.py)" -- "Create hello.py that prints Hello from localcode and run it with python3."
python3 hello.py
localcode stop
```

Success is `Hello from localcode` printed by the created file. Allow a few minutes.
This configured flow needs no Anthropic API key or paid Claude subscription:
`localcode` supplies the local endpoint and placeholder token.

On later runs, `localcode` starts the server automatically. `localcode stop` shuts
it down and waits for memory to be released.

### Troubleshooting

- **Command not found:** reopen Terminal and check
  `command -v brew go python3 llama-server claude localcode`.
- **Startup fails or health is not ready:** check the server terminal, or
  `tail -n 80 ~/.local/state/localcode/serve.log` for automatic startup.
  Automatic startup waits 20 minutes; use the foreground download on slow connections.
- **Wrong context or port busy:** stop the existing server, then start
  `config/agent.env` again. If another application owns port 8081, stop it first.
- **Sluggish desktop or Metal allocation failure:** run `localcode stop` and close
  memory-heavy apps.
- **Still failing:** include the command/error, chip/RAM, `sw_vers`,
  `claude --version` and `llama-server --version` in your report.

## Coding against the local model

Run from the repository you want the agent to edit:

```sh
localcode claude                  # Claude Code on the local model
localcode pi                      # Pi
localcode codex                   # Codex
localcode claude -p "fix the failing test"   # anything after the name is the harness's own
localcode -unconfined pi          # outside the sandbox: see below
localcode stop                    # free the memory
localcode -h                      # all commands and flags
```

Each starts the server when none is running and leaves it running. The harness keeps its own
sessions, permissions and compaction, and its own settings are not touched: a plain `claude`
still goes where you sent it. localcode's flags come before the command.

Claude Code opens in accept-edits mode unless you name a `--permission-mode`: its auto mode
cannot check a local model, and its default mode asks before every edit.

At a small context, give Claude Code few tools: `localcode claude --tools Bash,Edit,Read,Write`.
Its whole set costs tens of thousands of tokens before the first word.

**Web search** is on for Claude Code and Pi, through [Exa](https://exa.ai)'s keyless service, because a local model has
none of its own. What the model searches for leaves your machine; `-no-search` turns it off.

**Your keys stay behind.** A harness is not given variables that look like credentials: any
with `KEY`, `TOKEN`, `SECRET`, `PASSWORD` or `CREDENTIAL` in its name, or a login inside a URL.
Name one in `~/.config/localcode/pass-env`, one a line, to let it through. Files are another
matter: with `-unconfined` a harness can still read a key written in `~/.zshrc`.

### Configuration and sandbox

The default [agent config](config/agent.env) serves **49,152 tokens**, thinking off,
model-card sampling and the Claude Code template override. The optional
[MTP config](config/driver-mtp-32k.env) uses 32,768 tokens and requires a llama.cpp
build carrying the MTP head. Stop the server before changing configs; an existing
server is reused. See [serving measurements](docs/TECH.md#serving) and
[harness comparisons](harness/README.md) for alternatives.

**A harness runs sandboxed.** It writes to the project, its named sibling worktrees, temporary
files, caches and its own state; it cannot read credential directories such as `~/.ssh`, the
keychain or `~/.zshrc`, or reach an ssh agent. Docker stays reachable, because agents run
containers, and a container mounts what it is told: the sandbox does not hold it. The network is open;
`-offline` closes it to loopback, which turns search off too. Additional writable paths go in
`~/.config/localcode/writable`, one per line.

**Destructive commands are refused** inside the sandbox: `git push`, `git reset --hard`,
`git clean`, `git checkout --`, `git restore` without `--staged`, `git stash drop` and `clear`,
`git worktree remove`, `sudo`, `launchctl`, `rm` that is both recursive and forced, and `kill`,
`pkill` and `killall`. Other forms of the same commands run. `kill` is also built into the shell,
which Claude Code's own rule stops and the other harnesses' wrapper does not. Run a refused one yourself, or open the session with `-unconfined`, which runs the
harness as it would run without localcode, held only by its own permissions, and says so.
See [the sandbox boundary](docs/TECH.md#the-local-model-runs-in-any-repository-sandboxed).

### Serving from another Mac

Serve on the Mac with the memory, bound beyond loopback:

```sh
HOST=0.0.0.0 make serve CONFIG=config/agent.env
```

Committed configs keep `HOST="127.0.0.1"`; the environment overrides it for that run and
the banner prints what was bound. From the other Mac on the same trusted network, check
the endpoint and drive it:

```sh
ENDPOINT=http://mac.local:8081 make smoke
localcode -endpoint http://mac.local:8081 claude
```

Write that URL to `~/.config/localcode/endpoint` to make it this machine's default;
`-endpoint` still wins, and `localcode status` reports which was used. A remote model is
started and stopped from here only when `~/.config/localcode/ssh` names a login for it, one
line of `user@host`: opening a harness then starts it there when it is down, and `localcode
start` and `localcode stop` do that alone. With no such file they refuse and name it, and the
commands to run are `make serve` and `localcode stop` on the machine that serves.
Nothing authenticates, so serve only on a network you trust.

### Dedicated node

A Mac kept only to serve: no desk, lid closed, reachable by SSH, set up by running the
scripts below in order. Each one is re-runnable and skips what is already done. The node
here is an M5 Max with 36 GB that the laptop reaches over Tailscale, or over a Thunderbolt
cable when Tailscale is down; it serves
[`config/node.env`](config/node.env) at 49,152 tokens.

**0. What macOS will not let a script do.** Do these once, at the machine:

- Join the node to Wi-Fi, which is how it reaches the internet, and to your tailnet, which is
  how the laptop reaches it.
- Create the serving user, and turn on System Settings › General › Sharing › Remote Login
  for it. Nothing can enable the first login remotely, and a fresh account has no session.
- Copy your key: `ssh-copy-id <user>@<node>`. Password login is turned off in step 2, and
  a node with no key installed has no way back in.
- Turn on System Settings › General › Sharing › Remote Login › (i) › "Allow full disk
  access for remote users". Step 2's Remote Login levers need it, and root is not enough;
  for an SSH session the grant is on the node, not on the machine you connect from.
- Check `fdesetup status`. With FileVault on, no daemon starts and no key-only SSH login
  works until somebody unlocks the data volume after a reboot: either turn it off on a
  machine that only serves, or accept that a reboot needs a password before it serves.

**1. Bootstrap, over SSH as the serving user.** Fetch the script on its own — there is no
checkout yet — read it, then run it:

```sh
curl -fsSLO https://raw.githubusercontent.com/sanyatihy/localcode/main/scripts/node/bootstrap.sh
sudo -v
LOCALCODE_NODE=1 bash bootstrap.sh
```

It installs the Command Line Tools without the GUI dialog, Homebrew, `go`, `python`,
`llama.cpp` and Claude Code, runs the `qwen35` architecture check, clones this repository
into `~/Developer/localcode` and runs `make install`. It prints what it did and what was
already there; a second run should say it did nothing. `LOCALCODE_REF` names the branch to
check out and defaults to `main`, so pass it on a node that follows a branch or the rerun
switches the checkout back. `sudo -v` first because it asks for
the password once, in your session, rather than installing a sudoers rule. It appends
Homebrew to `~/.zprofile`, which this shell has already read: open a new SSH session, or run
`exec zsh -l`, before step 2.

**2. Prepare**, from `~/Developer/localcode`:

```sh
sudo LOCALCODE_NODE=1 SERVE_USER=<user> ./scripts/node/prepare.sh
```

It turns off Spotlight, Siri, Apple Intelligence, Handoff, AirPlay, Bluetooth, Time Machine,
automatic updates, the screen saver, sleep on power and every sharing service but Remote
Login, restricts SSH to the serving user by key, and leaves Wi-Fi alone. It then prints what
macOS still keeps with nobody logged in and refuses a node reading above the record in
[`config/machine-m5max-36gb.json`](config/machine-m5max-36gb.json). Run it logged out at the
login window.

**3. Install the daemons:**

```sh
sudo LOCALCODE_NODE=1 SERVE_USER=<user> ./scripts/node/install.sh
```

`com.localcode.gpucap` applies the GPU wired cap as root at every boot, and
`com.localcode.serve` serves `config/node.env` as the serving user bound to `0.0.0.0`. Both
log to `/Library/Logs/localcode/`.

A Mac that also does other work and starts the model on demand needs only the cap, which a
restart otherwise undoes:

```sh
sudo LOCALCODE_NODE=1 ./scripts/node/install.sh --cap-only
```

That installs `com.localcode.gpucap` and nothing else: no server at boot, and nothing bound
beyond loopback. To undo it, `sudo launchctl bootout system/com.localcode.gpucap`, then
`sudo rm /Library/LaunchDaemons/com.localcode.gpucap.plist`, and restart.

The cap runs as root, so it runs copies `install.sh` puts in `/usr/local/libexec/localcode`,
owned by root, never the checkout, which anything running as you can write. So after a pull
that changes `cap.sh`, the scripts it runs or the machine file, run `install.sh` again on each
machine; until then root keeps running the old copy. To check what root runs:

```sh
ls -lR /usr/local/libexec/localcode
plutil -p /Library/LaunchDaemons/com.localcode.gpucap.plist
```

A Mac that still has the retired USB link's daemon, `com.localcode.link`, drops it, root's
copy of its script and its log with:

```sh
sudo launchctl bootout system/com.localcode.link; sudo rm -f /Library/LaunchDaemons/com.localcode.link.plist /usr/local/libexec/localcode/scripts/node/link.sh /Library/Logs/localcode/link.log
```

`launchctl` reports an error when the daemon is not loaded, and the removal still runs. On a
Mac with no other `com.localcode.*` daemon in `/Library/LaunchDaemons`, nothing else in
`/usr/local/libexec/localcode` or `/Library/Logs/localcode` is used, and `sudo rm -rf` removes
both.

The serving daemon is gated on a switch file, `~/.local/state/localcode/serve.on` in the
serving user's home: launchd keeps the server up while that file is there and leaves it down
while it is not. `install.sh` creates it on a first install, and after that it is the node's
on-off switch — `./scripts/stop.sh` removes it and waits for the memory back, `localcode
serve` puts it back, and neither needs `sudo`, because the file belongs to the serving user.
It survives a reboot, so a node stopped on purpose comes up not serving.

What the node serves that the committed config does not goes in `~/.config/localcode/serve.env`
in the serving user's home, `KEY="value"` lines applied over `config/node.env`, for example
`CTX_SIZE="65536"`. The repository holds defaults; a setting one machine runs is that
machine's state. The daemon writes the merged file to `~/.local/state/localcode/serving.env`
and names it in its banner, so what is being served is one file a reader can open. Restart
with `localcode stop` and `localcode serve` to apply a change.

Every node script refuses without `LOCALCODE_NODE=1`, because each ruins a machine somebody
works at.

**4. Drive it from the laptop**, over Tailscale, where `<node>` is the node's tailnet name or
address:

```sh
ENDPOINT=http://<node>:8081 make smoke
localcode -endpoint http://<node>:8081 claude
```

Name the node's login once, beside the endpoint, and the laptop stops and starts it with no
password:

```sh
echo 'http://<node>:8081' > ~/.config/localcode/endpoint
echo '<user>@<node>' > ~/.config/localcode/ssh
localcode stop      # over SSH: removes the switch, waits for the node's memory back
localcode status    # nothing serving
localcode start     # puts the switch back, waits for the model to answer
```

When Tailscale is down, the Thunderbolt bridge is the fallback. Each Mac's Thunderbolt Bridge
service holds a manual address, the laptop `10.99.1.1` and the node `10.99.1.2`, set once with
`networksetup -setmanual "Thunderbolt Bridge" <address> 255.255.255.0` and kept without a
daemon. The model listens on the node's loopback alone, so a tunnel brings it to the laptop's:

```sh
ssh -f -N -L 18081:127.0.0.1:8081 <user>@10.99.1.2
localcode -endpoint http://127.0.0.1:18081 -no-serve claude
```

`-no-serve` because nothing on the laptop should start a model; start the node's with
`ssh <user>@10.99.1.2 localcode start` first.

Both run the node's own `~/.local/bin/localcode` over `ssh -o BatchMode=yes`, so the key from
step 0 is what authorises them and a missing key is an error rather than a prompt. Without
`~/.config/localcode/ssh` they refuse: an endpoint somebody else shares is not this laptop's
to stop.

What this machine runs the harness with that the committed file does not goes in
`~/.config/localcode/claude-code.env`, applied over
[`harness/claude-code/claude-code.env`](harness/claude-code/claude-code.env). `localcode`
gives Claude Code and Pi a quarter of the served context for one reply, because a thinking
model's reasoning counts against it; `CLAUDE_CODE_MAX_OUTPUT_TOKENS` set in this machine's file
overrides that for Claude Code. The repository holds defaults; a setting one machine runs is
that machine's state.

The launcher's own settings go in `~/.config/localcode/localcode.env`, in the same form.
`SERVE_CONFIG="config/node-qwen4.env"` names the config a server started on this machine gets
when `-config` does not.

The node is also on Wi-Fi at `<its Wi-Fi address>`. Nothing authenticates the endpoint — serve
only on a network you trust.

### Qwen4 on a Mac that does other work

A 36 GB M5 Max that is logged in and runs Docker or agents can serve
[Qwen4-35B-A3B](config/node-qwen4.env) at 262,144 tokens on demand. The first start downloads
about 33 GB, and it wants the raised GPU cap that `install.sh --cap-only` keeps (above):

```sh
localcode -config config/node-qwen4.env claude
localcode stop                # frees about 26 GB
```

A copy of that file outside the checkout, named by its full path, is where a machine's own
changes go.

## Checks and benchmarks

From the Localcode checkout:

```sh
brew install shellcheck
make check
make help
```

The gate needs no model, but downloads Go tools on a cold run and uses the
vulnerability database. Keep network access available.

For tier-1 scoring, use `config/tuned.env`: the scorer supplies its own sampling
settings. This config is for evaluation; use `config/agent.env` for coding.

```sh
localcode stop
make serve CONFIG=config/tuned.env
```

In another terminal, from the checkout:

```sh
make eval N=3 LABEL=tuned-32k
```

Evaluation checks [machine limits](config/machine.json) recorded for the measured
laptop. Results and their limits live in [TECH](docs/TECH.md); raw rows are in
[docs/data](docs/data/).

## Repository and contributing

| directory | contents |
|---|---|
| [cmd](cmd) | Localcode launcher, scoring and reporting commands |
| [internal](internal) | harness openers and adapters, and measurement code |
| [config](config) | serving profiles and machine limits |
| [scripts](scripts) | serving, checks and measurement scripts |
| [tasks](tasks) | scoring fixtures |
| [harness](harness) | agent setup and comparisons |
| [runtimes](runtimes) | alternative runtime experiments |
| [docs](docs) | vision, technical findings, feature plans and data |

Read [VISION](docs/VISION.md) for scope, [TECH](docs/TECH.md) for as-built facts and
[gotchas](docs/TECH.md#gotchas), and [AGENTS.md](AGENTS.md) for the work protocol.
Feature plans and history are in [docs/features](docs/features/).
Changes go through human-reviewed PRs; submitted feature docs on trunk are frozen.

The protocol uses `kit`, a separate private tool. Installing, running and testing
Localcode does not require it; `make check` is the repository gate used by CI.
