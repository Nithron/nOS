// Command live-sink stands in for a mail server and a webhook receiver in the
// live test's alerts pass (scripts/live-ui/alerts-e2e.sh). It takes SMTP on
// one address and HTTP requests on another, and writes each message to its own
// file in a folder: mail-N.eml, and hook-N.json with hook-N.sig, which says
// whether the request's X-Signature is the HMAC-SHA256 of its body under the
// given secret ("ok", "bad" or "none").
//
// It speaks just enough SMTP for Go's net/smtp: no TLS, no AUTH.
package main

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// maxMessage bounds one mail or one request body.
const maxMessage = 1 << 20

type sink struct {
	dir    string
	secret string
	mu     sync.Mutex
	mails  int
	hooks  int
}

func main() {
	smtpAddr := flag.String("smtp", "127.0.0.1:2525", "address for SMTP")
	httpAddr := flag.String("http", "127.0.0.1:8099", "address for webhooks")
	dir := flag.String("dir", "/run/live-sink", "folder for what arrives")
	secret := flag.String("hook-secret", "", "the webhooks' HMAC secret")
	flag.Parse()

	if err := os.MkdirAll(*dir, 0o755); err != nil {
		log.Fatal(err)
	}
	s := &sink{dir: *dir, secret: *secret}
	ln, err := net.Listen("tcp", *smtpAddr)
	if err != nil {
		log.Fatal(err)
	}
	go s.serveSMTP(ln)
	log.Fatal(http.ListenAndServe(*httpAddr, http.HandlerFunc(s.hook)))
}

// write saves one message as <kind>-<n><ext> and returns its path.
func (s *sink) write(kind, ext string, body []byte) string {
	s.mu.Lock()
	n := &s.mails
	if kind == "hook" {
		n = &s.hooks
	}
	*n++
	name := filepath.Join(s.dir, fmt.Sprintf("%s-%d%s", kind, *n, ext))
	s.mu.Unlock()
	if err := os.WriteFile(name, body, 0o644); err != nil {
		log.Printf("live-sink: %v", err)
	}
	return name
}

func (s *sink) hook(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet { // the pass's "is it up yet"
		_, _ = io.WriteString(w, "live-sink\n")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxMessage))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	name := s.write("hook", ".json", body)
	verdict := "none"
	if got := r.Header.Get("X-Signature"); got != "" {
		mac := hmac.New(sha256.New, []byte(s.secret))
		mac.Write(body)
		verdict = "bad"
		if hmac.Equal([]byte(got), []byte(hex.EncodeToString(mac.Sum(nil)))) {
			verdict = "ok"
		}
	}
	if err := os.WriteFile(strings.TrimSuffix(name, ".json")+".sig", []byte(verdict+"\n"), 0o644); err != nil {
		log.Printf("live-sink: %v", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *sink) serveSMTP(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("live-sink: %v", err)
			return
		}
		go s.session(conn)
	}
}

// session answers one SMTP conversation and saves each message's DATA.
func (s *sink) session(conn net.Conn) {
	defer conn.Close()
	in := bufio.NewReader(conn)
	reply := func(line string) bool {
		_, err := io.WriteString(conn, line+"\r\n")
		return err == nil
	}
	if !reply("220 live-sink") {
		return
	}
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return
		}
		verb := strings.ToUpper(strings.Fields(line + " x")[0])
		var ok bool
		switch verb {
		case "EHLO", "HELO":
			ok = reply("250 live-sink")
		case "MAIL", "RCPT", "RSET", "NOOP":
			ok = reply("250 OK")
		case "DATA":
			if !reply("354 End with <CRLF>.<CRLF>") {
				return
			}
			msg, err := readData(in)
			if err != nil {
				return
			}
			s.write("mail", ".eml", msg)
			ok = reply("250 OK")
		case "QUIT":
			reply("221 Bye")
			return
		default:
			ok = reply("502 Not implemented")
		}
		if !ok {
			return
		}
	}
}

// readData reads a message up to the line holding a single dot, undoing the
// dot-stuffing of lines that begin with one.
func readData(in *bufio.Reader) ([]byte, error) {
	var msg strings.Builder
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return nil, err
		}
		if strings.TrimRight(line, "\r\n") == "." {
			return []byte(msg.String()), nil
		}
		if msg.Len() < maxMessage {
			msg.WriteString(strings.TrimPrefix(line, "."))
		}
	}
}
