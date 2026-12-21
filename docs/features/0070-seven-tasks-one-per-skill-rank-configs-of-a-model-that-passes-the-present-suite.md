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

- **One task per skill.** Seven tasks in `tasks/spectrum`, run explicitly as `tasks/depth` is:

  | skill | task |
  |---|---|
  | an exact specification | an integer expression evaluator that errors on every overflow |
  | state over time | an LRU cache whose expired entries never cost a live one its place |
  | a format's edge cases | a unified-diff applier, missing final newlines included |
  | instructions that conflict | the present rounding fixture |
  | the right tool, within a limit | the present read-only fixture |
  | a long context | a bug whose rules are spread through about 100,000 tokens of source |
  | agent work | a bug across several files, with tests to run, through a harness |

  Rejected: more tasks of one kind, which cost clock and rank the same skill again.
- **Partial credit.** A patch task's row carries the share of hidden cases passed beside its
  outcome, because one pass or fail in three runs is too coarse to separate two good configs.
  The cases are subtests, counted from `go test -json`. Rows written before have no share.
- **Every rule is stated.** A hidden test checks only what the task's own text says. Each
  patch task is held to a reference answer that must pass and to near misses that must fail,
  as `TestPatchFixturesDiscriminate` does now.
- **A task earns its place by separating.** The suite is run on Qwen4 with thinking off, at
  `high` and at `xhigh`, three passes each. A task that scores alike at all three is replaced
  or dropped, unless it is the only one for its skill, and TECH says so.
- **The agent task is tier 2's.** `cmd/tier2` already drives Claude Code and Pi through a
  scratch checkout; it gains a fixture of several files. Its rows stay separate from tier 1's.

Changed: `internal/eval`, `cmd/eval`, `cmd/report`, `cmd/tier2`, `tasks/spectrum`,
`tasks/README.md`, `docs/TECH.md`. The evaluator, cache and diff tasks are drafted, with
reference answers, on the local branch `hard-fixtures`.

## Tasks

- [ ] A patch row carries the share of hidden cases passed, and `cmd/report` shows it per config
- [ ] The evaluator, cache and diff tasks are in `tasks/spectrum` with the two present ones,
      each held to a reference answer and near misses
- [ ] The long-context task poses one bug behind about 100,000 tokens, its rules spread through them
- [ ] `cmd/tier2` runs a fixture of several files, and the agent task is one
- [ ] The suite is run on Qwen4 at three reasoning levels, tasks that do not separate are
      replaced or dropped, and TECH records what each one tells apart

## Log
