---
id: 0070
title: One command shows which launch config and harness are best on this Mac
status: Submitted
created: 2026-12-21
submitted: 2026-12-22
needs:
---

## Problem

Choosing how to serve a model on a Mac means comparing configs and harnesses on the work they
will do. Today that is several scripts read by hand, and the suite behind the quality half
passes Qwen4 whole at every setting, so it cannot show that a setting made answers worse. The
result to see: one command per comparison, on one Mac, that names the faster and lighter
config and says whether its answers are as good, and the same for harnesses.

## Non-goals

- Grading the model. Qwen4 is not a frontier model and a score against others changes no
  setting here.
- Choosing a config. This measures; TECH records what the first comparisons decide.
- Removing the ranking fixtures. They stay as the check that a config is not broken.

## Design

- **Settings are split by what they can change.** Context, prompt cache, checkpoints and the
  GPU cap cannot change an answer, so they are judged on speed and memory. Quant, KV
  precision, thinking and sampling can, so they are judged on quality too. Speculation and
  batch size are held to the fidelity probes that exist.
- **A replay for speed and memory.** One command serves a config and drives the same work
  through it: a conversation that grows deep, two conversations taking turns, and a full
  context, with a named amount of memory held beside it. A row carries time, tokens ingested
  and reused, peak wired, least memory left and swap traffic. Rejected: rates alone, which
  hid that a small prompt cache costs 25 s a turn.
- **Swap traffic, not swap used.** What was moved out once and stays out costs nothing.
- **A small quality check.** Two or three patch tasks with partial credit, several runs a
  side, for the settings that can change answers. Qwen4 must not pass them every time, or a
  worse setting would not show. A long task may be asked in stages in one conversation, each
  checked on its reply and the first failure ending it, so a run that goes wrong stops early
  and its depth is the credit. Rejected: one task per skill, which grades the model; and many
  short tasks, which need a screened pool to find ones the model passes about half the time.
- **Every rule is stated.** A hidden test checks only what the task's text says, a reference
  answer must pass and near misses must fail.
- **Harnesses on one served config.** `cmd/tier2` runs Claude Code, Pi and Codex
  over one task of several files, in turn, three runs or more each. A row carries hidden cases passed, time,
  tokens generated and ingested, and turns. Runs alternate, since one run of a thinking model
  varies by minutes.
- **A difference has to clear the spread.** Reports give each side's range, and call two
  sides level when the ranges overlap.

Changed: `internal/eval`, `cmd/report`, `cmd/tier2`, a replay command, `tasks`,
`docs/TECH.md`.

## Tasks

- [x] A patch row carries the share of hidden cases passed, and `cmd/report` shows it per config
- [x] One command replays the same work on a config and records time, reuse, memory and swap
      traffic, with a named amount of memory held beside it
- [x] Two or three patch tasks with partial credit, held to references and near misses, that
      Qwen4 does not pass every time
- [x] `cmd/tier2` compares Claude Code, Pi and Codex on a task of several files, in
      alternating runs, by hidden cases, time and tokens
- [x] A Pi or Claude Code session's reply may take a quarter of the served context, so long
      thinking does not end the session
- [x] The graded tasks' hidden tests share no name with an answer, the sheet's first stage turns
      on reading order alone, and a stage may reply at the length the harnesses may
- [x] TECH records Qwen4 on the node at two KV precisions and three thinking levels, and the
      three harnesses, with what each comparison decides
- [x] Review: the grader confines writes, a harness's process group ends with it or an interrupt,
      no hidden test is written through a link or counted past its cases, tier 2 refuses a staged
      task, and the report compares whole passes and leaves a swapped one out of time
- [x] Second review: no directory is made through a link, an interrupt records no row, a side
      with no clean pass gets no time, and the group kill spares a number taken again

## Log
- 2026-12-21 · The owner's rule: a suite Qwen4 can complete is not hard enough. Tasks are now
  calibrated against it, and being the only one for its skill no longer saves a task. The
  drafted evaluator is in doubt already: Qwen4 passed the one try that finished, thinking on.
- 2026-12-21 · The owner redirects this from grading Qwen4 to comparing launch configs and
  harnesses on one Mac. The seven skills go, and with them the long-context and
  conflicting-instruction tasks; partial credit and the calibration rule stay. The title
  changes with it.
- 2026-12-21 · localcode leaves the harness comparison: the owner retires it as a harness.
- 2026-12-21 · Qwen4 passed the one-shot spreadsheet task 4 times of 4, so it can show no
  setting worse. On the owner's suggestion of long tasks that fail fast, it is now six stages
  in one conversation, the later ones harder, and a run ends at its first failing stage.
- 2026-12-22 · The graded tasks are revised after their first comparisons: 17 of 20 sheet runs
  stopped at one sentence of stage 1, an empty cell, which said nothing about the setting; a
  hidden test's name clashed with an answer's; and a 32,768 cap a stage cut off xhigh, where
  the harnesses allow 65,536.
