package alerts

import (
	"bufio"
	"encoding/base64"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeSMTP answers one connection: it offers exts after EHLO, takes AUTH
// LOGIN, and keeps what it is told. silent: it never says hello.
func fakeSMTP(t *testing.T, exts []string, silent bool) (port int, got chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got = make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		if silent {
			time.Sleep(2 * time.Second)
			return
		}
		r := bufio.NewReader(c)
		say := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
		var log strings.Builder
		say("220 fake")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				got <- log.String()
				return
			}
			line = strings.TrimRight(line, "\r\n")
			log.WriteString(line + "\n")
			switch cmd := strings.ToUpper(strings.Fields(line + " x")[0]); cmd {
			case "EHLO":
				lines := append([]string{"fake"}, exts...)
				for i, l := range lines {
					sep := "-"
					if i == len(lines)-1 {
						sep = " "
					}
					say("250" + sep + l)
				}
			case "AUTH":
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
				u, _ := r.ReadString('\n')
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
				p, _ := r.ReadString('\n')
				ub, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(u))
				pb, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(p))
				log.WriteString("login " + string(ub) + "/" + string(pb) + "\n")
				say("235 ok")
			case "DATA":
				say("354 go")
				for {
					l, _ := r.ReadString('\n')
					if l == ".\r\n" {
						break
					}
					log.WriteString(l)
				}
				say("250 queued")
			case "QUIT":
				say("221 bye")
				got <- log.String()
				return
			default:
				say("250 ok")
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, got
}

func mailTo(port int) EmailConfig {
	return EmailConfig{SMTPHost: "127.0.0.1", SMTPPort: port, From: "nas@example.com", To: []string{"alex@example.com"}}
}

func TestSMTPLoginAndParts(t *testing.T) {
	port, got := fakeSMTP(t, []string{"AUTH LOGIN"}, false)
	c := mailTo(port)
	c.SMTPUser, c.SMTPPassword = "nas", "pw"
	msg := emailMessage(c.From, c.To, "Pool tank is 96 % full", "96 % used", "<p>96 % used</p>", time.Now())
	if err := sendSMTP(c, msg); err != nil {
		t.Fatal(err)
	}
	log := <-got
	for _, want := range []string{"login nas/pw", "MAIL FROM:<nas@example.com>", "Content-Type: text/plain", "Content-Type: text/html", "96 % used"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in\n%s", want, log)
		}
	}
}

func TestSMTPRefusals(t *testing.T) {
	// STARTTLS chosen, not offered: nothing is sent.
	port, got := fakeSMTP(t, []string{"AUTH PLAIN"}, false)
	c := mailTo(port)
	c.Security = "starttls"
	if err := sendSMTP(c, []byte("x")); err == nil || !strings.Contains(err.Error(), "no STARTTLS") {
		t.Fatalf("starttls: %v", err)
	}
	if log := <-got; strings.Contains(log, "MAIL FROM") {
		t.Fatalf("sent without STARTTLS:\n%s", log)
	}
	// A password to another machine without TLS: refused before connecting.
	c = EmailConfig{SMTPHost: "mail.example.com", SMTPPort: 25, SMTPUser: "nas", SMTPPassword: "pw", From: "a@b", To: []string{"c@d"}}
	if err := sendSMTP(c, []byte("x")); err == nil || !strings.Contains(err.Error(), "without TLS") {
		t.Fatalf("plain password: %v", err)
	}
	// A server that never answers: the time limit ends it.
	old := smtpTimeout
	smtpTimeout = 200 * time.Millisecond
	defer func() { smtpTimeout = old }()
	port, _ = fakeSMTP(t, nil, true)
	start := time.Now()
	if err := sendSMTP(mailTo(port), []byte("x")); err == nil || time.Since(start) > time.Second {
		t.Fatalf("silent server: %v after %v", err, time.Since(start))
	}
	if smtpSecurity(EmailConfig{SMTPPort: 587}) != "starttls" || smtpSecurity(EmailConfig{SMTPPort: 465}) != "tls" || smtpSecurity(EmailConfig{SMTPPort: 25}) != "none" {
		t.Fatal("older channels' security")
	}
}
