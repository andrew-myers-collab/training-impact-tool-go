package main

import (
	"slices"
	"testing"
)

// The JSON text equals the text of the original: ASCII only, no HTML escapes, two-space indent.
func TestToJSONMatchesOriginalEscapes(t *testing.T) {
	got := toJSON(struct {
		Name string `json:"name"`
	}{"Ana Démo <&> \x7f \U0001F600 tab\there"})
	want := "{\n  \"name\": \"Ana D\\u00e9mo <&> \\u007f \\ud83d\\ude00 tab\\there\"\n}"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if got := toJSON([]Finding{}); got != "[]" {
		t.Fatalf("empty list: got %s", got)
	}
}

func TestMarkdownTable(t *testing.T) {
	got := mdTable([]string{"A", "B"}, [][]string{{"1", "x"}})
	want := []string{"| A | B |", "|---|---|", "| 1 | x |"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestLastTrainingText(t *testing.T) {
	tests := []struct {
		p    ImpactPerson
		want string
	}{
		{ImpactPerson{}, "never trained"},
		{ImpactPerson{LastRevision: "B", LastTrained: "2026-01-10"}, "last trained rev B 2026-01-10"},
		{ImpactPerson{LastRevision: "B"}, "last trained rev B"}, // a record with no valid date
	}
	for _, tc := range tests {
		if got := lastTraining(tc.p); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
