---
id: 0076
title: The node serves the thinking effort and batch size that a dozen runs each prefer
status: Draft
created: 2026-12-22
submitted:
needs:
---

<!-- A feature is one coherent, reviewable improvement. Addition, removal, security,
     reliability, performance and cost reductions all qualify. Prefer a substantial
     outcome with implementation steps as tasks. Split for independent value, distinct
     approval decisions or reviewability, not by code layer or agent count.
     Name the benefit and an observable result before choosing implementation tasks. -->

<!-- List prerequisite ids in `needs:` only when this work cannot start until their
     implementation is merged. Leave it empty for independent work.
     Depend on an API, schema or decision you must build on. Shared files alone do not
     create a dependency; incompatible decisions or a shared number allocation can.
     `status: Submitted` on a working branch records a submission, not integration. -->


## Problem

0070 left two settings open. On its graded tasks Qwen4 at `reasoning_effort` xhigh led high, 6
of 8 transaction-store passes against 4 of 7 and deeper sheet runs, in about the same time, but
every range overlapped; and a physical batch of 1,024 read a full prompt 6% faster in its one
run. Four to eight runs a side cannot separate them. The observable result is that the node
serves whichever effort and batch size a dozen runs a side prefer, or keeps what it serves
with the evidence that they are level.

## Non-goals

- Thinking off or low, KV precision and the other launch settings: 0070 settled them.
- Grading the model, or the harnesses: one served config, scored by the graded tasks.

## Design

Effort is compared by `cmd/eval` over `tasks/graded`, high and xhigh in alternating passes on
one server, twelve passes a side. Alternation needs passes numbered across invocations, so
`cmd/eval` takes the number of the first pass. The batch is compared by `scripts/replay.py`,
the committed config and `UBATCH_SIZE=1024` in turn, six cold starts each. `cmd/report` and
0070's rule decide: a side wins only where the ranges by the pass do not overlap.

Should xhigh win, it becomes what every path asks for: the served default through
`CHAT_TEMPLATE_KWARGS` in `config/node-qwen4.env`, Codex's `model_reasoning_effort` in
`internal/harness/open.go`, and Pi's thinking level in `harness/pi/served.js`. Should the batch
win, `UBATCH_SIZE="1024"` goes in the same config. Each change is checked by a request that
reads back the effort and batch the server applied.

Files: `cmd/eval`, `config/node-qwen4.env`, `internal/harness/open.go`,
`harness/pi/served.js`, `docs/TECH.md`, `docs/data/`.

## Tasks

- [ ] `cmd/eval` numbers its passes from a given first one, so alternating invocations make one
      run of numbered passes
- [ ] High and xhigh over `tasks/graded`, twelve alternating passes a side, and the committed
      batch and 1,024 by `scripts/replay.py`, six cold starts each, are recorded in `docs/data`
- [ ] The node serves the winner of each, and every harness asks for the served effort, or
      nothing changes because they are level
- [ ] TECH records both comparisons and what each decided

## Log
