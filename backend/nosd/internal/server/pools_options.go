package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"nos/backend/nosd/internal/config"
	"nos/backend/nosd/internal/fsatomic"
	"nos/backend/nosd/internal/pools"
	"nos/backend/nosd/pkg/agentclient"
	"nos/backend/nosd/pkg/httpx"
)

// poolOptionsRecord is what nOS remembers about a pool in pools.json.
type poolOptionsRecord struct {
	Name         string    `json:"name,omitempty"`
	Mount        string    `json:"mount"`
	UUID         string    `json:"uuid,omitempty"`
	MountOptions string    `json:"mountOptions"`
	Devices      []string  `json:"devices,omitempty"`
	CreatedAt    time.Time `json:"createdAt,omitzero"`
}

// poolOptionsStore is pools.json: {"records": [...]}. Pool import and create
// used to write a bare list instead, so each kind of write wiped the other's
// records; a bare list is still read and saved back in this format.
type poolOptionsStore struct {
	Records []poolOptionsRecord `json:"records"`
}

func poolsStorePath(cfg config.Config) string { return filepath.Join(cfg.EtcDir, "nos", "pools.json") }

func readPoolsFile(path string) (poolOptionsStore, error) {
	var st poolOptionsStore
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	data = bytes.TrimSpace(data)
	switch {
	case len(data) == 0:
		return st, nil
	case data[0] == '[':
		// The old list (its keys were Go field names; JSON matching ignores case).
		err = json.Unmarshal(data, &st.Records)
	default:
		err = json.Unmarshal(data, &st)
	}
	if err != nil {
		return poolOptionsStore{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return st, nil
}

func loadPoolOptions(cfg config.Config) (poolOptionsStore, error) {
	return readPoolsFile(poolsStorePath(cfg))
}

// updatePoolOptions loads the pool options store, applies mutate and saves it,
// all under one exclusive lock. Never call it while already holding the
// pools.json lock: flock locks are per open file, so a nested lock from the
// same process blocks forever. A file that can't be parsed is left alone.
func updatePoolOptions(cfg config.Config, mutate func(st *poolOptionsStore)) error {
	return fsatomic.WithLock(poolsStorePath(cfg), func() error {
		st, err := readPoolsFile(poolsStorePath(cfg))
		if err != nil {
			return err
		}
		mutate(&st)
		return fsatomic.SaveJSON(poolsStorePath(cfg), st, 0o600)
	})
}

// recordPool adds rec, or fills in the record with the same mount point.
func recordPool(cfg config.Config, rec poolOptionsRecord) error {
	return updatePoolOptions(cfg, func(st *poolOptionsStore) {
		for i := range st.Records {
			if st.Records[i].Mount == rec.Mount {
				cur := &st.Records[i]
				if rec.Name != "" {
					cur.Name = rec.Name
				}
				if rec.UUID != "" {
					cur.UUID = rec.UUID
				}
				if rec.MountOptions != "" {
					cur.MountOptions = rec.MountOptions
				}
				if len(rec.Devices) > 0 {
					cur.Devices = rec.Devices
				}
				return
			}
		}
		if rec.CreatedAt.IsZero() {
			rec.CreatedAt = time.Now().UTC()
		}
		st.Records = append(st.Records, rec)
	})
}

func findPoolMountByID(r *http.Request, id string) (string, error) {
	// Allow passing mount path directly
	if strings.HasPrefix(id, "/") {
		return id, nil
	}
	list, err := pools.ListPools(r.Context())
	if err != nil {
		return "", err
	}
	id = strings.TrimSpace(id)
	for _, p := range list {
		if p.Mount == id || p.UUID == id || p.ID == id {
			if p.Mount != "" {
				return p.Mount, nil
			}
		}
	}
	return "", fmt.Errorf("not found")
}

func handlePoolOptionsGet(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if strings.TrimSpace(id) == "" {
			httpx.WriteError(w, http.StatusBadRequest, "id required")
			return
		}
		mount, err := findPoolMountByID(r, id)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				httpx.WriteError(w, http.StatusNotFound, "not found")
			} else {
				httpx.WriteError(w, http.StatusInternalServerError, err.Error())
			}
			return
		}
		st, _ := loadPoolOptions(cfg)
		opts := ""
		for _, rec := range st.Records {
			if rec.Mount == mount {
				opts = rec.MountOptions
				break
			}
		}
		if opts == "" {
			// default conservative
			opts = "compress=zstd:3,noatime"
		}
		writeJSON(w, poolMountOptions{MountOptions: opts})
	}
}

type invalidTokenError struct{ token string }

func (e invalidTokenError) Error() string { return "invalid token: " + e.token }

func validateMountOptions(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return fmt.Errorf("mountOptions required")
	}
	// tokens
	for _, raw := range strings.Split(s, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		lower := strings.ToLower(tok)
		if lower == "nodatacow" {
			return invalidTokenError{token: "nodatacow"}
		}
		if strings.HasPrefix(lower, "compress=") {
			val := strings.TrimPrefix(lower, "compress=")
			if !strings.HasPrefix(val, "zstd") {
				return invalidTokenError{token: "compress"}
			}
			if strings.Contains(val, ":") {
				parts := strings.SplitN(val, ":", 2)
				if len(parts) == 2 {
					lvl, err := strconv.Atoi(parts[1])
					if err != nil || lvl < 1 || lvl > 15 {
						return invalidTokenError{token: "compress"}
					}
				}
			}
			continue
		}
		if lower == "ssd" || lower == "noatime" || lower == "nodiratime" || lower == "autodefrag" || lower == "discard" || lower == "discard=async" ||
			// on every pool's line already; nos-agent keeps them
			lower == "nosuid" || lower == "nodev" || lower == "nofail" {
			continue
		}
		return invalidTokenError{token: tok}
	}
	return nil
}

// poolOptionsReply is nos-agent's answer to /v1/pools/options.
type poolOptionsReply struct {
	Fstab       string `json:"fstab"`
	Remounted   bool   `json:"remounted"`
	RemountNote string `json:"remount_note"`
}

// applyPoolOptions asks nos-agent to rewrite the pool's own /etc/fstab line
// and remount it with the options; tests replace it.
var applyPoolOptions = func(r *http.Request, cfg config.Config, mount, opts string) (poolOptionsReply, error) {
	var reply poolOptionsReply
	err := agentclient.New(cfg.AgentSocket()).PostJSON(r.Context(), "/v1/pools/options",
		map[string]any{"mountpoint": mount, "mount_options": opts}, &reply)
	return reply, err
}

func handlePoolOptionsPost(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if strings.TrimSpace(id) == "" {
			httpx.WriteError(w, http.StatusBadRequest, "id required")
			return
		}
		var body poolMountOptions
		_ = json.NewDecoder(r.Body).Decode(&body)
		if err := validateMountOptions(body.MountOptions); err != nil {
			switch e := err.(type) {
			case invalidTokenError:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnprocessableEntity)
				if err := json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "mount.options.invalid", "message": "invalid mount option", "details": map[string]any{"token": e.token}}}); err != nil {
					fmt.Printf("Failed to write error response: %v\n", err)
				}
				return
			default:
				httpx.WriteError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		mount, err := findPoolMountByID(r, id)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				httpx.WriteError(w, http.StatusNotFound, "not found")
			} else {
				httpx.WriteError(w, http.StatusInternalServerError, err.Error())
			}
			return
		}
		// The agent changes the pool's fstab line and remounts; only then
		// are the options recorded. (A remount through /v1/run used to be
		// refused, and the fallback replaced the pool's fstab line with a
		// literal "UUID=<uuid>" line.)
		reply, err := applyPoolOptions(r, cfg, mount, body.MountOptions)
		if err != nil {
			httpx.WriteTypedError(w, http.StatusBadGateway, "mount.options.failed", "Could not change the mount options: "+err.Error(), 0)
			return
		}
		old := ""
		if err := updatePoolOptions(cfg, func(st *poolOptionsStore) {
			for i := range st.Records {
				if st.Records[i].Mount == mount {
					old = st.Records[i].MountOptions
					st.Records[i].MountOptions = body.MountOptions
					return
				}
			}
			st.Records = append(st.Records, poolOptionsRecord{Mount: mount, MountOptions: body.MountOptions})
		}); err != nil {
			Logger(cfg).Warn().Err(err).Str("mount", mount).Msg("pool options applied but not recorded in pools.json")
		}
		rebootRequired := !reply.Remounted

		// Log structured event
		Logger(cfg).Info().
			Str("event", "pool.options.updated").
			Str("mount", mount).
			Str("old", old).
			Str("new", body.MountOptions).
			Bool("requiresReboot", rebootRequired).
			Msg("")

		writeJSON(w, poolOptionsUpdated{OK: true, MountOptions: body.MountOptions, RebootRequired: rebootRequired,
			Note: reply.RemountNote, UpdatedAt: time.Now().UTC().Format(time.RFC3339)})
	}
}

// poolMountOptions is a pool's mount options, as read and as sent to
// change them.
type poolMountOptions struct {
	MountOptions string `json:"mountOptions"`
}

// poolOptionsUpdated is a pool's new mount options and whether they take a
// reboot (the remount didn't happen).
type poolOptionsUpdated struct {
	OK             bool   `json:"ok"`
	MountOptions   string `json:"mountOptions"`
	RebootRequired bool   `json:"rebootRequired"`
	Note           string `json:"note"`
	UpdatedAt      string `json:"updatedAt"`
}
