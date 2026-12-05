package main

import (
	"slices"
	"strings"
	"testing"
)

func checkSet(t *testing.T, s fileSet) []Finding {
	t.Helper()
	return check(loadSet(t, s), testToday, 30)
}

func TestCheckCleanBaseHasNoFindings(t *testing.T) {
	if fs := checkSet(t, base()); len(fs) != 0 {
		t.Fatalf("got %v, want no findings", fs)
	}
}

// Each rule fires on one planted defect in the clean base set.
func TestCheckRulesFire(t *testing.T) {
	b := base()
	tests := []struct {
		id  string
		set fileSet
	}{
		{"TRN001", b.with("matrix", "Packer,SOP-9,minor")},
		{"TRN002", b.with("register", "SOP-1,Demo Doc,B,effective,2026-01-01", "SOP-2,Demo Two,A,effective,2026-01-01")},
		{"TRN003", b.with("people", "DEMO-P001,Alex Demo,Packer;Ghost")},
		{"TRN004", b.with("records", "DEMO-P009,SOP-1,B,2026-01-05")},
		{"TRN004", b.with("records", "DEMO-P001,SOP-9,B,2026-01-05")},
		{"TRN005", b.with("records", "DEMO-P001,SOP-1,C,2026-01-05")},
		{"TRN006", b.with("records", "DEMO-P001,SOP-1,2,2026-01-05")},
		{"TRN007", b.with("matrix", "Packer,SOP-1,sometimes")},
		{"TRN007", b.with("records", "DEMO-P001,SOP-1,B,2026-02-30")},
		{"TRN007", b.with("records", "DEMO-P001,SOP-1,B,01/05/2026")},
		{"TRN007", b.with("people", "DEMO-P001,,Packer")},
		{"TRN007", b.with("register", "SOP-1,Demo Doc,B,retired,2026-01-01")},
		{"TRN008", b.with("register", "SOP-1,Demo Doc,B,obsolete,2026-01-01")},
		{"TRN009", b.with("people", "DEMO-P001,Alex Demo,Packer", "DEMO-P001,Alex Demo,Packer")},
		{"TRN009", b.with("records", "DEMO-P001,SOP-1,B,2026-01-05", "DEMO-P001,SOP-1,B,2026-01-05")},
		{"TRN010", b.with("records")},
		{"TRN011", b.with("register", "SOP-1,Demo Doc,B,effective,2026-02-15").with("records")},
		{"TRN012", b.with("records", "DEMO-P001,SOP-1,B,2025-12-20")},
		{"TRN020", b.with("matrix", "Packer,SOP-1,minor", "Ghost,SOP-1,any")},
		{"TRN021", b.with("people", "DEMO-P001,Alex Demo,Packer", "DEMO-P002,Blake Demo,")},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			if fs := checkSet(t, tc.set); !hasRule(fs, tc.id) {
				t.Fatalf("%s did not fire; got %v", tc.id, ruleIDs(fs))
			}
		})
	}
}

// Near misses: data close to a defect that must not fire the rule.
func TestCheckRulesQuiet(t *testing.T) {
	b := base()
	tests := []struct {
		id  string
		set fileSet
	}{
		{"TRN005", b.with("records", "DEMO-P001,SOP-1,B,2026-01-05", "DEMO-P001,SOP-1,A,2025-01-05")},
		{"TRN009", b.with("records", "DEMO-P001,SOP-1,B,2026-01-05", "DEMO-P001,SOP-1,A,2025-01-05")},
		{"TRN012", b.with("records", "DEMO-P001,SOP-1,B,2026-01-01")},
		{"TRN006", b.with("records", "DEMO-P001,SOP-1,B,2026-01-05", "DEMO-P001,SOP-1,AA,2026-01-05")},
		{"TRN010", b.with("register", "SOP-1,Demo Doc,B,effective,2026-01-30").with("records")},
		{"TRN002", b.with("register", "SOP-1,Demo Doc,B,effective,2026-01-01", "SOP-2,Demo Two,A,draft,")},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			if fs := checkSet(t, tc.set); hasRule(fs, tc.id) {
				t.Fatalf("%s fired; got %v", tc.id, ruleIDs(fs))
			}
		})
	}
}

func TestTRN010AndTRN011Severity(t *testing.T) {
	late := checkSet(t, base().with("records"))
	if !slices.Equal(ruleIDs(late), []string{"TRN010"}) || late[0].Sev != "ERROR" {
		t.Fatalf("late: got %v", late)
	}
	soon := checkSet(t, base().with("register", "SOP-1,Demo Doc,B,effective,2026-02-15").with("records"))
	if !slices.Equal(ruleIDs(soon), []string{"TRN011"}) || soon[0].Sev != "WARN" {
		t.Fatalf("soon: got %v", soon)
	}
}

func TestCheckSortsByFileRowAndID(t *testing.T) {
	s := base().
		with("matrix", "Packer,SOP-1,minor", "Ghost,SOP-9,any").
		with("records", "DEMO-P009,SOP-1,B,2026-01-05", "DEMO-P001,SOP-1,B,2026-01-05")
	var got []string
	for _, f := range checkSet(t, s) {
		got = append(got, findingText(f))
	}
	want := []string{
		"matrix.csv:3: TRN001 ERROR SOP-9 is not in the register",
		"matrix.csv:3: TRN020 WARN role Ghost has no person",
		"records.csv:2: TRN004 ERROR unknown person DEMO-P009",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// Impact base: four matrix rows with each retrain_on value and a role with no person.
func impactSet() fileSet {
	return fileSet{
		"register": {"SOP-1,Demo Doc,B,effective,2026-01-01"},
		"matrix":   {"Packer,SOP-1,any", "Inspector,SOP-1,minor", "Lead,SOP-1,major", "Ghost,SOP-1,any"},
		"people":   {"DEMO-P002,Blake Demo,Inspector;Packer", "DEMO-P001,Alex Demo,Packer", "DEMO-P003,Casey Demo,Lead"},
		"records":  {},
	}
}

func TestImpactChangeRanks(t *testing.T) {
	tests := []struct {
		change string
		roles  []string
	}{
		{"editorial", []string{"Packer", "Ghost"}},
		{"minor", []string{"Packer", "Inspector", "Ghost"}},
		{"major", []string{"Packer", "Inspector", "Lead", "Ghost"}},
	}
	d := loadSet(t, impactSet())
	for _, tc := range tests {
		t.Run(tc.change, func(t *testing.T) {
			r, err := impact(d, "SOP-1", "C", tc.change, testToday, 30)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, x := range r.Roles {
				got = append(got, x.Role)
			}
			if !slices.Equal(got, tc.roles) {
				t.Fatalf("got %v, want %v", got, tc.roles)
			}
		})
	}
}

func TestImpactBlankRetrainOnIsMajor(t *testing.T) {
	d := loadSet(t, impactSet().with("matrix", "Lead,SOP-1,"))
	minor, _ := impact(d, "SOP-1", "C", "minor", testToday, 30)
	major, _ := impact(d, "SOP-1", "C", "major", testToday, 30)
	if len(minor.Roles) != 0 || len(major.Roles) != 1 || major.Roles[0].Role != "Lead" {
		t.Fatalf("minor %v, major %v", minor.Roles, major.Roles)
	}
}

func TestImpactPeopleAndTRN020(t *testing.T) {
	r, err := impact(loadSet(t, impactSet()), "SOP-1", "C", "minor", testToday, 30)
	if err != nil {
		t.Fatal(err)
	}
	want := []RoleCount{{"Packer", 2}, {"Inspector", 1}, {"Ghost", 0}}
	if !slices.Equal(r.Roles, want) {
		t.Fatalf("roles %v, want %v", r.Roles, want)
	}
	if len(r.People) != 2 || r.People[0].PersonID != "DEMO-P001" || r.People[1].PersonID != "DEMO-P002" {
		t.Fatalf("people %v", r.People)
	}
	// A person with two affected roles appears once, with both roles.
	if !slices.Equal(r.People[1].Roles, []string{"Inspector", "Packer"}) {
		t.Fatalf("roles of DEMO-P002: %v", r.People[1].Roles)
	}
	if ids := ruleIDs(r.Findings); !slices.Equal(ids, []string{"TRN020"}) || !strings.Contains(r.Findings[0].Msg, "Ghost") {
		t.Fatalf("findings %v", r.Findings)
	}
}

func TestImpactAlreadyTrained(t *testing.T) {
	s := impactSet().with("records", "DEMO-P001,SOP-1,C,2026-02-01", "DEMO-P002,SOP-1,B,2026-01-10")
	r, _ := impact(loadSet(t, s), "SOP-1", "C", "minor", testToday, 30)
	if r.People[0].Status != "ALREADY_TRAINED" || r.People[1].Status != "MUST_RETRAIN" {
		t.Fatalf("people %v", r.People)
	}
	if r.People[1].LastRevision != "B" || r.People[1].LastTrained != "2026-01-10" {
		t.Fatalf("last training of DEMO-P002: %v", r.People[1])
	}
}

func TestImpactTrainByDate(t *testing.T) {
	d := loadSet(t, impactSet())
	tests := []struct {
		effective string
		days      int
		want      string
	}{
		{"2026-03-01", 30, "2026-03-31"},
		{"2026-04-10", 45, "2026-05-25"},
		{"2026-12-31", 0, "2026-12-31"},
	}
	for _, tc := range tests {
		r, _ := impact(d, "SOP-1", "C", "minor", mustDate(tc.effective), tc.days)
		if r.TrainBy != tc.want {
			t.Errorf("%s + %d: got %s, want %s", tc.effective, tc.days, r.TrainBy, tc.want)
		}
	}
}

func TestImpactUnknownDocument(t *testing.T) {
	if _, err := impact(loadSet(t, impactSet()), "SOP-404", "C", "minor", testToday, 30); err == nil {
		t.Fatal("want an error for an unknown document")
	}
}

func TestGapsNeverAndStale(t *testing.T) {
	s := base().
		with("people", "DEMO-P001,Alex Demo,Packer", "DEMO-P002,Blake Demo,Packer").
		with("records", "DEMO-P002,SOP-1,A,2025-12-01")
	g, err := gaps(loadSet(t, s), testToday, 30, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(g) != 2 || g[0].Kind != "NEVER" || g[0].HaveRevision != "" || g[1].Kind != "STALE" || g[1].HaveRevision != "A" {
		t.Fatalf("gaps %v", g)
	}
}

func TestGapsCurrentAndIgnored(t *testing.T) {
	tests := []struct {
		name string
		set  fileSet
	}{
		{"same revision", base()},
		{"later revision", base().with("records", "DEMO-P001,SOP-1,C,2026-02-01")},
		{"draft document", base().with("register", "SOP-1,Demo Doc,B,draft,2026-01-01").with("records")},
		{"obsolete document", base().with("register", "SOP-1,Demo Doc,B,obsolete,2026-01-01").with("records")},
		{"bad effective date", base().with("register", "SOP-1,Demo Doc,B,effective,2026-02-30").with("records")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if g, _ := gaps(loadSet(t, tc.set), testToday, 30, ""); len(g) != 0 {
				t.Fatalf("gaps %v, want none", g)
			}
		})
	}
}

func TestGapsDaysLateBoundary(t *testing.T) {
	d := loadSet(t, base().with("records"))
	// Effective 2026-01-01 + 30 days = 2026-01-31: day 30 is not late, day 31 is.
	tests := []struct {
		today string
		late  int
		id    string
	}{
		{"2026-01-31", 0, "TRN011"},
		{"2026-02-01", 1, "TRN010"},
		{"2025-12-01", -61, "TRN011"},
	}
	for _, tc := range tests {
		g, _ := gaps(d, mustDate(tc.today), 30, "")
		if g[0].DaysLate != tc.late || gapFindings(d, g)[0].ID != tc.id {
			t.Errorf("today %s: days late %d (%s), want %d (%s)", tc.today, g[0].DaysLate, gapFindings(d, g)[0].ID, tc.late, tc.id)
		}
	}
}

func TestGapsIgnoreIncomparableRecord(t *testing.T) {
	// The digit revision cannot compare with letter B, so the person is NEVER trained.
	g, _ := gaps(loadSet(t, base().with("records", "DEMO-P001,SOP-1,2,2026-01-05")), testToday, 30, "")
	if len(g) != 1 || g[0].Kind != "NEVER" {
		t.Fatalf("gaps %v", g)
	}
}

func TestGapsPersonOnceForTwoRoles(t *testing.T) {
	s := base().
		with("matrix", "Packer,SOP-1,minor", "Inspector,SOP-1,any").
		with("people", "DEMO-P001,Alex Demo,Packer;Inspector").
		with("records")
	g, _ := gaps(loadSet(t, s), testToday, 30, "")
	if len(g) != 1 || !slices.Equal(g[0].Roles, []string{"Packer", "Inspector"}) {
		t.Fatalf("gaps %v", g)
	}
}

func TestGapsUnknownDocument(t *testing.T) {
	if _, err := gaps(loadSet(t, base()), testToday, 30, "SOP-404"); err == nil {
		t.Fatal("want an error for an unknown document")
	}
}
