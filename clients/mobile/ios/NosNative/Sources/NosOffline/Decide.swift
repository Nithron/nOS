// The one sync decision, ported from sync-core (engine/decide.go) and tested
// with the same vectors (clients/sync-core/engine/testdata/decisions.json),
// as the Android app's Decide.kt is.

public enum SyncAction: String {
    case none                      // in step, or only this side changed and its upload is queued
    case record                    // both sides already have the same content
    case download                  // the server changed, this side didn't
    case upload                    // this side changed (or is new), the server didn't
    case conflict                  // both changed: keep both (the server's wins the name)
    case deleteHere = "delete_here" // deleted on the server, unchanged here
    case keepUpload = "keep_upload" // deleted on the server but changed or new here
    case forget                    // gone on both sides
}

/// Content hashes of one file; "" means absent. base*: at the last sync.
public struct Sides: Equatable {
    public var baseLocal: String
    public var baseRemote: String
    public var local: String
    public var remote: String

    public init(baseLocal: String, baseRemote: String, local: String, remote: String) {
        self.baseLocal = baseLocal
        self.baseRemote = baseRemote
        self.local = local
        self.remote = remote
    }
}

public func decide(_ s: Sides) -> SyncAction {
    if s.local.isEmpty && s.remote.isEmpty { return .forget }
    if s.remote.isEmpty {
        if s.baseRemote.isEmpty { return .upload }
        return !s.baseLocal.isEmpty && s.local == s.baseLocal ? .deleteHere : .keepUpload
    }
    if s.local.isEmpty {
        return !s.baseLocal.isEmpty && s.remote == s.baseRemote ? .none : .download
    }
    if s.local == s.remote {
        return s.local == s.baseLocal && s.remote == s.baseRemote ? .none : .record
    }
    if !s.baseRemote.isEmpty && s.remote == s.baseRemote { return .upload }
    if !s.baseLocal.isEmpty && s.local == s.baseLocal { return .download }
    return .conflict
}
