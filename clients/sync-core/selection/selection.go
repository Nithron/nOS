// Package selection decides which paths of a share sync (pre-v1 F-13): all
// of it, or the chosen folders. Files at the share's root always sync; the
// folders above a chosen one are walked and created, and nothing else in
// them syncs. Paths are share-relative with "/" between their parts.
package selection

import (
	"path"
	"sort"
	"strings"
)

// Normalize cleans a list of chosen folders: no leading or trailing "/",
// no "." or "..", no duplicates, and none inside another chosen one.
func Normalize(folders []string) []string {
	var clean []string
	for _, f := range folders {
		f = strings.Trim(path.Clean("/"+strings.ReplaceAll(f, "\\", "/")), "/")
		if f == "" || f == "." || strings.HasPrefix(f, "..") {
			continue
		}
		clean = append(clean, f)
	}
	sort.Strings(clean)
	var out []string
	for _, f := range clean {
		if len(out) > 0 && (f == out[len(out)-1] || strings.HasPrefix(f, out[len(out)-1]+"/")) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// InScope says whether rel syncs when only folders are chosen (none: the
// whole share). isDir: rel is a folder.
func InScope(folders []string, rel string, isDir bool) bool {
	if len(folders) == 0 {
		return true
	}
	// "." is the share itself, as filepath.Rel names it (the watcher's
	// root was skipped, so nothing here was watched).
	rel = strings.Trim(path.Clean("/"+strings.ReplaceAll(rel, "\\", "/")), "/")
	if rel == "" {
		return true
	}
	for _, f := range folders {
		if rel == f || strings.HasPrefix(rel, f+"/") {
			return true // the chosen folder, or inside it
		}
		if isDir && strings.HasPrefix(f, rel+"/") {
			return true // above a chosen folder: walked and created
		}
	}
	return !isDir && !strings.Contains(rel, "/") // a file at the root
}

// Added are the folders newly in scope going from old to next: what must
// be brought down. From "only some" to all of it, the whole share ("").
func Added(old, next []string) []string {
	if len(next) == 0 {
		if len(old) == 0 {
			return nil
		}
		return []string{""}
	}
	if len(old) == 0 {
		return nil // from all of it to some: nothing new
	}
	var out []string
	for _, f := range next {
		if InScope(old, f, true) && !isAbove(old, f) {
			continue // already synced
		}
		out = append(out, f)
	}
	return out
}

// isAbove: f is only above chosen folders in sel, not in or under one.
func isAbove(sel []string, f string) bool {
	for _, s := range sel {
		if f == s || strings.HasPrefix(f, s+"/") {
			return false
		}
	}
	return true
}
