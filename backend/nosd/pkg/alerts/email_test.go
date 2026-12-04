package alerts

import (
	"strings"
	"testing"
	"time"
)

// A line break in a rule name (the subject) or an address can't add a
// header: each header stays one line (pre-v1 #125).
func TestEmailHeadersStayOneLine(t *testing.T) {
	msg := string(emailMessage("nos@example.test\r\nX-From: no",
		[]string{"admin@example.test\nBcc: x@evil.test"},
		"Disk full\r\nBcc: x@evil.test", "body", "<p>body</p>", time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC)))
	head, body, ok := strings.Cut(msg, "\r\n\r\n")
	if !ok || !strings.Contains(body, "<p>body</p>") || !strings.Contains(body, "text/plain") {
		t.Fatalf("no header and body: %q", msg)
	}
	var names []string
	for _, line := range strings.Split(head, "\r\n") {
		name, _, _ := strings.Cut(line, ":")
		names = append(names, name)
	}
	if got := strings.Join(names, ","); got != "From,To,Subject,Date,MIME-Version,Content-Type" {
		t.Fatalf("headers %s in\n%s", got, head)
	}
	if !strings.Contains(head, "Subject: Disk full Bcc: x@evil.test\r\n") {
		t.Fatalf("the subject: %q", head)
	}
}
