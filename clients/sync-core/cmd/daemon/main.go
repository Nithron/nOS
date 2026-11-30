// Package main provides a headless daemon for NithronSync.
package main

import (
	"context"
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

func main() {
	// Parse flags
	var (
		showVersion = flag.Bool("version", false, "Show version information")
		debugMode   = flag.Bool("debug", false, "Enable debug logging")
		configPath  = flag.String("config", "", "Path to configuration file")
		serverURL   = flag.String("server", "", "Server URL (for initial setup)")
		deviceToken = flag.String("token", "", "Device token (for initial setup): - reads it from standard input, @file from a file")
		syncFolder  = flag.String("folder", "", "Sync folder path (for initial setup)")
		pairLink    = flag.String("pair", "", "Pairing link from the nOS web interface (nos://sync?...), instead of --server, --token and --server-key: - reads it from standard input, @file from a file")
		serverKey   = flag.String("server-key", "", "The server's TLS key, SHA-256 in hex, as the pairing page shows it (for initial setup; not needed for a public domain)")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("NithronSync Daemon v%s\n", Version)
		fmt.Printf("Build time: %s\n", BuildTime)
		fmt.Printf("Commit: %s\n", Commit)
		os.Exit(0)
	}

	// Set up logging
	logLevel := zerolog.InfoLevel
	if *debugMode {
		logLevel = zerolog.DebugLevel
	}
	zerolog.SetGlobalLevel(logLevel)

	// Set up log output
	logDir, err := config.GetLogDir()
	if err == nil {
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

	// Load or create configuration
	var cfg *config.Config
	if *configPath != "" {
		cfg, err = config.LoadFrom(*configPath)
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

	// A link or token from standard input or a file, not the command line
	// (pre-v1 #78).
	warnArg := func(s string) { log.Warn().Msg(s) }
	if *pairLink, err = secretArg("pair", *pairLink, os.Stdin, warnArg); err != nil {
		log.Fatal().Err(err).Msg("--pair")
	}
	if *deviceToken, err = secretArg("token", *deviceToken, os.Stdin, warnArg); err != nil {
		log.Fatal().Err(err).Msg("--token")
	}

	// Handle initial setup via command line
	if *pairLink != "" {
		p, err := api.ParsePairingLink(*pairLink)
		if err != nil {
			log.Fatal().Err(err).Msg("--pair")
		}
		folder := *syncFolder
		if folder == "" {
			folder, _ = config.GetDefaultSyncFolder()
		}
		if err := p.Apply(cfg, folder); err != nil {
			log.Fatal().Err(err).Msg("Failed to save configuration")
		}
		if err := os.MkdirAll(folder, 0o755); err != nil {
			log.Fatal().Err(err).Msg("Failed to create sync folder")
		}
		log.Info().Str("server", p.ServerURL).Str("folder", folder).Msg("Paired")
	} else if *serverURL != "" && *deviceToken != "" {
		log.Info().Msg("Setting up from command line arguments...")

		folder := *syncFolder
		if folder == "" {
			folder, _ = config.GetDefaultSyncFolder()
		}

		pin := ""
		if *serverKey != "" {
			if pin, err = api.NormalizeKeyPin(*serverKey); err != nil {
				log.Fatal().Err(err).Msg("--server-key")
			}
		}
		if err := api.CheckServerURL(*serverURL); err != nil {
			log.Fatal().Err(err).Msg("--server")
		}
		if err := cfg.Update(func(c *config.Config) {
			c.ServerKeySHA256 = pin
			c.ServerURL = *serverURL
			c.DeviceToken = *deviceToken
			c.SyncFolder = folder
			c.SyncEnabled = true
		}); err != nil {
			log.Fatal().Err(err).Msg("Failed to save configuration")
		}

		if err := os.MkdirAll(folder, 0755); err != nil {
			log.Fatal().Err(err).Msg("Failed to create sync folder")
		}

		log.Info().Str("folder", folder).Msg("Configuration saved")
	}

	// Check if configured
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

	// Create sync engine
	eng, err := engine.New(cfg, log.Logger)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create sync engine")
	}

	// Set up callbacks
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

	// Start engine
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

	// Wait for shutdown signal
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Info().Msg("Received shutdown signal")
		cancel()
	}()

	<-ctx.Done()

	// Graceful shutdown
	log.Info().Msg("Shutting down...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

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
	case <-shutdownCtx.Done():
		log.Warn().Msg("Shutdown timed out")
	}
}
