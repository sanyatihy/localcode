---
id: 0069
title: Root runs only root-owned copies of localcode's daemon scripts
status: Submitted
created: 2026-12-07
submitted: 2026-12-07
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
  one home, so a missing file fails a test rather than a boot.
- **One machine file, named by both plists.** `com.localcode.gpucap` now names `MACHINE` as
  `com.localcode.link` does, pointing at the copy. On the node the default is the same file
  `cap.sh` read before, so the cap does not change; it stops being a second default.
- **A fixed LIBEXEC, built afresh under checked parents.** `LIBEXEC` is a literal, not an
  environment override. Every directory above it must be root's, unwritable by others by mode
  or ACL, and not a symlink, which refuses a `/usr/local` an Intel-era Homebrew took. The tree
  is built in a `mktemp` directory and renamed into place, so nothing in an old tree is
  trusted or chowned. Rejected: auditing the old tree in place, which trusts what it walks;
  and `/Library/PrivilegedHelperTools`, the `SMJobBless` convention rather than a script tree.
- **Root runs only the system's tools.** sudo here keeps the owner's PATH, so `install.sh`
  and each root script name `/bin/bash`, `install.sh` sets the system PATH first instead of
  evaluating `brew shellenv`, and both root plists pin `PATH`. Python runs with `-I`, since a
  bare `-c` imports from the working directory.
- **Root reads the owner's files as the owner, once.** Scripts, templates and the machine file
  are read with `sudo -u "$SUDO_USER"` into root's private staging tree, and those bytes are
  validated and installed. Rejected: validating the source and then copying it, which reads a
  path the owner can swap between the two.
- **Values are checked where root uses them.** `reserve_gb` must be an integer from 0 to 1024,
  the interface a bare interface name and the address IPv4, in `install.sh` and again in the
  scripts, because bash arithmetic runs a substitution in an array subscript.
- **The log directory is root's alone, and so is its parent.** launchd reopens each log by path
  at every launch, so `/Library/Logs` is checked like LIBEXEC's parents and refused if
  group-writable. A directory an earlier install gave the serving user is renamed aside whole,
  root's logs are fresh files every install, and `serve.log` is the serving user's. Rejected:
  refusing that old directory, which would refuse every node installed before this; and
  separate log directories, which move every log path the docs name.
- **The tests run `install.sh` itself.** `LOCALCODE_TEST_ROOT` writes everything under a
  directory, expects the caller's uid where root's is checked, skips launchd and is refused
  under root. Rejected: tests that render and copy on their own, which stayed green with
  `install.sh`'s logic reverted. What it cannot show is the privilege drop, which needs root.
- **Nothing inherited reaches root.** Each root script sets the system PATH first, and a test
  prefixes it through `LOCALCODE_TEST_PATH` only when `EUID` is not 0. Root's python runs
  under `env -i`. The caller is `SUDO_UID`, checked against `SUDO_USER`, and privileges drop
  by uid. Rejected: trusting sudo's environment, which here keeps the owner's PATH.
- **One install at a time, and an interrupted one recovered.** A lock directory beside
  LIBEXEC is held from staging to exit. Leftover staged or renamed-aside trees are removed and
  LIBEXEC rebuilt. Rejected: restoring the `.old` tree, which the rebuild replaces anyway.
- **`--link-only` refuses where the cap is installed.** Rejected: rebuilding with every
  installed daemon's files, which would also need the other plist's machine file.
- **The gate runs `go.mod`'s toolchain.** `make` exports `GOTOOLCHAIN` from `go.mod`, which
  works in CI, under `kit` and without mise. Rejected: a `mise.toml`, a second home for the
  version that only an activated shell reads.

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
- [x] install.sh reads the machine file and each copied script once, as the invoking user, and installs exactly the bytes it validated
- [x] A machine-file value root uses in arithmetic or as an argument is checked to be a bounded integer, an interface name or an IPv4 address first
- [x] link.sh, cap.sh, gpuraise.sh and gpulimit.sh export the system PATH before any lookup, and only a non-root test may prefix it
- [x] prepare.sh starts from /bin/bash and the system PATH, and looks Homebrew's binaries up as the serving user without running Homebrew's code as root
- [x] install.sh drops to the invoking user by a SUDO_UID that is numeric, non-zero and the SUDO_USER's own
- [x] Every python3 root runs is /usr/bin/python3 under env -i, with its values passed as arguments
- [x] The ACL check refuses a directory whose listing cannot be read
- [x] install.sh renders the plists in one pass, so a substituted value is never substituted again
- [x] install.sh --link-only refuses a machine whose cap daemon is installed
- [x] install.sh holds a lock while it stages and swaps, and recovers what an interrupted install left
- [x] Moving a serving-user-owned log directory aside reloads the serving daemon once, so the server writes to the new serve.log
- [x] A RESERVE_GB override is held to the same 0–1024 bound and returned in canonical decimal
- [x] BACKLOG holds installer tests on a macOS CI runner

## Log

- 2026-12-07: review round 1 added the boxes after the first two: gaps in how install.sh
  trusts the invoking environment and the filesystem, tests that did not run install.sh, and a
  gate that could not pass on the owner's Mac.
- 2026-12-07: review round 2 added the last eleven boxes: inherited PATH and environment
  reaching root, sudo's identity, single-pass rendering, a link-only run over a full install,
  concurrent and interrupted installs, the server's open log, and installer tests in CI.
