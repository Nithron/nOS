package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func withAcmeDirs(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	oldE, oldL := acmeEtc, acmeLib
	acmeEtc, acmeLib = filepath.Join(dir, "etc"), filepath.Join(dir, "lib")
	t.Cleanup(func() { acmeEtc, acmeLib = oldE, oldL })
}

func TestAcmeRequestValidation(t *testing.T) {
	ok := acmeRequest{Job: "acme-12345678", Domain: "nas.example.org", Email: "me@example.org", Provider: "cloudflare", Directory: "staging"}
	if err := ok.validate(); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]acmeRequest{
		"provider":  {Job: ok.Job, Domain: ok.Domain, Email: ok.Email, Provider: "godaddy", Directory: "staging"},
		"key":       {Job: ok.Job, Domain: ok.Domain, Email: ok.Email, Provider: "cloudflare", Directory: "staging", Credentials: map[string]string{"AWS_REGION": "x"}},
		"newline":   {Job: ok.Job, Domain: ok.Domain, Email: ok.Email, Provider: "cloudflare", Directory: "staging", Credentials: map[string]string{"CLOUDFLARE_DNS_API_TOKEN": "a\nB=c"}},
		"directory": {Job: ok.Job, Domain: ok.Domain, Email: ok.Email, Provider: "cloudflare", Directory: "https://acme.evil/dir"},
		"domain":    {Job: ok.Job, Domain: "-x.example.org", Email: ok.Email, Provider: "cloudflare", Directory: "staging"},
		"job":       {Job: "../x", Domain: ok.Domain, Email: ok.Email, Provider: "cloudflare", Directory: "staging"},
	} {
		if bad.validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A custom directory only with the test CA's file.
	test := ok
	test.Directory, test.CAFile = "https://localhost:14000/dir", "/run/pebble-root.pem"
	if err := test.validate(); err != nil {
		t.Fatal(err)
	}
}

// The credentials are kept root-only; those left out or sent as *** keep
// the saved ones; a required one must end up set.
func TestAcmeEnv(t *testing.T) {
	withAcmeDirs(t)
	req := acmeRequest{Provider: "route53", Credentials: map[string]string{"AWS_ACCESS_KEY_ID": "AKIA", "AWS_SECRET_ACCESS_KEY": `s"e\c`, "AWS_REGION": "eu-central-1"}}
	env, err := acmeEnv(req)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(acmeEtc, "dns.env")
	if err := writeEnvFile(path, env); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	back, _ := readEnvFile(path)
	if back["AWS_SECRET_ACCESS_KEY"] != `s"e\c` {
		t.Fatalf("round trip: %q", back["AWS_SECRET_ACCESS_KEY"])
	}
	env2, err := acmeEnv(acmeRequest{Provider: "route53", Credentials: map[string]string{"AWS_SECRET_ACCESS_KEY": "***", "AWS_REGION": "us-east-1"}})
	if err != nil || env2["AWS_SECRET_ACCESS_KEY"] != `s"e\c` || env2["AWS_ACCESS_KEY_ID"] != "AKIA" || env2["AWS_REGION"] != "us-east-1" {
		t.Fatalf("kept: %v %v", env2, err)
	}
	if _, err := acmeEnv(acmeRequest{Provider: "cloudflare"}); err == nil || !strings.Contains(err.Error(), "CLOUDFLARE_DNS_API_TOKEN") {
		t.Fatalf("a required token: %v", err)
	}
}

// The unit's script, run with stubs: lego's arguments, then the files to
// Caddy's group.
func TestAcmeCommand(t *testing.T) {
	withAcmeDirs(t)
	req := acmeRequest{Job: "acme-12345678", Domain: "nas.live.test", Email: "me@live.test", Provider: "rfc2136", Directory: "https://localhost:14000/dir", CAFile: "/run/pebble-root.pem", Renew: true, Days: 365}
	cmd := acmeCommand(req, "https://localhost:14000/dir", map[string]string{"RFC2136_NAMESERVER": "127.0.0.1:5353"})
	joined := strings.Join(cmd, " ")
	for _, want := range []string{"--unit=nos-acme-acme-12345678", "--property=EnvironmentFile=" + filepath.Join(acmeEtc, "dns.env"), "--setenv=LEGO_CA_CERTIFICATES=/run/pebble-root.pem"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	for _, name := range []string{"lego", "chgrp", "chmod"} {
		_ = os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho \""+name+" $*\" >> "+log+"\n"), 0o755)
	}
	i := slicesIndex(cmd, "-c")
	c := exec.Command("/bin/bash", append([]string{"-o", "pipefail", "-c"}, cmd[i+1:]...)...)
	c.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	b, _ := os.ReadFile(log)
	got := string(b)
	for _, want := range []string{
		"lego --accept-tos --email me@live.test --dns rfc2136 --domains nas.live.test --path " + acmeLib + " --server https://localhost:14000/dir --dns.resolvers 127.0.0.1:5353 renew --days 365",
		"chgrp caddy " + acmeLib + " " + acmeLib + "/certificates " + acmeLib + "/certificates/nas.live.test.crt " + acmeLib + "/certificates/nas.live.test.key",
		"chmod 0750 " + acmeLib + " " + acmeLib + "/certificates",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestPublicSiteFromFiles(t *testing.T) {
	withAcmeDirs(t)
	h := newFakeAppHost()
	if _, err := setPublicSite(h, PublicSiteRequest{Domain: "nas.example.org", Files: true}); err == nil {
		t.Fatal("served a certificate that isn't there")
	}
	crt, key := acmeFiles("nas.example.org")
	_ = os.MkdirAll(filepath.Dir(crt), 0o700)
	_ = os.WriteFile(crt, []byte("x"), 0o640)
	if _, err := setPublicSite(h, PublicSiteRequest{Domain: "nas.example.org", Files: true}); err != nil {
		t.Fatal(err)
	}
	block := h.files[publicSitePath()]
	if !strings.Contains(block, "tls "+crt+" "+key+" {") || !strings.Contains(block, "protocols tls1.2 tls1.3") {
		t.Fatalf("site block:\n%s", block)
	}
}
