package engine

import (
	"regexp"
	"strings"
)

// A plain sentence for each kind of failure; the window shows it first and
// the raw error after it (pre-v1 #79). Checked in order, first match wins.
var reasons = []struct {
	match *regexp.Regexp
	say   func(op string) string
}{
	{regexp.MustCompile(`read-only on nos`), fixed("You may only read this share on nOS, so the change stays on this computer.")},
	{regexp.MustCompile(`status 507|insufficient storage`), fixed("nOS has no space left on this share.")},
	{regexp.MustCompile(`status 413`), fixed("The file is larger than nOS accepts.")},
	{regexp.MustCompile(`status 401`), fixed("nOS did not accept this device. Pair it again if this lasts.")},
	{regexp.MustCompile(`status 403`), fixed("This device may not change that file on nOS.")},
	{regexp.MustCompile(`status 404`), fixed("The file is no longer on nOS.")},
	{regexp.MustCompile(`status 409|parent folder doesn't exist`), fixed("Its folder is not on nOS yet.")},
	{regexp.MustCompile(`status 412|changed on the server since`), fixed("The file changed on nOS while this computer was sending it.")},
	{regexp.MustCompile(`status 423`), fixed("The file is locked on nOS.")},
	{regexp.MustCompile(`status 5\d\d`), fixed("nOS ran into a problem with this file.")},
	{regexp.MustCompile(`tls key doesn't match`), fixed("nOS's key is not the one this device was paired with. Pair it again.")},
	{regexp.MustCompile(`unsafe path from the server`), fixed("nOS sent a name this computer cannot use safely.")},
	{regexp.MustCompile(`larger than nos syncs`), fixed("The file is larger than nOS syncs.")},
	{regexp.MustCompile(`no space left on device|not enough space on the disk`), fixed("This computer has no space left for the file.")},
	{regexp.MustCompile(`being used by another process|sharing violation`), fixed("Another program has the file open.")},
	{regexp.MustCompile(`permission denied|access is denied`), func(op string) string {
		if op == "upload" {
			return "This computer would not let NithronSync read the file."
		}
		return "This computer would not let NithronSync write the file."
	}},
	{regexp.MustCompile(`no such file or directory|cannot find the (file|path)`), func(op string) string {
		if op == "upload" {
			return "The file was moved or deleted before it was sent."
		}
		return "The file was moved or deleted while it synced."
	}},
	{regexp.MustCompile(`connection refused|no such host|network is unreachable|i/o timeout|connection reset|no data moved|tls: |x509: |eof$`),
		fixed("nOS could not be reached.")},
}

func fixed(s string) func(string) string { return func(string) string { return s } }

// PlainReason says in a sentence why an operation (upload, download,
// delete_remote, ...) failed, from its raw error.
func PlainReason(op, raw string) string {
	lower := strings.ToLower(raw)
	for _, r := range reasons {
		if r.match.MatchString(lower) {
			return r.say(op)
		}
	}
	return "NithronSync tried several times; the error below says why."
}
