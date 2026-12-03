package db

import (
	"fmt"
	"testing"
	"time"
)

// The activity log drops entries past their age, and the oldest beyond the
// count it keeps (pre-v1 #87: nothing pruned it).
func TestPruneActivityLog(t *testing.T) {
	d := openTestDB(t)
	for i := 0; i < 5; i++ {
		if err := d.LogActivity("s", fmt.Sprint(i), "upload", "success", "", 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.db.Exec(`UPDATE activity_log SET created_at = datetime('now', '-40 days') WHERE path IN ('0', '1')`); err != nil {
		t.Fatal(err)
	}
	if err := d.PruneActivityLog(30*24*time.Hour, 2); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetRecentActivity(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != "4" || got[1].Path != "3" {
		t.Fatalf("kept %+v", got)
	}
}
