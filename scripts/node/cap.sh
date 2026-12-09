#!/bin/bash
# Apply the node's GPU wired cap. Run as root at boot by com.localcode.gpucap, because
# `iogpu.wired_limit_mb` does not survive a reboot and the sysctl needs root. What runs is the
# root-owned copy scripts/node/install.sh puts under /usr/local/libexec/localcode, with the
# scripts this sources and execs beside it, so an edit here reaches the daemon only when
# install.sh is run again.
#
# The value is total memory less the machine file's reserve, computed here rather than
# written into the plist: the reserve is a measurement 0056 takes on the node, and a number
# copied into a property list is a second home for it.
# The system's own directories, before anything is looked up: root runs this, and a PATH it
# inherited could name a directory somebody else writes. Only a test, never as root, may put
# its stubs first.
PATH=/usr/bin:/bin:/usr/sbin:/sbin
if [ "$EUID" != 0 ] && [ -n "${LOCALCODE_TEST_PATH:-}" ]; then PATH="$LOCALCODE_TEST_PATH:$PATH"; fi
export PATH
set -euo pipefail
cd "$(dirname "$0")/../.."

# The node's own file, not the laptop's. A node that serves and nothing else keeps far less.
MACHINE="${MACHINE:-config/machine-m5max-36gb.json}"
export MACHINE

# shellcheck source=scripts/lib.sh
. scripts/lib.sh

# Both read into variables and checked before any arithmetic: a failure inside $(( )) is not
# an exit, and bash arithmetic runs what an array subscript in its operand substitutes.
memsize=$(sysctl -n hw.memsize)
reserve=$(reserve_gb)
for n in "$memsize" "$reserve"; do
  case "$n" in ''|*[!0-9]*) echo "cap: $n is not a whole number; the cap is left alone" >&2; exit 2 ;; esac
done
total_mb=$(( memsize / 1048576 ))
want=$(( total_mb - reserve * 1024 ))
exec ./scripts/gpuraise.sh "$want"
