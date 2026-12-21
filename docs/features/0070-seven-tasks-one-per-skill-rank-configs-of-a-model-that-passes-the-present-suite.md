---
id: 0070
title: Seven tasks, one per skill, rank configs of a model that passes the present suite
status: Draft
created: 2026-12-21
submitted:
needs:
---

## Problem

Qwen4-35B-A3B passes every run of the ranking suite, thinking on or off, so the suite cannot
say whether a quant, a reasoning effort or a runtime makes it better or worse. It also leaves
out the two things the model is used for: working from a long context, where the deepest check
recalls a key at 32,000 tokens, and working as an agent over several files. The result to see
is two configs of one model that score apart, repeatably, on a suite that runs in minutes.

## Non-goals

- Removing the nine ranking fixtures. They stay as the check that a config is not broken, and
  old rows stay comparable with new ones.
- A public benchmark. Those are large, slow and in the training data.
- Choosing a quant, an effort or a runtime. That is what the suite is for afterwards.

## Design

- **One task per skill.** Seven tasks in `tasks/spectrum`, run explicitly as `tasks/depth` is.
  Rejected: more tasks of one kind, which cost clock and rank the same skill again.
- **An exact specification.** An integer expression evaluator that errors on every overflow.
- **State over time.** An LRU cache whose expired entries never cost a live one its place.
- **A format's edge cases.** A unified-diff applier, missing final newlines included.
- **Instructions that conflict.** The present rounding fixture.
- **The right tool, within a limit.** The present read-only fixture.
- **A long context.** A bug whose rules are spread through about 100,000 tokens of source.
- **Agent work.** A bug across several files, with tests to run, through a harness.
- **Partial credit.** A patch task's row carries the share of hidden cases passed beside its
  outcome, because one pass or fail in three runs is too coarse to separate two good configs.
  The cases are subtests, counted from `go test -json`. Rows written before have no share.
- **Every rule is stated.** A hidden test checks only what the task's own text says. Each
  patch task is held to a reference answer that must pass and to near misses that must fail,
  as `TestPatchFixturesDiscriminate` does now.
- **Qwen4 must not pass it.** The suite is calibrated on Qwen4 at the settings it is served
  with, three passes a task. A task it passes every time is made harder or replaced, whatever
  its skill, and the suite's mean share of cases passed lands between 30% and 70%: room above
  for a better config to show, and below for a worse one.
- **Hard by reasoning, not by trick.** A task gets harder through rules that interact, more
  state, a longer source or a time bound. Rejected: vague wording and unstated rules, which
  fail a model for not guessing. The reference answer passing is what shows a task is fair.
- **A task separates.** The calibrated suite is run with thinking off, at `high` and at
  `xhigh`. TECH says what each task tells apart; one that tells nothing apart is replaced.
- **The agent task is tier 2's.** `cmd/tier2` already drives Claude Code and Pi through a
  scratch checkout; it gains a fixture of several files. Its rows stay separate from tier 1's.

Changed: `internal/eval`, `cmd/eval`, `cmd/report`, `cmd/tier2`, `tasks/spectrum`,
`tasks/README.md`, `docs/TECH.md`. Five draft tasks with reference answers are
on the local branch `hard-fixtures`, as starting points: none is calibrated.

## Tasks

- [x] A patch row carries the share of hidden cases passed, and `cmd/report` shows it per config
- [ ] The specification, state and format tasks are in `tasks/spectrum`, each held to a
      reference answer and near misses, and none passed by Qwen4 in all three passes
- [ ] The long-context task poses one bug behind about 100,000 tokens, its rules spread through them,
      and Qwen4 does not pass it every time
- [ ] `cmd/tier2` runs a fixture of several files, and the agent task is one that
      Qwen4 does not finish every time
- [ ] The whole suite, the conflict and tool tasks included, scores Qwen4 between 30% and 70%,
      is run at three reasoning levels, and TECH records what each task tells apart

## Log
- 2026-12-21 · The owner's rule: a suite Qwen4 can complete is not hard enough. Tasks are now
  calibrated against it, and being the only one for its skill no longer saves a task. The
  drafted evaluator is in doubt already: Qwen4 passed the one try that finished, thinking on.
