package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// usageError is a bad option, unreadable file, missing column, or bad date. Exit code 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error { return usageError{fmt.Sprintf(format, args...)} }

// Finding is one check result. Row is the CSV line number (the header is line 1).
type Finding struct {
	File string `json:"file"`
	Row  int    `json:"row"`
	ID   string `json:"id"`
	Sev  string `json:"severity"`
	Msg  string `json:"message"`
}

// Doc is one register row.
type Doc struct {
	Row                    int
	ID, Title, Rev, Status string
	Eff                    *time.Time // nil when blank or bad
}

// MatrixRow says that a role must train on a document.
type MatrixRow struct {
	Row                  int
	Role, DocID, Retrain string
	OK                   bool // false when retrain_on is not a known value
}

// Person is one people row, with roles in file order and without duplicates.
type Person struct {
	Row      int
	ID, Name string
	Roles    []string
}

// Record is one training record. Date is nil when blank or bad.
type Record struct {
	Row             int
	PersonID, DocID string
	Rev             string
	Date            *time.Time
}

// The four input files, in the order that findings sort.
var kinds = []string{"register", "matrix", "people", "records"}

var columns = map[string][]string{
	"register": {"doc_id", "title", "revision", "status", "effective_date"},
	"matrix":   {"role", "doc_id", "retrain_on"},
	"people":   {"person_id", "name", "roles"},
	"records":  {"person_id", "doc_id", "revision", "trained_date"},
}

var (
	statuses      = []string{"draft", "effective", "obsolete"}
	retrainValues = []string{"any", "minor", "major"}
)

// Data holds the loaded files.
type Data struct {
	Names    map[string]string // kind -> file name shown in findings
	Docs     []*Doc            // register in file order, first row of each doc_id
	Register map[string]*Doc
	Matrix   []MatrixRow
	People   []Person
	Records  []Record
	Findings []Finding // TRN007 findings found while loading

	records map[[2]string][]Record // (person_id, doc_id) -> records
}

func (d *Data) add(kind string, row int, id, sev, msg string) {
	d.Findings = append(d.Findings, Finding{d.Names[kind], row, id, sev, msg})
}

func (d *Data) recordsOf(personID, docID string) []Record {
	return d.records[[2]string{personID, docID}]
}

// parseDate reads YYYY-MM-DD and rejects every other text.
func parseDate(s string) (time.Time, error) {
	bad := fmt.Errorf("bad date (use YYYY-MM-DD): %s", s)
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return time.Time{}, bad
	}
	for i := 0; i < len(s); i++ {
		if i != 4 && i != 7 && (s[i] < '0' || s[i] > '9') {
			return time.Time{}, bad
		}
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.Year() < 1 {
		return time.Time{}, bad
	}
	return t, nil
}

func isoDate(t time.Time) string { return t.Format(time.DateOnly) }

// csvRow is one data row with its line number and trimmed values by column name.
type csvRow struct {
	line int
	vals map[string]string
}

func readRows(path string, src []byte, kind string) ([]csvRow, error) {
	src = bytes.TrimPrefix(src, []byte{0xEF, 0xBB, 0xBF}) // UTF-8 byte order mark
	if !utf8.Valid(src) {
		return nil, usagef("cannot read %s: the file is not UTF-8", path)
	}
	r := csv.NewReader(bytes.NewReader(src))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil && err != io.EOF {
		return nil, usagef("cannot read %s: %v", path, err)
	}
	index := map[string]int{}
	for i, h := range header {
		index[h] = i // the last column of a repeated name wins
	}
	var missing []string
	for _, c := range columns[kind] {
		if _, ok := index[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return nil, usagef("%s: missing column %s", path, strings.Join(missing, ", "))
	}
	var rows []csvRow
	for {
		rec, err := r.Read()
		if err == io.EOF {
			return rows, nil
		}
		if err != nil {
			return nil, usagef("cannot read %s: %v", path, err)
		}
		// The row number is the line where the record ends.
		last := len(rec) - 1
		line, _ := r.FieldPos(last)
		line += strings.Count(rec[last], "\n")
		vals := map[string]string{}
		for name, i := range index {
			if i < len(rec) {
				vals[name] = strings.TrimSpace(rec[i])
			}
		}
		rows = append(rows, csvRow{line, vals})
	}
}

// load reads the four files. paths maps kind -> path; read gives the bytes of a path.
func load(paths map[string]string, read func(string) ([]byte, error)) (*Data, error) {
	d := &Data{Names: map[string]string{}, Register: map[string]*Doc{}, records: map[[2]string][]Record{}}
	rows := map[string][]csvRow{}
	for _, k := range kinds {
		d.Names[k] = filepath.Base(paths[k])
		src, err := read(paths[k])
		if err != nil {
			return nil, usagef("cannot read %s: %v", paths[k], err)
		}
		if rows[k], err = readRows(paths[k], src, k); err != nil {
			return nil, err
		}
	}

	// required adds TRN007 for each empty field and tells if any was empty.
	required := func(kind string, r csvRow, fields ...string) bool {
		bad := false
		for _, f := range fields {
			if r.vals[f] == "" {
				d.add(kind, r.line, "TRN007", "ERROR", "empty required field: "+f)
				bad = true
			}
		}
		return bad
	}
	dateOf := func(kind string, r csvRow, field string) *time.Time {
		v := r.vals[field]
		if v == "" {
			return nil
		}
		t, err := parseDate(v)
		if err != nil {
			d.add(kind, r.line, "TRN007", "ERROR", fmt.Sprintf("bad date in %s: %s", field, v))
			return nil
		}
		return &t
	}

	for _, r := range rows["register"] {
		v := r.vals
		required("register", r, "doc_id", "title", "revision", "status")
		if v["status"] != "" && !slices.Contains(statuses, v["status"]) {
			d.add("register", r.line, "TRN007", "ERROR", "bad status: "+v["status"])
		}
		if v["status"] == "effective" && v["effective_date"] == "" {
			d.add("register", r.line, "TRN007", "ERROR", "empty required field: effective_date")
		}
		eff := dateOf("register", r, "effective_date")
		if v["doc_id"] != "" && v["revision"] != "" && d.Register[v["doc_id"]] == nil {
			doc := &Doc{r.line, v["doc_id"], v["title"], v["revision"], v["status"], eff}
			d.Register[doc.ID] = doc
			d.Docs = append(d.Docs, doc)
		}
	}

	for _, r := range rows["matrix"] {
		if required("matrix", r, "role", "doc_id") {
			continue
		}
		value := r.vals["retrain_on"]
		if value == "" {
			value = "major" // blank means major
		}
		ok := slices.Contains(retrainValues, value)
		if !ok {
			d.add("matrix", r.line, "TRN007", "ERROR", "bad retrain_on: "+value)
		}
		d.Matrix = append(d.Matrix, MatrixRow{r.line, r.vals["role"], r.vals["doc_id"], value, ok})
	}

	for _, r := range rows["people"] {
		if required("people", r, "person_id", "name") {
			continue
		}
		roles := []string{}
		for _, x := range strings.Split(r.vals["roles"], ";") {
			x = strings.TrimSpace(x)
			if x != "" && !slices.Contains(roles, x) {
				roles = append(roles, x)
			}
		}
		d.People = append(d.People, Person{r.line, r.vals["person_id"], r.vals["name"], roles})
	}

	for _, r := range rows["records"] {
		v := r.vals
		// A record without a date still counts; one without person, document or revision does not.
		if required("records", r, "person_id", "doc_id", "revision", "trained_date") &&
			(v["person_id"] == "" || v["doc_id"] == "" || v["revision"] == "") {
			continue
		}
		rec := Record{r.line, v["person_id"], v["doc_id"], v["revision"], dateOf("records", r, "trained_date")}
		d.Records = append(d.Records, rec)
		key := [2]string{rec.PersonID, rec.DocID}
		d.records[key] = append(d.records[key], rec)
	}
	return d, nil
}
