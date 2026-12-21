---
id: 0074
title: A laptop starts and uses the node's model on demand, and a sandboxed agent cannot read ~/.zshrc
status: Submitted
created: 2026-12-21
submitted: 2026-12-21
needs:
---

## Problem

The owner's laptop runs no model and uses the node's. Opening a harness there failed three ways:
localcode insisted on loopback port 8081, which another program held; a model that was down
could not be started over ssh; and Codex sent an effort Qwen4 refuses. In testing it, a session
also printed keys the owner's shell exports. The result to see: with the node's model down,
`localcode claude` on the laptop starts it and answers, and a confined session cannot open the
file those keys are written in.

## Non-goals

- Taking the keys out of `~/.zshrc`. That is mac-iac's, and it is what would keep them from an
  agent that is not opened through localcode.
- Stopping the model when a session ends. That is 0068's.
- Search for Codex. It listed the server it was given and never called it.
- Authentication on the endpoint. Who reaches it is the tailnet's rules to say.

## Design

- **Started where it is served.** A login in `~/.config/localcode/ssh` is the owner saying the
  machine is theirs to start, as it already was for `stop`. That machine picks its own config,
  so `-config` for a remote model is refused instead of dropped.
- **`start` beside `serve`.** `serve` keeps the terminal; `start` returns once the model
  answers, which is what another machine needs. Rejected: `serve` meaning one thing here and
  another over ssh.
- **Direct unless confined.** Only a sandbox needs the model on loopback, and then any free port
  will do, since each harness is told its address.
- **`~/.zshrc` joins the refused reads.** It is a file a tool might want, unlike the others, and
  all three harnesses work without it. A link is refused at its target too, because seatbelt
  matches resolved paths.
- **Keys are held back by name.** Read broadly, with a file to let one through, because one
  dropped by mistake is named once and one passed by mistake is in a transcript. Rejected: a
  list of known keys, which the next one is not on.
- **Codex reads `~/.zshrc` no more.** Its shell snapshot brought the keys back into an
  environment started empty, so it is switched off for the session.
- **Codex loses its search.** A session told to use it went through the machine for another
  way, and printed the environment while looking.

## Tasks

- [x] Opening a harness on another machine's endpoint starts the model there when it is down, and reaches it directly
- [x] `localcode start` brings the model up in the background, also from a shell with no Homebrew on its PATH
- [x] Codex asks Qwen4 for an effort it has, and is given no search it cannot call
- [x] `-sandbox` refuses reads of `~/.zshrc` and of the file it links to
- [x] No harness is given a variable that looks like a credential, however it is started, unless
      `~/.config/localcode/pass-env` names it

## Log
- 2026-12-21 · Hiding exported variables was a non-goal when this was first submitted. The owner
  then asked for it, and it joined before review.
