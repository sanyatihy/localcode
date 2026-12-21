---
id: 0071
title: The raised GPU limit survives a restart on a Mac that serves on demand
status: Submitted
created: 2026-12-21
submitted: 2026-12-21
needs:
---

## Problem

The owner's node now does other work and starts Qwen4 on demand, at a context that wants the
GPU cap raised to 30,720 MiB. A restart undoes the raise. The only thing that reapplies it is
the full node install, which also serves a model from boot on every interface. The result to
see: after a restart the cap reads 30,720 MiB, no server is running and port 8081 is closed.

## Non-goals

- The roles of 0067. `--cap-only` is one flag beside `--link-only`, and a role can call it.
- A new reserve. 6 GiB is the dedicated node's, and the owner chose 30,720 MiB knowing that.
  0068's desk reserve still has to be measured.

## Design

- **A flag, not a role.** `install.sh --cap-only` installs `com.localcode.gpucap` from the
  same root-owned copies the full install makes. Rejected: a role file now, which is 0067's
  and carries the revert and the bootstrap with it.
- **It asks first.** It needs `LOCALCODE_NODE=1`, as the full install does, because the cap
  leaves the system 6 GiB on a Mac somebody may be working at.
- **It never strands a daemon.** Root's copies are rebuilt whole on each install, so it
  refuses a machine with the link installed, whose script it would drop.
- **An unread cap refuses a raise.** `gpuraise.sh` took an empty reading for a low cap and
  raised unchecked. Run as root at every boot, that check has to fail closed.
- **What it leaves of 0068.** That plan's workstation role still installs the cap with a
  measured reserve; this gives it the installer mode to do it with.

## Tasks

- [x] `install.sh --cap-only` installs the GPU cap's daemon and nothing that serves or listens
- [x] `gpuraise.sh` refuses a raise when the cap cannot be read, rather than raising unchecked

## Log

