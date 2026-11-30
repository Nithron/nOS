import XCTest
@testable import NosOffline

final class PropfindTests: XCTestCase {
    func testAnswerGivesTheFoldersEntriesNotTheFolder() {
        let xml = """
        <?xml version="1.0" encoding="UTF-8"?><D:multistatus xmlns:D="DAV:">
        <D:response><D:href>/dav/s1/photos/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop></D:propstat></D:response>
        <D:response><D:href>/dav/s1/photos/2026/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop></D:propstat></D:response>
        <D:response><D:href>/dav/s1/photos/a%20b%2Bc.jpg</D:href><D:propstat><D:prop><D:resourcetype/><D:getcontentlength>42</D:getcontentlength></D:prop></D:propstat></D:response>
        </D:multistatus>
        """
        XCTAssertEqual(parsePropfind(xml, shareId: "s1", folder: "photos"), [
            RemoteEntry(path: "photos/2026", isDir: true, size: 0),
            RemoteEntry(path: "photos/a b+c.jpg", isDir: false, size: 42),
        ])
    }
}
