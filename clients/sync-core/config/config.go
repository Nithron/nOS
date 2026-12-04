// Package config provides configuration management for the sync client.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// Config represents the sync client configuration.
type Config struct {
	// Server settings
	ServerURL string `json:"server_url"`
	DeviceID  string `json:"device_id"`
	// DeviceToken is what every request sends (nosd's nos_dt_ token);
	// RefreshToken gets a new one when it expires.
	DeviceToken  string `json:"device_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	// TokensInKeychain: the tokens are in the OS keychain (UseSecretStore),
	// and the file has none (pre-v1 #78).
	TokensInKeychain bool `json:"tokens_in_keychain,omitempty"`
	// ServerKeySHA256 pins the server's TLS public key (SHA-256 of its
	// SubjectPublicKeyInfo, hex): nOS's own certificate is self-signed, so
	// a client trusts exactly that machine instead of a CA. Empty: the
	// usual CA check (a public domain's Let's Encrypt certificate).
	ServerKeySHA256 string `json:"server_key_sha256,omitempty"`

	// Local settings
	SyncFolder      string   `json:"sync_folder"`
	SyncShares      []string `json:"sync_shares"`
	ExcludePatterns []string `json:"exclude_patterns"`
	// Selective sync (pre-v1 F-13): the shares turned off, the folders
	// chosen per share (none: all of it), and the folders chosen again
	// that still have to be brought down.
	OffShares  []string            `json:"off_shares,omitempty"`
	Selections map[string][]string `json:"selections,omitempty"`
	Resync     map[string][]string `json:"resync,omitempty"`

	// Sync behavior
	SyncEnabled        bool `json:"sync_enabled"`
	SyncOnMetered      bool `json:"sync_on_metered"`
	BandwidthLimitKBps int  `json:"bandwidth_limit_kbps"`
	PollIntervalSecs   int  `json:"poll_interval_secs"`

	// Advanced
	DebugLogging   bool   `json:"debug_logging"`
	MaxConcurrent  int    `json:"max_concurrent"`
	ConflictPolicy string `json:"conflict_policy"` // "keep_both", "keep_local", "keep_remote"
	RetryAttempts  int    `json:"retry_attempts"`
	RetryDelaySecs int    `json:"retry_delay_secs"`

	// Internal
	configPath string
	mu         sync.RWMutex
	// saveMu serializes saves, which write the keychain too.
	saveMu sync.Mutex
	// secrets holds the tokens when set (UseSecretStore); stored is what
	// it was last given.
	secrets SecretStore
	stored  [2]string
}

// DefaultConfig returns a configuration with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		SyncEnabled:        true,
		SyncOnMetered:      false,
		BandwidthLimitKBps: 0, // Unlimited
		PollIntervalSecs:   30,
		DebugLogging:       false,
		MaxConcurrent:      4,
		ConflictPolicy:     "keep_both",
		RetryAttempts:      3,
		RetryDelaySecs:     5,
		// The user's own, on top of each share's list from the server
		// (pre-v1 #81: this was a third default list, never read).
		ExcludePatterns: []string{},
	}
}

// GetConfigDir returns the platform-specific configuration directory.
func GetConfigDir() (string, error) {
	var baseDir string

	switch runtime.GOOS {
	case "windows":
		baseDir = os.Getenv("APPDATA")
		if baseDir == "" {
			baseDir = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		baseDir = filepath.Join(home, "Library", "Application Support")
	default: // Linux and others
		baseDir = os.Getenv("XDG_CONFIG_HOME")
		if baseDir == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			baseDir = filepath.Join(home, ".config")
		}
	}

	configDir := filepath.Join(baseDir, "NithronSync")
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create config directory: %w", err)
	}

	return configDir, nil
}

// GetDataDir returns the platform-specific data directory.
func GetDataDir() (string, error) {
	var baseDir string

	switch runtime.GOOS {
	case "windows":
		baseDir = os.Getenv("LOCALAPPDATA")
		if baseDir == "" {
			baseDir = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		baseDir = filepath.Join(home, "Library", "Application Support")
	default: // Linux and others
		baseDir = os.Getenv("XDG_DATA_HOME")
		if baseDir == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			baseDir = filepath.Join(home, ".local", "share")
		}
	}

	dataDir := filepath.Join(baseDir, "NithronSync")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create data directory: %w", err)
	}

	return dataDir, nil
}

// GetLogDir returns the platform-specific log directory.
func GetLogDir() (string, error) {
	var logDir string

	switch runtime.GOOS {
	case "windows":
		baseDir := os.Getenv("LOCALAPPDATA")
		if baseDir == "" {
			baseDir = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
		}
		logDir = filepath.Join(baseDir, "NithronSync", "logs")
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		logDir = filepath.Join(home, "Library", "Logs", "NithronSync")
	default: // Linux and others
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		logDir = filepath.Join(home, ".local", "share", "nithron-sync", "logs")
	}

	if err := os.MkdirAll(logDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create log directory: %w", err)
	}

	return logDir, nil
}

// GetDefaultSyncFolder returns the default sync folder path.
func GetDefaultSyncFolder() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "NithronSync"), nil
}

// Load loads the configuration from the default location.
func Load() (*Config, error) {
	configDir, err := GetConfigDir()
	if err != nil {
		return nil, err
	}

	configPath := filepath.Join(configDir, "config.json")
	return LoadFrom(configPath)
}

// LoadFrom loads the configuration from a specific file.
func LoadFrom(path string) (*Config, error) {
	cfg := DefaultConfig()
	cfg.configPath = path

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		// No config file yet, use defaults
		syncFolder, _ := GetDefaultSyncFolder()
		cfg.SyncFolder = syncFolder
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		// Kept aside, not written over by the next save of the defaults
		// (pre-v1 #78: that lost the device's tokens for good).
		fresh := DefaultConfig()
		fresh.configPath = path
		fresh.SyncFolder, _ = GetDefaultSyncFolder()
		kept := fmt.Sprintf("%s.unreadable-%s", path, time.Now().Format("20060102-150405"))
		if rerr := os.Rename(path, kept); rerr != nil {
			return nil, fmt.Errorf("failed to parse config file: %w", err)
		}
		return fresh, &UnreadableError{Path: path, KeptAt: kept, Err: err}
	}

	return cfg, nil
}

// UnreadableError: the configuration file couldn't be parsed; it was moved
// to KeptAt and the defaults are in use (the device must be paired again,
// or the file mended).
type UnreadableError struct {
	Path, KeptAt string
	Err          error
}

func (e *UnreadableError) Error() string {
	return fmt.Sprintf("the configuration %s couldn't be read (%v); it was kept at %s", e.Path, e.Err, e.KeptAt)
}

func (e *UnreadableError) Unwrap() error { return e.Err }

// Save saves the configuration to disk.
func (c *Config) Save() error {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	// Without the keychain in use, tokens here are in the file now (paired
	// again while it couldn't be read): the file no longer points at the
	// keychain's older ones. With none, it still does.
	if c.secrets == nil && (c.DeviceToken != "" || c.RefreshToken != "") {
		c.TokensInKeychain = false
	}

	if c.configPath == "" {
		configDir, err := GetConfigDir()
		if err != nil {
			return err
		}
		c.configPath = filepath.Join(configDir, "config.json")
	}

	if c.secrets != nil {
		if err := c.storeTokens(); err != nil {
			return fmt.Errorf("failed to save the tokens in the keychain: %w", err)
		}
	}
	data, err := c.fileJSON()
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := writeAtomic(c.configPath, data); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// writeAtomic writes data to path whole or not at all: a new file in the
// same folder (0600), synced, then renamed over path (pre-v1 #78: the file
// with the device's tokens was written in place).
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // nothing once renamed
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Update updates config values and saves.
func (c *Config) Update(fn func(*Config)) error {
	c.mu.Lock()
	fn(c)
	c.mu.Unlock()
	return c.Save()
}

// IsConfigured returns true if the client has been configured with server details.
func (c *Config) IsConfigured() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ServerURL != "" && c.DeviceToken != ""
}

// GetServerURL returns the server URL.
func (c *Config) GetServerURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ServerURL
}

// GetServerKeySHA256 returns the pinned server key, if any.
func (c *Config) GetServerKeySHA256() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ServerKeySHA256
}

// GetDeviceToken returns the device token.
func (c *Config) GetDeviceToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.DeviceToken
}

// GetRefreshToken returns the refresh token.
func (c *Config) GetRefreshToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.RefreshToken
}

// SetTokens stores a refreshed device token and its refresh token.
func (c *Config) SetTokens(deviceToken, refreshToken string) error {
	return c.Update(func(cfg *Config) {
		cfg.DeviceToken = deviceToken
		cfg.RefreshToken = refreshToken
	})
}

// SecretStore keeps the device's tokens out of the configuration file: the
// OS keychain on desktop (macOS Keychain, Windows Credential Manager, the
// Secret Service on Linux).
type SecretStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

const (
	deviceTokenKey  = "device_token"
	refreshTokenKey = "refresh_token"
)

// UseSecretStore keeps the device's tokens in s instead of the file
// (pre-v1 #78: they were in plain JSON). Tokens in the file move into s and
// leave it; tokens the file says are in s are read from it. On an error
// nothing changes: the tokens stay where they were (the file, 0600).
func (c *Config) UseSecretStore(s SecretStore) error {
	c.mu.Lock()
	if c.TokensInKeychain {
		dt, err := s.Get(deviceTokenKey)
		if err == nil {
			var rt string
			if rt, err = s.Get(refreshTokenKey); err == nil {
				c.DeviceToken, c.RefreshToken = dt, rt
				c.secrets, c.stored = s, [2]string{dt, rt}
			}
		}
		c.mu.Unlock()
		if err != nil {
			return fmt.Errorf("reading the device's tokens from the keychain: %w", err)
		}
		return nil
	}
	for _, kv := range [][2]string{{deviceTokenKey, c.DeviceToken}, {refreshTokenKey, c.RefreshToken}} {
		if err := putSecret(s, kv[0], kv[1]); err != nil {
			c.mu.Unlock()
			return fmt.Errorf("moving the device's tokens into the keychain (they stay in the file): %w", err)
		}
	}
	c.secrets, c.stored = s, [2]string{c.DeviceToken, c.RefreshToken}
	c.TokensInKeychain = true
	c.mu.Unlock()
	return c.Save()
}

// storeTokens gives the keychain the tokens when they changed. Called by
// Save, with saveMu and mu held.
func (c *Config) storeTokens() error {
	now := [2]string{c.DeviceToken, c.RefreshToken}
	if now == c.stored {
		return nil
	}
	if err := putSecret(c.secrets, deviceTokenKey, now[0]); err != nil {
		return err
	}
	if err := putSecret(c.secrets, refreshTokenKey, now[1]); err != nil {
		return err
	}
	c.stored = now
	return nil
}

// putSecret stores v under k; an empty v removes k.
func putSecret(s SecretStore, k, v string) error {
	if v == "" {
		_ = s.Delete(k)
		return nil
	}
	return s.Set(k, v)
}

// fileJSON is what the configuration file holds: everything, without the
// tokens when the keychain has them.
func (c *Config) fileJSON() ([]byte, error) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil || c.secrets == nil {
		return data, err
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	delete(m, "device_token")
	delete(m, "refresh_token")
	m["tokens_in_keychain"] = true
	return json.MarshalIndent(m, "", "  ")
}

// GetPollIntervalSecs returns the poll interval setting, in seconds.
func (c *Config) GetPollIntervalSecs() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.PollIntervalSecs
}

// GetBandwidthLimitKBps returns the bandwidth limit in KB/s (0: none).
func (c *Config) GetBandwidthLimitKBps() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.BandwidthLimitKBps
}

// GetExcludePatterns returns the user's own exclude patterns (a copy).
func (c *Config) GetExcludePatterns() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]string(nil), c.ExcludePatterns...)
}

// GetSyncOnMetered returns whether syncing on a metered connection is
// allowed.
func (c *Config) GetSyncOnMetered() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.SyncOnMetered
}

// GetSyncEnabled returns whether syncing is turned on.
func (c *Config) GetSyncEnabled() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.SyncEnabled
}

// ShareOff reports whether the user turned a share off (F-13).
func (c *Config) ShareOff(shareID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, id := range c.OffShares {
		if id == shareID {
			return true
		}
	}
	return false
}

// GetSelection returns the folders chosen in a share (none: all of it).
func (c *Config) GetSelection(shareID string) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]string(nil), c.Selections[shareID]...)
}

// GetResync returns the folders of a share still to be brought down.
func (c *Config) GetResync(shareID string) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]string(nil), c.Resync[shareID]...)
}

// SetShare turns a share on or off and sets its chosen folders. Folders
// newly in scope (and the whole share, turned on again) are kept to be
// brought down; it saves.
func (c *Config) SetShare(shareID string, off bool, folders []string, added []string) error {
	return c.Update(func(cfg *Config) {
		var offs []string
		for _, id := range cfg.OffShares {
			if id != shareID {
				offs = append(offs, id)
			}
		}
		if off {
			offs = append(offs, shareID)
		}
		cfg.OffShares = offs
		if cfg.Selections == nil {
			cfg.Selections = map[string][]string{}
		}
		if len(folders) == 0 {
			delete(cfg.Selections, shareID)
		} else {
			cfg.Selections[shareID] = append([]string(nil), folders...)
		}
		if len(added) > 0 {
			if cfg.Resync == nil {
				cfg.Resync = map[string][]string{}
			}
			cfg.Resync[shareID] = mergeFolders(cfg.Resync[shareID], added)
		}
	})
}

// ResyncDone drops a folder brought down from the list.
func (c *Config) ResyncDone(shareID, folder string) error {
	return c.Update(func(cfg *Config) {
		var left []string
		for _, f := range cfg.Resync[shareID] {
			if f != folder {
				left = append(left, f)
			}
		}
		if len(left) == 0 {
			delete(cfg.Resync, shareID)
		} else {
			cfg.Resync[shareID] = left
		}
	})
}

func mergeFolders(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range append(append([]string(nil), a...), b...) {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}
