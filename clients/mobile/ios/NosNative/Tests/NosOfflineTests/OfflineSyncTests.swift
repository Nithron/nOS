import Foundation
import XCTest
@testable import NosOffline

/// A share on a fake nOS: path -> content. The "hash" is the content (the
/// pass only compares hashes).
final class FakeNos: OfflineApi {
    var files: [String: String] = [:]
    var uploads: [String] = []
    var reports: [[String]] = []
    var down = false

    func hashes(_ shareId: String, _ paths: [String]) throws -> [String: String] {
        if down { throw URLError(.cannotConnectToHost) }
        return Dictionary(uniqueKeysWithValues: paths.compactMap { p in files[p].map { (p, "h:" + $0) } })
    }

    func list(_ shareId: String, _ folder: String) throws -> [RemoteEntry] {
        let prefix = folder.isEmpty ? "" : folder + "/"
        let children = files.keys.filter { $0.hasPrefix(prefix) }.map { String($0.dropFirst(prefix.count)) }
        let dirs = Set(children.filter { $0.contains("/") }.map { prefix + $0.split(separator: "/")[0] })
        let plain = children.filter { !$0.contains("/") }.map { prefix + $0 }
        return dirs.sorted().map { RemoteEntry(path: $0, isDir: true, size: 0) } +
            plain.sorted().map { RemoteEntry(path: $0, isDir: false, size: Int64(files[$0]!.count)) }
    }

    func download(_ shareId: String, _ path: String, to dest: URL, progress: (Int) -> Void) throws {
        guard let c = files[path] else { throw URLError(.fileDoesNotExist) }
        try Data(c.utf8).write(to: dest)
        progress(100)
    }

    func upload(_ shareId: String, _ path: String, from src: URL) throws {
        files[path] = try String(contentsOf: src, encoding: .utf8)
        uploads.append(path)
    }

    func reportConflict(_ shareId: String, _ path: String, copy: String) throws {
        reports.append([shareId, path, copy])
    }
}

final class OfflineSyncTests: XCTestCase {
    var dir: URL!
    var nos: FakeNos!
    var store: OfflineStore!
    var sync: OfflineSync!

    override func setUpWithError() throws {
        dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        nos = FakeNos()
        store = OfflineStore(file: dir.appendingPathComponent("pins.tsv"))
        sync = OfflineSync(api: nos, store: store, root: dir.appendingPathComponent("files"),
                           hash: { "h:" + (try String(contentsOf: $0, encoding: .utf8)) },
                           now: { Date(timeIntervalSince1970: 0) })
    }

    func local(_ p: String) -> URL { sync.localFile("s", p) }
    func text(_ p: String) -> String? { try? String(contentsOf: local(p), encoding: .utf8) }
    func pin(_ p: String) -> PinnedFile? { store.files().first { $0.path == p } }

    func testAPinnedFileIsDownloadedThenFollowsTheServer() throws {
        nos.files["doc.txt"] = "v1"
        store.pinFile("s", "doc.txt")
        XCTAssertEqual(try sync.run().downloaded, 1)
        XCTAssertEqual(text("doc.txt"), "v1")
        XCTAssertEqual(pin("doc.txt")?.state, .downloaded)
        XCTAssertEqual(try sync.run().downloaded, 0)
        nos.files["doc.txt"] = "v2"
        XCTAssertEqual(try sync.run().downloaded, 1)
        XCTAssertEqual(text("doc.txt"), "v2")
    }

    func testAChangeHereIsUploaded() throws {
        nos.files["doc.txt"] = "v1"
        store.pinFile("s", "doc.txt")
        _ = try sync.run()
        try Data("mine".utf8).write(to: local("doc.txt"))
        XCTAssertEqual(try sync.run().uploaded, 1)
        XCTAssertEqual(nos.files["doc.txt"], "mine")
    }

    func testBothChangedKeepsBoth() throws {
        nos.files["notes/a.md"] = "v1"
        store.pinFile("s", "notes/a.md")
        _ = try sync.run()
        try Data("phone".utf8).write(to: local("notes/a.md"))
        nos.files["notes/a.md"] = "nas"
        XCTAssertEqual(try sync.run().conflicts, 1)
        XCTAssertEqual(text("notes/a.md"), "nas")
        let copy = try XCTUnwrap(nos.uploads.first)
        XCTAssertTrue(copy.hasPrefix("notes/a (Conflict ") && copy.hasSuffix(").md"), copy)
        XCTAssertEqual(nos.files[copy], "phone")
        XCTAssertEqual(nos.reports, [["s", "notes/a.md", copy]]) // nOS lists it (pre-v1 #82)
        XCTAssertEqual(pin("notes/a.md")?.state, .conflict)
        _ = try sync.run() // nothing new: still marked
        XCTAssertEqual(pin("notes/a.md")?.state, .conflict)
        nos.files["notes/a.md"] = "nas, again"
        _ = try sync.run() // changed again: the mark goes
        XCTAssertEqual(pin("notes/a.md")?.state, .downloaded)
    }

    func testDeletedOnTheNAS() throws {
        nos.files["a.txt"] = "a"
        nos.files["b.txt"] = "b"
        store.pinFile("s", "a.txt")
        store.pinFile("s", "b.txt")
        _ = try sync.run()
        try Data("b, edited".utf8).write(to: local("b.txt"))
        nos.files.removeAll()
        let r = try sync.run()
        XCTAssertEqual(r.removed, ["a.txt"])
        XCTAssertNil(text("a.txt"))
        XCTAssertNil(pin("a.txt"))
        XCTAssertEqual(nos.files["b.txt"], "b, edited")
    }

    func testAPinnedFolderAndTheWholeShare() throws {
        nos.files["photos/1.jpg"] = "1"
        nos.files["photos/2024/2.jpg"] = "2"
        nos.files["other.txt"] = "x"
        store.pinFolder("s", "photos")
        XCTAssertEqual(try sync.run().downloaded, 2)
        nos.files["photos/3.jpg"] = "3"
        XCTAssertEqual(try sync.run().downloaded, 1)
        XCTAssertNil(text("other.txt"))
        XCTAssertEqual(store.unpin("s", "photos").count, 3)
        store.pinFolder("s", "")
        XCTAssertEqual(try sync.run().downloaded, 1) // other.txt; the photos are still here
        XCTAssertEqual(store.unpin("s", "").count, 4)
        XCTAssertTrue(store.files().isEmpty && store.folders().isEmpty)
    }

    func testNosOutOfReachKeepsTheCopies() throws {
        nos.files["doc.txt"] = "v1"
        store.pinFile("s", "doc.txt")
        _ = try sync.run()
        nos.down = true
        XCTAssertEqual(try sync.run().failed, 1)
        XCTAssertEqual(pin("doc.txt")?.state, .failed)
        XCTAssertEqual(text("doc.txt"), "v1")
    }

    func testTheStoreKeepsOddNames() {
        store.pinFile("s", "a\tb/c%20d é+.txt")
        XCTAssertEqual(OfflineStore(file: dir.appendingPathComponent("pins.tsv")).files().first?.path, "a\tb/c%20d é+.txt")
    }

    func testConflictName() {
        XCTAssertEqual(conflictName("a/b.c.txt", at: Date(timeIntervalSince1970: 0)).replacingOccurrences(of: #"\d"#, with: "9", options: .regularExpression),
                       "a/b.c (Conflict 9999-99-99 99-99-99).txt")
        XCTAssertTrue(conflictName(".hidden", at: Date()).hasPrefix(".hidden (Conflict "))
    }
}
