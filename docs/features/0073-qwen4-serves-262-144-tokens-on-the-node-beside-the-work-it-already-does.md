---
id: 0073
title: Qwen4 serves 262,144 tokens on the node beside the work it already does
status: Submitted
created: 2026-12-21
submitted: 2026-12-21
needs:
---

## Problem

The node's config serves Qwen3.8 at 49,152 tokens to a Mac with nobody logged in. The owner
now keeps that Mac logged in, runs Docker and agents on it, starts the model when it is
wanted, and asked for Qwen4 with a larger window. The result to see: Qwen4 serving 262,144
tokens there with Docker loaded, passing the scorer, and recalling what it read at depth.

## Non-goals

- Changing the launcher's default config. 0072 rewrites the launcher.
- Splash. It is faster on this model by its vendor's figures, and the owner deferred it.
- A quality ranking of settings, thinking among them. The present suite cannot give one: 0070.
- A model for other machines. VISION's measured model stays Qwen3.8 elsewhere.

## Design

- **The model.** Qwen4-35B-A3B at `UD-Q4_K_M`. The owner chose a Q4, and quality and memory
  before speed. Rejected: a Q3 build, smaller and level by its publisher's scores.
- **The context.** 262,144. It costs 1.1 GB more than 196,608 and no time, and swap settles at
  2 MB/s or less. It wants the cap at 30,720 MiB, which 0071 keeps.
- **The prompt cache.** 2 GiB and 8 checkpoints. The defaults swapped, and 1 GiB lost a
  conversation whenever another took a turn.
- **Thinking.** On, from the model card. The scorer reads both modes level.
- **On demand.** Loopback only and no daemon: nothing runs until it is asked for.
- **The ladder.** It filled with sixteen repeated words, which never made this model read its
  n-gram table from disk. It now uses this repository's text, so its ingest rates are not
  comparable with earlier ladders'.
- **Go 1.26.12.** Already on the trunk with 0071.

## Tasks

- [x] `config/node-qwen4.env` serves Qwen4-35B-A3B at 262,144 tokens with no swap added by a full context beside a 2 GB container
- [x] The ladder fills with real text, records prompt size, decode and memory left, and stops its last server
- [x] TECH records the context rungs, the prompt cache, the speed settings, recall at depth and the scorer, on the node's own rows
- [x] Claude Code sends its tools whole, so a tool lookup no longer ends the session in HTTP 500

## Log

