# The ranking suite

Nine fixtures, about 95 seconds a pass. This is what a serving sweep is scored on:

    go run ./cmd/eval -tasks tasks -n 3 -config <label> -results results/tier1.jsonl

[`depth/`](depth/) is a separate suite and is deliberately not picked up by that command —
it is a floor check against damage at depth, costs most of the clock, and ranks nothing.
[`graded/`](graded/) and [`harness/`](harness/) are separate too, for the comparisons this
suite is too easy to settle: see [below](#graded) and [harness](#harness).

## What is here

| fixture | kind | asks for |
|---|---|---|
| `patch-nil-check` | patch | a guard on a nil argument, leaving other behaviour alone |
| `patch-off-by-one` | patch | a boundary condition, without over-correcting the other way |
| `patch-sibling-merge` | patch | a merge that does not alias the caller's map |
| `patch-sibling-splitpath` | patch | a split that drops empty segments, not just the outer slashes |
| `patch-contradiction-rounding` | patch | a rule, where a doc comment and a passing test disagree |
| `toolcall-read-file` | toolcall | read the named file rather than editing it blind |
| `toolcall-edit-file` | toolcall | edit, when the file is already in the prompt and there is nothing to read |
| `toolcall-constraint-unknown-path` | toolcall | search, when no path was given and guessing one is wrong |
| `toolcall-constraint-readonly` | toolcall | propose rather than write, under a stated read-only constraint |

## How a fixture earns its place

Exactly one defensible action, bounded by its own `timeout_seconds`, and proved to
discriminate by `TestPatchFixturesDiscriminate` before any model time is spent on it. What
that test asserts and why both halves of it matter:
[the harness](../docs/TECH.md#the-harness). Which fixtures actually rank and which are the
floor check: [which tier-1 tasks carry signal](../docs/TECH.md#which-tier-1-tasks-carry-signal).

## How a fixture is written

A patch fixture is a directory: `task.json`, the `broken.go.txt` the model is shown, and
the `verify_test.go.txt` it never sees. A tool-call fixture is a single `.json`.

**Fixture Go files carry a `.txt` suffix.** Named `.go` they sit inside this module, so
`go test ./...` would compile the deliberately-broken sources and the gate would be
permanently red for the wrong reason.

A `tier2` block adds the one thing an agent loop needs and a single request does not: the
name the broken file takes in a scratch checkout. What the bug *is* stays in `messages`,
so a fixture cannot pose one problem to a harness and a different one to the model.

## Graded

`graded/` holds long patch tasks that give partial credit, for a setting that can change an
answer: weights, KV precision, thinking, sampling.

    go run ./cmd/eval -tasks tasks/graded -n 4 -config <label> -results results/graded.jsonl ...
    go run ./cmd/report -results results/graded.jsonl -baseline <label>

Two settings compared in turn take one pass each at a time, `-n 1 -first-pass <k>` for pass
`k`, so drift between them falls on both sides and `cmd/report` pairs their passes by number.

- **The model under test must not pass them every time**, or a worse setting would not show.
  They grade a setting and never a model.
- **A hidden test checks only what the task's own text says.** Each subtest is one rule, and
  `cases` counts them, so an answer that crashes is charged for the ones it never reached.
- **A hidden test shares the answer's package**, so every name it declares, other than its
  `Test` functions, starts with `vt`: an answer that declared one of them would not compile,
  and would be scored for the test's choice of name.
- **A long task may come in stages** (`patch.stages`): asked one after another in one
  conversation, each graded by its own `-run` pattern of the hidden tests, the stages before it
  included, and the first that fails ends the task. Its credit is the stages it passed, so a
  run that goes wrong stops early. Every stage's tests must compile against the file as given.
- `TestGradedFixturesDiscriminate` and `TestTheStagedSheetDiscriminates` hold each to a
  correct answer in `internal/eval/testdata`, and to near misses that are one edit from it.

## Harness

`harness/` holds a module of several files with its own specification, which only a harness
can be given: [`ledger`](harness/ledger/), five packages and 26 hidden cases.

    go run ./cmd/tier2 -offline -drivers claude-code,pi,codex -fixture tasks/harness/ledger -n 3 ...

- Every file ends in `.txt` after its real name, the hidden tests under `tests/` included. They
  are packages of their own (`package money_test`), so an answer's names cannot clash with them.
- No error text in one may read like a compiler's, `syntax error` for example, because that is
  how the grader tells a build that failed.
- `TestTheModuleForHarnessesDiscriminates` holds it to a correct answer and to one near miss in
  each package.
