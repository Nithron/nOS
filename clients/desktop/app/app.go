// Package app provides the main application logic for NithronSync desktop.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	gruntime "runtime"
	"sync"

	"github.com/rs/zerolog"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
	"nos/clients/sync-core/db"
	"nos/clients/sync-core/engine"
)

// Icon is the application icon (PNG), set by main.
var Icon []byte

// App represents the main application.
type App struct {
	ctx     context.Context
	logger  zerolog.Logger
	cfg     *config.Config
	trayMgr *TrayManager

	// engMu guards engine, which the Sync switch and pairing replace.
	engMu  sync.Mutex
	engine *engine.Engine
}

// eng is the current sync engine (nil before pairing).
func (a *App) eng() *engine.Engine {
	a.engMu.Lock()
	defer a.engMu.Unlock()
	return a.engine
}

// New creates a new App.
func New(logger zerolog.Logger) *App {
	return &App{
		logger: logger.With().Str("component", "app").Logger(),
	}
}

// Startup is called when the app starts.
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		a.logger.Error().Err(err).Msg("Failed to load configuration")
		// An unreadable file was kept aside; the fresh configuration saves
		// to the usual place without touching it (pre-v1 #78).
		var unreadable *config.UnreadableError
		if !errors.As(err, &unreadable) || cfg == nil {
			cfg = config.DefaultConfig()
		}
	}
	// The device's tokens in the OS keychain, not the file (pre-v1 #78).
	if err := cfg.UseSecretStore(keychain{service: keychainService}); err != nil {
		a.logger.Warn().Err(err).Msg("The OS keychain isn't available")
	}
	a.cfg = cfg

	// Initialize sync engine if configured
	if cfg.IsConfigured() {
		if err := a.initEngine(); err != nil {
			a.logger.Error().Err(err).Msg("Sync engine didn't start")
		}
	}

	// Initialize tray icon
	if HasTray {
		a.trayMgr = NewTrayManager(a)
		go a.trayMgr.Run()
	}

	a.logger.Info().Msg("Application started")
}

// DomReady is called after the frontend is loaded.
func (a *App) DomReady(ctx context.Context) {
	a.logger.Debug().Msg("DOM ready")
}

// BeforeClose is called before the app closes.
func (a *App) BeforeClose(ctx context.Context) (prevent bool) {
	// Hide window instead of closing
	wailsruntime.WindowHide(ctx)
	return true
}

// Shutdown is called when the app is shutting down.
func (a *App) Shutdown(ctx context.Context) {
	a.engMu.Lock()
	if a.engine != nil {
		if err := a.engine.Stop(); err != nil {
			a.logger.Error().Err(err).Msg("Stopping the sync engine")
		}
	}
	a.engMu.Unlock()
	if a.trayMgr != nil {
		a.trayMgr.Stop()
	}
	a.logger.Info().Msg("Application shutdown")
}

// initEngine makes a new sync engine in place of the current one, which is
// stopped first (pairing again, the Sync switch: pre-v1 #80, two engines
// shared the database after a new pairing, and the switch did nothing).
// The new one starts when Sync is on; off, it only answers the lists.
func (a *App) initEngine() error {
	a.engMu.Lock()
	defer a.engMu.Unlock()
	if a.engine != nil {
		if err := a.engine.Stop(); err != nil {
			a.logger.Error().Err(err).Msg("Stopping the sync engine")
		}
		a.engine = nil
	}
	eng, err := engine.New(a.cfg, a.logger)
	if err != nil {
		return err
	}
	a.engine = eng

	// Set up callbacks
	eng.SetCallbacks(
		func(state engine.State) {
			a.onStateChange(state)
		},
		func(progress engine.Progress) {
			a.onProgress(progress)
		},
		func(err error) {
			a.onError(err)
		},
		func(conflict engine.Conflict) {
			a.onConflict(conflict)
		},
	)

	// Start engine
	if a.cfg.GetSyncEnabled() {
		go func() {
			// Tries again while the server is out of reach (pre-v1 #74).
			if err := eng.StartRetrying(); err != nil {
				a.logger.Error().Err(err).Msg("Failed to start sync engine")
			}
		}()
	}

	return nil
}

// Frontend-callable methods

// GetConfig returns the current configuration.
func (a *App) GetConfig() *ConfigResponse {
	return &ConfigResponse{
		ServerURL:          a.cfg.ServerURL,
		SyncFolder:         a.cfg.SyncFolder,
		SyncEnabled:        a.cfg.SyncEnabled,
		SyncOnMetered:      a.cfg.SyncOnMetered,
		BandwidthLimitKBps: a.cfg.BandwidthLimitKBps,
		PollIntervalSecs:   a.cfg.PollIntervalSecs,
		IsConfigured:       a.cfg.IsConfigured(),
	}
}

// ConfigResponse is the response for GetConfig.
type ConfigResponse struct {
	ServerURL          string `json:"server_url"`
	SyncFolder         string `json:"sync_folder"`
	SyncEnabled        bool   `json:"sync_enabled"`
	SyncOnMetered      bool   `json:"sync_on_metered"`
	BandwidthLimitKBps int    `json:"bandwidth_limit_kbps"`
	PollIntervalSecs   int    `json:"poll_interval_secs"`
	IsConfigured       bool   `json:"is_configured"`
}

// SetupRequest is the pairing link from nOS's pairing dialog and where to sync.
type SetupRequest struct {
	PairingLink string `json:"pairing_link"`
	SyncFolder  string `json:"sync_folder"`
}

// Setup pairs the client with a nOS machine. (It took a server address
// and a device token only: no refresh token, so the device stopped
// syncing when its token expired, and no server key, so it couldn't
// connect to a machine's own certificate.)
func (a *App) Setup(req SetupRequest) error {
	p, err := api.ParsePairingLink(req.PairingLink)
	if err != nil {
		return err
	}
	if req.SyncFolder == "" {
		if req.SyncFolder, err = config.GetDefaultSyncFolder(); err != nil {
			return fmt.Errorf("failed to get default sync folder: %w", err)
		}
	}
	if err := os.MkdirAll(req.SyncFolder, 0o755); err != nil {
		return fmt.Errorf("failed to create sync folder: %w", err)
	}
	if err := p.Apply(a.cfg, req.SyncFolder); err != nil {
		return fmt.Errorf("failed to save configuration: %w", err)
	}
	if err := a.initEngine(); err != nil {
		return fmt.Errorf("failed to initialize sync engine: %w", err)
	}
	return nil
}

// UpdateSettings updates sync settings.
func (a *App) UpdateSettings(settings SettingsUpdate) error {
	wasOn := a.cfg.GetSyncEnabled()
	// The shares turned on or off (F-13) restart the sync.
	sharesChanged, err := a.setSharesOff(settings.Shares)
	if err != nil {
		return err
	}
	err = a.cfg.Update(func(cfg *config.Config) {
		if settings.SyncEnabled != nil {
			cfg.SyncEnabled = *settings.SyncEnabled
		}
		if settings.SyncOnMetered != nil {
			cfg.SyncOnMetered = *settings.SyncOnMetered
		}
		if settings.BandwidthLimitKBps != nil {
			cfg.BandwidthLimitKBps = *settings.BandwidthLimitKBps
		}
		if settings.PollIntervalSecs != nil {
			cfg.PollIntervalSecs = *settings.PollIntervalSecs
		}
		if settings.ConflictPolicy != nil {
			cfg.ConflictPolicy = *settings.ConflictPolicy
		}
	})
	if err != nil {
		return err
	}
	// The Sync switch starts or stops syncing; the limit and the poll
	// interval take effect now (pre-v1 #80).
	if (a.cfg.GetSyncEnabled() != wasOn || sharesChanged) && a.cfg.IsConfigured() {
		return a.initEngine()
	}
	if eng := a.eng(); eng != nil {
		eng.ApplySettings()
	}
	return nil
}

// SettingsUpdate contains settings to update.
type SettingsUpdate struct {
	SyncEnabled        *bool   `json:"sync_enabled,omitempty"`
	SyncOnMetered      *bool   `json:"sync_on_metered,omitempty"`
	BandwidthLimitKBps *int    `json:"bandwidth_limit_kbps,omitempty"`
	PollIntervalSecs   *int    `json:"poll_interval_secs,omitempty"`
	ConflictPolicy     *string `json:"conflict_policy,omitempty"`
	// Shares turned on or off (F-13).
	Shares []ShareToggle `json:"shares,omitempty"`
}

// GetStatus returns the current sync status.
func (a *App) GetStatus() *StatusResponse {
	status := &StatusResponse{
		State:       "stopped",
		IsConnected: false,
	}

	eng := a.eng()
	if eng == nil {
		return status
	}

	progress := eng.GetProgress()
	status.State = progress.State.String()
	if !a.cfg.GetSyncEnabled() {
		status.State = "off" // the Sync switch (pre-v1 #80)
	}
	status.WaitingForUnmetered = progress.WaitingForUnmetered
	status.IsConnected = progress.State != engine.StateStopped && progress.State != engine.StateError
	status.CurrentFile = progress.CurrentFile
	status.UploadedBytes = progress.UploadedBytes
	status.DownloadedBytes = progress.DownloadedBytes
	status.PendingUploads = progress.PendingUploads
	status.PendingDownloads = progress.PendingDownloads

	return status
}

// StatusResponse contains the sync status.
type StatusResponse struct {
	State            string `json:"state"`
	IsConnected      bool   `json:"is_connected"`
	CurrentFile      string `json:"current_file"`
	UploadedBytes    int64  `json:"uploaded_bytes"`
	DownloadedBytes  int64  `json:"downloaded_bytes"`
	PendingUploads   int64  `json:"pending_uploads"`
	PendingDownloads int64  `json:"pending_downloads"`
	// WaitingForUnmetered: syncing waits for a connection that isn't
	// metered (Sync on metered connections is off; pre-v1 #80).
	WaitingForUnmetered bool `json:"waiting_for_unmetered"`
}

// GetStats returns sync statistics.
func (a *App) GetStats() map[string]*db.SyncStats {
	eng := a.eng()
	if eng == nil {
		return nil
	}
	return eng.GetStats()
}

// GetRecentActivity returns recent sync activity.
func (a *App) GetRecentActivity(limit int) ([]ActivityResponse, error) {
	eng := a.eng()
	if eng == nil {
		return []ActivityResponse{}, nil
	}
	if limit <= 0 {
		limit = 50
	}
	acts, err := eng.GetRecentActivity(limit)
	return activityResponses(acts), err
}

// PauseSync pauses synchronization.
func (a *App) PauseSync() {
	if eng := a.eng(); eng != nil {
		eng.Pause()
	}
}

// ResumeSync resumes synchronization.
func (a *App) ResumeSync() {
	if eng := a.eng(); eng != nil {
		eng.Resume()
	}
}

// SyncNow triggers an immediate sync.
func (a *App) SyncNow() {
	if eng := a.eng(); eng != nil {
		eng.SyncNow()
	}
}

// OpenSyncFolder opens the sync folder in the file manager.
func (a *App) OpenSyncFolder() error {
	folder := a.cfg.SyncFolder
	if folder == "" {
		return fmt.Errorf("sync folder not configured")
	}

	var cmd string
	var args []string

	switch gruntime.GOOS {
	case "windows":
		cmd = "explorer"
		args = []string{folder}
	case "darwin":
		cmd = "open"
		args = []string{folder}
	default: // Linux
		cmd = "xdg-open"
		args = []string{folder}
	}

	return exec.Command(cmd, args...).Start()
}

// OpenWebUI opens the nOS web UI in the browser.
func (a *App) OpenWebUI() error {
	url := a.cfg.GetServerURL()
	if url == "" {
		return fmt.Errorf("server not configured")
	}
	wailsruntime.BrowserOpenURL(a.ctx, url)
	return nil
}

// GetSystemInfo returns system information.
func (a *App) GetSystemInfo() *SystemInfo {
	return &SystemInfo{
		OS:        gruntime.GOOS,
		Arch:      gruntime.GOARCH,
		Version:   "1.0.0",
		GoVersion: gruntime.Version(),
		ConfigDir: getOrEmpty(config.GetConfigDir),
		DataDir:   getOrEmpty(config.GetDataDir),
		LogDir:    getOrEmpty(config.GetLogDir),
	}
}

// SystemInfo contains system information.
type SystemInfo struct {
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	Version   string `json:"version"`
	GoVersion string `json:"go_version"`
	ConfigDir string `json:"config_dir"`
	DataDir   string `json:"data_dir"`
	LogDir    string `json:"log_dir"`
}

// SelectFolder opens a folder selection dialog.
func (a *App) SelectFolder() (string, error) {
	return wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Select Sync Folder",
	})
}

// Quit quits the application.
func (a *App) Quit() {
	wailsruntime.Quit(a.ctx) // Shutdown stops the engine

}

// ShowWindow shows the main window.
func (a *App) ShowWindow() {
	wailsruntime.WindowShow(a.ctx)
	wailsruntime.WindowUnminimise(a.ctx)
	wailsruntime.WindowSetAlwaysOnTop(a.ctx, true)
	wailsruntime.WindowSetAlwaysOnTop(a.ctx, false)
}

// ShowSettings shows the window on its Settings screen (the tray's
// Settings item; it only showed the window, pre-v1 #91).
func (a *App) ShowSettings() {
	a.ShowWindow()
	a.emit("nav:settings")
}

// HideWindow hides the main window.
func (a *App) HideWindow() {
	wailsruntime.WindowHide(a.ctx)
}

// Event handlers

// emit sends an event to the window. Without the window's context (before
// Startup, in tests) there is nothing to send to, and Wails would stop the
// process.
func (a *App) emit(name string, data ...interface{}) {
	if a.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(a.ctx, name, data...)
}

func (a *App) onStateChange(state engine.State) {
	a.logger.Debug().Str("state", state.String()).Msg("State changed")
	a.emit("sync:state", state.String())
}

func (a *App) onProgress(progress engine.Progress) {
	a.emit("sync:progress", map[string]interface{}{
		"state":                 progress.State.String(),
		"current_file":          progress.CurrentFile,
		"uploaded_bytes":        progress.UploadedBytes,
		"downloaded_bytes":      progress.DownloadedBytes,
		"pending_uploads":       progress.PendingUploads,
		"pending_downloads":     progress.PendingDownloads,
		"waiting_for_unmetered": progress.WaitingForUnmetered,
	})
}

func (a *App) onError(err error) {
	a.logger.Error().Err(err).Msg("Sync error")
	a.emit("sync:error", err.Error())
}

func (a *App) onConflict(conflict engine.Conflict) {
	a.logger.Warn().
		Str("share", conflict.ShareID).
		Str("path", conflict.Path).
		Msg("Conflict detected")
	a.emit("sync:conflict", map[string]interface{}{
		"share_id": conflict.ShareID,
		"path":     conflict.Path,
	})
}

// Helper functions

func getOrEmpty(fn func() (string, error)) string {
	s, _ := fn()
	return s
}
