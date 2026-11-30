package engine

// Decide is the one sync decision, shared with the phone app
// (clients/mobile/src/sync/decide.ts) through testdata/decisions.json.
// It compares what each side has now with what both had at the last sync.

// Action is what to do with one file.
type Action string

const (
	ActNone       Action = "none"        // in step, or only this side changed and its upload is queued
	ActRecord     Action = "record"      // both sides already have the same content: note it as synced
	ActDownload   Action = "download"    // the server changed, this side didn't
	ActUpload     Action = "upload"      // this side changed (or is new), the server didn't
	ActConflict   Action = "conflict"    // both changed: keep both (the server's wins the name)
	ActDeleteHere Action = "delete_here" // deleted on the server, unchanged here
	ActKeepUpload Action = "keep_upload" // deleted on the server but changed or new here: keep, upload again
	ActForget     Action = "forget"      // gone on both sides
)

// Sides are the content hashes of one file; "" means absent.
type Sides struct {
	// BaseLocal and BaseRemote: the hashes recorded at the last sync
	// ("" if never synced).
	BaseLocal, BaseRemote string
	// Local and Remote: the hashes now ("" if the file doesn't exist).
	Local, Remote string
}

// Decide applies the rules (see needsDownload and deleteIfSynced).
func Decide(s Sides) Action {
	switch {
	case s.Local == "" && s.Remote == "":
		return ActForget
	case s.Remote == "":
		// Deleted on the server (or never there).
		if s.BaseRemote == "" {
			return ActUpload // new here
		}
		if s.BaseLocal != "" && s.Local == s.BaseLocal {
			return ActDeleteHere
		}
		return ActKeepUpload
	case s.Local == "":
		// Not here: new on the server, or deleted here.
		if s.BaseLocal != "" && s.Remote == s.BaseRemote {
			return ActNone // deleted here; the delete is queued
		}
		return ActDownload
	case s.Local == s.Remote:
		if s.Local == s.BaseLocal && s.Remote == s.BaseRemote {
			return ActNone
		}
		return ActRecord
	case s.BaseRemote != "" && s.Remote == s.BaseRemote:
		// The server has what it had (often this side's own upload coming
		// back): what changed is here.
		return ActUpload
	case s.BaseLocal != "" && s.Local == s.BaseLocal:
		return ActDownload
	default:
		return ActConflict
	}
}
