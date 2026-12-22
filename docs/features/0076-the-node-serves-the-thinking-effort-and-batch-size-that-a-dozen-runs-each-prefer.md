---
id: 0076
title: The node serves the thinking effort and batch size that a dozen runs each prefer
status: Submitted
created: 2026-12-22
submitted: 2026-12-22
needs:
---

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

- **Effort is compared by `cmd/eval` over `tasks/graded`**, high and xhigh in alternating
  passes on one server, twelve passes a side. Rejected: one side after the other, which reads
  drift as a difference.
- **`cmd/eval` takes the number of its first pass**, so alternating invocations make one run of
  numbered passes that `cmd/report` can pair.
- **The batch is compared by `scripts/replay.py`**, the committed config and `UBATCH_SIZE=1024`
  in turn, six cold starts each.
- **0070's rule decides:** a side wins only where the ranges by the pass do not overlap, and
  level keeps what is served.
- **An xhigh win changes every path that asks:** the served default through
  `CHAT_TEMPLATE_KWARGS` in `config/node-qwen4.env`, Codex's `model_reasoning_effort` in
  `internal/harness/open.go`, and Pi's thinking level in `harness/pi/served.js`. A batch win puts
  `UBATCH_SIZE="1024"` in the same config. Each is checked by a request that reads back what the
  server applied.

Files: `cmd/eval`, `config/node-qwen4.env`, `internal/harness/open.go`,
`harness/pi/served.js`, `docs/TECH.md`, `docs/data/`.

## Tasks

- [x] `cmd/eval` numbers its passes from a given first one, so alternating invocations make one
      run of numbered passes
- [x] High and xhigh over `tasks/graded`, twelve alternating passes a side, and the committed
      batch and 1,024 by `scripts/replay.py`, six cold starts each, are recorded in `docs/data`
- [x] The node serves the winner of each, and every harness asks for the served effort, or
      nothing changes because they are level
- [x] TECH records both comparisons and what each decided
- [x] Review: `make smoke` and the ladder's fill say thinking off both ways to Qwen4, which the
      served default effort would otherwise refuse, and `-first-pass` is bounded

## Log
- 2026-12-23 · Both came out level by 0070's rule, and the owner chose to serve them anyway:
  xhigh for 70% of the graded cases against 60% and fewer collapsed answers, at about 30% more
  time; a batch of 1,024 for being faster in all six pairs. A server default effort makes the
  template refuse `enable_thinking` false alone, so Qwen4's profile sends `reasoning_effort` off
  with it.
