package sync

import (
	"path"
	"strings"
)

// matchExclude is the clients' rule (clients/sync-core/exclude), so both
// sides leave the same paths alone; both are tested with the clients'
// testdata/vectors.json (pre-v1 #81). relPath is "/"-separated, from the
// share's root:
//   - a pattern without "/" matches the name of any part of the path, so
//     ".git" leaves out the folder and everything in it;
//   - a pattern with "/" matches the path from the share's root, and
//     everything under what it matches;
//   - a trailing "/" or "/**", or a leading "**/", changes nothing;
//   - empty patterns and "#" comments are skipped.
func matchExclude(relPath string, patterns []string) bool {
	relPath = strings.Trim(relPath, "/")
	if relPath == "" || relPath == "." {
		return false
	}
	parts := strings.Split(relPath, "/")
	for _, p := range patterns {
		p = normalizeExclude(p)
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

// normalizeExclude trims what changes nothing; "" for a pattern to skip.
func normalizeExclude(p string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "#") {
		return ""
	}
	p = strings.TrimSuffix(p, "/**")
	p = strings.TrimSuffix(p, "/")
	p = strings.TrimPrefix(p, "**/")
	return strings.TrimPrefix(p, "/")
}
