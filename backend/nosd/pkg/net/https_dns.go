package net

// DNS-01 certificates (pre-v1 F-12, D-21): nos-agent runs lego as a job;
// nosd follows it, then has Caddy serve the certificate's files. A newer
// configuration supersedes the job being followed.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"
)

var dnsProviders = map[string]bool{"cloudflare": true, "route53": true, "rfc2136": true}

// dnsSecrets are the credentials never kept or answered by nosd.
var dnsSecrets = map[string]bool{"CLOUDFLARE_DNS_API_TOKEN": true, "AWS_SECRET_ACCESS_KEY": true, "RFC2136_TSIG_SECRET": true}

// dnsSettings are the credentials that aren't secrets, to keep.
func dnsSettings(creds map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range creds {
		if !dnsSecrets[k] && v != "" && v != "***" && len(v) <= 512 {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// How the job is followed (HTTPSManager.pollEvery and jobLimit; tests
// shorten them).
const (
	dnsPollEvery = 3 * time.Second
	dnsJobLimit  = 10 * time.Minute
)

type acmeUnit struct {
	State string   `json:"state"`
	Log   []string `json:"log"`
}

func newJobID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "acme-" + hex.EncodeToString(b)
}

func (hm *HTTPSManager) startDNS01Locked(next *HTTPSConfig, req ConfigureHTTPSRequest) error {
	provider := strings.TrimSpace(req.DNSProvider)
	if !dnsProviders[provider] {
		return fmt.Errorf("choose the DNS provider: Cloudflare, Route 53, or your own DNS server (RFC 2136)")
	}
	dir := req.Directory
	if dir == "" {
		dir = "production"
	}
	if dir != "production" && dir != "staging" {
		return fmt.Errorf(`the certificate authority is "production" or "staging"`)
	}
	creds := req.DNSCredentials
	if len(creds) == 0 && req.DNSAPIKey != "" && provider == "cloudflare" {
		creds = map[string]string{"CLOUDFLARE_DNS_API_TOKEN": req.DNSAPIKey} // the older field
	}
	job := newJobID()
	body := map[string]any{"job": job, "domain": next.Domain, "email": next.Email, "provider": provider,
		"credentials": creds, "directory": dir}
	// The live test's own ACME server (pebble) and its CA, from nosd's
	// environment: never set by the API.
	if d := os.Getenv("NOS_ACME_DIRECTORY"); d != "" {
		body["directory"], body["ca_file"] = d, os.Getenv("NOS_ACME_CA_FILE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := hm.agent.PostJSON(ctx, "/v1/acme/dns", body, nil); err != nil {
		return fmt.Errorf("the certificate could not be asked for: %w", err)
	}
	next.DNSProvider, next.Directory, next.Job, next.Status = provider, dir, job, "pending"
	next.DNSSettings = dnsSettings(creds)
	go hm.followDNS01(job, next.Domain)
	return nil
}

// followDNS01 waits for lego, then serves the certificate. Only the job of
// the current configuration changes it.
func (hm *HTTPSManager) followDNS01(job, domain string) {
	deadline := time.Now().Add(hm.jobLimit)
	var st acmeUnit
	for {
		time.Sleep(hm.pollEvery)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := hm.agent.GetJSON(ctx, "/v1/acme/status?job="+job, &st)
		cancel()
		if err == nil && (st.State == "succeeded" || st.State == "failed") {
			break
		}
		if time.Now().After(deadline) {
			hm.finishDNS01(job, fmt.Errorf("no certificate after %s", hm.jobLimit), nil)
			return
		}
	}
	if st.State == "failed" {
		hm.finishDNS01(job, fmt.Errorf("lego: %s", lastLines(st.Log, 3)), nil)
		return
	}
	if !hm.current(job) {
		return // superseded: Caddy stays as the newer settings made it
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := hm.agent.PostJSON(ctx, "/v1/caddy/public-site", map[string]any{"domain": domain, "files": true}, nil); err != nil {
		hm.finishDNS01(job, fmt.Errorf("failed to configure Caddy: %w", err), nil)
		return
	}
	var info struct {
		NotAfter time.Time `json:"not_after"`
	}
	var exp *time.Time
	if hm.agent.GetJSON(ctx, "/v1/acme/certificate?domain="+domain, &info) == nil && !info.NotAfter.IsZero() {
		exp = &info.NotAfter
	}
	hm.finishDNS01(job, nil, exp)
}

func (hm *HTTPSManager) current(job string) bool {
	hm.mu.RLock()
	defer hm.mu.RUnlock()
	return hm.config.Job == job
}

func (hm *HTTPSManager) finishDNS01(job string, err error, exp *time.Time) {
	hm.mu.Lock()
	defer hm.mu.Unlock()
	if hm.config.Job != job {
		return // superseded
	}
	if err != nil {
		hm.config.Status, hm.config.ErrorMessage = "failed", err.Error()
	} else {
		hm.config.Status, hm.config.ErrorMessage, hm.config.Expiry = "active", "", exp
	}
	_ = hm.save()
}

func lastLines(log []string, n int) string {
	if len(log) > n {
		log = log[len(log)-n:]
	}
	if len(log) == 0 {
		return "it failed without a message"
	}
	return strings.Join(log, " / ")
}

// Refresh reads a DNS-01 certificate's end and the renewal timer's last
// result, so the settings show a renewal that failed.
func (hm *HTTPSManager) Refresh(ctx context.Context) {
	hm.mu.RLock()
	c := *hm.config
	hm.mu.RUnlock()
	if c.Mode != HTTPSModeDNS01 || c.Status != "active" {
		return
	}
	var info struct {
		NotAfter time.Time `json:"not_after"`
		Renewal  *struct {
			At    time.Time `json:"at"`
			OK    bool      `json:"ok"`
			Error string    `json:"error"`
		} `json:"renewal"`
	}
	if hm.agent.GetJSON(ctx, "/v1/acme/certificate?domain="+c.Domain, &info) != nil {
		return
	}
	hm.mu.Lock()
	defer hm.mu.Unlock()
	if hm.config.Job != c.Job {
		return
	}
	if !info.NotAfter.IsZero() {
		hm.config.Expiry = &info.NotAfter
	}
	hm.config.RenewalError = ""
	if r := info.Renewal; r != nil {
		at := r.At
		hm.config.LastRenewal = &at
		if !r.OK {
			hm.config.RenewalError = r.Error
			if hm.config.RenewalError == "" {
				hm.config.RenewalError = "the renewal failed without a message"
			}
		}
	}
	_ = hm.save()
}

// Retry asks again with the saved settings; the DNS provider's
// credentials stay as they are.
func (hm *HTTPSManager) Retry() error {
	hm.mu.RLock()
	c := *hm.config
	hm.mu.RUnlock()
	if c.Mode == HTTPSModeSelfSigned {
		return fmt.Errorf("there is no certificate to ask for: the self-signed one needs none")
	}
	return hm.Configure(ConfigureHTTPSRequest{Mode: c.Mode, Domain: c.Domain, Email: c.Email, DNSProvider: c.DNSProvider,
		Directory: c.Directory, DNSCredentials: c.DNSSettings})
}
