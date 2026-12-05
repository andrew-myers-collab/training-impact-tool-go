package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each input or usage error gives exit code 2 and a message on stderr.
func TestInputErrorsExit2(t *testing.T) {
	dir := base().write(t)
	files := fileArgs(dir)
	write := func(name, text string) string {
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	empty := write("register.csv", "")
	noColumn := write("records.csv", "person_id,doc_id,revision\nDEMO-P001,SOP-1,B\n")
	notUTF8 := write("people.csv", "person_id,name,roles\nDEMO-P001,Alex \xff,Packer\n")
	impactArgs := []string{"impact", "--doc", "SOP-1", "--new-rev", "C", "--change-type", "minor"}

	tests := []struct {
		name string
		args []string
	}{
		{"missing file", append(files, "--register", filepath.Join(dir, "nope.csv"), "check")},
		{"empty file", append(files, "--register", empty, "check")},
		{"missing column", append(files, "--records", noColumn, "check")},
		{"file not UTF-8", append(files, "--people", notUTF8, "check")},
		{"bad today", append(files, "--today", "2026-13-01", "check")},
		{"bad effective", append(append(files, impactArgs...), "--effective", "2026/04/01")},
		{"wrong option", append(files, "check", "--bogus", "1")},
		{"unknown command", append(files, "report")},
		{"no command", files},
		{"extra argument", append(files, "check", "extra")},
		{"bad format", append(files, "--format", "xml", "check")},
		{"bad change type", append(files, "impact", "--doc", "SOP-1", "--new-rev", "C", "--change-type", "huge")},
		{"missing doc option", append(files, "impact", "--new-rev", "C", "--change-type", "minor")},
		{"bad new revision", append(files, "impact", "--doc", "SOP-1", "--new-rev", "c2", "--change-type", "minor")},
		{"unknown document", append(files, "impact", "--doc", "SOP-404", "--new-rev", "C", "--change-type", "minor")},
		{"negative days", append(files, "--train-by-days", "-1", "gaps")},
		{"bad days", append(files, "--train-by-days", "ten", "gaps")},
		{"generate without out", []string{"generate-sample"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errOut := runCLI(tc.args...)
			if code != 2 || out != "" || !strings.HasPrefix(errOut, "error: ") {
				t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
			}
		})
	}
}

func TestExitCodes(t *testing.T) {
	clean := fileArgs(base().write(t))
	late := fileArgs(base().with("records").write(t))
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"check clean", append(clean, "--today", "2026-03-01", "check"), 0},
		{"gaps clean", append(clean, "--today", "2026-03-01", "gaps"), 0},
		{"check with overdue gap", append(late, "--today", "2026-03-01", "check"), 1},
		{"gaps with overdue gap", append(late, "--today", "2026-03-01", "gaps"), 1},
		{"gaps not late yet", append(late, "--today", "2026-01-31", "gaps"), 0},
		{"impact", append(late, "impact", "--doc", "SOP-1", "--new-rev", "C", "--change-type", "major"), 0},
		{"help", []string{"-h"}, 0},
		{"command help", []string{"impact", "--help"}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if code, _, errOut := runCLI(tc.args...); code != tc.want {
				t.Fatalf("code %d, want %d (stderr %q)", code, tc.want, errOut)
			}
		})
	}
}

func TestCommonOptionsBeforeOrAfterCommand(t *testing.T) {
	files := fileArgs(base().with("records").write(t))
	_, before, _ := runCLI(append(files, "--format=json", "--today=2026-03-01", "check")...)
	_, after, _ := runCLI(append(files, "check", "--format", "json", "--today", "2026-03-01")...)
	if before != after || !strings.HasPrefix(before, "{\n  \"findings\": [") {
		t.Fatalf("before %q\nafter %q", before, after)
	}
}

// The demo exits 1 by design: the sample has an overdue gap.
func TestDemoExitsOne(t *testing.T) {
	code, out, errOut := runCLI("demo")
	if code != 1 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		"matrix.csv:6: TRN020 WARN role Auditor has no person\n",
		"16 error(s), 7 warning(s), 1 info\n",
		"Affected roles: Packer (6), Inspector (3)\nMUST_RETRAIN 8 of 9 people\n",
		"Open gaps (today 2026-03-01): 6, of which 1 overdue\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("demo output has no %q", want)
		}
	}
	// The demo always uses the sample date, whatever --today says.
	if _, other, _ := runCLI("--today", "2020-01-01", "demo"); other != out {
		t.Error("demo output changed with --today")
	}
}

// The check counts on the sample match the planted defects in planted.json.
func TestSamplePlantedCounts(t *testing.T) {
	var planted struct {
		Counts map[string]int `json:"expected_counts"`
	}
	if err := json.Unmarshal([]byte(readText(t, filepath.Join("samples", "planted.json"))), &planted); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(append(fileArgs("samples"), "--format=json", "--today=2026-03-01", "check")...)
	var report struct {
		Findings []Finding `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 1 {
		t.Fatalf("code %d, err %v", code, err)
	}
	got := map[string]int{}
	for _, f := range report.Findings {
		got[f.ID]++
	}
	if len(got) != len(planted.Counts) {
		t.Errorf("rule IDs %v, want %v", got, planted.Counts)
	}
	for id, n := range planted.Counts {
		if got[id] != n {
			t.Errorf("%s: %d findings, want %d", id, got[id], n)
		}
	}
}

func TestGenerateSampleWritesSampleFiles(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	code, stdout, errOut := runCLI("generate-sample", "--out", out)
	if code != 0 || stdout != "wrote sample files to "+out+"\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, errOut)
	}
	for _, name := range sampleFiles {
		if got, want := readText(t, filepath.Join(out, name)), readText(t, filepath.Join("samples", name)); got != want {
			t.Errorf("%s differs from samples/%s", name, name)
		}
	}
}

func TestRosterWriteErrorExit2(t *testing.T) {
	files := fileArgs(base().write(t))
	folder := t.TempDir() // a folder is not a writable file
	code, out, errOut := runCLI(append(files, "impact", "--doc", "SOP-1", "--new-rev", "C",
		"--change-type", "minor", "--roster-out", folder)...)
	if code != 2 || out != "" || !strings.HasPrefix(errOut, "error: cannot write ") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}
