# Backlog

Ideas that are not features yet. Nothing here is scheduled or prioritised — the
default state is **stays frozen**.

Brainstorm output lands here. Promote one to its own `NNNN-*.md` with `kit new`
only on a real signal: someone asked, a metric moved, something else needs it.

Keep each entry to a few lines: what it is, and what would make it worth doing.

An entry earns its place by being consulted when its trigger fires. A decision already
taken belongs in `docs/TECH.md`, which is where anyone would look for it; an idea whose
trigger nobody watches is not an idea, it is a hedge.

- **The attended desktop verdict for the MTP config** — 0017 adopted it for the grind
  profile and measured it `unattended` only. It peaks at 22.10 GB where 0014's desktop died
  at 22.29, so the margin is 0.19 GB and the answer is not obvious. One 90-second screen with
  somebody driving the machine settles it. Promote when: anyone wants to run the fast config
  and use the Mac at the same time — which is the likeliest trigger in this file, since the
  developer owns the machine. Two operator reports (2026-08-20, 2026-09-07) describe lag in
  this regime while WindowServer held 0.37–0.50 cores, which 0014's bounds (0.02, 0.90) never
  fire on. Leaning: record WindowServer's rise over its own pre-load baseline on the next MTP
  cell and calibrate a bound from it, leaving 0014's two bounds as they are.
- **The host-RAM prompt cache, against the memory ceiling** — llama-server keeps prefixes it
  has evicted from a slot in host RAM and restores them, which is what makes reuse survive
  traffic beside a conversation (0018). The budget is `--cache-ram`, 8192 MiB by default, and
  it is bought from the same 32 GB the weights and the KV reservation sit in. 0041 screened a
  load and one prompt with the cache on and off and found them 12 MB apart, so **the budget is
  a ceiling filled lazily and a ladder cell is not where it binds**; what is still unmeasured
  is a long session that has actually saved prefixes into it. Promote when: a session at depth
  is seen swapping with the model's own footprint unchanged.
- **Restricting the editor's tool set through the `agent` setting** — the extension spends
  36,309 tokens of preamble before anything is typed and has no equivalent of `--tools`, which
  costs 462 s a turn against 45 s in a terminal (0008). The `agent` setting is documented to
  run the main thread as a named subagent and apply *its* tool restrictions, which would be
  `--tools` by another route. Untested, and cheap to test. Promote when: the editor flow is
  something somebody wants to use daily rather than prove works.
- **`--tools` is variadic, so the instruction can be swallowed** — `internal/harness/claudecode.go`
  passes `--tools <list> --permission-mode <mode> <instruction>`, and works only because
  `--permission-mode` terminates the tool list. Drop that flag and the instruction joins the
  tools, the run dies asking for input, and nothing says why. Promote when: that call site is
  edited for any other reason — a `--` separator or the instruction on stdin costs one line.
  **Its real home is a comment at the call site**, since that is where it fires; it sits here
  until someone puts it there.
- **`serverUp`'s error text reaches nobody** — it composes a message naming the command that
  fixes a dead endpoint, and both callers in `cmd/localcode/main.go` test it with `== nil` and
  throw it away. What a user actually sees is `no server at <url>, and -no-serve was given`, or
  a twenty-minute wait. Two call sites, one line each. Promote when: someone hits a dead
  endpoint and cannot tell from the output what to start — or when that file is open anyway.
- **A controlled chain on real source at both ceilings** — 0034 settled the driver's default
  on two readings that disagree, and neither is the measurement wanted. The fixture pair is
  controlled but runs work whose calls cost a third of real ones, so the small ceiling never
  binds in it; the real-source pair binds every session but interleaved the two
  configurations across phases of one instruction, so its arms did different work. What
  would settle it is one instruction on a real repository run twice, once per ceiling, from
  the same starting commit — scored by what landed rather than by wall clock, since the two
  are within 3% per tool call. Promote when: the default is questioned again, or a repository
  and an instruction worth spending two full chains on are in hand.
- **Spill a tool result to a file instead of dropping it** — Pi caps tool output at 50 KB or
  2,000 lines; `localcode` sets `BASH_MAX_OUTPUT_LENGTH` and the excess is simply gone, so a
  session that needed it re-runs the command through a filter and pays a turn plus the
  command's own time. 0023 considered a spill and dropped it, reasoning that a `PostToolUse`
  hook runs once the result is already in the conversation and so can only add context. That
  is true of `PostToolUse` and not of `PreToolUse`, which is the hook the gate already uses
  to rewrite an input — `ClampRead` narrows a `Read` there today, and the `Verdict.Input`
  channel it returns through is not specific to `Read`. A `Bash` command rewritten to
  redirect into the session directory and return only its tail would leave the whole output
  where the session can grep it, and name the path so the loss is visible rather than
  silent. Against it: a targeted re-run costs one call and so does a grep, so the win is on
  slow commands and on the session knowing what it lost, not on tokens. Promote when: a
  chain is measured losing work to a truncated result, or `go test` output at a real
  repository's size is shown to exceed the cap that a session then cannot recover.

- **Flip the chain's default harness to Pi** — 0040 measured Pi cheaper than the incumbent
  on every per-session column across four chains, and TECH says to drive a chain with
  `-harness pi`, but `harness.DefaultAgent` is still `claude-code`. Promote when: more
  chains agree, or a reading exists of what the default costs one-shot patch work, which
  0010 says is the job the incumbent wins.
- **Move `AppendJSON` out of the scoring package** — `cmd/localcode` imports `internal/eval`
  for a durable JSONL append and nothing else, so the session supervisor depends on the
  scorer to write a line. Promote when: a third caller needs it, or something else forces
  the import graph open. Behaviour-neutral either way.
- **Declare `Agent` in the package that consumes it** — the interface sits in
  `internal/harness` beside its implementations; its only consumer is `cmd/localcode`.
  `Driver` gets this right, declared in `internal/eval`. The registry behind `NewAgent` is a
  real reason to keep the constructor where it is, and none to keep the interface there.
  Promote when: a second consumer appears, or the registry moves anyway.
- **Fold the two harness adapter families into one** — every harness is written twice:
  `ClaudeCode`/`claudeCodeAgent`, `Pi`/`piAgent`, once behind `Driver` for `cmd/tier2` and
  once behind `Agent` for `cmd/localcode`, 863 lines across six files. Looked at as debt it
  is obvious and it was examined and left: the two lifecycles genuinely differ — tier 2 runs
  a harness to completion in a scratch checkout, `localcode` runs a budgeted session with
  hooks — and tier 2 is the instrument VISION requires to keep reproducing its numbers, so
  the merge risks a published comparison for a gain that is aesthetic. Promote when: a third
  harness has to be written twice, or a bug is found in one copy and not the other.
- **Deny a read of a `.env` inside the repository being worked on** — 0044 denies the
  credential roots outside the working tree, and the commonest real secret on a developer's
  disk is inside it, where a path deny cannot reach without breaking the case where fixing
  that file is the task. Promote when: a session is seen reading one it had no reason to,
  or the sandbox gains a rule that can express "read once, never write onward".
- **Split `cmd/localcode/main.go`** — 787 lines carrying flag parsing, subcommand dispatch,
  the server lifecycle, seatbelt profile generation, the state-directory layout and the hook
  entry point. Examined and left: the split is a pure move with no behaviour change, it
  costs every `git blame` on the file, and no feature so far has had to edit three of those
  concerns at once. Promote when: one does, or the file grows a seventh concern.
- **Structured logging, which this project should not adopt** — the Go checklist asks for
  `log/slog` with key-value pairs and this repo uses `fmt.Fprintf` to stderr throughout.
  That is correct here and the checklist's own CLI section says why: stdout is data, stderr
  is diagnostics, and the diagnostics are sentences a person reads while a chain runs.
  Recorded so it is not "fixed" later. Promote when: something other than a person consumes
  the driver's stderr.
- **A coverage floor in the gate** — `cmd/eval` and `cmd/tier2` sit at 26% and 24% against
  70-91% elsewhere. Both are flag wiring around a loop that needs a live server and a model,
  so a floor would buy tests written to satisfy a number. Promote when: a bug is found in
  the part of either that is not covered, which is the signal a floor is standing in for.
- **Pin the workflow's actions to commit SHAs** — `actions/checkout@v5`, `setup-go@v6` and
  `golangci-lint-action@v9` are the only third-party code this repo runs, and a major-version
  tag can be moved under it. Left out of 0050 on blast radius rather than on principle: the
  job grants `contents: read`, carries no secret and publishes nothing, so a moved tag reaches
  a public checkout and a lint run. Promote when: the workflow gains a secret, a write
  permission, or a publishing step — any one of those turns this from tidy into necessary.
- **Retire `runtimes/mtplx`** — 165 lines and three configs for a runtime VISION calls
  permanently excluded by measurement, its filled peak 1.5 GiB above what this machine can
  cap at. Its two shell scripts are gated by shellcheck on every `make check`, so it is not
  free. Against cutting it: the same reasoning that keeps the harness adapters — the numbers
  behind a published exclusion should stay re-takeable, and `harness/README.md` freezes
  versions for exactly that reason. Unresolved, and the developer's call. Promote when: the
  exclusion is questioned, or a Python dependency in it stops resolving.

- **Community chat templates against this repo's own patch** — `config/templates/qwen3.8-system-anywhere.jinja`
  fixes the shipped template's `System message must be at the beginning` exception and nothing else.
  Maintained forks of the same fix (froggeric v21.x, Moore2877 v20 for llama.cpp) also stop reasoning
  rendering twice from history, stop tool arguments that are neither mapping nor string being dropped,
  and add loop detection, tool-failure classification and argument grounding. That last group aims at
  the one deficit 150 tool-call runs left standing: zero unparseable, zero schema-invalid, the whole
  remainder a right-shaped call addressed to the wrong tool. Against it: third-party text injected into
  every system prompt, and a template change re-bases every tier-1 number. Promote when: the wrong-tool
  failures are worth a run, or the editor flow needs a template fix this one does not carry.
- **`vllm-mlx`, which serves `/v1/messages` where `mlx_lm` does not** — 0006 stayed on llama.cpp for
  three reasons, and two have since expired somewhere other than `mlx_lm`: `vllm-mlx` serves a native
  Anthropic Messages endpoint, reports request and token counters, and bounds the Metal buffer cache
  that made MLX stall rather than degrade on 32 GB. MLX still wins the column that binds — 18.02 GB
  wired against 20.89, zero swapping runs against seven. Native MTP in `mlx_lm` is still absent
  (ml-explore/mlx-lm#872 open, no PR), so the other reversal condition is unmet. Promote when: the
  llama.cpp verdict is questioned, or a chain stops needing Anthropic Messages from its server.
- **`config/README.md` says `localcode` serves a config it does not** — the table calls
  `driver-mtp-32k.env` "what `localcode` serves", and `cmd/localcode` defaults `-config` to
  `config/agent.env`. One of the two is wrong and the doc is the likelier one, since 0025
  measured the chain at 32,768 by passing the flag. Whichever way it is settled, the default
  now wants to be the stock config rather than the fork one. Promote when: a chain is started
  without `-config` and the context it gets is questioned.
- **A session whose transcript cannot be found is recorded as costing nothing** — `chain.Cost`
  answers `-1, 0` when no transcript exists, the gate never sees the ceiling, and every call
  lands in one turn, so the session runs until the server refuses it (seen on the first node,
  where the sandbox had dropped `~/.claude`; that cause is fixed, the silence is not). Promote
  when: the next launcher change touches the gate — a missing transcript should end the
  session with a named reason, not a zero.
- **A killed launcher orphans its Claude Code child** — the launcher runs the agent in its own
  session so the terminal's Ctrl-C reaches it, but a `kill` of the launcher from elsewhere
  leaves the agent running against the endpoint; on 2026-09-15 that orphan shared the node's
  one slot with the next run and halved it. Promote when: the launcher gains any lifecycle
  change — it should end its process group on any exit, not only on SIGINT.
- **Ternary Bonsai 2 27B, the same base model at 5.9 GB** — PrismML's 1.75-bit package of
  Qwen3.8-27B frees about 11 GB at any context, which the node does not need and the laptop
  does: every cap refusal TECH records there would lift. It loads only on the vendor's
  llama.cpp fork, publishes no prefill figure, and its M5 workaround disables the Metal tensor
  path the node's ingest lead likely rests on. Promote when: the laptop's desk is what binds a
  real session again, or 0060 shows a second runtime can be driven through a chain.
- **A chain can re-plan the same work every session and finish none of it** — on 0062's
  real-work instruction, at a 24,576-token ceiling, sessions on both runtimes re-read a 32 KB
  report and the data, wrote part of a generator, hit the ceiling and handed off a plan the
  next one began again, until the stall guards (0036) ended both chains; one Splash session
  changed five lines and no other session changed anything. Faster decode bought more such
  sessions, not a result. The ceiling is already all the launcher's arithmetic allows at a served 49,152, and the
sessions' last turns used three quarters of the reserve above it, so the lever is a larger
served context and not a smaller reserve; that was not tried. Promote when: real work is next judged — a session should be told to
  commit partial work to the repository before it plans, so the next one inherits files and
  not intentions.
- **A `Write` that fails to parse twice for the same reason is a loop the launcher can see** —
  on 2026-09-22 a session retried one file write five times at five minutes each, every
  reply cut at the output cap and refused by the harness as unparsable JSON, until its
  ceiling ended it. The launcher reads the transcript already; two identical unparsable calls
  in a row should end the session with that reason named in the handoff, and a handoff that
  says "the file is too big for one reply" is what the next session needs. Promote when: the
  launcher's gate next changes, or a chain loses another half hour to this.
- **A licence for the repository** — VISION names people reproducing these choices on
  comparable Apple Silicon as an audience, but with no LICENSE they have no right to copy,
  run or adapt any of it. Leaning: Apache-2.0, or MIT. Promote when: the owner picks one; it
  is one file and a line in README.md.
- **Reopen the quant ladder now that the GPU cap moved** — a45646b closed Q5_K_M, Q6_K and
  others on the premise that no larger machine was coming. 0042 found the binding limit was
  the two-thirds wired cap, which one command raises (24,576 MiB serves 49,152 attended), so
  Q6_K, about 6 GB heavier than Q4_K_M, is likeliest to fit. Promote when: the owner decides a
  permanent exclusion may reopen once the projection behind it is falsified.
- **The unattended ceiling on build 10809** — 10809 refuses 65,536 at the derived Metal cap
  (21.82–22.08 GB wired against 21.33) where 10450 served it, so `config/machine.json`'s
  ceiling of 65,536 is falsified on the current build and 57,344 is untested. Leaning: walk
  40,960 through 57,344 on 10809 and set the ceiling from what serves rather than raise the
  cap. Promote when: the next unattended sweep, or the owner wants the raised cap walked too.
- **Two audit ideas for project-kit** — first, find comments that restate docs by matching
  comment text against `docs/**.md`, rather than budgeting a comment ratio that rewards
  padding. Second, doc-bloat findings on Shipped docs ask for edits the frozen-doc rule
  forbids; the audit should not flag frozen history. Promote when: project-kit next plans
  its audit, after checking whether kit already does either.
- **gpuraise.sh raises when it cannot read the cap** — when `./scripts/gpulimit.sh` fails
  (missing, or not executable), the here-string leaves the current cap empty, the lowering
  check errors out of its `[`, and the raise goes ahead unchecked against the derived floor;
  found while testing the root daemons' copies. Leaning: treat an empty reading as `unread`
  and refuse. Promote when: the cap is next touched, or a copy is ever installed incomplete.
- **Installer tests on a macOS CI runner** — both CI jobs run Linux, so `scripts/install_test.go`,
  which runs the real `scripts/node/install.sh` into a test root and needs `plutil`, `dscl` and
  macOS `stat`, is skipped in every pull request's checks and runs only on a Mac. A macOS job
  running `make check` would hold the installer to its tests where review happens. Promote when:
  CI minutes allow a macOS runner, or the foundation's pipeline offers one.
- **Splash with Qwen4 on the node** — Splash 1.9.1 loads the same `UD-Q4_K_M` file
  `config/node-qwen4.env` serves, with a 0.79 GB drafter; its release notes claim 299 tok/s of
  decode and 5,947 of prefill on a 32-core 36 GB M5 Max, against about 100 and 1,200 measured
  here on llama.cpp, and it releases its memory after ten idle minutes. Vendor figures, none
  taken here. It now takes `--port`, so 0063's forwarder is not needed. The owner deferred it
  on 2026-12-21, putting quality and memory before speed. Promote when: Qwen4's speed is what
  limits real work, or the owner asks; re-plan 0063 first, which was written for 1.0 and 27B.
- **A smaller Q4 of Qwen4** — ISTA-DASLab's GSQ-RCO `Q4_K_S` takes 19.4 GB on the GPU, against
  about 22 for `UD-Q4_K_M`, and its publisher scores it level with the unquantised model.
  Promote when: the node runs short of memory with the model loaded, and a
  suite exists that Qwen4 does not pass outright, to check the claim.
- **`screen.sh` fills with sixteen repeated words** — the ladder did too until it moved to
  `scripts/ladderfill.py`: a model with an n-gram table on disk is never made to read it, so
  a filled screen flatters its ingest. Promote when: a Qwen4 candidate is screened.
