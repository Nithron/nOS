package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// rclone destinations (pre-v1 F-10, part c): S3, B2, SFTP and WebDAV, each
// wrapped in an rclone "crypt" remote whose keys nOS makes and keeps here,
// root-only. nosd knows a remote by its name only. A snapshot is stored as
// its btrfs send stream, one file each:
//   <share>/<snapshot>.full.btrfs        (whole)
//   <share>/<snapshot>.from-<parent>.btrfs  (what changed since parent)

var (
	rcloneRemotesFile = "/etc/nos/backup/rclone-remotes.json" // the truth
	rcloneConf        = "/etc/nos/backup/rclone.conf"         // made from it
	rcloneCommand     = runCombinedIn                         // tests replace it
	reRemoteName      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	reRemotePath      = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,200}$`)
	reStreamFile      = regexp.MustCompile(`^(\d{8}-\d{6}-[a-z0-9-]{1,64})\.(full|from-(\d{8}-\d{6}-[a-z0-9-]{1,64}))\.btrfs$`)
)

// runCombinedIn runs a command with stdin, within the slow limit.
func runCombinedIn(stdin string, name string, args ...string) ([]byte, error) {
	cmd, cancel := boundedCommand(context.Background(), slowTimeout, name, args...)
	defer cancel()
	cmd.Stdin = strings.NewReader(stdin)
	return cmd.CombinedOutput()
}

// rcloneParams: what each backend takes, and which values are secrets
// (stored obscured, as rclone wants them).
var rcloneParams = map[string]map[string]bool{
	"s3":     {"provider": false, "access_key_id": false, "secret_access_key": false, "region": false, "endpoint": false},
	"b2":     {"account": false, "key": false},
	"sftp":   {"host": false, "user": false, "port": false, "pass": true},
	"webdav": {"url": false, "vendor": false, "user": false, "pass": true},
}

// rcloneSecret: values left out of the recovery text (the admin has them).
var rcloneSecret = map[string]bool{"secret_access_key": true, "key": true, "pass": true}

// An SFTP server's host key is read once, when the remote is set up or
// its host changes, and rclone checks it on every connection after that.
var (
	reSFTPHost = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.:-]{0,252}$`)
	reSFTPPort = regexp.MustCompile(`^[0-9]{1,5}$`)
)

func knownHostsFile(name string) string {
	return filepath.Join(filepath.Dir(rcloneConf), "rclone-"+name+".known_hosts")
}

// scanHostKey reads an SFTP server's host keys into the remote's own
// known_hosts file (0600).
func scanHostKey(r rcloneRemote) error {
	port := r.Params["port"]
	if port == "" {
		port = "22"
	}
	out, err := rcloneCommand("", "ssh-keyscan", "-T", "10", "-p", port, r.Params["host"])
	keys := strings.TrimSpace(string(out))
	if err != nil || keys == "" {
		return fmt.Errorf("the SFTP server's host key could not be read from %s port %s", r.Params["host"], port)
	}
	var lines []string
	for _, l := range strings.Split(keys, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return fmt.Errorf("the SFTP server at %s port %s offered no host key", r.Params["host"], port)
	}
	return writeRootFileMode(knownHostsFile(r.Name), strings.Join(lines, "\n")+"\n", 0o600)
}

// recoveryDoc is where the steps to read the copies without nOS are written.
const recoveryDoc = "docs/backup/cloud-recovery.md"

// rcloneRemote is one destination: the backend and its crypt keys.
type rcloneRemote struct {
	Name     string            `json:"name"`
	Backend  string            `json:"backend"`
	Params   map[string]string `json:"params"`
	Path     string            `json:"path"` // bucket and folder, or folder
	Password string            `json:"password"`
	Salt     string            `json:"salt"`
	// Label is the destination's name in nOS, for the recovery text.
	Label string `json:"label,omitempty"`
}

func (r rcloneRemote) validate() error {
	allowed, ok := rcloneParams[r.Backend]
	switch {
	case !reRemoteName.MatchString(r.Name):
		return errors.New("invalid remote name")
	case !ok:
		return errors.New("backend must be s3, b2, sftp or webdav")
	case !reRemotePath.MatchString(r.Path) || strings.Contains(r.Path, ".."):
		return errors.New("invalid path")
	case len(r.Label) > 64 || strings.ContainsAny(r.Label, "\r\n\x00\""):
		return errors.New("invalid label")
	case r.Backend == "sftp" && !reSFTPHost.MatchString(r.Params["host"]):
		return errors.New("sftp needs a host name or address")
	case r.Backend == "sftp" && r.Params["port"] != "" && (!reSFTPPort.MatchString(r.Params["port"]) || r.Params["port"] == "0"):
		return errors.New("invalid sftp port")
	}
	for k, v := range r.Params {
		if _, ok := allowed[k]; !ok {
			return fmt.Errorf("%s doesn't take %q", r.Backend, k)
		}
		if len(v) > 512 || strings.ContainsAny(v, "\r\n\x00") {
			return fmt.Errorf("invalid value for %s", k)
		}
	}
	return nil
}

func randomKey() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func loadRcloneRemotes() (map[string]rcloneRemote, error) {
	b, err := os.ReadFile(rcloneRemotesFile)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]rcloneRemote{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]rcloneRemote{}
	return out, json.Unmarshal(b, &out)
}

// obscure is rclone's reversible encoding of a secret in its config.
func obscure(secret string) (string, error) {
	out, err := rcloneCommand(secret, "rclone", "obscure", "-")
	if err != nil {
		return "", fmt.Errorf("rclone obscure: %s", strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// rcloneConfig is the rclone.conf for the remotes: "<name>-base" is the
// backend, "<name>" its crypt.
func rcloneConfig(remotes map[string]rcloneRemote) (string, error) {
	names := make([]string, 0, len(remotes))
	for n := range remotes {
		names = append(names, n)
	}
	sort.Strings(names)
	var b bytes.Buffer
	for _, n := range names {
		r := remotes[n]
		fmt.Fprintf(&b, "[%s-base]\ntype = %s\n", n, r.Backend)
		if r.Backend == "sftp" {
			fmt.Fprintf(&b, "known_hosts_file = %s\n", knownHostsFile(n))
		}
		keys := make([]string, 0, len(r.Params))
		for k := range r.Params {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := r.Params[k]
			if rcloneParams[r.Backend][k] {
				o, err := obscure(v)
				if err != nil {
					return "", err
				}
				v = o
			}
			fmt.Fprintf(&b, "%s = %s\n", k, v)
		}
		pw, err := obscure(r.Password)
		if err != nil {
			return "", err
		}
		salt, err := obscure(r.Salt)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n[%s]\ntype = crypt\nremote = %s-base:%s\nfilename_encryption = standard\ndirectory_name_encryption = true\npassword = %s\npassword2 = %s\n\n", n, n, r.Path, pw, salt)
	}
	return b.String(), nil
}

func saveRcloneRemotes(remotes map[string]rcloneRemote) error {
	conf, err := rcloneConfig(remotes)
	if err != nil {
		return err
	}
	b, err := json.Marshal(remotes)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(rcloneRemotesFile), 0o700); err != nil {
		return err
	}
	if err := writeRootFileMode(rcloneRemotesFile, string(b), 0o600); err != nil {
		return err
	}
	return writeRootFileMode(rcloneConf, conf, 0o600)
}

// recoveryConfig is what the admin keeps offline: what it is in plain
// words, then the crypt keys in the clear and an rclone config that reads
// the copies on any machine once the backend's secret is added back.
func recoveryConfig(r rcloneRemote, day string) (string, error) {
	label := r.Label
	if label == "" {
		label = r.Name
	}
	pw, err := obscure(r.Password)
	if err != nil {
		return "", err
	}
	salt, err := obscure(r.Salt)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "nOS recovery text for the backup destination %q, given on %s.\n", label, day)
	b.WriteString("Keep it somewhere that is not the NAS: a password manager, or on paper.\n\n")
	// One sentence to a line, so an editor wraps each once (the site's ask).
	b.WriteString("The copies on this destination are encrypted.\n")
	b.WriteString("With this text and rclone (rclone.org), they can be read on any computer, without the NAS.\n")
	fmt.Fprintf(&b, "The steps are in the nOS documentation, %s.\n\n", recoveryDoc)
	fmt.Fprintf(&b, "Crypt password: %s\nCrypt salt (password2): %s\nService: %s\nWhere: %s\n\n", r.Password, r.Salt, r.Backend, r.Path)
	b.WriteString("# An rclone config for it.\n# Add the access key or password of the service to the first section; nOS does not put it here.\n")
	fmt.Fprintf(&b, "[nos-recovery-base]\ntype = %s\n", r.Backend)
	keys := make([]string, 0, len(r.Params))
	for k := range r.Params {
		if !rcloneSecret[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s = %s\n", k, r.Params[k])
	}
	fmt.Fprintf(&b, "\n[nos-recovery]\ntype = crypt\nremote = nos-recovery-base:%s\nfilename_encryption = standard\ndirectory_name_encryption = true\npassword = %s\npassword2 = %s\n", r.Path, pw, salt)
	return b.String(), nil
}

func handleRcloneRemote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		rcloneRemote
		Delete bool `json:"delete,omitempty"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	remotes, err := loadRcloneRemotes()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Delete {
		if !reRemoteName.MatchString(req.Name) {
			writeErr(w, http.StatusBadRequest, "invalid remote name")
			return
		}
		delete(remotes, req.Name)
		if err := os.Remove(knownHostsFile(req.Name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := saveRcloneRemotes(remotes); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	rr := req.rcloneRemote
	if err := rr.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// The keys are made here once, and kept when the remote changes.
	// An SFTP server's key is read when it is new to this remote.
	if old, ok := remotes[rr.Name]; rr.Backend == "sftp" && (!ok || old.Params["host"] != rr.Params["host"] || old.Params["port"] != rr.Params["port"]) {
		if err := scanHostKey(rr); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	fresh := false
	if old, ok := remotes[rr.Name]; ok {
		rr.Password, rr.Salt = old.Password, old.Salt
	} else {
		rr.Password, rr.Salt, fresh = randomKey(), randomKey(), true
	}
	remotes[rr.Name] = rr
	if err := saveRcloneRemotes(remotes); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	logAuthPriv("backup.rclone.remote " + rr.Name + " " + rr.Backend)
	ans := map[string]any{"ok": true}
	if fresh {
		text, err := recoveryConfig(rr, time.Now().UTC().Format("2006-01-02"))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		ans["recovery"] = text // shown once
	}
	writeJSON(w, http.StatusOK, ans)
}

// parseStreamList reads `rclone lsf -R --files-only` lines: share/file.
func parseStreamList(out string) []map[string]string {
	list := []map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		share, file, ok := strings.Cut(strings.TrimSpace(line), "/")
		if !ok || !reShareDir.MatchString(share) {
			continue
		}
		m := reStreamFile.FindStringSubmatch(file)
		if m == nil {
			continue
		}
		list = append(list, map[string]string{"share": share, "name": m[1], "file": file, "parent": m[3]})
	}
	return list
}

func handleRcloneList(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("remote")
	if !reRemoteName.MatchString(name) {
		writeErr(w, http.StatusBadRequest, "invalid remote name")
		return
	}
	out, err := rcloneCommand("", "rclone", "--config", rcloneConf, "lsf", "-R", "--files-only", name+":")
	if err != nil {
		writeErr(w, http.StatusBadGateway, "rclone lsf: "+truncate(strings.TrimSpace(string(out)), 300))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"streams": parseStreamList(string(out))})
}
