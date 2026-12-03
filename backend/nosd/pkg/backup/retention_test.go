package backup

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// snapsAt makes one snapshot per time, ids "s0", "s1", ... in the given order.
func snapsAt(times ...time.Time) []*Snapshot {
	out := make([]*Snapshot, len(times))
	for i, t := range times {
		out[i] = &Snapshot{ID: fmt.Sprintf("s%d", i), CreatedAt: t}
	}
	return out
}

func kept(snaps []*Snapshot, r RetentionPolicy) string {
	keep := keepByRetention(snaps, r, time.UTC)
	var ids []string
	for id := range keep {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestRetentionKeepsOnePerDay(t *testing.T) {
	// Four snapshots on 3 December, two on the 2nd, one on the 1st.
	s := snapsAt(at("2026-12-03 18:00"), at("2026-12-03 12:00"), at("2026-12-03 06:00"), at("2026-12-03 00:30"),
		at("2026-12-02 18:00"), at("2026-12-02 06:00"), at("2026-12-01 18:00"))
	// Days: 2 keeps the newest of the 3rd and of the 2nd (it kept the newest
	// two snapshots, both from the 3rd).
	if got := kept(s, RetentionPolicy{Days: 2}); got != "s0,s4" {
		t.Fatalf("days 2: %s", got)
	}
	if got := kept(s, RetentionPolicy{Days: 7}); got != "s0,s4,s6" {
		t.Fatalf("days 7: %s", got)
	}
}

func TestRetentionKeepsOnePerISOWeek(t *testing.T) {
	// 2026-12-03 is a Thursday (week 49); 2026-11-30 the Monday of it;
	// 2026-11-29 the Sunday of week 48; 2026-11-22 week 47.
	s := snapsAt(at("2026-12-03 03:00"), at("2026-11-30 03:00"), at("2026-11-29 03:00"), at("2026-11-23 03:00"), at("2026-11-22 03:00"))
	// The old key ("2006-W01" is year-W-month) put all of these in one
	// "week", so weeks: 3 kept one snapshot.
	if got := kept(s, RetentionPolicy{Weeks: 3}); got != "s0,s2,s4" {
		t.Fatalf("weeks 3: %s", got)
	}
}

func TestRetentionMonthsYearsAndMinKeep(t *testing.T) {
	s := snapsAt(at("2026-12-03 03:00"), at("2026-11-15 03:00"), at("2026-11-01 03:00"), at("2026-10-01 03:00"), at("2025-12-31 03:00"), at("2024-06-01 03:00"))
	if got := kept(s, RetentionPolicy{Months: 2}); got != "s0,s1" {
		t.Fatalf("months 2: %s", got)
	}
	if got := kept(s, RetentionPolicy{Years: 2}); got != "s0,s4" {
		t.Fatalf("years 2: %s", got)
	}
	// MinKeep keeps the newest whatever else; periods add to it.
	if got := kept(s, RetentionPolicy{MinKeep: 2, Years: 3}); got != "s0,s1,s4,s5" {
		t.Fatalf("min 2 + years 3: %s", got)
	}
	// No retention set: everything stays (it used to delete them all).
	if got := kept(s, RetentionPolicy{}); got != "s0,s1,s2,s3,s4,s5" {
		t.Fatalf("empty policy: %s", got)
	}
	// The input order doesn't matter.
	rev := append([]*Snapshot(nil), s...)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	if got := kept(rev, RetentionPolicy{Months: 2}); got != "s0,s1" {
		t.Fatalf("reversed: %s", got)
	}
}
