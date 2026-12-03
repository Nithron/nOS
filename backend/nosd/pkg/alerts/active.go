package alerts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/google/uuid"
)

// Alerts as events (pre-v1 F-11): something in nOS raises an alert of a
// kind for a key (a disk, a pool, a schedule, an address) and resolves it
// when it is over. One alert is open per kind and key; raising it again
// changes nothing unless its severity rises. Each opening and each
// resolution goes once to every enabled channel.

// The kinds nOS raises.
const (
	KindDiskSMART     = "disk.smart"
	KindPoolDegraded  = "pool.degraded"
	KindPoolScrub     = "pool.scrub"
	KindPoolSpace     = "pool.space"
	KindUpdateFailed  = "update.failed"
	KindBackupFailed  = "backup.failed"
	KindSigninsFailed = "signin.failed"
)

// Kinds are all of them, in the order the settings show them.
var Kinds = []string{KindDiskSMART, KindPoolDegraded, KindPoolScrub, KindPoolSpace, KindUpdateFailed, KindBackupFailed, KindSigninsFailed}

// Active is an open alert.
type Active struct {
	Kind     string    `json:"kind"`
	Key      string    `json:"key"`
	Severity Severity  `json:"severity"`
	Title    string    `json:"title"`
	Detail   string    `json:"detail,omitempty"`
	Since    time.Time `json:"since"`
	Updated  time.Time `json:"updated"`
}

// Settings are which kinds are on and their thresholds.
type Settings struct {
	// Off lists the kinds turned off; every kind is on by default.
	Off []string `json:"off,omitempty"`
	// SpaceWarning and SpaceCritical are a pool's used percent.
	SpaceWarning  float64 `json:"space_warning"`
	SpaceCritical float64 `json:"space_critical"`
	// SigninFailures within SigninWindow from one address raise an alert.
	SigninFailures int `json:"signin_failures"`
	SigninWindow   int `json:"signin_window_minutes"`
}

// DefaultSettings are what a new system has.
func DefaultSettings() Settings {
	return Settings{SpaceWarning: 85, SpaceCritical: 95, SigninFailures: 10, SigninWindow: 15}
}

func (s Settings) on(kind string) bool {
	for _, k := range s.Off {
		if k == kind {
			return false
		}
	}
	return true
}

func activeID(kind, key string) string { return kind + "\x00" + key }

var severityRank = map[Severity]int{SeverityInfo: 0, SeverityWarning: 1, SeverityCritical: 2}

// Raise opens an alert, or updates the open one. It notifies when the
// alert is new or its severity rose.
func (e *Engine) Raise(kind, key string, sev Severity, title, detail string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.settings.on(kind) {
		return
	}
	now := time.Now()
	id := activeID(kind, key)
	old, open := e.active[id]
	if open && severityRank[sev] <= severityRank[old.Severity] {
		old.Detail, old.Updated = detail, now
		return
	}
	a := &Active{Kind: kind, Key: key, Severity: sev, Title: title, Detail: detail, Since: now, Updated: now}
	if open {
		a.Since = old.Since
	}
	e.active[id] = a
	e.recordLocked(a, "firing", now)
}

// Resolve closes an open alert and notifies; nothing happens when none is
// open.
func (e *Engine) Resolve(kind, key, detail string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	id := activeID(kind, key)
	a, open := e.active[id]
	if !open {
		return
	}
	delete(e.active, id)
	resolved := *a
	if detail != "" {
		resolved.Detail = detail
	}
	e.recordLocked(&resolved, "resolved", time.Now())
}

// recordLocked keeps the event, saves, and queues it for every channel.
func (e *Engine) recordLocked(a *Active, state string, now time.Time) {
	ev := AlertEvent{
		ID: uuid.New().String(), RuleID: a.Kind, RuleName: a.Title, Kind: a.Kind, Key: a.Key,
		Severity: a.Severity, State: state, Message: a.Detail, FiredAt: a.Since,
	}
	if state == "resolved" {
		ev.ClearedAt = &now
	}
	msg := NotificationMessage{
		Title: a.Title, Body: a.Detail, Severity: a.Severity, Timestamp: now, State: state,
		RuleName: a.Title, Metric: a.Kind, Hostname: e.hostname, Labels: map[string]string{"kind": a.Kind, "key": a.Key},
	}
	if state == "resolved" {
		msg.Title = "Resolved: " + a.Title
	}
	var ids []string
	for id, ch := range e.channels {
		if ch.Enabled {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	ev.Channels = ids
	ev.Notified = len(ids) > 0
	e.appendEventLocked(ev)
	e.saveStateLocked()
	for _, id := range ids {
		e.enqueue(id, msg)
	}
}

func (e *Engine) appendEventLocked(ev AlertEvent) {
	e.events = append(e.events, ev)
	if len(e.events) > maxEvents {
		e.events = e.events[len(e.events)-maxEvents:]
	}
}

const maxEvents = 200

// ActiveAlerts are the open alerts, the most severe and newest first.
func (e *Engine) ActiveAlerts() []Active {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Active, 0, len(e.active))
	for _, a := range e.active {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		if severityRank[out[i].Severity] != severityRank[out[j].Severity] {
			return severityRank[out[i].Severity] > severityRank[out[j].Severity]
		}
		return out[i].Since.After(out[j].Since)
	})
	return out
}

// OpenKeys are the keys of a kind's open alerts, so a check can resolve
// the ones it no longer sees.
func (e *Engine) OpenKeys(kind string) []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var keys []string
	for _, a := range e.active {
		if a.Kind == kind {
			keys = append(keys, a.Key)
		}
	}
	sort.Strings(keys)
	return keys
}

// GetSettings and SetSettings: which kinds are on, and the thresholds. A
// kind turned off has its open alerts dropped without a notice.
func (e *Engine) GetSettings() Settings {
	e.mu.RLock()
	defer e.mu.RUnlock()
	s := e.settings
	s.Off = append([]string(nil), s.Off...)
	return s
}

func (e *Engine) SetSettings(s Settings) error {
	if err := s.validate(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.settings = s
	for id, a := range e.active {
		if !s.on(a.Kind) {
			delete(e.active, id)
		}
	}
	e.saveStateLocked()
	return writeJSON0600(filepath.Join(e.configPath, "settings.json"), s)
}

func (s Settings) validate() error {
	known := map[string]bool{}
	for _, k := range Kinds {
		known[k] = true
	}
	for _, k := range s.Off {
		if !known[k] {
			return errorf("unknown alert kind %q", k)
		}
	}
	switch {
	case s.SpaceWarning < 50 || s.SpaceWarning > 99:
		return errorf("the space warning is a percent from 50 to 99")
	case s.SpaceCritical <= s.SpaceWarning || s.SpaceCritical > 100:
		return errorf("the critical space is above the warning, at most 100")
	case s.SigninFailures < 3 || s.SigninFailures > 1000:
		return errorf("failed sign-ins: from 3 to 1000")
	case s.SigninWindow < 1 || s.SigninWindow > 1440:
		return errorf("the sign-in window is from 1 to 1440 minutes")
	}
	return nil
}

// saveStateLocked writes the open alerts and the recent events; a failure
// is logged, the alerts stay in memory.
func (e *Engine) saveStateLocked() {
	if e.configPath == "" {
		return
	}
	act := make([]*Active, 0, len(e.active))
	for _, a := range e.active {
		act = append(act, a)
	}
	if err := writeJSON0600(filepath.Join(e.configPath, "active.json"), act); err != nil {
		e.logger.Error().Err(err).Msg("Failed to save the open alerts")
	}
	if err := writeJSON0600(filepath.Join(e.configPath, "events.json"), e.events); err != nil {
		e.logger.Error().Err(err).Msg("Failed to save the alert events")
	}
}

func (e *Engine) loadStateLocked() {
	if b, err := os.ReadFile(filepath.Join(e.configPath, "active.json")); err == nil {
		var act []*Active
		if json.Unmarshal(b, &act) == nil {
			for _, a := range act {
				e.active[activeID(a.Kind, a.Key)] = a
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(e.configPath, "settings.json")); err == nil {
		s := DefaultSettings()
		if json.Unmarshal(b, &s) == nil && s.validate() == nil {
			e.settings = s
		}
	}
}

// writeJSON0600 writes v through a temporary file, so a crash leaves the
// old file whole.
func writeJSON0600(path string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
