package main

import (
	"fmt"
	"slices"
	"sort"
	"time"
)

// Change types in rank order: editorial = 0, minor = 1, major = 2.
var changeTypes = []string{"editorial", "minor", "major"}

// retrainRank gives the lowest change rank that triggers a matrix row.
var retrainRank = map[string]int{"any": 0, "minor": 1, "major": 2}

// roleMembers maps role -> people with that role, in file order. A repeated person_id counts once.
func roleMembers(d *Data) map[string][]Person {
	out := map[string][]Person{}
	seen := map[string]bool{}
	for _, p := range d.People {
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		for _, r := range p.Roles {
			out[r] = append(out[r], p)
		}
	}
	return out
}

// lastRecord gives the record with the highest revision.
func lastRecord(d *Data, personID, docID string) (Record, bool) {
	recs := d.recordsOf(personID, docID)
	if len(recs) == 0 {
		return Record{}, false
	}
	best := recs[0]
	for _, r := range recs[1:] {
		if isLater(r.Rev, best.Rev) {
			best = r
		}
	}
	return best, true
}

// daysFrom gives the number of days from a to b.
func daysFrom(a, b time.Time) int {
	return int((b.Unix() - a.Unix()) / 86400)
}

// RoleCount is one affected role and its number of people.
type RoleCount struct {
	Role   string `json:"role"`
	People int    `json:"people"`
}

// ImpactPerson is one affected person.
type ImpactPerson struct {
	PersonID     string   `json:"person_id"`
	Name         string   `json:"name"`
	Roles        []string `json:"roles"`
	Status       string   `json:"status"`
	LastRevision string   `json:"last_revision"`
	LastTrained  string   `json:"last_trained"`
}

// Impact is the result of a planned change.
type Impact struct {
	DocID, NewRev, ChangeType string
	Effective, TrainBy        string
	Roles                     []RoleCount
	People                    []ImpactPerson
	Findings                  []Finding
}

// impact lists the affected roles and people for a planned change of one document.
func impact(d *Data, docID, newRev, change string, effective time.Time, days int) (*Impact, error) {
	if d.Register[docID] == nil {
		return nil, usagef("unknown document: %s", docID)
	}
	rank := slices.Index(changeTypes, change)

	// Affected roles in the order of the first matrix row that triggers each one.
	var roles []string
	roleRow := map[string]int{}
	for _, m := range d.Matrix {
		if m.DocID == docID && m.OK && rank >= retrainRank[m.Retrain] {
			if _, ok := roleRow[m.Role]; !ok {
				roleRow[m.Role] = m.Row
				roles = append(roles, m.Role)
			}
		}
	}
	members := roleMembers(d)
	res := &Impact{
		DocID: docID, NewRev: newRev, ChangeType: change,
		Effective: isoDate(effective), TrainBy: isoDate(effective.AddDate(0, 0, days)),
		Roles: []RoleCount{}, People: []ImpactPerson{}, Findings: []Finding{},
	}
	for _, role := range roles {
		res.Roles = append(res.Roles, RoleCount{role, len(members[role])})
		if len(members[role]) == 0 {
			res.Findings = append(res.Findings, Finding{d.Names["matrix"], roleRow[role], "TRN020", "WARN",
				fmt.Sprintf("role %s has no person", role)})
		}
	}

	people := slices.Clone(d.People)
	sort.SliceStable(people, func(i, j int) bool { return people[i].ID < people[j].ID })
	seen := map[string]bool{}
	for _, p := range people {
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		var causes []string
		for _, r := range p.Roles {
			if _, ok := roleRow[r]; ok {
				causes = append(causes, r)
			}
		}
		if len(causes) == 0 {
			continue
		}
		status := "MUST_RETRAIN"
		for _, r := range d.recordsOf(p.ID, docID) {
			if r.Rev == newRev {
				status = "ALREADY_TRAINED"
			}
		}
		ip := ImpactPerson{PersonID: p.ID, Name: p.Name, Roles: causes, Status: status}
		if last, ok := lastRecord(d, p.ID, docID); ok {
			ip.LastRevision = last.Rev
			if last.Date != nil {
				ip.LastTrained = isoDate(*last.Date)
			}
		}
		res.People = append(res.People, ip)
	}
	return res, nil
}

// Gap is one person who is not trained on the current revision of an effective document.
type Gap struct {
	PersonID     string   `json:"person_id"`
	Name         string   `json:"name"`
	DocID        string   `json:"doc_id"`
	Roles        []string `json:"roles"`
	Kind         string   `json:"kind"`
	HaveRevision string   `json:"have_revision"`
	NeedRevision string   `json:"need_revision"`
	DaysLate     int      `json:"days_late"`
	Row          int      `json:"row"`
}

// gaps lists open training gaps by document (register order), then by person_id.
// An empty onlyDoc means all documents.
func gaps(d *Data, today time.Time, days int, onlyDoc string) ([]Gap, error) {
	if onlyDoc != "" && d.Register[onlyDoc] == nil {
		return nil, usagef("unknown document: %s", onlyDoc)
	}
	members := roleMembers(d)
	out := []Gap{}
	for _, doc := range d.Docs {
		if doc.Status != "effective" || doc.Eff == nil || (onlyDoc != "" && doc.ID != onlyDoc) {
			continue
		}
		// Each person once, with all the roles that need this document.
		type need struct {
			person Person
			roles  []string
		}
		needed := map[string]*need{}
		for _, m := range d.Matrix {
			if m.DocID != doc.ID {
				continue
			}
			for _, p := range members[m.Role] {
				n := needed[p.ID]
				if n == nil {
					n = &need{person: p}
					needed[p.ID] = n
				}
				if !slices.Contains(n.roles, m.Role) {
					n.roles = append(n.roles, m.Role)
				}
			}
		}
		late := daysFrom(doc.Eff.AddDate(0, 0, days), today)
		ids := make([]string, 0, len(needed))
		for id := range needed {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			have, current := "", false
			for _, r := range d.recordsOf(id, doc.ID) {
				c, ok := compareRevs(r.Rev, doc.Rev)
				switch {
				case !ok:
					// TRN006 reports this record.
				case c >= 0:
					current = true
				case have == "" || isLater(r.Rev, have):
					have = r.Rev
				}
			}
			if current {
				continue
			}
			kind := "NEVER"
			if have != "" {
				kind = "STALE"
			}
			n := needed[id]
			out = append(out, Gap{id, n.person.Name, doc.ID, n.roles, kind, have, doc.Rev, late, n.person.Row})
		}
	}
	return out, nil
}

// gapFindings turns gaps into TRN010 (late) and TRN011 (not late yet) findings.
func gapFindings(d *Data, list []Gap) []Finding {
	out := []Finding{}
	for _, g := range list {
		detail := "needs rev " + g.NeedRevision
		if g.Kind == "STALE" {
			detail += ", has rev " + g.HaveRevision
		}
		msg := fmt.Sprintf("%s %s on %s (%s); days late %d", g.PersonID, g.Kind, g.DocID, detail, g.DaysLate)
		id, sev := "TRN011", "WARN"
		if g.DaysLate > 0 {
			id, sev = "TRN010", "ERROR"
		}
		out = append(out, Finding{d.Names["people"], g.Row, id, sev, msg})
	}
	return out
}

// check runs all data checks and gives the findings sorted by file, row and rule ID.
func check(d *Data, today time.Time, days int) []Finding {
	fs := slices.Clone(d.Findings)
	add := func(kind string, row int, id, sev, msg string) {
		fs = append(fs, Finding{d.Names[kind], row, id, sev, msg})
	}
	matrixDocs, matrixRoles := map[string]bool{}, map[string]bool{}
	for _, m := range d.Matrix {
		matrixDocs[m.DocID], matrixRoles[m.Role] = true, true
	}
	for _, m := range d.Matrix {
		doc := d.Register[m.DocID]
		switch {
		case doc == nil:
			add("matrix", m.Row, "TRN001", "ERROR", m.DocID+" is not in the register")
		case doc.Status == "obsolete":
			add("matrix", m.Row, "TRN008", "ERROR", m.DocID+" is obsolete")
		}
	}
	for _, doc := range d.Docs {
		if doc.Status == "effective" && !matrixDocs[doc.ID] {
			add("register", doc.Row, "TRN002", "WARN", doc.ID+" is effective but no role must train")
		}
	}
	ids, peopleRoles := map[string]bool{}, map[string]bool{}
	for _, p := range d.People {
		if ids[p.ID] {
			add("people", p.Row, "TRN009", "ERROR", "duplicate person_id "+p.ID)
		}
		ids[p.ID] = true
		if len(p.Roles) == 0 {
			add("people", p.Row, "TRN021", "WARN", p.ID+" has no roles")
		}
		for _, r := range p.Roles {
			peopleRoles[r] = true
			if !matrixRoles[r] {
				add("people", p.Row, "TRN003", "ERROR", fmt.Sprintf("%s has role %s, which no matrix row uses", p.ID, r))
			}
		}
	}
	firstRow := map[string]bool{}
	for _, m := range d.Matrix {
		if firstRow[m.Role] {
			continue
		}
		firstRow[m.Role] = true
		if !peopleRoles[m.Role] {
			add("matrix", m.Row, "TRN020", "WARN", fmt.Sprintf("role %s has no person", m.Role))
		}
	}
	seen := map[[3]string]bool{}
	for _, r := range d.Records {
		doc := d.Register[r.DocID]
		if !ids[r.PersonID] {
			add("records", r.Row, "TRN004", "ERROR", "unknown person "+r.PersonID)
		}
		if doc == nil {
			add("records", r.Row, "TRN004", "ERROR", "unknown document "+r.DocID)
		}
		key := [3]string{r.PersonID, r.DocID, r.Rev}
		if seen[key] {
			add("records", r.Row, "TRN009", "ERROR", fmt.Sprintf("duplicate record %s %s rev %s", r.PersonID, r.DocID, r.Rev))
		}
		seen[key] = true
		if doc == nil {
			continue
		}
		c, ok := compareRevs(r.Rev, doc.Rev)
		switch {
		case !ok:
			add("records", r.Row, "TRN006", "ERROR",
				fmt.Sprintf("cannot compare revision %s with register revision %s", r.Rev, doc.Rev))
		case c == 1:
			add("records", r.Row, "TRN005", "ERROR",
				fmt.Sprintf("revision %s is later than register revision %s", r.Rev, doc.Rev))
		case c == 0 && r.Date != nil && doc.Eff != nil && r.Date.Before(*doc.Eff):
			add("records", r.Row, "TRN012", "INFO", fmt.Sprintf("%s trained %s before %s rev %s was effective %s",
				r.PersonID, isoDate(*r.Date), doc.ID, doc.Rev, isoDate(*doc.Eff)))
		}
	}
	g, _ := gaps(d, today, days, "")
	fs = append(fs, gapFindings(d, g)...)

	// Sort by file (in kind order), then row, then rule ID. Equal keys keep their order.
	order := map[string]int{}
	for i, k := range kinds {
		order[d.Names[k]] = i
	}
	rank := func(file string) int {
		if i, ok := order[file]; ok {
			return i
		}
		return 9
	}
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if ra, rb := rank(a.File), rank(b.File); ra != rb {
			return ra < rb
		}
		if a.Row != b.Row {
			return a.Row < b.Row
		}
		return a.ID < b.ID
	})
	return fs
}
