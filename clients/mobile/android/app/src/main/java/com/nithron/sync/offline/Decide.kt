package com.nithron.sync.offline

/**
 * The one sync decision, ported from sync-core (engine/decide.go) and tested
 * with the same vectors (clients/sync-core/engine/testdata/decisions.json).
 * It compares what each side has now with what both had at the last sync.
 */
enum class SyncAction(val wire: String) {
    /** In step, or only this side changed and its upload is queued. */
    NONE("none"),
    /** Both sides already have the same content: note it as synced. */
    RECORD("record"),
    /** The server changed, this side didn't. */
    DOWNLOAD("download"),
    /** This side changed (or is new), the server didn't. */
    UPLOAD("upload"),
    /** Both changed: keep both (the server's wins the name). */
    CONFLICT("conflict"),
    /** Deleted on the server, unchanged here. */
    DELETE_HERE("delete_here"),
    /** Deleted on the server but changed or new here: keep, upload again. */
    KEEP_UPLOAD("keep_upload"),
    /** Gone on both sides. */
    FORGET("forget"),
}

/** Content hashes of one file; "" means absent. base*: at the last sync. */
data class Sides(
    val baseLocal: String,
    val baseRemote: String,
    val local: String,
    val remote: String,
)

fun decide(s: Sides): SyncAction = when {
    s.local.isEmpty() && s.remote.isEmpty() -> SyncAction.FORGET
    s.remote.isEmpty() -> when {
        s.baseRemote.isEmpty() -> SyncAction.UPLOAD
        s.baseLocal.isNotEmpty() && s.local == s.baseLocal -> SyncAction.DELETE_HERE
        else -> SyncAction.KEEP_UPLOAD
    }
    s.local.isEmpty() ->
        if (s.baseLocal.isNotEmpty() && s.remote == s.baseRemote) SyncAction.NONE else SyncAction.DOWNLOAD
    s.local == s.remote ->
        if (s.local == s.baseLocal && s.remote == s.baseRemote) SyncAction.NONE else SyncAction.RECORD
    s.baseRemote.isNotEmpty() && s.remote == s.baseRemote -> SyncAction.UPLOAD
    s.baseLocal.isNotEmpty() && s.local == s.baseLocal -> SyncAction.DOWNLOAD
    else -> SyncAction.CONFLICT
}
