---
id: 0078
title: A local model's session is sandboxed and kept from destructive commands unless the owner says otherwise
status: Draft
created: 2026-12-23
submitted:
needs:
---

## Problem

Qwen4 is not a frontier model, and when it is stuck it flails: on the first day, Codex on Qwen4
ran `env` and printed every key in the shell. Keys are now hidden from every harness (0074), but
`localcode claude`, `pi` and `codex` still run unconfined unless `-sandbox` is typed, with the
project's uncommitted work, the remotes, Docker and `sudo` within reach, and Claude Code's auto
mode cannot check a local model at all. The owner runs Qwen4 on the node from Rex, and now and
then from the laptop. The observable result is that a plain `localcode <harness>` is confined,
and a listed destructive command is refused in all three harnesses, unless the owner asks
otherwise for that session.

## Non-goals

- Worktrees per session. kit manages them.
- Isolation in a container or a separate macOS user, which costs more friction than flailing
  calls for; revisited only if a listed gap cannot be closed.
- Changing any harness's own settings. Everything is passed for the one session, as today.

## Design

- **The sandbox is the default.** `localcode <harness>` runs under the profile `-sandbox` gives
  today: writes only to the project, temporary directories and caches, and the credential roots
  unreadable. `-unconfined` runs it as it is run now, and says so on stderr. Rejected: keeping it
  opt-in, which is how it went unused.
- **The network stays open inside.** Search and dependency fetches need it, and the keys it
  could leak are not in the environment. `-offline` closes it, as `-sandbox` without `-net` does
  today. Rejected: closed by default, which breaks most real work for little gained.
- **Claude Code opens in accept-edits mode** when the owner names no `--permission-mode`. Auto
  mode's check runs on Anthropic's side and never reaches a local model, so it fails every
  action; the default mode asks before every edit.
- **One list of refused commands**, in `internal/harness`: `git push`, `git reset --hard`,
  `git clean`, `git checkout --` and `git restore` without `--staged`, `git stash drop` and
  `clear`, `git worktree remove`, `sudo`, `launchctl`, and `docker run` and `exec`. Each harness
  gets it as wrapper commands put first on its `PATH` inside the sandbox, which refuse a listed
  form with a message naming it and run the real command otherwise, and Claude Code gets it as its
  own deny rules as well. Rejected: each harness's own rules alone, since Pi has none and Codex
  keeps its rules in the owner's configuration. A wrapper stops a model that types `git`, not
  one that types `/usr/bin/git`; the sandbox is what holds against that.
- **Two gaps are tested and closed:** whether a sandboxed harness can reach Docker's socket, and
  whether git can push through the macOS keychain with the keys hidden. Each that it can is
  denied in the profile, with what that breaks recorded in TECH.

Files: `cmd/localcode`, `internal/harness`, `harness/README.md`, `README.md`, `docs/TECH.md`.

## Tasks

- [x] `localcode <harness>` is sandboxed unless `-unconfined` is given, the network is open
      unless `-offline` is given, and the launcher's tests cover both ways
- [x] Claude Code opens in accept-edits mode when the owner names no permission mode
- [x] Each listed command is refused in Claude Code, Pi and Codex on the node, and an unlisted
      form of the same command runs
- [ ] A sandboxed harness on the node can neither reach Docker's socket nor push through the
      keychain, or TECH records which it can and why that stays
- [ ] README and TECH describe the defaults, the list and the ways out

## Log
