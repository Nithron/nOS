package alerts

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"mime/multipart"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

// Sending mail (pre-v1 F-11): with time limits, TLS on connect or a
// STARTTLS that must happen, and never a password in the clear except to
// this machine.

var (
	smtpDialTimeout = 15 * time.Second
	smtpTimeout     = 60 * time.Second
)

// smtpSecurity is the channel's choice: "tls", "starttls" or "none". An
// older channel without one gets it from its flags and port.
func smtpSecurity(c EmailConfig) string {
	switch c.Security {
	case "tls", "starttls", "none":
		return c.Security
	}
	switch {
	case c.UseTLS || c.SMTPPort == 465:
		return "tls"
	case c.UseSTARTTLS || c.SMTPPort == 587:
		return "starttls"
	}
	return "none"
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// loginAuth is AUTH LOGIN, for servers that offer no PLAIN.
type loginAuth struct{ user, pass string }

func (a loginAuth) Start(_ *smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (a loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(string(fromServer))) {
	case "username:":
		return []byte(a.user), nil
	case "password:":
		return []byte(a.pass), nil
	}
	return nil, fmt.Errorf("unexpected AUTH LOGIN prompt %q", fromServer)
}

func sendSMTP(c EmailConfig, msg []byte) error {
	if c.SMTPHost == "" || c.SMTPPort <= 0 || c.SMTPPort > 65535 {
		return errors.New("the mail server's host and port are needed")
	}
	if c.From == "" || len(c.To) == 0 {
		return errors.New("a sender and at least one recipient are needed")
	}
	sec := smtpSecurity(c)
	if sec == "none" && c.SMTPUser != "" && !isLoopback(c.SMTPHost) {
		return errors.New("nOS does not send the mail password without TLS; choose TLS or STARTTLS")
	}
	addr := net.JoinHostPort(c.SMTPHost, strconv.Itoa(c.SMTPPort))
	conn, err := (&net.Dialer{Timeout: smtpDialTimeout}).Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(smtpTimeout))
	tlsConf := &tls.Config{ServerName: c.SMTPHost, MinVersion: tls.VersionTLS12}
	if sec == "tls" {
		tc := tls.Client(conn, tlsConf)
		if err := tc.Handshake(); err != nil {
			return fmt.Errorf("TLS: %w", err)
		}
		conn = tc
	}
	client, err := smtp.NewClient(conn, c.SMTPHost)
	if err != nil {
		return err
	}
	defer client.Close()
	if sec == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("the mail server offers no STARTTLS")
		}
		if err := client.StartTLS(tlsConf); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if c.SMTPUser != "" {
		_, mechs := client.Extension("AUTH")
		var auth smtp.Auth
		switch {
		case strings.Contains(" "+mechs+" ", " PLAIN "):
			auth = smtp.PlainAuth("", c.SMTPUser, c.SMTPPassword, c.SMTPHost)
		case strings.Contains(" "+mechs+" ", " LOGIN "):
			auth = loginAuth{c.SMTPUser, c.SMTPPassword}
		default:
			return fmt.Errorf("the mail server offers no PLAIN or LOGIN sign-in (%q)", mechs)
		}
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("sign-in: %w", err)
		}
	}
	if err := client.Mail(c.From); err != nil {
		return err
	}
	for _, to := range c.To {
		if err := client.Rcpt(to); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// emailMessage builds an alert mail: its headers, one line each, then a
// plain-text part and an HTML part.
func emailMessage(from string, to []string, subject, text, html string, at time.Time) []byte {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for _, part := range []struct{ kind, content string }{{"text/plain", text}, {"text/html", html}} {
		w, _ := mw.CreatePart(textproto.MIMEHeader{"Content-Type": {part.kind + `; charset="UTF-8"`}})
		_, _ = w.Write([]byte(part.content))
	}
	_ = mw.Close()

	var m bytes.Buffer
	m.WriteString("From: " + headerValue.Replace(from) + "\r\n")
	m.WriteString("To: " + headerValue.Replace(strings.Join(to, ", ")) + "\r\n")
	m.WriteString("Subject: " + headerValue.Replace(subject) + "\r\n")
	m.WriteString("Date: " + at.Format(time.RFC1123Z) + "\r\n")
	m.WriteString("MIME-Version: 1.0\r\n")
	m.WriteString(`Content-Type: multipart/alternative; boundary="` + mw.Boundary() + "\"\r\n")
	m.WriteString("\r\n")
	m.Write(body.Bytes())
	return m.Bytes()
}

// emailText is the plain-text part.
func emailText(msg NotificationMessage) string {
	var b strings.Builder
	b.WriteString(msg.Title + "\r\n\r\n")
	if msg.Body != "" {
		b.WriteString(msg.Body + "\r\n\r\n")
	}
	fmt.Fprintf(&b, "Host: %s\r\nTime: %s\r\n", msg.Hostname, msg.Timestamp.Format(time.RFC1123Z))
	return b.String()
}
