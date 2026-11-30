// Package exclude decides which paths a sync leaves alone (pre-v1 #81: the
// client ignored its configured patterns and kept a list, and a way of
// matching, different from the server's). nosd's pkg/sync/exclude.go is the
// same rule; both are tested with testdata/vectors.json.
package exclude

import (
	"path"
	"strings"
)

// Defaults is nOS's list, the one the server sends with each share. A
// server from before sends none: the client uses these.
var Defaults = []string{
	"*.tmp", "*.temp", "~*", ".DS_Store", "Thumbs.db", "desktop.ini",
	".git", ".svn", "*.swp", "*.bak", ".sync", ".nos", ".nos-delta-*", ".env",
}

// clientOnly is the client's own working files (a download being written),
// never synced whatever the lists say.
var clientOnly = []string{"*.nstmp"}

// ForShare is what a share's files are matched with: the share's list from
// the server (Defaults when it sends none), the user's own patterns, and
// the client's working files.
func ForShare(shareList, own []string) []string {
	if len(shareList) == 0 {
		shareList = Defaults
	}
	out := make([]string, 0, len(shareList)+len(own)+len(clientOnly))
	out = append(out, shareList...)
	out = append(out, own...)
	return append(out, clientOnly...)
}

// Match reports whether relPath ("/"-separated, from the share's root) is
// left alone:
//   - a pattern without "/" matches the name of any part of the path, so
//     ".git" leaves out the folder and everything in it;
//   - a pattern with "/" matches the path from the share's root, and
//     everything under what it matches ("/src/build", "build/*");
//   - a trailing "/" or "/**", or a leading "**/", changes nothing;
//   - empty patterns and "#" comments are skipped.
//
// Patterns are globs (path.Match: *, ?, [...]); a malformed one matches
// nothing.
func Match(relPath string, patterns []string) bool {
	relPath = strings.Trim(relPath, "/")
	if relPath == "" || relPath == "." {
		return false
	}
	parts := strings.Split(relPath, "/")
	for _, p := range patterns {
		p = normalize(p)
		if p == "" {
			continue
		}
		if !strings.Contains(p, "/") {
			for _, part := range parts {
				if ok, _ := path.Match(p, part); ok {
					return true
				}
			}
			continue
		}
		for i := range parts {
			if ok, _ := path.Match(p, strings.Join(parts[:i+1], "/")); ok {
				return true
			}
		}
	}
	return false
}

// normalize trims what changes nothing; "" for a pattern to skip.
func normalize(p string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "#") {
		return ""
	}
	p = strings.TrimSuffix(p, "/**")
	p = strings.TrimSuffix(p, "/")
	p = strings.TrimPrefix(p, "**/")
	return strings.TrimPrefix(p, "/")
}
