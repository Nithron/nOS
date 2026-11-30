package alerts

import (
	"strings"
	"testing"
)

// A line break in a rule name (the subject) or an address can't add a
// header: each header stays one line (pre-v1 #125).
func TestEmailHeadersStayOneLine(t *testing.T) {
	msg := string(emailMessage("nos@example.test\r\nX-From: no",
		[]string{"admin@example.test\nBcc: x@evil.test"},
		"Disk full\r\nBcc: x@evil.test", "<p>body</p>"))
	head, body, ok := strings.Cut(msg, "\r\n\r\n")
	if !ok || body != "<p>body</p>" {
		t.Fatalf("no header and body: %q", msg)
	}
	var names []string
	for _, line := range strings.Split(head, "\r\n") {
		name, _, _ := strings.Cut(line, ":")
		names = append(names, name)
	}
	if got := strings.Join(names, ","); got != "From,To,Subject,MIME-Version,Content-Type" {
		t.Fatalf("headers %s in\n%s", got, head)
	}
	if !strings.Contains(head, "Subject: Disk full Bcc: x@evil.test\r\n") {
		t.Fatalf("the subject: %q", head)
	}
}
