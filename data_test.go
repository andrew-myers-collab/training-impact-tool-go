package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseDate(t *testing.T) {
	tests := []struct {
		in string
		ok bool
	}{
		{"2026-03-01", true},
		{"2024-02-29", true},
		{"0001-01-01", true},
		{"2026-02-30", false},
		{"2026-13-01", false},
		{"0000-01-01", false},
		{"01/05/2026", false},
		{"2026-3-1", false},
		{"2026-03-01T00:00", false},
		{"", false},
	}
	for _, tc := range tests {
		_, err := parseDate(tc.in)
		if (err == nil) != tc.ok {
			t.Errorf("parseDate(%q): err %v, want ok %v", tc.in, err, tc.ok)
		}
	}
}

func TestLoadRetrainOnAndRoles(t *testing.T) {
	s := base().
		with("matrix", "Packer,SOP-1,", "Inspector,SOP-1,sometimes").
		with("people", "DEMO-P001,Alex Demo, Packer ;;Packer;Inspector")
	d := loadSet(t, s)
	if d.Matrix[0].Retrain != "major" || !d.Matrix[0].OK {
		t.Errorf("blank retrain_on: got %+v, want major", d.Matrix[0])
	}
	if d.Matrix[1].OK {
		t.Errorf("bad retrain_on must not be OK: %+v", d.Matrix[1])
	}
	if got := d.People[0].Roles; !slices.Equal(got, []string{"Packer", "Inspector"}) {
		t.Errorf("roles %v", got)
	}
}

func TestLoadRowNumbersBOMAndQuotes(t *testing.T) {
	dir := base().write(t)
	reg := "\xef\xbb\xbfdoc_id,title,revision,status,effective_date\n" +
		"SOP-1,\"Demo, \"\"Quoted\"\"\nTitle\",B,effective,2026-01-01\n" +
		"\n" +
		"SOP-2,Demo Two,A,retired,2026-01-01\n"
	if err := os.WriteFile(filepath.Join(dir, "register.csv"), []byte(reg), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(append(fileArgs(dir), "--today", "2026-03-01", "check")...)
	// The quoted title spans lines 2 and 3, and line 4 is blank, so SOP-2 is on line 5.
	if code != 1 || out != "register.csv:5: TRN007 ERROR bad status: retired\n1 error(s), 0 warning(s), 0 info\n" {
		t.Fatalf("code %d, out %q", code, out)
	}
}

func TestLoadRecordWithoutDateStillCounts(t *testing.T) {
	d := loadSet(t, base().with("records", "DEMO-P001,SOP-1,B,", "DEMO-P001,SOP-1,,2026-01-05"))
	if len(d.Records) != 1 || d.Records[0].Date != nil {
		t.Fatalf("records %+v", d.Records)
	}
	if got := ruleIDs(d.Findings); !slices.Equal(got, []string{"TRN007", "TRN007"}) {
		t.Fatalf("findings %v", got)
	}
	if g, _ := gaps(d, testToday, 30, ""); len(g) != 0 {
		t.Fatalf("an undated record of the current revision must count; gaps %v", g)
	}
}

func TestLoadFirstRegisterRowWins(t *testing.T) {
	d := loadSet(t, base().with("register", "SOP-1,Demo Doc,B,effective,2026-01-01", "SOP-1,Demo Copy,C,effective,2026-02-01"))
	if len(d.Docs) != 1 || d.Register["SOP-1"].Rev != "B" {
		t.Fatalf("docs %+v", d.Docs)
	}
}
