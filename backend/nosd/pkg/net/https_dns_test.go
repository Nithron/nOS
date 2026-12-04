package net

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// acmeAgent answers the agent's ACME calls: the job runs, then ends.
type acmeAgent struct {
	mu      sync.Mutex
	posts   map[string][]map[string]any
	states  []acmeUnit // returned in turn, the last one repeated
	renewal map[string]any
}

func (a *acmeAgent) PostJSON(_ context.Context, path string, body any, _ any) error {
	b, _ := json.Marshal(body)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.posts == nil {
		a.posts = map[string][]map[string]any{}
	}
	a.posts[path] = append(a.posts[path], m)
	return nil
}

func (a *acmeAgent) GetJSON(_ context.Context, path string, out any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var v any
	switch {
	case strings.HasPrefix(path, "/v1/acme/status"):
		v = a.states[0]
		if len(a.states) > 1 {
			a.states = a.states[1:]
		}
	case strings.HasPrefix(path, "/v1/acme/certificate"):
		m := map[string]any{"not_after": "2027-03-03T22:00:00Z"}
		if a.renewal != nil {
			m["renewal"] = a.renewal
		}
		v = m
	}
	b, _ := json.Marshal(v)
	return json.Unmarshal(b, out)
}

func (a *acmeAgent) sent(path string) []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.posts[path]
}

func newFastManager(t *testing.T, agent AgentJSON) *HTTPSManager {
	t.Helper()
	hm := NewHTTPSManager(filepath.Join(t.TempDir(), "https.json"), agent)
	hm.pollEvery, hm.jobLimit = time.Millisecond, time.Second
	return hm
}

func waitStatus(t *testing.T, hm *HTTPSManager, want string) *HTTPSConfig {
	t.Helper()
	for i := 0; i < 500; i++ {
		c, _ := hm.GetConfig()
		if c.Status == want {
			return c
		}
		time.Sleep(2 * time.Millisecond)
	}
	c, _ := hm.GetConfig()
	t.Fatalf("status %q, want %q (%s)", c.Status, want, c.ErrorMessage)
	return nil
}

func TestDNS01(t *testing.T) {
	agent := &acmeAgent{states: []acmeUnit{{State: "running"}, {State: "succeeded"}}}
	hm := newFastManager(t, agent)
	err := hm.Configure(ConfigureHTTPSRequest{Mode: HTTPSModeDNS01, Domain: "NAS.example.org", Email: "me@example.org",
		DNSProvider: "cloudflare", DNSCredentials: map[string]string{"CLOUDFLARE_DNS_API_TOKEN": "tok"}, Directory: "staging"})
	if err != nil {
		t.Fatal(err)
	}
	req := agent.sent("/v1/acme/dns")[0]
	if req["domain"] != "nas.example.org" || req["provider"] != "cloudflare" || req["directory"] != "staging" || req["ca_file"] != nil {
		t.Fatalf("asked: %v", req)
	}
	c := waitStatus(t, hm, "active")
	site := agent.sent("/v1/caddy/public-site")
	if len(site) != 1 || site[0]["files"] != true || site[0]["domain"] != "nas.example.org" {
		t.Fatalf("site: %v", site)
	}
	if c.Expiry == nil || c.Expiry.Year() != 2027 || c.Job == "" {
		t.Fatalf("config: %+v", c)
	}
	b, _ := json.Marshal(c)
	if c.DNSSettings != nil {
		t.Fatalf("a token-only provider kept settings: %v", c.DNSSettings)
	}
	if strings.Contains(string(b), "tok") {
		t.Fatalf("the token is in the settings: %s", b)
	}
}

func TestDNS01Failure(t *testing.T) {
	agent := &acmeAgent{states: []acmeUnit{{State: "failed", Log: []string{"a", "acme: error presenting token: cloudflare: failed to find zone example.org", "b"}}}}
	hm := newFastManager(t, agent)
	if err := hm.Configure(ConfigureHTTPSRequest{Mode: HTTPSModeDNS01, Domain: "nas.example.org", Email: "me@example.org", DNSProvider: "cloudflare"}); err != nil {
		t.Fatal(err)
	}
	c := waitStatus(t, hm, "failed")
	if !strings.Contains(c.ErrorMessage, "failed to find zone") || len(agent.sent("/v1/caddy/public-site")) != 0 {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []ConfigureHTTPSRequest{
		{Mode: HTTPSModeDNS01, Domain: "nas.example.org", Email: "me@example.org", DNSProvider: "godaddy"},
		{Mode: HTTPSModeDNS01, Domain: "nas.example.org", Email: "me@example.org", DNSProvider: "cloudflare", Directory: "https://evil/dir"},
	} {
		if hm.Configure(bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

// A newer configuration supersedes the job being followed; the live test's
// directory comes from nosd's environment only.
func TestDNS01SupersededAndTestDirectory(t *testing.T) {
	t.Setenv("NOS_ACME_DIRECTORY", "https://localhost:14000/dir")
	t.Setenv("NOS_ACME_CA_FILE", "/run/pebble-root.pem")
	agent := &acmeAgent{states: []acmeUnit{{State: "running"}}}
	hm := newFastManager(t, agent)
	if err := hm.Configure(ConfigureHTTPSRequest{Mode: HTTPSModeDNS01, Domain: "nas.example.org", Email: "me@example.org", DNSProvider: "rfc2136"}); err != nil {
		t.Fatal(err)
	}
	if r := agent.sent("/v1/acme/dns")[0]; r["directory"] != "https://localhost:14000/dir" || r["ca_file"] != "/run/pebble-root.pem" {
		t.Fatalf("asked: %v", r)
	}
	hm.mu.Lock()
	hm.config = &HTTPSConfig{Mode: HTTPSModeSelfSigned, Status: "active"}
	hm.mu.Unlock()
	agent.mu.Lock()
	agent.states = []acmeUnit{{State: "succeeded"}}
	agent.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	if c, _ := hm.GetConfig(); c.Mode != HTTPSModeSelfSigned || c.Status != "active" || len(agent.sent("/v1/caddy/public-site")) != 0 {
		t.Fatalf("a superseded job changed the settings: %+v", c)
	}
}

// A failed renewal shows while the certificate is still valid; a retry
// asks again with the saved settings and no credentials.
func TestDNS01RenewalAndRetry(t *testing.T) {
	agent := &acmeAgent{states: []acmeUnit{{State: "succeeded"}}}
	hm := newFastManager(t, agent)
	if err := hm.Configure(ConfigureHTTPSRequest{Mode: HTTPSModeDNS01, Domain: "nas.example.org", Email: "me@example.org", DNSProvider: "cloudflare",
		DNSCredentials: map[string]string{"CLOUDFLARE_DNS_API_TOKEN": "tok"}}); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, hm, "active")
	agent.mu.Lock()
	agent.renewal = map[string]any{"at": "2027-02-01T03:12:00Z", "ok": false, "error": "cloudflare: invalid request headers"}
	agent.mu.Unlock()
	hm.Refresh(context.Background())
	c, _ := hm.GetConfig()
	if c.RenewalError != "cloudflare: invalid request headers" || c.LastRenewal == nil || c.Status != "active" {
		t.Fatalf("after a failed renewal: %+v", c)
	}
	if err := hm.Retry(); err != nil {
		t.Fatal(err)
	}
	asks := agent.sent("/v1/acme/dns")
	if len(asks) != 2 || asks[1]["credentials"] != nil || asks[1]["provider"] != "cloudflare" || asks[1]["domain"] != "nas.example.org" {
		t.Fatalf("the retry asked: %v", asks)
	}
	waitStatus(t, hm, "active")
}

// The provider's values that aren't secrets are kept for a change and a
// retry; the secret never is.
func TestDNS01KeepsSettings(t *testing.T) {
	agent := &acmeAgent{states: []acmeUnit{{State: "succeeded"}}}
	hm := newFastManager(t, agent)
	creds := map[string]string{"RFC2136_NAMESERVER": "192.168.1.2:53", "RFC2136_TSIG_KEY": "nos-acme.", "RFC2136_TSIG_SECRET": "c2VjcmV0", "RFC2136_TSIG_ALGORITHM": "hmac-sha256."}
	if err := hm.Configure(ConfigureHTTPSRequest{Mode: HTTPSModeDNS01, Domain: "nas.example.org", Email: "me@example.org", DNSProvider: "rfc2136", DNSCredentials: creds}); err != nil {
		t.Fatal(err)
	}
	c := waitStatus(t, hm, "active")
	if c.DNSSettings["RFC2136_NAMESERVER"] != "192.168.1.2:53" || c.DNSSettings["RFC2136_TSIG_SECRET"] != "" {
		t.Fatalf("settings: %v", c.DNSSettings)
	}
	if err := hm.Retry(); err != nil {
		t.Fatal(err)
	}
	asked := agent.sent("/v1/acme/dns")[1]["credentials"].(map[string]any)
	if asked["RFC2136_NAMESERVER"] != "192.168.1.2:53" || asked["RFC2136_TSIG_SECRET"] != nil {
		t.Fatalf("the retry asked: %v", asked)
	}
	waitStatus(t, hm, "active") // the retry's job ends before the folder goes
}
