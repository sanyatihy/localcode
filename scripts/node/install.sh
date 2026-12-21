#!/bin/bash
# Install the node's three LaunchDaemons: the link address, the GPU cap as root at boot, and
# the server as the serving user with restart on failure.
#
# The plists beside this file are templates. The checkout path, the machine file, the serving
# user, that user's home and the serving PATH are substituted here rather than committed,
# because each is a fact about one machine and a committed one is wrong on the next.
#
# Root runs only root-owned files. The two daemons that run as root, the link and the cap,
# run copies this installs under LIBEXEC, with the machine file they read, rather than the
# checkout: the checkout is the owner's to write, and a root job reading it would hand root
# to anything running as the owner. Rerunning this after a pull is the only way a change in
# the repository reaches root. The server runs as the serving user, from the checkout.
#
#   sudo LOCALCODE_NODE=1 SERVE_USER=<user> ./scripts/node/install.sh
#   sudo MACHINE=config/machine.json ./scripts/node/install.sh --link-only
#   sudo LOCALCODE_NODE=1 ./scripts/node/install.sh --cap-only
#
# --link-only installs the link daemon and nothing else, which is what the laptop end of the
# cable needs: it loses its address on a replug too, and `networksetup` cannot manage that
# interface either. It is not a node's configuration, so it does not ask to be told it is one.

# The system's own tools only, before anything else is looked up: this runs as root, and sudo
# here keeps the owner's PATH, whose Homebrew prefix and the like belong to the owner — its
# python3, or `brew shellenv` itself, would be the owner's code run as root. /bin/bash in the
# first line for the same reason.
PATH=/usr/bin:/bin:/usr/sbin:/sbin
# Only a test, never as root, may put its stubs first.
if [ "$EUID" != 0 ] && [ -n "${LOCALCODE_TEST_PATH:-}" ]; then PATH="$LOCALCODE_TEST_PATH:$PATH"; fi
export PATH
set -euo pipefail
cd "$(dirname "$0")/../.."

# Fixed rather than read from the environment: where root's copies live is the guarantee,
# and every directory above it is checked to be root's before anything is copied there.
LIBEXEC=/usr/local/libexec/localcode
# What each root daemon runs, sources or execs, relative to the checkout and to LIBEXEC: the
# copies keep the repository's layout, so the scripts' own `cd "$(dirname "$0")/../.."`
# lands in LIBEXEC. scripts/scripts_test.go runs each daemon from a copy of exactly these.
LINK_FILES="scripts/node/link.sh"
CAP_FILES="scripts/node/cap.sh scripts/lib.sh scripts/gpuraise.sh scripts/gpulimit.sh"

# Which daemons this run installs. --cap-only is a Mac that raises the GPU cap at every boot
# and starts its server on demand: no serving daemon, and nothing bound beyond loopback.
LINK=1 CAP=1 SERVER=1
case "${1:-}" in
  --link-only) CAP=0 SERVER=0 ;;
  --cap-only) LINK=0 SERVER=0 ;;
  "") ;;
  *) echo "install: unknown argument: $1 (only --link-only or --cap-only)" >&2; exit 2 ;;
esac

# The full install takes over the machine: the GPU cap leaves the system side a node's
# reserve rather than a desk's, and the server starts at boot and is restarted when it fails.
# Neither belongs on a machine anyone works at, and neither is undone by a reboot. An address
# on an interface ruins nothing, so --link-only does not ask.
[ "$CAP" = 0 ] || [ "${LOCALCODE_NODE:-}" = "1" ] || {
  echo "install: this caps the GPU and serves the model at every boot, which is a dedicated node's" >&2
  echo "         configuration and would take over a machine somebody works at. Set LOCALCODE_NODE=1" >&2
  echo "         on the node to confirm that is what this machine is, or pass --link-only." >&2
  exit 2; }

# LOCALCODE_TEST_ROOT is scripts/scripts_test.go's: it runs this script without root, with
# every path it writes under that directory, the caller rather than root as the owner every
# check expects, and launchd left alone. What the plists say is unchanged by it, so the test
# reads what a real install writes. Refused under root, so a real install never takes it.
R="${LOCALCODE_TEST_ROOT:-}"
ROOT_UID=0
if [ -n "$R" ]; then
  [ "$(id -u)" != 0 ] || { echo "install: LOCALCODE_TEST_ROOT is for tests, never under root" >&2; exit 2; }
  case "$R" in /*) ;; *) echo "install: LOCALCODE_TEST_ROOT must be absolute" >&2; exit 2 ;; esac
  ROOT_UID=$(id -u)
else
  [ "$(id -u)" = "0" ] || { echo "install: writing /Library/LaunchDaemons needs root; run under sudo" >&2; exit 2; }
fi
# What this makes is readable by all and writable by its owner alone, whatever umask sudo kept.
umask 022
# Root's ownership, given where it is not a test's to give.
own() { [ -n "$R" ] || chown "$@"; }
# root_fault names why a directory is one anybody but root could change, and root_alone
# refuses it: a symlink or not a directory,
# not root's, group- or world-writable by its mode, or with an ACL entry allowing anyone a
# write, a delete or a chown. macOS stat shows no ACL; ls -le lists one entry a line.
root_fault() { # dir
  local uid mode listing
  if [ -L "$1" ] || [ ! -d "$1" ]; then echo "is a symlink or not a directory"; return 1; fi
  read -r uid mode <<<"$(stat -f '%u %Lp' "$1")"
  if [ "$uid" != "$ROOT_UID" ] || (( 8#$mode & 8#022 )); then
    echo "is not root's alone (uid $uid, mode $mode)"
    return 1
  fi
  # Read on its own, so a listing that fails refuses the directory rather than reading as one
  # with no ACL.
  # shellcheck disable=SC2012 # ls is the only reader of ACL entries; the name is not parsed
  if ! listing=$(ls -led "$1"); then echo "has an ACL that could not be read"; return 1; fi
  if grep -Eq ' allow .*(write|append|delete|add_file|add_subdirectory|chown)' <<<"$(sed 1d <<<"$listing")"; then
    echo "has an ACL that lets someone besides root change it"
    return 1
  fi
}
root_alone() { # dir
  local fault
  if ! fault=$(root_fault "$1"); then
    echo "install: $1 $fault, so root's files cannot depend on it" >&2
    exit 2
  fi
}
# ensure_root_dir makes a directory and whatever is missing above it, each made as root under
# a parent already checked, and refuses any of them that is not root's alone.
ensure_root_dir() { # dir
  if [ "$1" != / ] && [ "$1" != "$R" ]; then ensure_root_dir "$(dirname "$1")"; fi
  if [ ! -e "$1" ] && [ ! -L "$1" ]; then mkdir -m 755 "$1"; fi
  root_alone "$1"
}
# What a run that stops early leaves behind is removed: a half-built LIBEXEC, staged plists.
NEW_LIBEXEC=""
PLIST_STAGE=""
LOCK=""
cleanup() {
  [ -z "$NEW_LIBEXEC" ] || rm -rf "$NEW_LIBEXEC"
  [ -z "$PLIST_STAGE" ] || rm -rf "$PLIST_STAGE"
  [ -z "$LOCK" ] || rmdir "$LOCK"
}
trap cleanup EXIT
# render writes a plist from its template in one pass over the placeholders, so a value
# substituted in — a machine file named __PATH__.json, say — is never itself substituted.
render() { # template out
  /usr/bin/env -i /usr/bin/python3 -I - "$1" "$2" "$PWD" "$LIBEXEC" "$ROOT_MACHINE" \
    "$SERVE_USER" "$SERVE_HOME" "$SERVE_PATH" <<'PY'
import re, sys
template, out, *values = sys.argv[1:]
names = ("CHECKOUT", "LIBEXEC", "MACHINE", "USER", "HOME", "PATH")
by_name = dict(zip(names, values))
with open(template) as f:
    text = f.read()
text = re.sub("__(" + "|".join(names) + ")__", lambda m: by_name[m.group(1)], text)
with open(out, "w") as f:
    f.write(text)
PY
}
# A command run as another user, named by uid so no name lookup stands between this and the
# account; in a test the caller is that user already.
as_uid() { # uid cmd...
  local uid="$1"
  shift
  if [ -n "$R" ]; then "$@"; else sudo -u "#$uid" -- "$@"; fi
}

# A machine running the full install keeps it: --link-only builds LIBEXEC with the link's files
# alone, which would delete the cap's script and machine file from under its daemon.
if [ "$CAP" = 0 ] && [ -e "$R/Library/LaunchDaemons/com.localcode.gpucap.plist" ]; then
  echo "install: com.localcode.gpucap is installed here, so this machine takes the full install;" >&2
  echo "         run this without --link-only, with LOCALCODE_NODE=1" >&2
  exit 2
fi
# The same the other way: --cap-only would delete the link's script from under its daemon.
if [ "$LINK" = 0 ] && [ -e "$R/Library/LaunchDaemons/com.localcode.link.plist" ]; then
  echo "install: com.localcode.link is installed here, so --cap-only would drop the script it runs;" >&2
  echo "         run this without --cap-only, or remove that daemon first" >&2
  exit 2
fi

# What the caller named, read before the defaults below replace it: blanking these first is
# how SERVE_USER and SERVE_PATH were ignored whatever the command line said.
ASKED_USER="${SERVE_USER:-}"
ASKED_PATH="${SERVE_PATH:-}"
SERVE_USER=""
SERVE_HOME=""
SERVE_PATH=""
if [ "$SERVER" = 1 ]; then
  # SUDO_USER is who ran sudo, which on the node is the serving user. Named rather than
  # assumed when it is not: the daemon reads the weights out of this user's cache.
  SERVE_USER="${ASKED_USER:-${SUDO_USER:-}}"
  [ -n "$SERVE_USER" ] || { echo "install: name the serving user in SERVE_USER" >&2; exit 2; }
  # By uid, not by name: any account with uid 0 is root, and a server run as root would put
  # the checkout it runs from back in root's hands.
  serve_uid=$(id -u "$SERVE_USER" 2>/dev/null) || { echo "install: no such user: $SERVE_USER" >&2; exit 2; }
  [ "$serve_uid" != 0 ] || {
    echo "install: $SERVE_USER is uid 0, and the server never runs as root; name the serving user in SERVE_USER" >&2
    exit 2; }
  # cut rather than awk: a home with a space in it is read whole and then refused below,
  # where awk would have silently substituted its first word into the plist.
  SERVE_HOME=$(dscl . -read "/Users/$SERVE_USER" NFSHomeDirectory 2>/dev/null | cut -d' ' -f2-)
  [ -n "$SERVE_HOME" ] || { echo "install: no such user: $SERVE_USER" >&2; exit 2; }
  # launchd's own PATH carries no Homebrew, and llama-server is Homebrew's.
  SERVE_PATH="${ASKED_PATH:-/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin}"
fi

# Who ran sudo, as whom every file this copies out of the checkout is read: root reading it
# would follow a symlink the owner swapped in to a file only root may read, and publish it in
# a copy or a plist anyone can read. Read once, as the owner, into a directory only root can
# enter, and then only those bytes are checked and installed. The caller is sudo's own record,
# checked rather than trusted: SUDO_UID a number, not root's, and the uid of SUDO_USER. A test
# may give both, and is held to the same checks and to being that caller.
INVOKER_UID="${SUDO_UID:-}"
INVOKER_NAME="${SUDO_USER:-}"
if [ -n "$R" ]; then
  INVOKER_UID="${INVOKER_UID:-$(id -u)}"
  INVOKER_NAME="${INVOKER_NAME:-$(id -un)}"
fi
case "$INVOKER_UID" in
  ''|*[!0-9]*) echo "install: SUDO_UID is '$INVOKER_UID'; run this with sudo from the account that owns the checkout" >&2; exit 2 ;;
esac
if [ "$INVOKER_UID" = 0 ]; then
  echo "install: run this with sudo from the account that owns the checkout, not as root" >&2
  exit 2
fi
if [ -z "$INVOKER_NAME" ] || [ "$(id -u "$INVOKER_NAME" 2>/dev/null)" != "$INVOKER_UID" ]; then
  echo "install: SUDO_USER '$INVOKER_NAME' is not uid $INVOKER_UID, so who ran sudo is unclear" >&2
  exit 2
fi
if [ -n "$R" ] && [ "$INVOKER_UID" != "$(id -u)" ]; then
  echo "install: a test root reads as its caller, uid $(id -u), not $INVOKER_UID" >&2
  exit 2
fi

# The link is the machine file's, not this script's: scripts/node/link.sh reads it at every
# reconcile, from the root-owned copy the daemon's own environment names — which is how one
# daemon holds both ends of the cable. Its copy is named by its basename under LIBEXEC/config,
# so that name is held to a plain JSON file's.
MACHINE="${MACHINE:-config/machine-m5max-36gb.json}"
MACHINE_NAME=$(basename "$MACHINE")
case "$MACHINE_NAME" in
  .*|*[!A-Za-z0-9._-]*) echo "install: the machine file's name is not a plain file name: $MACHINE_NAME" >&2; exit 2 ;;
  *.json) ;;
  *) echo "install: the machine file is not a .json file: $MACHINE" >&2; exit 2 ;;
esac

# Each of these is substituted into XML, which takes some of these characters as syntax.
# Refusing is the fix: an escaper here would be a second parser, tested by nothing, standing
# between a boot and a served model.
for field in "checkout path=$PWD" "machine file=$MACHINE" "serving user=$SERVE_USER" \
             "home=$SERVE_HOME" "PATH=$SERVE_PATH"; do
  [ -n "${field#*=}" ] || continue   # unset in --link-only, and substituted into nothing
  case "${field#*=}" in
    *'|'*|*'&'*|*'<'*|*'>'*|*'"'*|*[[:space:]]*)
      echo "install: the ${field%%=*} holds a character XML reads as syntax: ${field#*=}" >&2
      exit 2 ;;
  esac
done

# Every directory root's files will live in is checked before anything is changed, so a
# refusal leaves the machine as it found it. The log directory's reasons are below.
LOGS="$R/Library/Logs/localcode"
ensure_root_dir "$(dirname "$LOGS")"
if [ -L "$LOGS" ] || { [ -e "$LOGS" ] && [ ! -d "$LOGS" ]; }; then
  echo "install: $LOGS is a symlink or not a directory; remove it, then run this again" >&2
  exit 2
fi

# Root's copies, before any plist names them. Every directory from / down to LIBEXEC's parent
# has to be root's alone, or a copy there is no safer than the checkout: an Intel-era Homebrew
# that took /usr/local is refused rather than written into. LIBEXEC itself is built afresh in
# a directory only root can enter and renamed into place, so nothing an earlier run, or anyone
# else, left in it is kept, and no ownership is changed across a tree this run did not make.
ensure_root_dir "$(dirname "$R$LIBEXEC")"
# One install at a time, from here to the end: two would stage and swap over each other. A
# directory made beside LIBEXEC, under a parent only root can write, so only an install holds
# it; the EXIT trap removes it, and one a killed install left is named rather than broken.
lock="$(dirname "$R$LIBEXEC")/.localcode.lock"
if ! mkdir "$lock" 2>/dev/null; then
  echo "install: $lock is held by another install; if none is running, one was killed:" >&2
  echo "         remove it with sudo rmdir $lock and run this again" >&2
  exit 2
fi
LOCK="$lock"
# What an interrupted install left: a staged tree it never renamed in, or the old tree it had
# renamed aside, which with no LIBEXEC is the moment between its two renames. Both are root's,
# under the lock, and rebuilt from the checkout below, so they are removed rather than reused.
for left in "$(dirname "$R$LIBEXEC")"/.localcode.?????? "$(dirname "$R$LIBEXEC")"/.localcode.??????.old; do
  [ -e "$left" ] || [ -L "$left" ] || continue
  [ -e "$R$LIBEXEC" ] || echo "install: $R$LIBEXEC is missing; an install was interrupted, and this rebuilds it" >&2
  rm -rf "$left"
  echo "install: removed $left, left by an interrupted install" >&2
done
if [ -L "$R$LIBEXEC" ] || { [ -e "$R$LIBEXEC" ] && [ ! -d "$R$LIBEXEC" ]; }; then
  echo "install: $R$LIBEXEC is a symlink or not a directory; remove it, then run this again" >&2
  exit 2
fi
NEW_LIBEXEC=$(mktemp -d "$(dirname "$R$LIBEXEC")/.localcode.XXXXXX")
root_files=""
[ "$LINK" = 0 ] || root_files="$LINK_FILES"
[ "$CAP" = 0 ] || root_files="$root_files $CAP_FILES"
for f in $root_files; do
  mkdir -p "$NEW_LIBEXEC/$(dirname "$f")"
  mode=644
  if [ -x "$f" ]; then mode=755; fi
  as_uid "$INVOKER_UID" cat -- "$f" > "$NEW_LIBEXEC/$f"
  chmod "$mode" "$NEW_LIBEXEC/$f"
done
ROOT_MACHINE="$LIBEXEC/config/$MACHINE_NAME"
mkdir -p "$NEW_LIBEXEC/config"
as_uid "$INVOKER_UID" cat -- "$MACHINE" > "$NEW_LIBEXEC/config/$MACHINE_NAME"
chmod 644 "$NEW_LIBEXEC/config/$MACHINE_NAME"
# The bytes just copied, which are the ones installed, are checked for what root does with
# them, to fail now rather than in a log nobody is watching: link.sh hands the interface and
# address to ifconfig, and cap.sh does arithmetic with reserve_gb, which the cap needs. Both
# scripts check again, since this is not the only way a file reaches them. -I because the
# working directory, the checkout, would otherwise come first on root's import path; env -i
# because Apple's python3 is a shim that DEVELOPER_DIR and its like redirect.
link=$(/usr/bin/env -i /usr/bin/python3 -I - "$NEW_LIBEXEC/config/$MACHINE_NAME" "$MACHINE" "$(( 1 - CAP ))" <<'PY'
import ipaddress, json, re, sys
copy, name, link_only = sys.argv[1], sys.argv[2], sys.argv[3] == "1"
try:
    m = json.load(open(copy))
    iface, addr = m["link_interface"], m["link_address"]
    if not isinstance(iface, str) or not re.fullmatch(r"[a-z][a-z0-9]{0,14}", iface):
        raise ValueError(f"link_interface {iface!r} is not an interface name")
    if not isinstance(addr, str):
        raise ValueError(f"link_address {addr!r} is not an address")
    ipaddress.IPv4Address(addr)
    if not link_only or "reserve_gb" in m:
        r = m["reserve_gb"]
        if type(r) is not int or not 0 <= r <= 1024:
            raise ValueError(f"reserve_gb {r!r} is not a whole number of GiB from 0 to 1024")
    print(iface, addr)
except (OSError, ValueError, KeyError, TypeError) as e:
    sys.exit(f"install: {name}: refused ({e})")
PY
)
read -r LINK_IF LINK_ADDR <<<"$link"
own -R root:wheel "$NEW_LIBEXEC"
chmod 755 "$NEW_LIBEXEC"
# Two renames, not one: the link's reconcile in between finds no script and fails once.
OLD_LIBEXEC=""
if [ -e "$R$LIBEXEC" ]; then
  OLD_LIBEXEC="$NEW_LIBEXEC.old"
  mv "$R$LIBEXEC" "$OLD_LIBEXEC"
fi
mv "$NEW_LIBEXEC" "$R$LIBEXEC"
NEW_LIBEXEC=""
[ -z "$OLD_LIBEXEC" ] || rm -rf "$OLD_LIBEXEC"
echo "install: root's copies of $root_files and $MACHINE are in $LIBEXEC" >&2

# The daemons write here as two different users, and launchd opens each log by its path at
# every launch, as root for the link and the cap. So the directory and every one above it are
# root's alone: one the serving user owned, or could rename, let that user put a symlink or a
# hard link where link.log or gpucap.log goes, and root's output would be appended to whatever
# it named. /Library/Logs is checked rather than assumed: where it is group-writable, as it
# may be for admin, this refuses rather than writes there.
# An earlier install gave the directory to the serving user, and one anybody else could change
# is no better. Its parent is root's alone, so it is renamed aside whole, never walked, and a
# fresh one made in its place. A running server still writes to the serve.log it opened in
# the old one, so the serving daemon is reloaded once below.
SERVE_RELOAD=0
if [ -d "$LOGS" ] && ! fault=$(root_fault "$LOGS"); then
  aside="$LOGS.before-$(date +%Y%m%d%H%M%S)"
  mv "$LOGS" "$aside"
  echo "install: $LOGS $fault; moved it to $aside" >&2
  [ "$SERVER" = 0 ] || SERVE_RELOAD=1
fi
[ -d "$LOGS" ] || mkdir -m 755 "$LOGS"
own root:wheel "$LOGS"
root_alone "$LOGS"
# Root's logs are fresh files every install: one kept could be the serving user's from when
# the directory was theirs, held open by them, or a link to something else.
root_logs=""
[ "$LINK" = 0 ] || root_logs="link.log"
[ "$CAP" = 0 ] || root_logs="$root_logs gpucap.log"
for log in $root_logs serve.log; do
  if [ -d "$LOGS/$log" ] && [ ! -L "$LOGS/$log" ]; then
    echo "install: $LOGS/$log is a directory; remove it, then run this again" >&2
    exit 2
  fi
done
for log in $root_logs; do
  rm -f "$LOGS/$log"
  : > "$LOGS/$log"
  own root:wheel "$LOGS/$log"
done
# The server's log is the one file the serving user owns here, made because that user cannot
# create one. Kept across installs when it is a plain file with one link, because a server
# left running writes to the one it opened.
if [ "$SERVER" = 1 ]; then
  log="$LOGS/serve.log"
  if [ -L "$log" ] || { [ -e "$log" ] && { [ ! -f "$log" ] || [ "$(stat -f %l "$log")" != 1 ]; }; }; then
    rm -f "$log"
    echo "install: removed $log, which was not a plain file with one link" >&2
  fi
  [ -e "$log" ] || : > "$log"
  own -h "$SERVE_USER" "$log"
fi


# Whether the server is installed here for the first time, read before the plist is
# rewritten. A node whose installed plist already names the switch (0061) has been through
# this, so an absent switch there is the owner having stopped the server and creating one
# would start a node that is stopped on purpose.
SERVE_SWITCH=""
FIRST_SERVE_INSTALL=0
if [ "$SERVER" = 1 ]; then
  SERVE_SWITCH="$SERVE_HOME/.local/state/localcode/serve.on"
  grep -qF "$SERVE_SWITCH" "$R/Library/LaunchDaemons/com.localcode.serve.plist" 2>/dev/null ||
    FIRST_SERVE_INSTALL=1
fi

# Before any plist is written, not after the bootstrap: a run that wrote the new plist and
# then failed left a node whose rerun read that plist as "installed before" and never made a
# switch, which is a node that does not serve and does not say why. Seen on the first node.
#
# Created as the serving user rather than as root, even though this runs under sudo: what it
# buys is a stop that needs no password, and a root-owned file is one only root can remove.
if [ "$FIRST_SERVE_INSTALL" = 1 ]; then
  as_uid "$serve_uid" mkdir -p "$(dirname "$R$SERVE_SWITCH")"
  as_uid "$serve_uid" touch "$R$SERVE_SWITCH"
  echo "install: the serving switch is $SERVE_SWITCH; removing it stops the server" >&2
fi

# The link first: an address the laptop can reach is what makes a failure of either of the
# others visible from anywhere but the node's own console, which it does not have.
LABELS=""
[ "$LINK" = 0 ] || LABELS="com.localcode.link"
[ "$CAP" = 0 ] || LABELS="$LABELS com.localcode.gpucap"
[ "$SERVER" = 0 ] || LABELS="$LABELS com.localcode.serve"

[ -z "$R" ] || mkdir -p "$R/Library/LaunchDaemons"
PLIST_STAGE=$(mktemp -d /tmp/localcode-plist.XXXXXX)
for label in $LABELS; do
  src="scripts/node/$label.plist"
  dst="$R/Library/LaunchDaemons/$label.plist"
  tmp="$PLIST_STAGE/$label.plist"
  as_uid "$INVOKER_UID" cat -- "$src" > "$PLIST_STAGE/$label.template"
  render "$PLIST_STAGE/$label.template" "$tmp"
  # Rendered and compared before anything is written: rewriting an identical plist and
  # bootstrapping it again would restart the server on every run of this script, which is a
  # loaded model dropped for nothing. The one exception is a server whose log moved: it is
  # reloaded once, which leaves its switch, and so whether it serves, as it was.
  reload=0
  [ "$label" != com.localcode.serve ] || reload="$SERVE_RELOAD"
  # A daemon that is not loaded has no server holding the old log open.
  if [ "$reload" = 1 ] && [ -z "$R" ] && ! launchctl print "system/$label" >/dev/null 2>&1; then
    reload=0
  fi
  if [ -n "$R" ]; then
    mv "$tmp" "$dst"
    [ "$reload" = 0 ] || echo "install: reloading $label so the server writes to the new serve.log (a test root: launchd untouched)" >&2
    continue
  fi
  if [ -f "$dst" ] && cmp -s "$tmp" "$dst" && [ "$reload" = 0 ]; then
    rm -f "$tmp"
    if launchctl print "system/$label" >/dev/null 2>&1; then
      echo "install: $label unchanged and loaded" >&2
    else
      launchctl bootstrap system "$dst"
      echo "install: $label unchanged, loaded it" >&2
    fi
    continue
  fi
  [ "$reload" = 0 ] || echo "install: reloading $label so the server writes to the new serve.log" >&2
  mv "$tmp" "$dst"
  chown root:wheel "$dst"
  chmod 644 "$dst"
  # Bootstrapping over a loaded service fails, and a reinstall is the usual case.
  launchctl bootout "system/$label" >/dev/null 2>&1 || true
  # A server holding 20 GB is still exiting when bootout returns, and a bootstrap over a
  # service that is not gone yet fails with an I/O error.
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30; do
    launchctl print "system/$label" >/dev/null 2>&1 || break
    sleep 1
  done
  launchctl bootstrap system "$dst"
  echo "install: installed $dst" >&2
done

[ "$LINK" = 0 ] || echo "install: the link is $LINK_IF at $LINK_ADDR, from $ROOT_MACHINE; it reconciles every 30 s" >&2
[ "$CAP" = 0 ] || echo "install: the cap applies at boot; check /Library/Logs/localcode/gpucap.log now" >&2
[ "$SERVER" = 0 ] || echo "install: the server logs to /Library/Logs/localcode/serve.log" >&2
