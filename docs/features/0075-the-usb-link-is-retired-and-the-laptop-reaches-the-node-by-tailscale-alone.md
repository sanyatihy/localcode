---
id: 0075
title: The USB link is retired, and the laptop reaches the node by Tailscale alone
status: Draft
created: 2026-12-22
submitted:
needs:
---

<!-- A feature is one coherent, reviewable improvement. Addition, removal, security,
     reliability, performance and cost reductions all qualify. Prefer a substantial
     outcome with implementation steps as tasks. Split for independent value, distinct
     approval decisions or reviewability, not by code layer or agent count.
     Name the benefit and an observable result before choosing implementation tasks. -->

<!-- List prerequisite ids in `needs:` only when this work cannot start until their
     implementation is merged. Leave it empty for independent work.
     Depend on an API, schema or decision you must build on. Shared files alone do not
     create a dependency; incompatible decisions or a shared number allocation can.
     `status: Submitted` on a working branch records a submission, not integration. -->


## Problem

The laptop reaches the node over Tailscale, and the USB link between them is dead: the
laptop has no `en14`, its `com.localcode.link` daemon is installed and not running, and the
node has none. Yet the link is still code, a daemon template, two machine-file fields, an
install mode, a bootstrap step, and the first steps of README and TECH, so a reader setting
up a laptop is told to install it. The observable result is that nothing names the link any
more, and the laptop holds no localcode daemon.

## Non-goals

- Changing how the endpoint is reached. `~/.config/localcode/endpoint` and `ssh` already name
  the node's Tailscale address, and README describes that.
- The node's GPU cap daemon, which 0071 keeps and the node runs.

## Design

The link is removed rather than left dormant: no machine of the owner's runs it, and a
daemon nobody runs still costs a root-owned copy, a test and setup steps. `link.sh`, its plist
template, `install.sh --link-only` and its `LINK` daemon, `bootstrap.sh`'s link step, and the
`link_interface` and `link_address` fields of both machine files go. `install.sh` with no
argument installs the cap and the server, as it does on the node today without the link.

The laptop's installed daemon is removed by a command the owner runs once with sudo, given in
README and run on the laptop as the last task; it is a root-owned file, and an install script
that deletes daemons it no longer knows would be a new power the repository does not need.

Files: `scripts/node/{install.sh,bootstrap.sh,link.sh,com.localcode.link.plist}`,
`scripts/install_test.go`, `config/machine.json`, `config/machine-m5max-36gb.json`,
`config/README.md`, `README.md`, `docs/TECH.md`.

## Tasks

- [ ] `link.sh`, its plist, `--link-only`, the link daemon in `install.sh`, `bootstrap.sh`'s link
      step and the machine files' link fields are gone, and `scripts/install_test.go` covers the
      install that remains
- [ ] README and TECH describe reaching the node by Tailscale alone, with the one command that
      removes an installed link daemon
- [ ] The laptop's `com.localcode.link` is removed, and neither machine lists a link daemon

## Log
