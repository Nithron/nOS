package server

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"nos/backend/nosd/internal/config"
	"nos/backend/nosd/pkg/agentclient"
)

// secretKey names a field holding a secret: a password, a secret, a token,
// a private or preshared key, a PSK, an API key (pre-v1 #26).
const secretKey = `[A-Za-z0-9_.-]*(?:password|passwd|secret|token|private_?key|preshared_?key|psk|api_?key)[A-Za-z0-9_.-]*`

var (
	// JSON: "name": "value" (or a bare value).
	redactJSON = regexp.MustCompile(`(?i)("` + secretKey + `"\s*:\s*)("(?:[^"\\]|\\.)*"|[^\s,}\]]+)`)
	// YAML and key=value: name: value, name = value, quoted or not.
	redactPair = regexp.MustCompile(`(?i)(^|[\s{,;])(` + secretKey + `\s*[:=]\s*)('[^']*'|"[^"]*"|[^\s,;]+)`)
	// A bare key=value.
	redactKey = regexp.MustCompile(`(?i)(^|[\s{,;])(key\s*=\s*)(\S+)`)
)

// redactLine hides the values of secret fields in a line of a config file or
// a command's output, by the field's name.
func redactLine(line string) string {
	s := redactJSON.ReplaceAllString(line, `$1"REDACTED"`)
	s = redactPair.ReplaceAllString(s, `$1${2}REDACTED`)
	return redactKey.ReplaceAllString(s, `$1${2}REDACTED`)
}

func writeTarFile(tw *tar.Writer, name string, r io.Reader) error {
	// Read all into buffer? For streams, we can read to memory to set size; but safer to stream without size by buffering.
	// We'll read into a temporary buffer since sizes are expected to be modest for text outputs.
	buf := bufio.NewScanner(r)
	var b strings.Builder
	for buf.Scan() {
		b.WriteString(redactLine(buf.Text()))
		b.WriteByte('\n')
	}
	data := []byte(b.String())
	hdr := &tar.Header{Name: name, Mode: 0600, Size: int64(len(data)), ModTime: time.Now()}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := tw.Write(data)
	return err
}

func writeTarFileIfExists(tw *tar.Writer, hostPath, name string) {
	f, err := os.Open(hostPath)
	if err != nil {
		return
	}
	defer f.Close()
	_ = writeTarFile(tw, name, f)
}

func writeCmdOutput(tw *tar.Writer, name string, cmd string, args ...string) {
	c := exec.Command(cmd, args...)
	out, _ := c.CombinedOutput()
	_ = writeTarFile(tw, name, strings.NewReader(string(out)))
}

// writeJournal adds a unit's last 2000 journal lines, read by the agent, or
// why it couldn't.
func writeJournal(ctx context.Context, tw *tar.Writer, agent *agentclient.Client, unit, name string) {
	var out struct {
		Lines []string `json:"lines"`
	}
	text := ""
	if err := agent.PostJSON(ctx, "/v1/journal", map[string]any{"unit": unit, "lines": 2000}, &out); err != nil {
		text = "couldn't read the journal: " + err.Error() + "\n"
	} else {
		text = strings.Join(out.Lines, "\n") + "\n"
	}
	_ = writeTarFile(tw, name, strings.NewReader(text))
}

func handleSupportBundle(cfg config.Config) http.HandlerFunc {
	agent := agentclient.New(cfg.AgentSocket())
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", "attachment; filename=nos-support-bundle.tar.gz")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		tw := tar.NewWriter(gz)
		defer tw.Close()

		// Journals (last 2000 lines)
		// The journals through the agent: nosd can't read the system journal
		// (pre-v1 #27).
		writeJournal(r.Context(), tw, agent, "nosd", "logs/journal_nosd.txt")
		writeJournal(r.Context(), tw, agent, "nos-agent", "logs/journal_nos_agent.txt")
		writeTarFileIfExists(tw, "/var/log/caddy/access.log", "logs/caddy_access.log")
		writeTarFileIfExists(tw, "/var/log/caddy/error.log", "logs/caddy_error.log")

		// System info
		writeCmdOutput(tw, "system/uname.txt", "uname", "-a")
		writeTarFileIfExists(tw, "/etc/os-release", "system/os-release")

		// Firewall rules
		writeCmdOutput(tw, "network/nft_ruleset.txt", "nft", "list", "ruleset")

		// Storage
		writeCmdOutput(tw, "storage/lsblk.json", "lsblk", "-J", "-O")
		writeCmdOutput(tw, "storage/blkid.txt", "blkid")
		writeCmdOutput(tw, "storage/btrfs_show.txt", "btrfs", "filesystem", "show")
		// usage for common mount roots if present
		for _, m := range []string{"/", "/srv", "/mnt", "/pool", "/data"} {
			if fi, err := os.Stat(m); err == nil && fi.IsDir() {
				name := strings.TrimPrefix(m, "/")
				writeCmdOutput(tw, "storage/usage_"+strings.ReplaceAll(name, "/", "_")+".txt", "btrfs", "fi", "usage", m)
			}
		}

		// Config files (redacted): /etc/nos/*.yaml, pools.json, schedules.yaml; fstab/crypttab
		nosDir := filepath.Join(cfg.EtcDir, "nos")
		if matches, _ := filepath.Glob(filepath.Join(nosDir, "*.yaml")); len(matches) > 0 {
			for _, p := range matches {
				name := filepath.Base(p)
				writeTarFileIfExists(tw, filepath.Join(nosDir, name), filepath.Join("configs/nos", name))
			}
		}
		writeTarFileIfExists(tw, filepath.Join(nosDir, "pools.json"), "configs/nos/pools.json")
		writeTarFileIfExists(tw, filepath.Join(cfg.EtcDir, "fstab"), "system/fstab")
		writeTarFileIfExists(tw, filepath.Join(cfg.EtcDir, "crypttab"), "system/crypttab")

		// The audit log (D-10): no secrets are written to it (no request
		// bodies), so it goes as it is, chain and all, for checking.
		if matches, _ := filepath.Glob(filepath.Join(filepath.Dir(cfg.SessionsPath), "audit", "audit*.jsonl")); len(matches) > 0 {
			for _, p := range matches {
				writeTarFileIfExists(tw, p, filepath.Join("audit", filepath.Base(p)))
			}
		}

		// SMART snapshots
		if matches, _ := filepath.Glob(filepath.Join("/var/lib/nos/health/smart", "*.json")); len(matches) > 0 {
			for _, p := range matches {
				name := filepath.Base(p)
				writeTarFileIfExists(tw, p, filepath.Join("health/smart", name))
			}
		}

		// Pool transactions (last N=10)
		txDir := filepath.Join("/var/lib/nos", "pools", "tx")
		if entries, err := os.ReadDir(txDir); err == nil {
			files := make([]string, 0, len(entries))
			for _, e := range entries {
				files = append(files, e.Name())
			}
			start := 0
			if len(files) > 10 {
				start = len(files) - 10
			}
			for _, name := range files[start:] {
				writeTarFileIfExists(tw, filepath.Join(txDir, name), filepath.Join("pools/tx", name))
			}
		}
	}
}
