---
id: 0072
title: localcode serves the model and starts any harness on it, and runs none of its own
status: Draft
created: 2026-12-21
submitted:
needs:
---

## Problem

localcode runs agents in budgeted sessions that hand off to one another, which made a
49,152-token window workable. Qwen4 serves 262,144, and the handoff now costs more than it
gives: on one task of several files a localcode run generated 22,058 tokens in 271 s where
Claude Code alone generated 7,889 in 113 s, with one reply reasoning about the handoff for
15,099. The result to see: `localcode claude`, `localcode pi` and `localcode codex` each start
the model if it is down and open that harness on it, unchanged.

## Non-goals

- Another harness. Claude Code, Pi and Codex own their sessions, context and compaction.
- The comparison of those three, which is 0070's.
- Rewriting history. Old rows, their tables in TECH and the features behind them stay.

## Design

- **What stays.** `serve`, `stop`, `status`, the endpoint file, remote control over SSH and
  the proxy that puts another Mac's model on this one's loopback.
- **What is new.** `localcode <harness> [args]` starts the server if nothing answers, sets
  the harness's own configuration for that process alone, and execs it with the arguments
  untouched. Context and model id come from the running server. Nothing is written to the
  user's harness settings, so a plain `claude` keeps its subscription.
- **What goes.** Chains, handoffs, budgets, the tool-call gate and its hooks, the session
  account, `-continue`, `-resume`, `-fork`, `-sessions`, `-ceiling` and `-calls`: 0022, 0023,
  0025, 0027, 0036, 0038 and 0039's outcomes. `chainrun.sh`, its fixture and `cmd/prefixlog` go with
  them; 0070's replay takes over what they measured.
- **The sandbox is an option.** `localcode -sandbox <harness>` holds a session's writes to its
  project and its network to loopback, as sessions are held today; `-net` still opens the
  network. It is off by default, because each harness asks for itself when somebody watches.
  Rejected: dropping it, since Pi documents that it has none and the node runs agents unwatched.
- **A removed flag says so.** It exits 2 and names the harness's own way to do it, rather
  than reading as a prompt.
- **One long job first.** Compaction by Claude Code on this model is untested. Before anything
  is deleted, one job that outgrows 262,144 tokens is run through it unattended. If it loses
  the work, the plan returns to the owner.
- **Overlap.** 0068's first task has the launcher stop the server when the session ends; it
  is written for this launcher instead, once this merges. 0066's reserve setting goes.

Changed: `cmd/localcode`, `internal/chain`, `internal/transcript`, `internal/harness`,
`harness`, `scripts`, `README.md`, `docs/VISION.md`, `docs/TECH.md`.

## Tasks

- [ ] A job that outgrows the served context finishes through Claude Code's own compaction on
      Qwen4, unattended, and TECH records what it cost
- [ ] `localcode claude`, `localcode pi` and `localcode codex` start the model and open the
      harness on it, with and without `-sandbox`, covered by tests, and each completes a task
      on the node
- [ ] Chains, budgets, hooks and their flags are gone, a removed flag names its replacement,
      and the scripts and packages only they used go too
- [ ] VISION, README and TECH describe a launcher, and VISION's paragraph on the driver goes

## Open questions

- [x] 2026-12-21 · Does the sandbox go with the sessions it wraps? Answered 2026-12-21: it
      stays as an option, off by default (Design).

## Log
