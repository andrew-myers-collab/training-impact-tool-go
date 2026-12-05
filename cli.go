package main

import (
	"embed"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// samples holds the synthetic sample files that demo and generate-sample use.
//
//go:embed samples/register.csv samples/matrix.csv samples/people.csv samples/records.csv samples/planted.json
var samples embed.FS

var sampleFiles = []string{"register.csv", "matrix.csv", "people.csv", "records.csv", "planted.json"}

var demoToday = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

const usageText = `usage: trainimpact [--today YYYY-MM-DD] [--format text|json|md] [--train-by-days N]
                   [--register FILE] [--matrix FILE] [--people FILE] [--records FILE]
                   {impact,gaps,check,generate-sample,demo} ...

Find who must retrain when a document changes.

commands:
  impact           --doc D --new-rev R --change-type editorial|minor|major
                   [--effective YYYY-MM-DD] [--roster-out FILE.csv]
  gaps             [--doc D]
  check
  generate-sample  --out DIR
  demo

The common options can come before or after the command.
Exit codes: impact 0; gaps 0 or 1 (overdue gap); check 0 or 1 (ERROR finding);
2 for a usage error, unreadable file, missing column, or bad date.
`

// options holds the parsed command line.
type options struct {
	cmd       string
	today     *time.Time
	format    string
	days      int
	paths     map[string]string
	doc       string
	newRev    string
	change    string
	effective *time.Time
	rosterOut string
	out       string
}

// dateFlag parses a date option.
func dateFlag(dst **time.Time) func(string) error {
	return func(s string) error {
		t, err := parseDate(s)
		if err != nil {
			return err
		}
		*dst = &t
		return nil
	}
}

// choiceFlag accepts one value of a fixed list.
func choiceFlag(dst *string, choices ...string) func(string) error {
	return func(s string) error {
		if !slices.Contains(choices, s) {
			return fmt.Errorf("invalid choice: %q (choose from %s)", s, strings.Join(choices, ", "))
		}
		*dst = s
		return nil
	}
}

// addCommon adds the options that can come before or after the command.
// The top level and the command share the same targets, so the last value given wins.
func addCommon(fs *flag.FlagSet, o *options) {
	fs.Func("today", "date to use as today (default: system date)", dateFlag(&o.today))
	fs.Func("format", "text, json, or md (default text)", choiceFlag(&o.format, "text", "json", "md"))
	fs.Func("train-by-days", "days from effective date to train (default 30)", func(s string) error {
		n, err := strconv.Atoi(s)
		if err != nil {
			return fmt.Errorf("invalid int value: %q", s)
		}
		o.days = n
		return nil
	})
	for _, k := range kinds {
		fs.Func(k, "path of "+k+".csv", func(s string) error { o.paths[k] = s; return nil })
	}
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parseArgs reads the command line. It gives flag.ErrHelp for -h or --help.
func parseArgs(args []string) (*options, error) {
	o := &options{format: "text", days: 30, paths: map[string]string{}}
	for _, k := range kinds {
		o.paths[k] = k + ".csv"
	}
	top := newFlagSet("trainimpact")
	addCommon(top, o)
	if err := top.Parse(args); err != nil {
		return nil, err
	}
	if top.NArg() == 0 {
		return nil, errors.New("the following arguments are required: command")
	}
	o.cmd = top.Arg(0)
	sub := newFlagSet(o.cmd)
	addCommon(sub, o)
	var required []string
	switch o.cmd {
	case "impact":
		sub.StringVar(&o.doc, "doc", "", "document id")
		sub.StringVar(&o.newRev, "new-rev", "", "new revision")
		sub.Func("change-type", "editorial, minor, or major", choiceFlag(&o.change, changeTypes...))
		sub.Func("effective", "effective date of the change (default today)", dateFlag(&o.effective))
		sub.StringVar(&o.rosterOut, "roster-out", "", "write the roster to this CSV file")
		required = []string{"doc", "new-rev", "change-type"}
	case "gaps":
		sub.StringVar(&o.doc, "doc", "", "only this document")
	case "generate-sample":
		sub.StringVar(&o.out, "out", "", "folder for the sample files")
		required = []string{"out"}
	case "check", "demo":
	default:
		return nil, fmt.Errorf("invalid command: %q (choose from impact, gaps, check, generate-sample, demo)", o.cmd)
	}
	if err := sub.Parse(top.Args()[1:]); err != nil {
		return nil, err
	}
	if sub.NArg() > 0 {
		return nil, fmt.Errorf("unrecognized arguments: %s", strings.Join(sub.Args(), " "))
	}
	given := map[string]bool{}
	sub.Visit(func(f *flag.Flag) { given[f.Name] = true })
	var missing []string
	for _, name := range required {
		if !given[name] {
			missing = append(missing, "--"+name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("the following arguments are required: %s", strings.Join(missing, ", "))
	}
	return o, nil
}

// run is the whole program. It gives the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	o, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, usageText)
		return 0
	}
	if err == nil {
		var code int
		code, err = dispatch(o, stdout)
		if err == nil {
			return code
		}
	}
	fmt.Fprintf(stderr, "error: %v\n", err)
	return 2
}

func dispatch(o *options, w io.Writer) (int, error) {
	switch o.cmd {
	case "generate-sample":
		return runGenerate(o, w)
	case "demo":
		return runDemo(o, w)
	}
	if o.days < 0 {
		return 0, usagef("--train-by-days must be 0 or more")
	}
	if o.cmd == "impact" && revKind(o.newRev) == revNone {
		return 0, usagef("bad revision: %s", o.newRev)
	}
	d, err := load(o.paths, os.ReadFile)
	if err != nil {
		return 0, err
	}
	switch o.cmd {
	case "impact":
		return runImpact(o, d, w)
	case "gaps":
		return runGaps(o, d, w)
	}
	return runCheck(o, d, w), nil
}

// todayOf gives --today, or the system date.
func todayOf(o *options) time.Time {
	if o.today != nil {
		return *o.today
	}
	y, m, day := time.Now().Date()
	return time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
}

func runImpact(o *options, d *Data, w io.Writer) (int, error) {
	eff := todayOf(o)
	if o.effective != nil {
		eff = *o.effective
	}
	r, err := impact(d, o.doc, o.newRev, o.change, eff, o.days)
	if err != nil {
		return 0, err
	}
	if o.rosterOut != "" {
		if err := writeRoster(o.rosterOut, r); err != nil {
			return 0, err
		}
	}
	fmt.Fprintln(w, impactOut(o.format, r))
	return 0, nil
}

func writeRoster(path string, r *Impact) error {
	f, err := os.Create(path)
	if err != nil {
		return usagef("cannot write %s: %v", path, err)
	}
	cw := csv.NewWriter(f)
	cw.Write([]string{"person_id", "name", "roles", "status", "last_revision", "last_trained", "train_by"})
	for _, p := range r.People {
		cw.Write([]string{p.PersonID, p.Name, strings.Join(p.Roles, ";"), p.Status, p.LastRevision, p.LastTrained, r.TrainBy})
	}
	cw.Flush()
	err = errors.Join(cw.Error(), f.Close())
	if err != nil {
		return usagef("cannot write %s: %v", path, err)
	}
	return nil
}

func runGaps(o *options, d *Data, w io.Writer) (int, error) {
	today := todayOf(o)
	g, err := gaps(d, today, o.days, o.doc)
	if err != nil {
		return 0, err
	}
	fmt.Fprintln(w, gapsOut(o.format, today, g, gapFindings(d, g)))
	for _, x := range g {
		if x.DaysLate > 0 {
			return 1, nil
		}
	}
	return 0, nil
}

func runCheck(o *options, d *Data, w io.Writer) int {
	findings := check(d, todayOf(o), o.days)
	fmt.Fprintln(w, checkOut(o.format, findings))
	for _, f := range findings {
		if f.Sev == "ERROR" {
			return 1
		}
	}
	return 0
}

func runGenerate(o *options, w io.Writer) (int, error) {
	if err := os.MkdirAll(o.out, 0o755); err != nil {
		return 0, usagef("cannot write %s: %v", o.out, err)
	}
	for _, name := range sampleFiles {
		data, err := samples.ReadFile("samples/" + name)
		if err == nil {
			err = os.WriteFile(filepath.Join(o.out, name), data, 0o644)
		}
		if err != nil {
			return 0, usagef("cannot write %s: %v", name, err)
		}
	}
	fmt.Fprintf(w, "wrote sample files to %s\n", o.out)
	return 0, nil
}

// runDemo runs check, impact, and gaps on the embedded sample with today 2026-03-01.
// It exits 1 by design: the sample has an overdue gap.
func runDemo(o *options, w io.Writer) (int, error) {
	if o.days < 0 {
		return 0, usagef("--train-by-days must be 0 or more")
	}
	paths := map[string]string{}
	for _, k := range kinds {
		paths[k] = k + ".csv"
	}
	d, err := load(paths, func(name string) ([]byte, error) { return samples.ReadFile("samples/" + name) })
	if err != nil {
		return 0, err
	}
	o.today, o.effective, o.rosterOut = &demoToday, nil, ""
	o.doc, o.newRev, o.change = "SOP-1001", "D", "minor"
	code := runCheck(o, d, w)
	fmt.Fprintln(w)
	if _, err := runImpact(o, d, w); err != nil {
		return 0, err
	}
	fmt.Fprintln(w)
	o.doc = "" // gaps covers every document
	gapCode, err := runGaps(o, d, w)
	return max(code, gapCode), err
}
