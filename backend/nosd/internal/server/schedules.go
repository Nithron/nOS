package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"nos/backend/nosd/internal/config"
	"nos/backend/nosd/internal/fsatomic"
	"nos/backend/nosd/pkg/agentclient"
	"nos/backend/nosd/pkg/httpx"
)

type Schedules struct {
	SmartScan  string `yaml:"smartScan" json:"smartScan"`
	BtrfsScrub string `yaml:"btrfsScrub" json:"btrfsScrub"`
	// SmartTest: the SMART short self-test on every disk (F-2).
	SmartTest string `yaml:"smartTest" json:"smartTest"`
}

func schedulesPath(cfg config.Config) string {
	return filepath.Join(cfg.EtcDir, "nos", "schedules.yaml")
}

func defaultSchedules() Schedules {
	return Schedules{SmartScan: "Sun 03:00", BtrfsScrub: "Sun *-**-01..07 03:00", SmartTest: "Sat 02:00"}
}

func loadSchedules(cfg config.Config) Schedules {
	p := schedulesPath(cfg)
	b, err := os.ReadFile(p)
	if err != nil {
		return defaultSchedules()
	}
	var s Schedules
	if yaml.Unmarshal(b, &s) != nil {
		return defaultSchedules()
	}
	if strings.TrimSpace(s.SmartScan) == "" {
		s.SmartScan = defaultSchedules().SmartScan
	}
	if strings.TrimSpace(s.BtrfsScrub) == "" {
		s.BtrfsScrub = defaultSchedules().BtrfsScrub
	}
	if strings.TrimSpace(s.SmartTest) == "" {
		s.SmartTest = defaultSchedules().SmartTest
	}
	return s
}

func saveSchedules(cfg config.Config, s Schedules) error {
	p := schedulesPath(cfg)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	// use fsatomic flow
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return fsatomic.FsyncDir(filepath.Dir(p))
}

// GET /api/v1/schedules
func handleSchedulesGet(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out := loadSchedules(cfg)
		view := schedulesView{Schedules: out}
		if b, err := os.ReadFile(filepath.Join("/var/lib/nos", "last_fstrim")); err == nil {
			last := strings.TrimSpace(string(b))
			view.LastFstrim = &last
		}
		writeJSON(w, view)
	}
}

// POST /api/v1/schedules: nos-agent checks the calendars and puts them in
// force (timer drop-ins, daemon-reload, timers restarted); only then are
// they saved, so the page never shows a schedule that isn't the one running.
func handleSchedulesPost(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var s Schedules
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&s); err != nil {
			httpx.WriteTypedError(w, http.StatusBadRequest, "schedules.invalid", "The schedules could not be read", 0)
			return
		}
		s.SmartScan, s.BtrfsScrub, s.SmartTest = strings.TrimSpace(s.SmartScan), strings.TrimSpace(s.BtrfsScrub), strings.TrimSpace(s.SmartTest)
		if s.SmartTest == "" {
			// A caller that doesn't know the self-test keeps the one in force.
			s.SmartTest = loadSchedules(cfg).SmartTest
		}
		if !validOnCalendar(s.SmartScan) || !validOnCalendar(s.BtrfsScrub) || !validOnCalendar(s.SmartTest) {
			httpx.WriteTypedError(w, http.StatusBadRequest, "schedules.invalid", "Each schedule is a systemd calendar expression, e.g. \"Sun 03:00\"", 0)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		err := agentclient.New(cfg.AgentSocket()).PostJSON(ctx, "/v1/schedules/apply",
			map[string]string{"smart_scan": s.SmartScan, "btrfs_scrub": s.BtrfsScrub, "smart_test": s.SmartTest}, nil)
		if err != nil {
			httpx.WriteTypedError(w, http.StatusBadGateway, "schedules.apply_failed", "Could not apply the schedules: "+err.Error(), 0)
			return
		}
		if err := saveSchedules(cfg, s); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, schedulesSaved{OK: true, Schedules: s})
	}
}

// schedulesView is GET /api/v1/schedules: the schedules, and when fstrim
// last ran if that has been recorded.
type schedulesView struct {
	Schedules
	LastFstrim *string `json:"lastFstrim,omitempty"`
}

// schedulesSaved is POST /api/v1/schedules: the schedules now in force.
type schedulesSaved struct {
	OK bool `json:"ok"`
	Schedules
}

// validOnCalendar: the characters of a systemd calendar expression (nos-agent
// also asks systemd-analyze).
func validOnCalendar(v string) bool {
	return calendarChars.MatchString(v)
}

var calendarChars = regexp.MustCompile(`^[A-Za-z0-9 *:,./~_+-]{1,100}$`)
