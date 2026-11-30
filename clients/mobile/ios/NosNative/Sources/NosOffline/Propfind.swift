import Foundation

/// The entries of a WebDAV PROPFIND (Depth 1) answer for folder, without the
/// folder itself (as NosApi.parsePropfind on Android).
public func parsePropfind(_ xml: String, shareId: String, folder: String) -> [RemoteEntry] {
    let base = "/dav/\(shareId)/"
    let me = folder.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
    var out: [RemoteEntry] = []
    for response in matches(#"<(?:\w+:)?response\b[\s\S]*?</(?:\w+:)?response>"#, in: xml) {
        guard var href = firstGroup(#"<(?:\w+:)?href>([^<]*)</(?:\w+:)?href>"#, in: response) else { continue }
        if let r = href.range(of: "://") { // an absolute URL: keep the path
            href = String(href[r.upperBound...]).drop { $0 != "/" }.description
        }
        let path = href.replacingOccurrences(of: "+", with: "%2B").removingPercentEncoding ?? href
        guard path.hasPrefix(base) else { continue }
        let rel = String(path.dropFirst(base.count)).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        if rel == me { continue }
        let isDir = response.range(of: #"<(?:\w+:)?collection\b"#, options: .regularExpression) != nil
        let size = firstGroup(#"<(?:\w+:)?getcontentlength>(\d+)<"#, in: response).flatMap { Int64($0) } ?? 0
        out.append(RemoteEntry(path: rel, isDir: isDir, size: size))
    }
    return out
}

private func matches(_ pattern: String, in s: String) -> [String] {
    guard let re = try? NSRegularExpression(pattern: pattern) else { return [] }
    return re.matches(in: s, range: NSRange(s.startIndex..., in: s)).compactMap { Range($0.range, in: s).map { String(s[$0]) } }
}

private func firstGroup(_ pattern: String, in s: String) -> String? {
    guard let re = try? NSRegularExpression(pattern: pattern),
          let m = re.firstMatch(in: s, range: NSRange(s.startIndex..., in: s)),
          let r = Range(m.range(at: 1), in: s) else { return nil }
    return String(s[r])
}
