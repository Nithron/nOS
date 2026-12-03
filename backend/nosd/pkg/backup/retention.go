package backup

import (
	"fmt"
	"sort"
	"time"
)

// Retention (pre-v1 F-10, item 54). A schedule's snapshots are kept by
// calendar period, the way restic's --keep-daily and its kin work: the
// newest snapshot of each of the last Days days that have one, of each of
// the last Weeks ISO weeks, Months months and Years years, and always the
// newest MinKeep. A snapshot kept for any reason stays. A schedule with no
// retention set (all zero) deletes nothing.
//
// It replaced a selection whose "weekly" key was the month (Go's
// "2006-W01" is year-W-month), whose "days" kept the newest N snapshots
// whatever their day, and which deleted through the agent while holding
// the scheduler's lock.

// keepByRetention returns the ids of the snapshots to keep; the others may
// be deleted.
func keepByRetention(snaps []*Snapshot, r RetentionPolicy, loc *time.Location) map[string]bool {
	keep := map[string]bool{}
	if r == (RetentionPolicy{}) {
		// No retention set: nothing is deleted (it deleted every snapshot).
		for _, s := range snaps {
			keep[s.ID] = true
		}
		return keep
	}
	sorted := append([]*Snapshot(nil), snaps...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].CreatedAt.After(sorted[j].CreatedAt) })
	for i := 0; i < r.MinKeep && i < len(sorted); i++ {
		keep[sorted[i].ID] = true
	}
	periods := []struct {
		n   int
		key func(time.Time) string
	}{
		{r.Days, func(t time.Time) string { return t.Format("2006-01-02") }},
		{r.Weeks, func(t time.Time) string { y, w := t.ISOWeek(); return fmt.Sprintf("%d-W%02d", y, w) }},
		{r.Months, func(t time.Time) string { return t.Format("2006-01") }},
		{r.Years, func(t time.Time) string { return t.Format("2006") }},
	}
	for _, p := range periods {
		seen := map[string]bool{}
		for _, s := range sorted {
			if len(seen) >= p.n {
				break
			}
			k := p.key(s.CreatedAt.In(loc))
			if !seen[k] {
				seen[k] = true // the newest of its period, sorted newest first
				keep[s.ID] = true
			}
		}
	}
	return keep
}

// applyRetention deletes a schedule's snapshots that its retention doesn't
// keep. The agent is called without the scheduler's lock held.
func (s *Scheduler) applyRetention(schedule *Schedule) {
	s.mu.Lock()
	var drop []*Snapshot
	for _, subvol := range schedule.Subvolumes {
		var mine []*Snapshot
		for _, snap := range s.snapshots[subvol] {
			if snap.ScheduleID == schedule.ID {
				mine = append(mine, snap)
			}
		}
		keep := keepByRetention(mine, schedule.Retention, time.Local)
		// The newest snapshot on each destination stays: the next
		// incremental send starts from it.
		for id := range replicaParents(mine) {
			keep[id] = true
		}
		for _, snap := range mine {
			if !keep[snap.ID] {
				drop = append(drop, snap)
			}
		}
	}
	s.mu.Unlock()

	for _, snap := range drop {
		s.logger.Info().Str("id", snap.ID).Str("path", snap.Path).Msg("Deleting snapshot per retention policy")
		if err := s.agentClient.DeleteSnapshot(snap); err != nil {
			s.logger.Error().Err(err).Str("path", snap.Path).Msg("Failed to delete snapshot")
			continue
		}
		s.mu.Lock()
		s.removeSnapshot(snap)
		s.mu.Unlock()
	}
}
