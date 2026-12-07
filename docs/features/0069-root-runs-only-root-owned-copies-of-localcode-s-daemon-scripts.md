---
id: 0069
title: Root runs only root-owned copies of localcode's daemon scripts
status: Draft
created: 2026-12-07
submitted:
needs:
---

## Problem

`com.localcode.link` and `com.localcode.gpucap` run as root, the link every 30 seconds, but
their programs, the scripts those source and exec, and the machine file they read lived in the
owner's checkout, as did their working directory. Anything running as the owner, agents
included, could edit one of those files and be run as root within a reconcile; the owner's
rule elsewhere is that root runs only root-owned files.

## Non-goals

- Moving `com.localcode.serve` out of the checkout. It runs as the serving user, which may
  already write the checkout, so a copy would protect nothing and would split what it serves
  from the configs it reads.
- Dropping root from the link or the cap. `ifconfig` setting an address and the
  `iogpu.wired_limit_mb` sysctl both need it.
- Guarding the developer directory `/usr/bin/python3` and `swift` resolve through. Only root
  can point `xcode-select` elsewhere, and on both Macs it is the root-owned Command Line Tools.

## Design

- **Copies, refreshed by `install.sh`.** `scripts/node/install.sh` copies what each root daemon
  runs, sources and execs, and the machine file, into `/usr/local/libexec/localcode` as
  root:wheel, and the plists name only those copies. Rerunning it after a pull is the one path
  from the repository to root, so an edit in the checkout does nothing until the owner
  reinstalls. Rejected: chowning the checkout to root, which breaks every `git pull` and every
  agent's worktree; and root-owning only the three scripts in place, since the directory
  above them stays the owner's and can swap them by rename.
- **The repository's layout under LIBEXEC.** The copies keep their relative paths, so
  `cd "$(dirname "$0")/../.."` and `./scripts/gpuraise.sh` resolve inside the copy and the
  scripts are unchanged. Rejected: a flattened directory with rewritten paths, a second
  layout for one daemon pair. The lists `LINK_FILES` and `CAP_FILES` in `install.sh` are the
  one home; `scripts/scripts_test.go` reads them and runs each daemon from a copy of exactly
  those, so a missing file fails a test rather than a boot.
- **One machine file, named by both plists.** `com.localcode.gpucap` now names `MACHINE` as
  `com.localcode.link` does, pointing at the copy. On the node the default is the same file
  `cap.sh` read before, so the cap does not change; it stops being a second default.
- **A fixed LIBEXEC whose ancestors are checked.** `LIBEXEC` is a literal, not an environment
  override. `install.sh` refuses a symlink in the path, or an ancestor that is not root's or
  is group- or world-writable, such as a `/usr/local` an Intel-era Homebrew took. Rejected:
  `/Library/PrivilegedHelperTools`, which is the `SMJobBless` convention, not a script tree.
- **Install-time root runs only the system's tools.** `install.sh` runs on
  `/usr/bin:/bin:/usr/sbin:/sbin` rather than evaluating `brew shellenv`, which ran the owner's
  `brew` as root and put the owner's `python3` first. Nothing it runs is Homebrew's. The machine
  file is read with `python3 -I`, since a bare `-c` imports from the checkout it runs in.
- **The log directory is root's alone.** It was the serving user's, so that user could leave a
  symlink or hard link where root's logs go. It is now root:wheel 755; a log that is not a
  plain file with one link is removed, and `serve.log` is pre-made for the serving user.
  Rejected: separate root and user log directories, which move every log path the docs name.
- **What the test enforces.** A plist with no `UserName` may name no absolute path outside
  `LIBEXEC` but its log, and each existing directory above `LIBEXEC` must be root's and not
  group- or world-writable on the machine running the test.

## Tasks

- [x] The link and cap daemons run root-owned copies under /usr/local/libexec/localcode, and a root daemon's plist naming any path outside them but its log fails the tests
- [x] Root's daemons log into a directory only root can write, with serve.log the one file the serving user owns
- [x] localcode's gate passes on this Mac: shellcheck 0.12's SC2337 lines are fed by here-strings, and `make` runs the toolchain go.mod names
- [x] install.sh and every script root runs start from /bin/bash and the system PATH, never the owner's
- [x] The tests run install.sh itself into a test root and check the plists and copies it writes
- [x] install.sh refuses a serving user whose uid is 0
- [x] A directory with an ACL granting write to anyone is refused like a writable one
- [x] install.sh builds LIBEXEC afresh in a verified parent and swaps it in, never changing ownership across an existing tree
- [x] install.sh refuses a symlinked or non-root log directory and gives root's logs fresh root-owned files
- [ ] install.sh reads the machine file and each copied script once, as the invoking user, and installs exactly the bytes it validated
- [ ] A machine-file value root uses in arithmetic or as an argument is checked to be a bounded integer, an interface name or an IPv4 address first

## Log

- 2026-12-07: review round 1 added the boxes after the first two: gaps in how install.sh
  trusts the invoking environment and the filesystem, tests that did not run install.sh, and a
  gate that could not pass on the owner's Mac.
