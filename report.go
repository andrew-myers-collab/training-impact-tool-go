package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

func findingText(f Finding) string {
	return fmt.Sprintf("%s:%d: %s %s %s", f.File, f.Row, f.ID, f.Sev, f.Msg)
}

// toJSON gives indented JSON with only ASCII characters, the same text as the original tool.
func toJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		panic(err) // the report types always encode
	}
	var b strings.Builder
	for _, r := range strings.TrimSuffix(buf.String(), "\n") {
		if r < 0x7f {
			b.WriteRune(r)
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			fmt.Fprintf(&b, `\u%04x`, u)
		}
	}
	return b.String()
}

func mdTable(head []string, rows [][]string) []string {
	out := []string{"| " + strings.Join(head, " | ") + " |", "|" + strings.Repeat("---|", len(head))}
	for _, r := range rows {
		out = append(out, "| "+strings.Join(r, " | ")+" |")
	}
	return out
}

func nonNil(fs []Finding) []Finding {
	if fs == nil {
		return []Finding{}
	}
	return fs
}

func checkOut(format string, findings []Finding) string {
	var c struct {
		Error int `json:"error"`
		Warn  int `json:"warn"`
		Info  int `json:"info"`
	}
	for _, f := range findings {
		switch f.Sev {
		case "ERROR":
			c.Error++
		case "WARN":
			c.Warn++
		case "INFO":
			c.Info++
		}
	}
	if format == "json" {
		return toJSON(struct {
			Findings []Finding `json:"findings"`
			Summary  any       `json:"summary"`
		}{nonNil(findings), c})
	}
	summary := fmt.Sprintf("%d error(s), %d warning(s), %d info", c.Error, c.Warn, c.Info)
	var lines []string
	if format == "md" {
		var rows [][]string
		for _, f := range findings {
			rows = append(rows, []string{f.File, fmt.Sprint(f.Row), f.ID, f.Sev, f.Msg})
		}
		lines = append([]string{"## Check", ""}, mdTable([]string{"File", "Row", "ID", "Severity", "Message"}, rows)...)
		lines = append(lines, "", summary)
	} else {
		for _, f := range findings {
			lines = append(lines, findingText(f))
		}
		lines = append(lines, summary)
	}
	return strings.Join(lines, "\n")
}

func lastTraining(p ImpactPerson) string {
	if p.LastRevision == "" {
		return "never trained"
	}
	return strings.TrimRightFunc("last trained rev "+p.LastRevision+" "+p.LastTrained, unicode.IsSpace)
}

func impactOut(format string, r *Impact) string {
	must, done := []ImpactPerson{}, []ImpactPerson{}
	for _, p := range r.People {
		if p.Status == "MUST_RETRAIN" {
			must = append(must, p)
		} else {
			done = append(done, p)
		}
	}
	if format == "json" {
		type change struct {
			DocID      string `json:"doc_id"`
			NewRev     string `json:"new_rev"`
			ChangeType string `json:"change_type"`
			Effective  string `json:"effective"`
			TrainBy    string `json:"train_by"`
		}
		type counts struct {
			MustRetrain    int `json:"must_retrain"`
			AlreadyTrained int `json:"already_trained"`
			Affected       int `json:"affected"`
		}
		return toJSON(struct {
			Change         change         `json:"change"`
			Roles          []RoleCount    `json:"roles"`
			MustRetrain    []ImpactPerson `json:"must_retrain"`
			AlreadyTrained []ImpactPerson `json:"already_trained"`
			Counts         counts         `json:"counts"`
			Findings       []Finding      `json:"findings"`
		}{
			change{r.DocID, r.NewRev, r.ChangeType, r.Effective, r.TrainBy},
			r.Roles, must, done,
			counts{len(must), len(done), len(r.People)},
			nonNil(r.Findings),
		})
	}
	head := fmt.Sprintf("Change %s -> %s (%s), effective %s, train by %s",
		r.DocID, r.NewRev, r.ChangeType, r.Effective, r.TrainBy)
	var parts []string
	for _, x := range r.Roles {
		parts = append(parts, fmt.Sprintf("%s (%d)", x.Role, x.People))
	}
	roles := strings.Join(parts, ", ")
	if roles == "" {
		roles = "none"
	}
	total := fmt.Sprintf("MUST_RETRAIN %d of %d people", len(must), len(r.People))
	alreadyLine := fmt.Sprintf("ALREADY_TRAINED %d", len(done))

	var lines []string
	if format == "md" {
		var rows [][]string
		for _, p := range must {
			rows = append(rows, []string{p.PersonID, p.Name, strings.Join(p.Roles, ", "), lastTraining(p)})
		}
		lines = []string{"## " + head, "", "Affected roles: " + roles, "", "**" + total + "**", ""}
		lines = append(lines, mdTable([]string{"Person", "Name", "Roles", "Last training"}, rows)...)
		lines = append(lines, "", alreadyLine, "")
		for _, f := range r.Findings {
			lines = append(lines, "- "+findingText(f))
		}
		return strings.Join(lines, "\n")
	}
	lines = []string{head, "Affected roles: " + roles, total}
	for _, p := range must {
		lines = append(lines, fmt.Sprintf("  %s  %-12s  %s", p.PersonID, strings.Join(p.Roles, ", "), lastTraining(p)))
	}
	lines = append(lines, alreadyLine)
	for _, f := range r.Findings {
		lines = append(lines, findingText(f))
	}
	return strings.Join(lines, "\n")
}

func gapsOut(format string, today time.Time, list []Gap, findings []Finding) string {
	over := 0
	for _, g := range list {
		if g.DaysLate > 0 {
			over++
		}
	}
	line := fmt.Sprintf("Open gaps (today %s): %d, of which %d overdue", isoDate(today), len(list), over)
	switch format {
	case "json":
		return toJSON(struct {
			Today    string    `json:"today"`
			Open     int       `json:"open"`
			Overdue  int       `json:"overdue"`
			Gaps     []Gap     `json:"gaps"`
			Findings []Finding `json:"findings"`
		}{isoDate(today), len(list), over, list, nonNil(findings)})
	case "md":
		var rows [][]string
		for _, g := range list {
			have := g.HaveRevision
			if have == "" {
				have = "-"
			}
			rows = append(rows, []string{g.PersonID, g.Name, g.DocID, g.Kind, have, g.NeedRevision, fmt.Sprint(g.DaysLate)})
		}
		lines := append([]string{"## Gaps", "", line, ""},
			mdTable([]string{"Person", "Name", "Document", "Kind", "Has", "Needs", "Days late"}, rows)...)
		return strings.Join(lines, "\n")
	}
	lines := []string{line}
	for _, f := range findings {
		lines = append(lines, findingText(f))
	}
	return strings.Join(lines, "\n")
}
