#!/usr/bin/env python3
"""Print one ladder cell's fill request: this repository's own text, cut to a token count.

Real text rather than words drawn from a short list. A model with an n-gram table read from
disk (Qwen4) looks up every bigram and trigram of the prompt, and sixteen words make only a
few thousand of them: such a fill never leaves the page cache and reports an ingest rate no
session gets.

    ladderfill.py <endpoint> <tokens> <slot>
"""
import json
import pathlib
import sys
import urllib.error
import urllib.request

ASK = "\n\nSummarise the text above in about 150 words."
CHARS_PER_TOKEN = 3.0  # for a server with no /tokenize; low, so the guess underfills


def corpus(root):
    files = [p for d in ("docs", "cmd", "internal", "scripts") for p in sorted((root / d).rglob("*"))
             if p.suffix in (".md", ".go", ".sh", ".py")]
    return "\n".join(p.read_text(encoding="utf-8") for p in files)


def count(endpoint, text):
    """The served tokeniser's count, or None where the server has no such route."""
    req = urllib.request.Request(endpoint + "/tokenize", json.dumps({"content": text}).encode(),
                                 {"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=120) as r:
            return len(json.load(r)["tokens"])
    except (urllib.error.HTTPError, ValueError, KeyError):
        return None


def fill(endpoint, target, slot, text):
    # Each slot starts elsewhere, so none is served from the prefix another one ingested.
    start = (slot - 1) * 65537 % len(text)
    text = text[start:] + text[:start]
    chars = int(target * CHARS_PER_TOKEN)
    for _ in range(5):
        while len(text) < chars:
            text += text
        n = count(endpoint, text[:chars])
        if not n or abs(n - target) <= target * 0.005:
            break
        chars = int(chars * target / n)
    return text[:chars]


def thinking_off(endpoint):
    """The template switches that turn thinking off. Qwen4's refuses thinking off at any effort
    but `off`, and a server may name a default effort, so it is told both; another model's
    template may know no `off` effort, so it is told only the toggle."""
    off = {"enable_thinking": False}
    try:
        with urllib.request.urlopen(endpoint + "/props", timeout=10) as r:
            if "qwen4" in r.read().decode().lower():
                off["reasoning_effort"] = "off"
    except (OSError, ValueError):
        pass
    return off


def main():
    endpoint, target, slot = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
    body = fill(endpoint, target, slot, corpus(pathlib.Path(__file__).resolve().parent.parent))
    json.dump({"messages": [{"role": "user", "content": body + ASK}],
               "max_tokens": 128, "temperature": 0,
               "chat_template_kwargs": thinking_off(endpoint)}, sys.stdout)


if __name__ == "__main__":
    main()
