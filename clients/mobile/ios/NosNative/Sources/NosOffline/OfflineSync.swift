import Foundation

/// One entry of a remote folder.
public struct RemoteEntry: Equatable {
    public let path: String
    public let isDir: Bool
    public let size: Int64
    public init(path: String, isDir: Bool, size: Int64) {
        self.path = path
        self.isDir = isDir
        self.size = size
    }
}

/// What a sync pass needs from nOS (NosApi in the app; a fake in tests).
public protocol OfflineApi {
    /// SHA-256 of each path that exists on the share (missing paths are left out).
    func hashes(_ shareId: String, _ paths: [String]) throws -> [String: String]
    /// The entries directly in a folder.
    func list(_ shareId: String, _ folder: String) throws -> [RemoteEntry]
    /// Downloads a file into dest, reporting progress (0-100).
    func download(_ shareId: String, _ path: String, to dest: URL, progress: (Int) -> Void) throws
    func upload(_ shareId: String, _ path: String, from src: URL) throws
    /// Tells nOS about a conflict this phone kept both versions of (the
    /// phone's is at copy), so the user's devices and the web interface list
    /// it and a choice there acts on the two files (pre-v1 #82).
    func reportConflict(_ shareId: String, _ path: String, copy: String) throws
}

public struct PassResult: Equatable {
    public var downloaded = 0, uploaded = 0, conflicts = 0, failed = 0
    public var removed: [String] = []
}

/// "name (Conflict 2026-11-30 14-05-00).ext", as sync-core names it.
public func conflictName(_ path: String, at: Date) -> String {
    let slash = path.lastIndex(of: "/")
    let dir = slash.map { String(path[...$0]) } ?? ""
    let name = slash.map { String(path[path.index(after: $0)...]) } ?? path
    let dot = name.lastIndex(of: ".").flatMap { $0 > name.startIndex ? $0 : nil } ?? name.endIndex
    let f = DateFormatter()
    f.locale = Locale(identifier: "en_US_POSIX")
    f.dateFormat = "yyyy-MM-dd HH-mm-ss"
    return "\(dir)\(name[..<dot]) (Conflict \(f.string(from: at)))\(name[dot...])"
}

/// One pass over the pinned files, with the shared decision; the same rules
/// as the Android app's OfflineSync.kt. Local copies are root/<share>/<path>.
public final class OfflineSync {
    private let api: OfflineApi
    private let store: OfflineStore
    private let root: URL
    private let hash: (URL) throws -> String
    private let now: () -> Date
    private let fm = FileManager.default

    public init(api: OfflineApi, store: OfflineStore, root: URL, hash: @escaping (URL) throws -> String, now: @escaping () -> Date = Date.init) {
        self.api = api
        self.store = store
        self.root = root
        self.hash = hash
        self.now = now
    }

    public func localFile(_ shareId: String, _ path: String) -> URL {
        root.appendingPathComponent(shareId).appendingPathComponent(path)
    }

    public func run() throws -> PassResult {
        try expandFolders()
        var r = PassResult()
        for (shareId, pins) in Dictionary(grouping: store.files(), by: { $0.shareId }) {
            let remote: [String: String]
            do {
                remote = try api.hashes(shareId, pins.map(\.path))
            } catch {
                for var p in pins {
                    p.state = .failed
                    p.message = "\(error)"
                    store.set(p)
                }
                r.failed += pins.count
                continue
            }
            for pin in pins {
                do {
                    switch try sync(pin, remote[pin.path] ?? "") {
                    case .download: r.downloaded += 1
                    case .upload, .keepUpload: r.uploaded += 1
                    case .conflict: r.conflicts += 1
                    case .deleteHere, .forget: r.removed.append(pin.path)
                    default: break
                    }
                } catch {
                    var p = pin
                    p.state = .failed
                    p.progress = 0
                    p.message = "\(error)"
                    store.set(p)
                    r.failed += 1
                }
            }
        }
        return r
    }

    private func expandFolders() throws {
        for folder in store.folders() {
            var todo = [folder.path]
            while !todo.isEmpty {
                for e in try api.list(folder.shareId, todo.removeFirst()) {
                    if e.isDir { todo.append(e.path) } else { store.pinFile(folder.shareId, e.path, folder: folder.path) }
                }
            }
        }
    }

    private func exists(_ u: URL) -> Bool {
        var dir: ObjCBool = false
        return fm.fileExists(atPath: u.path, isDirectory: &dir) && !dir.boolValue
    }

    private func size(_ u: URL) -> Int64 { ((try? fm.attributesOfItem(atPath: u.path))?[.size] as? NSNumber)?.int64Value ?? 0 }

    private func sync(_ pin: PinnedFile, _ remoteHash: String) throws -> SyncAction {
        let local = localFile(pin.shareId, pin.path)
        let here = exists(local)
        let localHash = here ? try hash(local) : ""
        // A pinned copy is only deleted here by unpinning: a missing one is
        // downloaded again, not a local delete.
        let action = decide(Sides(baseLocal: here ? pin.syncedHash : "", baseRemote: pin.syncedHash, local: localHash, remote: remoteHash))
        switch action {
        case .none:
            // A conflict stays marked until the file changes again (the
            // next pass used to clear it before anyone saw it).
            guard pin.state != .conflict else { break }
            var p = pin
            p.state = .downloaded
            p.progress = 0
            p.message = ""
            p.size = size(local)
            store.set(p)
        case .record:
            synced(pin, local, localHash)
        case .download:
            try download(pin, local)
        case .upload, .keepUpload:
            var p = pin
            p.state = .uploading
            store.set(p)
            try api.upload(pin.shareId, pin.path, from: local)
            synced(pin, local, localHash)
        case .conflict:
            let copy = conflictName(pin.path, at: now())
            try api.upload(pin.shareId, copy, from: local)
            try download(pin, local)
            // Both versions are on nOS either way; a report that fails
            // leaves the conflict marked on this phone only.
            try? api.reportConflict(pin.shareId, pin.path, copy: copy)
            if var p = store.files().first(where: { $0.shareId == pin.shareId && $0.path == pin.path }) {
                p.state = .conflict
                p.message = "Changed here and on the NAS. This phone's copy is on the NAS as \((copy as NSString).lastPathComponent)."
                store.set(p)
            }
        case .deleteHere, .forget:
            try? fm.removeItem(at: local)
            store.remove(pin.shareId, pin.path)
        }
        return action
    }

    private func download(_ pin: PinnedFile, _ local: URL) throws {
        var p = pin
        p.state = .downloading
        p.progress = 0
        p.message = ""
        store.set(p)
        try fm.createDirectory(at: local.deletingLastPathComponent(), withIntermediateDirectories: true)
        let part = local.appendingPathExtension("part")
        var last = -1
        try api.download(pin.shareId, pin.path, to: part) { pct in
            if pct >= last + 5 {
                last = pct
                var q = pin
                q.state = .downloading
                q.progress = pct
                store.set(q)
            }
        }
        if exists(local) { try fm.removeItem(at: local) }
        try fm.moveItem(at: part, to: local)
        synced(pin, local, try hash(local))
    }

    private func synced(_ pin: PinnedFile, _ local: URL, _ h: String) {
        var p = pin
        p.syncedHash = h
        p.size = size(local)
        p.state = .downloaded
        p.progress = 0
        p.message = ""
        store.set(p)
    }
}
