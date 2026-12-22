#!/usr/bin/env python3
"""Refuse what a public repository should not hold: keys, home directories, private addresses.

Reads every tracked file, and the messages of the commits not yet on origin/main, since those
are published too and cannot be edited afterwards. What it finds is printed cut short, because
this runs where its output is public as well.

It knows shapes and not names: an employer or a project in plain words is for the author to
see. Dependency-free and offline, as scripts/doclinks.py is.
"""

import ipaddress
import pathlib
import re
import subprocess
import sys

KEY = re.compile(
    r"\b(?:sk-(?:ant-)?[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|github_pat_\w{20,}|glpat-[\w-]{15,}"
    r"|xox[abprs]-[\w-]{10,}|AKIA[0-9A-Z]{16}|dop_v1_[0-9a-f]{20,}|cf[a-z]t_\w{20,}|hvs\.[\w-]{20,}"
    r"|hf_[A-Za-z0-9]{20,}|ops_[\w-]{40,})|-----BEGIN [A-Z ]*PRIVATE KEY-----")
HOME = re.compile(r"/(?:Users|home)/([A-Za-z0-9][A-Za-z0-9._-]*)")
IPV4 = re.compile(r"(?<![\w.])(\d{1,3}(?:\.\d{1,3}){3})(?![\w.]*\d)(/\d{1,2})?")
TAILNET = re.compile(r"\b[a-z0-9-]+\.ts\.net\b")

# Names nobody has: a stand-in in a test, a runner's own account.
PLACEHOLDER_HOMES = {"x", "you", "me", "user", "runner", "linuxbrew", "Shared"}
# Where a machine's address on the internet or a home network is not given away: loopback, and
# the ranges below, which this repository documents or uses as examples.
PRIVATE = [ipaddress.ip_network(n) for n in
           ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10")]
DOCUMENTED = [ipaddress.ip_network(n) for n in
              ("10.99.1.0/24",   # the Thunderbolt bridge between the laptop and the node, README
               "10.99.0.0/24",   # the retired cable between the laptop and the node, docs/data and 0056
               "10.0.0.5/32")]   # the example a sandbox rule is shown refusing, TECH


def private_address(text, mask):
    try:
        ip = ipaddress.ip_address(text)
        # A whole range, as 10.0.0.0/8 is, names no machine. An address with a mask does.
        if mask and int(mask[1:]) < 32 and ipaddress.ip_network(text + mask):
            return False
    except ValueError:
        if mask:
            return private_address(text, None)
        return False  # a version number with four parts, or an octet past 255
    return any(ip in n for n in PRIVATE) and not any(ip in n for n in DOCUMENTED)


def findings(text):
    """(what, line number, the match cut short) for everything in text."""
    for n, line in enumerate(text.splitlines(), 1):
        for m in KEY.finditer(line):
            yield "a key", n, m.group()[:6] + "…"
        for m in HOME.finditer(line):
            if m.group(1) not in PLACEHOLDER_HOMES:
                yield "a home directory", n, m.group()[:8] + "…"
        for m in IPV4.finditer(line):
            if private_address(m.group(1), m.group(2)):
                yield "a private address", n, m.group(1).split(".")[0] + ".…"
        for m in TAILNET.finditer(line):
            yield "a tailnet name", n, "….ts.net"


def git(*args):
    return subprocess.run(["git", *args], capture_output=True, text=True)


def main():
    root = pathlib.Path(git("rev-parse", "--show-toplevel").stdout.strip())
    bad = 0

    def report(where, text):
        nonlocal bad
        for what, n, shown in findings(text):
            bad += 1
            if bad <= 20:
                print(f"{where}:{n}: {what}: {shown}", file=sys.stderr)

    files = git("-C", str(root), "ls-files", "-z").stdout.split("\0")
    for name in filter(None, files):
        path = root / name
        if path.is_file():  # a file deleted and not yet committed is not there
            report(name, path.read_text(encoding="utf-8", errors="replace"))

    log = git("-C", str(root), "log", "--format=%h%x00%B%x01", "origin/main..HEAD")
    commits = [c.strip().split("\0", 1) for c in log.stdout.split("\x01") if c.strip()]
    for sha, message in commits:
        report(f"commit {sha}", message)
    messages = (f"{len(commits)} commit message(s)" if log.returncode == 0
                else "no commit messages, since there is no origin/main here")

    if bad:
        print(f"private: {bad} thing(s) a public repository should not hold. Write `<user>`, "
              "`~` or `<node>` instead; a key has to be replaced as well, once pushed", file=sys.stderr)
        sys.exit(1)
    print(f"private: {len(files) - 1} files and {messages} checked", file=sys.stderr)


if __name__ == "__main__":
    main()
