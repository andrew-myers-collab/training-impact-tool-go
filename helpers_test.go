package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var testToday = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

// fileSet holds the data rows of the four files (without the header line).
type fileSet map[string][]string

// The clean base set. Tests change one file at a time.
func base() fileSet {
	return fileSet{
		"register": {"SOP-1,Demo Doc,B,effective,2026-01-01"},
		"matrix":   {"Packer,SOP-1,minor"},
		"people":   {"DEMO-P001,Alex Demo,Packer"},
		"records":  {"DEMO-P001,SOP-1,B,2026-01-05"},
	}
}

// with gives a copy of s with one file replaced.
func (s fileSet) with(kind string, rows ...string) fileSet {
	out := fileSet{}
	for k, v := range s {
		out[k] = v
	}
	out[kind] = rows
	return out
}

// write puts the four files with headers in a new temp folder and gives the folder.
func (s fileSet) write(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, k := range kinds {
		text := strings.Join(append([]string{strings.Join(columns[k], ",")}, s[k]...), "\n") + "\n"
		if err := os.WriteFile(filepath.Join(dir, k+".csv"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// fileArgs gives the four file options for a folder.
func fileArgs(dir string) []string {
	var out []string
	for _, k := range kinds {
		out = append(out, "--"+k, filepath.Join(dir, k+".csv"))
	}
	return slices.Clip(out) // callers append to it
}

// loadSet writes s and loads it.
func loadSet(t *testing.T, s fileSet) *Data {
	t.Helper()
	dir := s.write(t)
	paths := map[string]string{}
	for _, k := range kinds {
		paths[k] = filepath.Join(dir, k+".csv")
	}
	d, err := load(paths, os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func ruleIDs(fs []Finding) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return out
}

func hasRule(fs []Finding, id string) bool {
	for _, f := range fs {
		if f.ID == id {
			return true
		}
	}
	return false
}

// runCLI runs the program in process and gives exit code, stdout, and stderr.
func runCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// readText reads a file and changes CRLF to LF.
func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func mustDate(s string) time.Time {
	t, err := parseDate(s)
	if err != nil {
		panic(err)
	}
	return t
}
