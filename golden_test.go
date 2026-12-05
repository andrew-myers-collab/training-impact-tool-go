package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goldenRun is one command that the original tool ran on a golden case.
type goldenRun struct {
	Name   string   `json:"name"`
	Args   []string `json:"args"`
	Exit   int      `json:"exit"`
	Roster string   `json:"roster"`
}

func readRuns(t *testing.T, dir string) []goldenRun {
	t.Helper()
	var f struct {
		Runs []goldenRun `json:"runs"`
	}
	if err := json.Unmarshal([]byte(readText(t, filepath.Join(dir, "runs.json"))), &f); err != nil {
		t.Fatal(err)
	}
	return f.Runs
}

// checkGolden runs each command of a case and compares stdout, exit code, and roster
// with the output of the original tool.
func checkGolden(t *testing.T, name string) {
	dir := filepath.Join("golden", name)
	runs := readRuns(t, dir)
	if len(runs) == 0 {
		t.Fatalf("no runs in %s", dir)
	}
	for _, r := range runs {
		t.Run(r.Name, func(t *testing.T) {
			roster := filepath.Join(t.TempDir(), "roster.csv")
			args := fileArgs(dir)
			for _, a := range r.Args {
				args = append(args, strings.ReplaceAll(a, "{roster}", roster))
			}
			code, out, errOut := runCLI(args...)
			if code != r.Exit {
				t.Errorf("exit code %d, want %d (stderr %q)", code, r.Exit, errOut)
			}
			want := readText(t, filepath.Join(dir, "expected", r.Name+".out"))
			if out != want {
				t.Errorf("stdout differs from golden file\n--- got ---\n%s\n--- want ---\n%s", out, want)
			}
			if r.Exit == 2 && !strings.HasPrefix(errOut, "error: ") {
				t.Errorf("stderr %q does not start with \"error: \"", errOut)
			}
			if r.Roster != "" {
				got := readText(t, roster)
				if want := readText(t, filepath.Join(dir, "expected", r.Roster)); got != want {
					t.Errorf("roster differs\n--- got ---\n%s\n--- want ---\n%s", got, want)
				}
			}
		})
	}
}

// The golden cases: a clean set, the planted sample, and edge cases.
var goldenCases = []string{"clean", "planted", "edge"}

func TestGoldenClean(t *testing.T)   { checkGolden(t, goldenCases[0]) }
func TestGoldenPlanted(t *testing.T) { checkGolden(t, goldenCases[1]) }
func TestGoldenEdge(t *testing.T)    { checkGolden(t, goldenCases[2]) }

func TestGoldenCasesHaveInputsAndRuns(t *testing.T) {
	if len(goldenCases) < 3 {
		t.Fatalf("%d golden cases, want 3 or more", len(goldenCases))
	}
	for _, c := range goldenCases {
		for _, name := range append([]string{"runs.json"}, sampleFiles[:4]...) {
			if _, err := os.Stat(filepath.Join("golden", c, name)); err != nil {
				t.Error(err)
			}
		}
	}
}
