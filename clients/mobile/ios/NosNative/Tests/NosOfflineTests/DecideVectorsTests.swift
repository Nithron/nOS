import Foundation
import XCTest
@testable import NosOffline

/// The vectors sync-core's engine and the Android app are tested with.
final class DecideVectorsTests: XCTestCase {
    struct Vector: Decodable {
        let name: String
        let base_local: String
        let base_remote: String
        let local: String
        let remote: String
        let want: String
    }

    struct File: Decodable { let cases: [Vector] }

    func testEverySharedVectorGivesSyncCoresDecision() throws {
        // Tests/NosOfflineTests -> clients/sync-core/engine/testdata
        let here = URL(fileURLWithPath: #filePath)
        let vectors = here.deletingLastPathComponent()
            .appendingPathComponent("../../../../../sync-core/engine/testdata/decisions.json").standardized
        let file = try JSONDecoder().decode(File.self, from: Data(contentsOf: vectors))
        XCTAssertGreaterThanOrEqual(file.cases.count, 10)
        for c in file.cases {
            let got = decide(Sides(baseLocal: c.base_local, baseRemote: c.base_remote, local: c.local, remote: c.remote))
            XCTAssertEqual(got.rawValue, c.want, c.name)
        }
    }
}
