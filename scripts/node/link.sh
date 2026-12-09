#!/bin/bash
# Hold the node's end of the USB link to the laptop. Run at boot and every 30 s by
# com.localcode.link, as root — from the root-owned copy scripts/node/install.sh puts under
# /usr/local/libexec/localcode, never from the checkout, so an edit here reaches the daemon
# only when install.sh is run again.
#
# It reconciles rather than applies once: `ifconfig` loses the address on a replug as well as
# on a reboot, and a job that ran at load has no way to notice. Nothing is logged when the
# address is already there, because this runs twice a minute forever.
# The system's own directories, before anything is looked up: root runs this, and a PATH it
# inherited could name a directory somebody else writes. Only a test, never as root, may put
# its stubs first.
PATH=/usr/bin:/bin:/usr/sbin:/sbin
if [ "$EUID" != 0 ] && [ -n "${LOCALCODE_TEST_PATH:-}" ]; then PATH="$LOCALCODE_TEST_PATH:$PATH"; fi
export PATH
set -euo pipefail
cd "$(dirname "$0")/../.."

MACHINE="${MACHINE:-config/machine-m5max-36gb.json}"
NETMASK="${NETMASK:-255.255.255.0}"

# Assigned first, then split: a here-string from a failed substitution still reads as one
# empty line, which would take an unset interface to ifconfig instead of stopping here.
#
# Both go to ifconfig as root, so the interface has to be an interface's name and the address
# an IPv4 address, not an option or a second word.
#
# Apple's python3 is a shim that DEVELOPER_DIR and its like redirect, so it runs under env -i
# with the file passed as an argument.
link=$(/usr/bin/env -i /usr/bin/python3 -I -c '
import ipaddress, json, re, sys
path = sys.argv[1]
try:
    m = json.load(open(path))
    iface, addr = m["link_interface"], m["link_address"]
    if not isinstance(iface, str) or not re.fullmatch(r"[a-z][a-z0-9]{0,14}", iface):
        raise ValueError(f"link_interface {iface!r} is not an interface name")
    if not isinstance(addr, str):
        raise ValueError(f"link_address {addr!r} is not an address")
    ipaddress.IPv4Address(addr)
    print(iface, addr)
except (OSError, ValueError, KeyError, TypeError) as e:
    sys.exit(f"{path}: no link to read ({e})")' "$MACHINE")
read -r iface addr <<<"$link"

# The cable is out: there is no interface to configure and nothing to report. Saying so
# twice a minute would fill the log with the normal state of an unplugged machine.
ifconfig "$iface" >/dev/null 2>&1 || exit 0

grep -qF "inet $addr " <<<"$(ifconfig "$iface")" && exit 0

ifconfig "$iface" inet "$addr" netmask "$NETMASK"
echo "link: $iface set to $addr" >&2
