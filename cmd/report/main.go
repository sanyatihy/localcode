// Command report summarises a results file: pass rate and per-metric spread,
// grouped by config and thinking mode.
//
// Spread is min-max rather than a standard deviation. Repeat counts here are small
// — three passes of the suite is already a multi-hour job on this hardware — and a
// standard deviation over three samples implies precision the data does not have,
// while a range shows exactly how far apart the runs fell.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/sanyatihy/localcode/internal/build"
	"github.com/sanyatihy/localcode/internal/eval"
)

type agg struct {
	pass, total     int
	tcValid, tcSeen int
	gen, wall       []float64
	completion      []int
	prompt, cached  []int
	turns           []int
	outcomes        map[eval.Outcome]int
	shares          int            // runs of a task that gives partial credit
	passes          map[int]*tally // by repeat, which is what two sides are compared on

	// A swapped run is void rather than slow, and a run that measured no memory cannot
	// claim to be clean. Both are counted so the summary can say so instead of folding
	// them into an average that looks fine.
	swapped, unmeasured int
	maxSwap             float64

	// A harness the desk profile excluded never ran, so it is held apart from the pass
	// rate and printed with the reason. Folded in, it would read as a harness that
	// failed everything; left out, its absence from the table would read as an
	// oversight rather than as the constraint it is.
	inadmissible int
	whyExcluded  string
}

// tally is one pass over the set. Sides are compared by the pass: single runs of an easy task
// and a hard one lie so far apart that any two sides' ranges would overlap.
type tally struct {
	wall, out, in float64 // in is what was ingested, a reused prefix left out
	share         float64
	shares        int
	tasks         []string // which tasks it ran, so that two passes are only compared like for like
	swapped       bool     // a run of it measured the pager, and its time is no reading
}

func (a *agg) byPass(f func(*tally) float64, clean bool) []float64 {
	var out []float64
	for _, rep := range slices.Sorted(maps.Keys(a.passes)) {
		if p := a.passes[rep]; !clean || !p.swapped {
			out = append(out, f(p))
		}
	}
	return out
}

// sameTasks is whether every pass of both sides ran the same tasks. A pass that missed one
// is shorter for that, and comparing its total with a whole one measures the gap.
func sameTasks(sides ...*agg) bool {
	want := ""
	for i, a := range sides {
		for _, p := range a.passes {
			got := strings.Join(slices.Sorted(slices.Values(p.tasks)), ",")
			if i == 0 && want == "" {
				want = got
			}
			if got != want {
				return false
			}
		}
	}
	return true
}

// credit is each pass's mean share of the hidden cases, in points of a hundred.
func (a *agg) credit() []float64 {
	var out []float64
	for _, rep := range slices.Sorted(maps.Keys(a.passes)) {
		if p := a.passes[rep]; p.shares > 0 {
			out = append(out, 100*p.share/float64(p.shares))
		}
	}
	return out
}

// against states what a differs from base in, by the pass, and calls level what it does not:
// with a few passes a side, ranges that overlap are no difference at all.
func against(a, base *agg) string {
	if !sameTasks(a, base) {
		return "not compared: the passes do not all hold the same tasks"
	}
	var parts []string
	if x, y := a.credit(), base.credit(); len(x) > 0 && len(y) > 0 {
		parts = append(parts, verdict("hidden cases", x, y, fmt.Sprintf("%+.0f points", meanF(x)-meanF(y))))
	}
	for _, m := range []struct {
		name  string
		of    func(*tally) float64
		clean bool // a pass that swapped is left out, as its time measured the pager
	}{
		{"wall", func(t *tally) float64 { return t.wall }, true},
		{"generated", func(t *tally) float64 { return t.out }, false},
		{"ingested", func(t *tally) float64 { return t.in }, false},
	} {
		x, y := a.byPass(m.of, m.clean), base.byPass(m.of, m.clean)
		switch {
		case len(x) == 0 || len(y) == 0:
			parts = append(parts, m.name+" not compared: no pass without swapping")
		case meanF(y) > 0:
			parts = append(parts, verdict(m.name, x, y, fmt.Sprintf("×%.2f", meanF(x)/meanF(y))))
		}
	}
	return strings.Join(parts, "  ")
}

func verdict(name string, x, y []float64, difference string) string {
	switch {
	case len(x) < 2 || len(y) < 2:
		return name + " " + difference + " (one pass: no spread)"
	case slices.Min(x) <= slices.Max(y) && slices.Min(y) <= slices.Max(x):
		return name + " level"
	}
	return name + " " + difference
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "report: %v\n", err)
		os.Exit(2)
	}
}

func run(args []string, stdout, stderr *os.File) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	version := fs.Bool("version", false, "print which build this is, and exit")
	fs.SetOutput(stderr)
	path := fs.String("results", "results/tier1.jsonl", "results file to summarise")
	only := fs.String("config", "", "summarise only this config label")
	baseline := fs.String("baseline", "", "harness or config label to report the others against, e.g. claude-code")
	if err := fs.Parse(args); err != nil {
		return err
	}
	// Before anything else is read: a build that cannot say what it is has nothing
	// to say about a machine either.
	if *version {
		_, _ = fmt.Fprintln(stdout, build.Version("report"))
		return nil
	}

	f, err := os.Open(*path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	// Rows that carry a session are the ones a ratio may be taken over, kept aside so
	// the paired section can divide them after the summary. Everything else about the
	// report is unchanged by their presence.
	paired := map[string]map[string]*pairAgg{}

	byConfig := map[string]map[string]*agg{}
	served := map[string]string{}
	// Rows per machine. Two envelopes averaged into one number is the comparison VISION
	// forbids, and nothing in the table below would show it had happened. A row written
	// before the field existed names none, and takes the machine from the file's own name.
	byMachine := map[string]int{}
	fileMachine, fileNames := eval.MachineFromFileName(*path)
	// Which groups compare harnesses rather than thinking modes, so the first column
	// can be named after what is in it.
	byHarness := map[string]bool{}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<20)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var r eval.Row
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			_, _ = fmt.Fprintf(stderr, "report: skipping unparseable row: %v\n", err)
			continue
		}
		if *only != "" && r.Config != *only {
			continue
		}
		machine := r.Machine
		if machine == "" {
			if !fileNames {
				return fmt.Errorf("%s holds rows that name no machine, and its own name does "+
					"not say which one measured them: docs/data/README names a results file "+
					"<date>-<machine>-<what>.jsonl, and rows nobody can attribute to an "+
					"envelope are not summarised", *path)
			}
			machine = fileMachine
		}
		byMachine[machine]++
		// The desk profile is part of the group, not a label on it: two profiles cap
		// the context differently, so their rows are not comparable and a harness may
		// be admissible under only one of them. Filtering stays on the config label,
		// which is what a human types.
		group := r.Config
		if r.Profile != "" {
			group += " · " + r.Profile
		}
		if byConfig[group] == nil {
			byConfig[group] = map[string]*agg{}
		}
		// Tier-2 rows are one harness each at one serving config, and the thinking
		// toggle on that path is the harness's own business and never set — so the
		// harness is what separates them, exactly as thinking separates tier-1 rows.
		key := r.Thinking
		if r.Harness != "" {
			key = r.Harness
			byHarness[group] = true
		}
		if key == "" {
			key = "(default)"
		}
		a := byConfig[group][key]
		if a == nil {
			a = &agg{outcomes: map[eval.Outcome]int{}, passes: map[int]*tally{}}
			byConfig[group][key] = a
		}

		// A tier-2 row records no served config — it drives a harness that builds its
		// own requests — and printing ctx=0 there would read as a server serving no
		// context rather than as a figure nobody took.
		props := "served config unrecorded"
		if r.ServedNCtx > 0 {
			props = fmt.Sprintf("ctx=%d model=%s", r.ServedNCtx, r.ServedModel)
		}
		served[group] = props

		if r.Session != "" {
			if paired[r.Session] == nil {
				paired[r.Session] = map[string]*pairAgg{}
			}
			pa := paired[r.Session][r.Config]
			if pa == nil {
				pa = &pairAgg{}
				paired[r.Session][r.Config] = pa
			}
			// A fidelity row is evidence about the pair rather than a scored task: it
			// carries a hash and no timings, and counting it as an unmeasured run would
			// report the instrument as a gap in the measurement.
			if r.Kind == "fidelity" {
				pa.fidelity = r.FidelityHash
			} else {
				pa.add(r)
			}
		}

		// A fidelity row is the instrument's own evidence, not a task the model was
		// scored on. Counting it would add a free pass to every config that ran one and
		// move the denominator the pass rate is read against.
		if r.Kind == "fidelity" {
			continue
		}

		if r.Outcome == eval.Inadmissible {
			a.inadmissible++
			a.whyExcluded = r.Detail
			continue
		}
		a.total++
		a.outcomes[r.Outcome]++
		switch {
		case !r.MemMeasured:
			a.unmeasured++
		case r.SwapDeltaMB > swapSlackMB:
			a.swapped++
			if r.SwapDeltaMB > a.maxSwap {
				a.maxSwap = r.SwapDeltaMB
			}
		}
		if r.Outcome == eval.Pass {
			a.pass++
		}
		// A server that failed says nothing about the answer. Every other way to miss a
		// case is a case missed, a reply cut off at its cap included.
		pass := a.passes[r.Repeat]
		if pass == nil {
			pass = &tally{}
			a.passes[r.Repeat] = pass
		}
		pass.wall += r.WallSeconds
		pass.tasks = append(pass.tasks, r.TaskID)
		pass.swapped = pass.swapped || (r.MemMeasured && r.SwapDeltaMB > swapSlackMB)
		pass.out += float64(r.CompletionTokens)
		pass.in += float64(r.PromptTokens)
		// A harness's row is read off the server's counters, whose prompt count has the reused
		// tokens left out already. A reply's own count has them in.
		if r.Harness == "" {
			pass.in -= float64(r.CachedTokens)
		}
		if r.Cases > 0 && r.Outcome != eval.FailServer {
			pass.share += float64(r.CasesPassed) / float64(r.Cases)
			pass.shares++
			a.shares++
		}
		if valid, applies := r.ToolCallValid(); applies {
			a.tcSeen++
			if valid {
				a.tcValid++
			}
		}
		a.gen = append(a.gen, r.GenPerSecond)
		a.wall = append(a.wall, r.WallSeconds)
		a.completion = append(a.completion, r.CompletionTokens)
		a.prompt = append(a.prompt, r.PromptTokens)
		a.cached = append(a.cached, r.CachedTokens)
		a.turns = append(a.turns, r.Turns)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	// Refused rather than reported: a summary is one number per config, and two machines
	// folded into it cannot be separated again by whoever reads the table.
	if len(byMachine) > 1 {
		counts := make([]string, 0, len(byMachine))
		for _, m := range slices.Sorted(maps.Keys(byMachine)) {
			counts = append(counts, fmt.Sprintf("%s: %d", m, byMachine[m]))
		}
		return fmt.Errorf("%s holds rows from %d machines (%s), which are separate envelopes "+
			"and not one measurement: summarise each machine's rows on their own",
			*path, len(byMachine), strings.Join(counts, ", "))
	}
	if len(byConfig) == 0 {
		_, _ = fmt.Fprintln(stdout, "no rows matched")
		return nil
	}

	// Named once, above the tables: every row here is from this machine, and a number from
	// it says nothing about the other envelope. Exactly one is left — more was refused above.
	for machine := range byMachine {
		_, _ = fmt.Fprintf(stdout, "\nmachine: %s\n", machine)
	}
	for _, cfg := range sortedKeys(byConfig) {
		harnesses := byHarness[cfg]
		_, _ = fmt.Fprintf(stdout, "\n%s  [%s]\n", cfg, served[cfg])
		// A tier-2 group answers different questions from a tier-1 one: what a whole
		// task cost, and in how many turns. Its columns say so rather than leaving
		// "toolcall valid" reading n/a beside a column of zeroes.
		if harnesses {
			_, _ = fmt.Fprintf(stdout, "  %-12s %-8s %-14s %-22s %-22s %-20s %s\n",
				"harness", "pass", "turns", "prompt tok", "cached tok", "predicted tok", "wall s")
		} else {
			_, _ = fmt.Fprintf(stdout, "  %-12s %-8s %-16s %-18s %-18s %s\n",
				"thinking", "pass", "toolcall valid", "gen tok/s", "completion tok", "wall s")
		}
		for _, th := range sortedKeys(byConfig[cfg]) {
			a := byConfig[cfg][th]
			tc := "n/a"
			if a.tcSeen > 0 {
				tc = fmt.Sprintf("%d/%d", a.tcValid, a.tcSeen)
			}
			// A group with nothing but excluded rows has no pass rate, and "0/0"
			// there would read as a harness that failed every task it was given.
			pass := "-"
			if a.total > 0 {
				pass = fmt.Sprintf("%d/%d", a.pass, a.total)
			}
			if harnesses {
				name := th
				if th == *baseline {
					name += "*"
				}
				_, _ = fmt.Fprintf(stdout, "  %-12s %-8s %-14s %-22s %-22s %-20s %s\n",
					name, pass, rangeI(a.turns), rangeI(a.prompt), rangeI(a.cached),
					rangeI(a.completion), rangeF(a.wall))
			} else {
				_, _ = fmt.Fprintf(stdout, "  %-12s %-8s %-16s %-18s %-18s %s\n",
					th, pass, tc,
					rangeF(a.gen), rangeI(a.completion), rangeF(a.wall))
			}
			if a.shares > 0 {
				_, _ = fmt.Fprintf(stdout, "  %-12s partial credit, %% of hidden cases by the pass: %s over %d run(s)\n",
					"", rangeF(a.credit()), a.shares)
			}
			// The same words for two harnesses on one config and for two configs.
			base := byConfig[cfg][*baseline]
			if !harnesses {
				base = byConfig[*baseline][th]
			}
			if base != nil && base != a {
				_, _ = fmt.Fprintf(stdout, "  %-12s vs %s: %s\n", "", *baseline, against(a, base))
			}
			if a.inadmissible > 0 {
				_, _ = fmt.Fprintf(stdout, "  %-12s NOT ADMISSIBLE: %s\n", "", a.whyExcluded)
			}
			if s := failSummary(a.outcomes); s != "" {
				_, _ = fmt.Fprintf(stdout, "  %-12s %s\n", "", s)
			}
			// A run whose swap grew was measuring the pager. The vision calls that void
			// rather than slow, so it is named here instead of being averaged into the
			// timings above, which is what would make it invisible.
			if a.swapped > 0 {
				_, _ = fmt.Fprintf(stdout, "  %-12s VOID: %d run(s) swapped (max +%.0f MB) — timings measure paging\n",
					"", a.swapped, a.maxSwap)
			}
			if a.unmeasured > 0 {
				_, _ = fmt.Fprintf(stdout, "  %-12s %d run(s) recorded no memory; cleanliness is unverified\n",
					"", a.unmeasured)
			}
		}
	}
	reportPaired(stdout, paired, *baseline)
	_, _ = fmt.Fprintln(stdout)
	return nil
}

// swapSlackMB is the swap growth a run is allowed before its timings are void. macOS moves
// swap around by a few MB without the run causing it, and flagging that would cry wolf on
// every clean sweep.
//
// One number, because two readings of one word is not a threshold. The summary allowed 20
// and the paired section voided any growth at all, so a run read clean in one half of a
// report and void in the other. 20 is the one with a measurement behind it.
const swapSlackMB = 20

// minPairs is how many accepted samples a side needs before its mean is a mean. Fewer
// than three is one machine state and a coincidence, not a measurement.
const minPairs = 3

// stallFactor rejects a sample slower than this multiple of its side's median. A run that
// hit a stall — a thermal event the cap did not report, a background process taking the
// GPU — is not a slow decode, and averaging it in moves the ratio by more than the effect
// being measured. The threshold is imported rather than invented: it is the one the
// ranked MLX harness this method comes from uses.
const stallFactor = 4.0

// pairAgg is one config's decode measurements inside one session.
type pairAgg struct {
	secPerToken []float64
	tau         []float64
	fidelity    string
	swapped     int
	throttled   int
	unmeasured  int
}

func (p *pairAgg) add(r eval.Row) {
	if r.AcceptanceMeasured {
		p.tau = append(p.tau, r.AcceptanceLength)
	}
	if !r.DecodeMeasured || r.CompletionTokens <= 0 || r.DecodeSeconds <= 0 {
		p.unmeasured++
		return
	}
	// A run whose swap grew measured the pager, and one the machine capped measured the
	// cap. The vision calls the first void rather than slow; the second is the same kind
	// of thing. Counted and named, never averaged in.
	if r.MemMeasured && r.SwapDeltaMB > swapSlackMB {
		p.swapped++
		return
	}
	if r.Throttled {
		p.throttled++
		return
	}
	p.secPerToken = append(p.secPerToken, r.DecodeSeconds/float64(r.CompletionTokens))
}

// accepted drops stalls and reports what is left beside how many it dropped. Judged at
// read time, because a sample can only be called a stall against the ones beside it — and
// pure, because a caller that reads twice must not be told the stalls happened twice.
func (p *pairAgg) accepted() (kept []float64, stalled int) {
	if len(p.secPerToken) < 2 {
		return p.secPerToken, 0
	}
	sorted := slices.Sorted(slices.Values(p.secPerToken))
	median := sorted[len(sorted)/2]
	for _, v := range p.secPerToken {
		if median > 0 && v > stallFactor*median {
			stalled++
			continue
		}
		kept = append(kept, v)
	}
	return kept, stalled
}

// reportPaired prints the decode ratio for each session, against the baseline named on
// the command line or, failing that, against the config that reported no acceptance —
// a run that drafted nothing is the run with the mechanism off, and that is what a
// candidate is divided by.
//
// The ratio is of seconds per token and not of wall: a speculative decoder moves decode
// and cannot move prefill, and on a deep prompt wall is nearly all prefill. Sessions
// exist so the two sides were measured back to back on one machine state; dividing
// across sessions would measure host drift as well as the change.
func reportPaired(stdout io.Writer, paired map[string]map[string]*pairAgg, baseline string) {
	if len(paired) == 0 {
		return
	}
	_, _ = fmt.Fprintf(stdout, "\npaired decode ratio\n")
	for _, session := range sortedKeys(paired) {
		configs := paired[session]
		base := baseline
		if _, ok := configs[base]; !ok {
			base = ""
			for _, name := range sortedKeys(configs) {
				if len(configs[name].tau) == 0 {
					if base != "" {
						base = "" // two candidates for the reference is not a guess to make
						break
					}
					base = name
				}
			}
		}
		_, _ = fmt.Fprintf(stdout, "  %s\n", session)
		if base == "" {
			_, _ = fmt.Fprintf(stdout, "    no baseline: name one with -baseline, or measure one config without speculation\n")
			continue
		}
		baseSamples, _ := configs[base].accepted()
		bm := meanF(baseSamples)
		for _, name := range sortedKeys(configs) {
			c := configs[name]
			samples, stalled := c.accepted()
			note := ""
			if c.swapped > 0 {
				note += fmt.Sprintf("  (%d void: swap grew)", c.swapped)
			}
			if c.throttled > 0 {
				note += fmt.Sprintf("  (%d void: machine throttled)", c.throttled)
			}
			if stalled > 0 {
				note += fmt.Sprintf("  (%d void: stalled past %.0fx the median)", stalled, stallFactor)
			}
			if c.unmeasured > 0 {
				note += fmt.Sprintf("  (%d unmeasured)", c.unmeasured)
			}
			tau := "tau unavailable"
			if len(c.tau) > 0 {
				tau = fmt.Sprintf("tau=%.2f", meanF(c.tau))
			}
			if name == base {
				_, _ = fmt.Fprintf(stdout, "    %-28s %6.4f s/token over %d  %s  (baseline)%s\n",
					name, bm, len(samples), tau, note)
				continue
			}
			m := meanF(samples)
			r := "ratio unavailable"
			// Lossless is the premise of the whole comparison, so a mismatch is not a
			// caveat printed beside the number — it takes the number away.
			mismatch := c.fidelity != "" && configs[base].fidelity != "" && c.fidelity != configs[base].fidelity
			switch {
			case mismatch:
				r = "VOID: greedy output differs from the baseline — not lossless"
			case len(samples) < minPairs || len(baseSamples) < minPairs:
				r = fmt.Sprintf("too few accepted pairs (need %d)", minPairs)
			case m > 0 && bm > 0:
				r = fmt.Sprintf("%.2fx", bm/m)
			}
			if c.fidelity == "" || configs[base].fidelity == "" {
				note += "  (fidelity unchecked)"
			}
			_, _ = fmt.Fprintf(stdout, "    %-28s %6.4f s/token over %d  %s  %s%s\n",
				name, m, len(samples), tau, r, note)
		}
	}
}

func meanF(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

func failSummary(m map[eval.Outcome]int) string {
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if k != eval.Pass {
			parts = append(parts, fmt.Sprintf("%s×%d", k, m[k]))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "failures: " + strings.Join(parts, " ")
}

func rangeF(xs []float64) string {
	if len(xs) == 0 {
		return "-"
	}
	lo, hi, sum := xs[0], xs[0], 0.0
	for _, x := range xs {
		if x < lo {
			lo = x
		}
		if x > hi {
			hi = x
		}
		sum += x
	}
	mean := sum / float64(len(xs))
	if len(xs) == 1 {
		return fmt.Sprintf("%.1f", mean)
	}
	return fmt.Sprintf("%.1f (%.1f-%.1f)", mean, lo, hi)
}

func rangeI(xs []int) string {
	f := make([]float64, len(xs))
	for i, x := range xs {
		f[i] = float64(x)
	}
	return rangeF(f)
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
