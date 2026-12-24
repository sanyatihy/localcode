---
id: 0077
title: localcode sets up no machine: mac-iac sets up the node, and localcode launches on it
status: Submitted
created: 2026-12-23
submitted: 2026-12-24
needs:
---

## Problem

`scripts/node/` prepares a Mac to serve: macOS levers, a GPU limit daemon, a serving daemon and
a bootstrap. Run by hand, its levers lapsed on the node, and mac-iac now sets SSH, the firewall
and power there too, one of them against `prepare.sh`. The owner decided mac-iac sets up the
whole node (its 0044) and localcode is a launcher. The observable result is that localcode holds
no machine setup and no daemon, the node serves on demand with mac-iac's settings alone, and
nothing here names a script that is gone.

## Non-goals

- The measurement tools: the scorer, harness comparison, replay, ladder and graded tasks stay
  until the owner decides whether they move to a repository of their own (BACKLOG).
- The serving configs, `scripts/serve.sh` and the machine files, which the launcher and the
  measurement tools read.

## Design

- **Removed:** `scripts/node/` whole (`prepare.sh`, `install.sh`, `bootstrap.sh`, `cap.sh`, its
  `serve.sh` and the two plists), `scripts/gpuraise.sh`, `scripts/install_test.go` and their
  tests and rows in README, TECH and `scripts/README.md`. README's node setup names mac-iac's 0044.
  `scripts/gpulimit.sh` stays, because the ladder reads the GPU limit it finds.
- **The launcher always starts and stops the server itself.** The serving daemon's switch,
  `serve.on`, and the checks for `com.localcode.serve` in `cmd/localcode` and `scripts/lib.sh` go.
  Rejected: keeping the switch for a daemon no machine installs.
- **This starts after mac-iac's 0044 has merged** and its daemon has raised the node's GPU limit
  after a restart, since the node then needs `com.localcode.gpucap` no more. The owner removes it
  with one sudo command the README gives, and a restart shows the limit still raised.

Files: `scripts/node/`, `scripts/gpuraise.sh`, `scripts/install_test.go`, `scripts/lib.sh`,
`scripts/stop.sh`, `cmd/localcode`, `runtimes/splash/setup.sh`, `scripts/README.md`, `README.md`,
`docs/TECH.md`.

## Tasks

- [x] `scripts/node/`, `scripts/gpuraise.sh` and `scripts/install_test.go` are gone, and the
      launcher and `scripts/lib.sh` start and stop the server with no daemon switch, covered by
      their tests
- [x] README, TECH and `scripts/README.md` say mac-iac sets up a node and localcode launches on
      it, with the command that removes a leftover localcode daemon
- [x] Review: VISION says setting up a node is mac-iac's, and TECH names the config the node
      serves
- [x] The node's `com.localcode.gpucap` is removed, and after a restart its GPU limit is still
      30,720 MiB from mac-iac's daemon and `localcode start` serves

## Log
