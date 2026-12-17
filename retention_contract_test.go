package main

import "testing"

func TestRetentionRejectInvalidMetadata(t *testing.T) {
	for _, b := range []Backup{{"d", " ", 1, false}, {" ", "x", 1, false}, {"d", "x", -1, false}} {
		if _, err := Candidates([]Backup{b}, 1, 10); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
}
func TestRetentionUnmodified(t *testing.T) {
	rows := []Backup{{"d", "old", 1, false}, {"d", "new", 3, false}, {"d", "bound", 2, false}}
	got, err := Candidates(rows, 1, 2)
	if err != nil || len(got) != 1 || got[0] != "old" || rows[0].ID != "old" {
		t.Fatal(got, err, rows)
	}
}
