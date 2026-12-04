package server

// DNS-01 certificates (pre-v1 F-12, D-21): lego, Debian's package, gets a
// certificate for a domain by putting a TXT record through the provider's
// API, as a transient unit (nos-acme-<job>). The provider's credentials
// live in a root-only env file, written here and never answered back. The
// certificate's files go to Caddy's group, and the public site serves them.

import (
	"bufio"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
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

var (
	acmeEtc      = "/etc/nos/acme"     // dns.env, settings.env (root-only)
	acmeLib      = "/var/lib/nos/acme" // lego's account and certificates
	reAcmeJob    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{7,63}$`)
	reEnvKey     = regexp.MustCompile(`^[A-Z0-9_]{1,64}$`)
	reAcmeCAFile = regexp.MustCompile(`^/(run|usr/local/share)/[A-Za-z0-9._/-]{1,200}\.pem$`)
)

// acmeProviders: what each provider takes, and which are needed.
var acmeProviders = map[string]struct {
	keys     []string
	required []string
}{
	"cloudflare": {[]string{"CLOUDFLARE_DNS_API_TOKEN"}, []string{"CLOUDFLARE_DNS_API_TOKEN"}},
	"route53": {[]string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_REGION", "AWS_HOSTED_ZONE_ID"},
		[]string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_REGION"}},
	"rfc2136": {[]string{"RFC2136_NAMESERVER", "RFC2136_TSIG_KEY", "RFC2136_TSIG_SECRET", "RFC2136_TSIG_ALGORITHM"},
		[]string{"RFC2136_NAMESERVER"}},
}

var acmeDirectories = map[string]string{
	"production": "https://acme-v02.api.letsencrypt.org/directory",
	"staging":    "https://acme-staging-v02.api.letsencrypt.org/directory",
}

// acmeRequest gets (or renews) a certificate. Credentials left out keep
// the saved ones. Directory is "production", "staging", or (the live test
// only) an https URL with CAFile, the test CA's certificate.
type acmeRequest struct {
	Job         string            `json:"job"`
	Domain      string            `json:"domain"`
	Email       string            `json:"email"`
	Provider    string            `json:"provider"`
	Credentials map[string]string `json:"credentials,omitempty"`
	Directory   string            `json:"directory"`
	CAFile      string            `json:"ca_file,omitempty"`
	// Renew: renew when fewer than Days days are left (0: 30).
	Renew bool `json:"renew,omitempty"`
	Days  int  `json:"days,omitempty"`
}

func (r acmeRequest) server() (string, error) {
	if u, ok := acmeDirectories[r.Directory]; ok {
		return u, nil
	}
	if strings.HasPrefix(r.Directory, "https://") && len(r.Directory) < 300 && !strings.ContainsAny(r.Directory, " \n\"'") && reAcmeCAFile.MatchString(r.CAFile) {
		return r.Directory, nil
	}
	return "", errors.New(`directory: "production" or "staging"`)
}

func (r acmeRequest) validate() error {
	p, ok := acmeProviders[r.Provider]
	switch {
	case !reAcmeJob.MatchString(r.Job):
		return errors.New("invalid job id")
	case !reSiteDomain.MatchString(r.Domain) || len(r.Domain) > 253:
		return errors.New("invalid domain")
	case !reSiteEmail.MatchString(r.Email):
		return errors.New("invalid email")
	case !ok:
		return errors.New("provider: cloudflare, route53 or rfc2136")
	case r.Days < 0 || r.Days > 3650:
		return errors.New("invalid days")
	}
	if _, err := r.server(); err != nil {
		return err
	}
	allowed := map[string]bool{}
	for _, k := range p.keys {
		allowed[k] = true
	}
	for k, v := range r.Credentials {
		if !allowed[k] {
			return fmt.Errorf("%s doesn't take %s", r.Provider, k)
		}
		if len(v) > 4096 || strings.ContainsAny(v, "\r\n\x00") {
			return fmt.Errorf("invalid value for %s", k)
		}
	}
	return nil
}

// readEnvFile reads KEY="value" lines as writeEnvFile writes them.
func readEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok || !reEnvKey.MatchString(k) {
			continue
		}
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(v[1 : len(v)-1])
		}
		out[k] = v
	}
	return out, sc.Err()
}

// writeEnvFile writes a systemd EnvironmentFile, root-only.
func writeEnvFile(path string, env map[string]string) error {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=\"%s\"\n", k, esc.Replace(env[k]))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeRootFileMode(path, b.String(), 0o600)
}

// acmeEnv is the provider's credentials: those sent, the saved ones of the
// same provider for the rest. A provider's required key must end up set.
func acmeEnv(req acmeRequest) (map[string]string, error) {
	saved, err := readEnvFile(filepath.Join(acmeEtc, "dns.env"))
	if err != nil {
		return nil, err
	}
	p := acmeProviders[req.Provider]
	env := map[string]string{}
	for _, k := range p.keys {
		if v, ok := req.Credentials[k]; ok && v != "***" {
			if v != "" {
				env[k] = v
			}
		} else if v, ok := saved[k]; ok {
			env[k] = v
		}
	}
	for _, k := range p.required {
		if env[k] == "" {
			return nil, fmt.Errorf("%s needs %s", req.Provider, k)
		}
	}
	return env, nil
}

// acmeCommand is the transient unit: lego, then the files to Caddy's group.
// $1 email, $2 provider, $3 domain, $4 path, $5 server, $6 run or renew,
// $7 days, $8 resolver ("" for the system's).
func acmeCommand(req acmeRequest, server string, env map[string]string) []string {
	action := "run"
	if req.Renew {
		action = "renew"
	}
	days := req.Days
	if days == 0 {
		days = 30
	}
	resolver := ""
	if req.Provider == "rfc2136" {
		// Your own DNS server is where the record is checked.
		resolver = env["RFC2136_NAMESERVER"]
	}
	script := `set -e
r=(); [ -n "$8" ] && r=(--dns.resolvers "$8")
d=(); [ "$6" = renew ] && d=(--days "$7")
lego --accept-tos --email "$1" --dns "$2" --domains "$3" --path "$4" --server "$5" "${r[@]}" "$6" "${d[@]}"
chgrp caddy "$4" "$4/certificates" "$4/certificates/$3.crt" "$4/certificates/$3.key"
chmod 0750 "$4" "$4/certificates"
chmod 0640 "$4/certificates/$3.crt" "$4/certificates/$3.key"
[ "$6" = run ] && rm -f "$4/renewal.json" || true`
	args := []string{"systemd-run", "--unit=nos-acme-" + req.Job, "--description=nOS certificate " + req.Domain, "--no-block",
		"--remain-after-exit", "--property=Type=oneshot", "--property=EnvironmentFile=" + filepath.Join(acmeEtc, "dns.env")}
	if req.CAFile != "" {
		args = append(args, "--setenv=LEGO_CA_CERTIFICATES="+req.CAFile)
	}
	return append(args, "--", "/bin/bash", "-o", "pipefail", "-c", script, "nos-acme",
		req.Email, req.Provider, req.Domain, acmeLib, server, action, fmt.Sprint(days), resolver)
}

func handleAcmeDNS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req acmeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	req.Domain = strings.ToLower(strings.TrimSpace(req.Domain))
	if err := req.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	server, _ := req.server()
	env, err := acmeEnv(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := writeEnvFile(filepath.Join(acmeEtc, "dns.env"), env); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// What the renewal timer reads (no secrets).
	settings := map[string]string{"ACME_DOMAIN": req.Domain, "ACME_EMAIL": req.Email, "ACME_PROVIDER": req.Provider, "ACME_SERVER": server}
	if req.Provider == "rfc2136" {
		settings["ACME_RESOLVER"] = env["RFC2136_NAMESERVER"]
	}
	if req.CAFile != "" {
		settings["LEGO_CA_CERTIFICATES"] = req.CAFile
	}
	if err := writeEnvFile(filepath.Join(acmeEtc, "settings.env"), settings); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.MkdirAll(acmeLib, 0o700); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	cmd := acmeCommand(req, server, env)
	if out, err := runCombined(slowTimeout, cmd[0], cmd[1:]...); err != nil {
		writeErr(w, http.StatusInternalServerError, "systemd-run: "+strings.TrimSpace(string(out)))
		return
	}
	logAuthPriv("acme.dns " + req.Domain + " " + req.Provider)
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "job": req.Job})
}

func handleAcmeStatus(w http.ResponseWriter, r *http.Request) {
	job := r.URL.Query().Get("job")
	if !reAcmeJob.MatchString(job) {
		writeErr(w, http.StatusBadRequest, "invalid job id")
		return
	}
	writeJSON(w, http.StatusOK, unitWithLog("nos-acme-"+job+".service"))
}

// certInfo reads a certificate file: when it ends and who issued it.
func certInfo(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, errors.New("no certificate in " + path)
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	return map[string]any{"not_after": c.NotAfter.UTC().Format(time.RFC3339), "not_before": c.NotBefore.UTC().Format(time.RFC3339),
		"issuer": c.Issuer.CommonName, "names": c.DNSNames}, nil
}

func handleAcmeCertificate(w http.ResponseWriter, r *http.Request) {
	domain := strings.ToLower(r.URL.Query().Get("domain"))
	if !reSiteDomain.MatchString(domain) {
		writeErr(w, http.StatusBadRequest, "invalid domain")
		return
	}
	info, err := certInfo(filepath.Join(acmeLib, "certificates", domain+".crt"))
	if errors.Is(err, os.ErrNotExist) {
		writeErr(w, http.StatusNotFound, "no certificate for "+domain)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// The renewal timer's last result (acme-renew.sh), when there is one.
	if b, err := os.ReadFile(filepath.Join(acmeLib, "renewal.json")); err == nil {
		var renewal map[string]any
		if json.Unmarshal(b, &renewal) == nil {
			info["renewal"] = renewal
		}
	}
	writeJSON(w, http.StatusOK, info)
}
