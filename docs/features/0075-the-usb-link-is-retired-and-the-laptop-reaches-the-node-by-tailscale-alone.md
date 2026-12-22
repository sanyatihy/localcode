---
id: 0075
title: The USB link is retired, and the laptop reaches the node by Tailscale alone
status: Draft
created: 2026-12-22
submitted:
needs:
---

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

- **The link is removed, not left dormant.** No machine of the owner's runs it, and a daemon
  nobody runs still costs a root-owned copy, a test and setup steps. Rejected: keeping it for a
  cable that might return, which Tailscale already covers.
- **What goes:** `link.sh`, its plist template, `install.sh --link-only` and its link daemon,
  `bootstrap.sh`'s link step, and the `link_interface` and `link_address` fields of both machine
  files. `install.sh` with no argument installs the cap and the server, as the node has them.
- **The laptop's installed daemon is removed by one command the owner runs with sudo**, given
  in README. Rejected: an installer that deletes daemons it no longer knows, a new power over
  root-owned files that one removal does not justify.

Files: `scripts/node/{install.sh,bootstrap.sh,link.sh,com.localcode.link.plist}`,
`scripts/install_test.go`, `config/machine.json`, `config/machine-m5max-36gb.json`,
`config/README.md`, `README.md`, `docs/TECH.md`.

## Tasks

- [x] `link.sh`, its plist, `--link-only`, the link daemon in `install.sh`, `bootstrap.sh`'s link
      step and the machine files' link fields are gone, and `scripts/install_test.go` covers the
      install that remains
- [x] README and TECH describe reaching the node by Tailscale alone, with the one command that
      removes an installed link daemon
- [x] Review: the installer refuses over a link daemon it would break, `--cap-only` over a
      serving daemon it would leave running, and more than one argument
- [ ] The laptop's `com.localcode.link` is removed, and neither machine lists a link daemon

## Log
