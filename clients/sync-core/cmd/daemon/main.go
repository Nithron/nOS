// Package main provides a headless daemon for NithronSync.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"nos/clients/sync-core/api"
	"nos/clients/sync-core/config"
	"nos/clients/sync-core/engine"
)

var (
	Version   = "1.0.0"
	BuildTime = "unknown"
	Commit    = "unknown"
)

// options are the command line's.
type options struct {
	showVersion, debug                             bool
	configPath, serverURL, deviceToken, syncFolder string
	pairLink, serverKey                            string
}

func parseFlags() options {
	var o options
	flag.BoolVar(&o.showVersion, "version", false, "Show version information")
	flag.BoolVar(&o.debug, "debug", false, "Enable debug logging")
	flag.StringVar(&o.configPath, "config", "", "Path to configuration file")
	flag.StringVar(&o.serverURL, "server", "", "Server URL (for initial setup)")
	flag.StringVar(&o.deviceToken, "token", "", "Device token (for initial setup): - reads it from standard input, @file from a file")
	flag.StringVar(&o.syncFolder, "folder", "", "Sync folder path (for initial setup)")
	flag.StringVar(&o.pairLink, "pair", "", "Pairing link from the nOS web interface (nos://sync?...), instead of --server, --token and --server-key: - reads it from standard input, @file from a file")
	flag.StringVar(&o.serverKey, "server-key", "", "The server's TLS key, SHA-256 in hex, as the pairing page shows it (for initial setup; not needed for a public domain)")
	flag.Parse()
	return o
}

// The daemon in steps (pre-v1 #93: one main() of 223 lines).
func main() {
	o := parseFlags()
	if o.showVersion {
		fmt.Printf("NithronSync Daemon v%s\n", Version)
		fmt.Printf("Build time: %s\n", BuildTime)
		fmt.Printf("Commit: %s\n", Commit)
		os.Exit(0)
	}
	setupLogging(o.debug)
	cfg := loadConfig(o.configPath)
	readSecrets(&o)
	setupFromArgs(cfg, o)
	checkReady(cfg)
	eng := newEngine(cfg)

	log.Info().
		Str("server", cfg.ServerURL).
		Str("folder", cfg.SyncFolder).
		Msg("Starting NithronSync daemon")
	// Offline at login, or the NAS asleep: keep trying (pre-v1 #74: the
	// daemon exited). Only an unpaired client is final.
	go func() {
		if err := eng.StartRetrying(); errors.Is(err, engine.ErrNotConfigured) {
			log.Fatal().Err(err).Msg("Failed to start sync engine")
		}
	}()
	waitForSignal()
	shutdown(eng)
}

func setupLogging(debug bool) {
	logLevel := zerolog.InfoLevel
	if debug {
		logLevel = zerolog.DebugLevel
	}
	zerolog.SetGlobalLevel(logLevel)

	logDir, err := config.GetLogDir()
	if err != nil {
		return
	}
	// 0600: the log names files and servers (pre-v1 #78: it was 0644).
	logFile, err := os.OpenFile(
		logDir+"/nithron-sync-daemon.log",
		os.O_CREATE|os.O_APPEND|os.O_WRONLY,
		0o600,
	)
	if err == nil {
		_ = logFile.Chmod(0o600) // one made before
		multi := zerolog.MultiLevelWriter(os.Stderr, logFile)
		log.Logger = zerolog.New(multi).With().Timestamp().Logger()
	}
}

// loadConfig loads the configuration (path, or the default one).
func loadConfig(path string) *config.Config {
	var cfg *config.Config
	var err error
	if path != "" {
		cfg, err = config.LoadFrom(path)
	} else {
		cfg, err = config.Load()
	}
	if err != nil {
		// An unreadable file was kept aside: pairing again goes on with the
		// defaults; without it the engine says it isn't configured.
		var unreadable *config.UnreadableError
		if !errors.As(err, &unreadable) || cfg == nil {
			log.Fatal().Err(err).Msg("Failed to load configuration")
		}
		log.Error().Err(err).Msg("Configuration")
	}
	return cfg
}

// readSecrets reads a link or token from standard input or a file, not the
// command line (pre-v1 #78).
func readSecrets(o *options) {
	warnArg := func(s string) { log.Warn().Msg(s) }
	var err error
	if o.pairLink, err = secretArg("pair", o.pairLink, os.Stdin, warnArg); err != nil {
		log.Fatal().Err(err).Msg("--pair")
	}
	if o.deviceToken, err = secretArg("token", o.deviceToken, os.Stdin, warnArg); err != nil {
		log.Fatal().Err(err).Msg("--token")
	}
}

// setupFromArgs pairs from a link, or sets up from --server and --token.
func setupFromArgs(cfg *config.Config, o options) {
	folder := o.syncFolder
	if folder == "" {
		folder, _ = config.GetDefaultSyncFolder()
	}
	switch {
	case o.pairLink != "":
		p, err := api.ParsePairingLink(o.pairLink)
		if err != nil {
			log.Fatal().Err(err).Msg("--pair")
		}
		if err := p.Apply(cfg, folder); err != nil {
			log.Fatal().Err(err).Msg("Failed to save configuration")
		}
		if err := os.MkdirAll(folder, 0o755); err != nil {
			log.Fatal().Err(err).Msg("Failed to create sync folder")
		}
		log.Info().Str("server", p.ServerURL).Str("folder", folder).Msg("Paired")
	case o.serverURL != "" && o.deviceToken != "":
		log.Info().Msg("Setting up from command line arguments...")
		pin := ""
		if o.serverKey != "" {
			var err error
			if pin, err = api.NormalizeKeyPin(o.serverKey); err != nil {
				log.Fatal().Err(err).Msg("--server-key")
			}
		}
		if err := api.CheckServerURL(o.serverURL); err != nil {
			log.Fatal().Err(err).Msg("--server")
		}
		if err := cfg.Update(func(c *config.Config) {
			c.ServerKeySHA256 = pin
			c.ServerURL = o.serverURL
			c.DeviceToken = o.deviceToken
			c.SyncFolder = folder
			c.SyncEnabled = true
		}); err != nil {
			log.Fatal().Err(err).Msg("Failed to save configuration")
		}
		if err := os.MkdirAll(folder, 0o755); err != nil {
			log.Fatal().Err(err).Msg("Failed to create sync folder")
		}
		log.Info().Str("folder", folder).Msg("Configuration saved")
	}
}

// checkReady exits when there is nothing to run: not paired (1), or sync
// turned off (0).
func checkReady(cfg *config.Config) {
	if !cfg.IsConfigured() {
		log.Error().Msg("NithronSync is not configured")
		if cfg.TokensInKeychain {
			// The desktop app moved this configuration's tokens into the
			// OS keychain, which the daemon doesn't read (pre-v1 #78).
			log.Info().Msg("This configuration's tokens are in the desktop app's keychain: pair the daemon with a configuration of its own (--config <file> --pair -)")
		} else {
			log.Info().Msg("Run with --pair - (paste the pairing link) to set up, or use the desktop app")
		}
		os.Exit(1)
	}
	// Sync turned off (the desktop app's switch, or
	// nithron-sync-cli config set sync_enabled false): nothing to run
	// (pre-v1 #80: the setting was ignored and the daemon synced anyway).
	if !cfg.SyncEnabled {
		log.Info().Msg("Sync is turned off in the configuration (sync_enabled): nothing to do. Turn it on with nithron-sync-cli config set sync_enabled true")
		os.Exit(0)
	}
}

// newEngine makes the engine, logging what it reports.
func newEngine(cfg *config.Config) *engine.Engine {
	eng, err := engine.New(cfg, log.Logger)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create sync engine")
	}
	eng.SetCallbacks(
		func(state engine.State) {
			log.Info().Str("state", state.String()).Msg("State changed")
		},
		func(progress engine.Progress) {
			if progress.CurrentFile != "" {
				log.Debug().
					Str("file", progress.CurrentFile).
					Int64("pending_up", progress.PendingUploads).
					Int64("pending_down", progress.PendingDownloads).
					Msg("Progress")
			}
		},
		func(err error) {
			log.Error().Err(err).Msg("Sync error")
		},
		func(conflict engine.Conflict) {
			log.Warn().
				Str("share", conflict.ShareID).
				Str("path", conflict.Path).
				Msg("Conflict detected")
		},
	)
	return eng
}

// waitForSignal returns on SIGINT or SIGTERM.
func waitForSignal() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
	log.Info().Msg("Received shutdown signal")
}

// shutdown stops the engine, giving it 30 seconds.
func shutdown(eng *engine.Engine) {
	log.Info().Msg("Shutting down...")
	done := make(chan struct{})
	go func() {
		if err := eng.Stop(); err != nil {
			log.Error().Err(err).Msg("stopping the sync engine")
		}
		close(done)
	}()
	select {
	case <-done:
		log.Info().Msg("Shutdown complete")
	case <-time.After(30 * time.Second):
		log.Warn().Msg("Shutdown timed out")
	}
}
