import Foundation

public enum PinState: String {
    case waiting, downloading, downloaded, uploading, conflict, failed
}

/// One file kept on this phone.
public struct PinnedFile: Equatable {
    public var shareId: String
    /// Relative to the share, '/'-separated.
    public var path: String
    /// The pinned folder it came from ("" when pinned on its own).
    public var folder: String = ""
    /// SHA-256 both sides had at the last sync ("" if not synced yet).
    public var syncedHash: String = ""
    public var size: Int64 = 0
    public var state: PinState = .waiting
    public var progress: Int = 0
    public var message: String = ""

    public init(shareId: String, path: String, folder: String = "") {
        self.shareId = shareId
        self.path = path
        self.folder = folder
    }
}

/// A pinned folder: every file under it is kept.
public struct PinnedFolder: Equatable {
    public var shareId: String
    public var path: String
}

/// The pins and their state (one line per entry, tab-separated,
/// percent-encoded fields; the same format as the Android app's).
public final class OfflineStore {
    private let file: URL
    private let lock = NSLock()

    public init(file: URL) { self.file = file }

    public func files() -> [PinnedFile] { locked { read().0 } }
    public func folders() -> [PinnedFolder] { locked { read().1 } }

    public func pinFile(_ shareId: String, _ path: String, folder: String = "") {
        update { files, folders in
            if !files.contains(where: { $0.shareId == shareId && $0.path == path }) {
                files.append(PinnedFile(shareId: shareId, path: path, folder: folder))
            }
        }
    }

    public func pinFolder(_ shareId: String, _ path: String) {
        update { _, folders in
            if !folders.contains(where: { $0.shareId == shareId && $0.path == path }) {
                folders.append(PinnedFolder(shareId: shareId, path: path))
            }
        }
    }

    /// Unpins a file, or a folder and every pinned file under it; returns what was unpinned.
    @discardableResult
    public func unpin(_ shareId: String, _ path: String) -> [PinnedFile] {
        var gone: [PinnedFile] = []
        update { files, folders in
            gone = files.filter { $0.shareId == shareId && Self.within($0.path, path) }
            files.removeAll { $0.shareId == shareId && Self.within($0.path, path) }
            folders.removeAll { $0.shareId == shareId && Self.within($0.path, path) }
        }
        return gone
    }

    public func set(_ f: PinnedFile) {
        update { files, _ in
            if let i = files.firstIndex(where: { $0.shareId == f.shareId && $0.path == f.path }) { files[i] = f }
        }
    }

    public func remove(_ shareId: String, _ path: String) {
        update { files, _ in files.removeAll { $0.shareId == shareId && $0.path == path } }
    }

    public func clear() { locked { try? FileManager.default.removeItem(at: file) } }

    /// child is parent or under it ("" is the whole share).
    static func within(_ child: String, _ parent: String) -> Bool {
        parent.isEmpty || child == parent || child.hasPrefix(parent + "/")
    }

    private func locked<T>(_ fn: () -> T) -> T {
        lock.lock()
        defer { lock.unlock() }
        return fn()
    }

    private func update(_ fn: (inout [PinnedFile], inout [PinnedFolder]) -> Void) {
        locked {
            var (files, folders) = read()
            fn(&files, &folders)
            write(files, folders)
        }
    }

    private static let plain: CharacterSet = {
        var c = CharacterSet.alphanumerics
        c.insert(charactersIn: "-._~")
        return c
    }()

    private func enc(_ s: String) -> String { s.addingPercentEncoding(withAllowedCharacters: Self.plain) ?? "" }
    private func dec(_ s: String) -> String { s.replacingOccurrences(of: "+", with: " ").removingPercentEncoding ?? s }

    private func read() -> ([PinnedFile], [PinnedFolder]) {
        guard let text = try? String(contentsOf: file, encoding: .utf8) else { return ([], []) }
        var files: [PinnedFile] = []
        var folders: [PinnedFolder] = []
        for line in text.split(separator: "\n") {
            let f = line.split(separator: "\t", omittingEmptySubsequences: false).map { dec(String($0)) }
            switch f.first {
            case "f" where f.count >= 9:
                var p = PinnedFile(shareId: f[1], path: f[2], folder: f[3])
                p.syncedHash = f[4]
                p.size = Int64(f[5]) ?? 0
                p.state = PinState(rawValue: f[6].lowercased()) ?? .waiting
                p.progress = Int(f[7]) ?? 0
                p.message = f[8]
                files.append(p)
            case "d" where f.count >= 3:
                folders.append(PinnedFolder(shareId: f[1], path: f[2]))
            default:
                break
            }
        }
        return (files, folders)
    }

    private func write(_ files: [PinnedFile], _ folders: [PinnedFolder]) {
        let lines = folders.map { ["d", $0.shareId, $0.path] } +
            files.map { ["f", $0.shareId, $0.path, $0.folder, $0.syncedHash, String($0.size), $0.state.rawValue.uppercased(), String($0.progress), $0.message] }
        let text = lines.map { $0.map(enc).joined(separator: "\t") }.joined(separator: "\n")
        try? FileManager.default.createDirectory(at: file.deletingLastPathComponent(), withIntermediateDirectories: true)
        try? Data(text.utf8).write(to: file, options: .atomic)
    }
}
