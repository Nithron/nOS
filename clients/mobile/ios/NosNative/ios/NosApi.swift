import Foundation

struct PairingEnded: LocalizedError {
    var errorDescription: String? { "This phone is no longer paired with nOS" }
}

struct HTTPError: LocalizedError {
    let what: String
    let status: Int
    var errorDescription: String? { "\(what): HTTP \(status)" }
}

/// The parts of nOS's sync API and WebDAV the background sync uses, through
/// a URLSession that trusts the paired nOS by its key (as NosApi.kt).
final class NosApi: NSObject, OfflineApi, URLSessionDelegate, URLSessionTaskDelegate {
    private let credentials: CredentialStore
    private lazy var session = URLSession(configuration: .default, delegate: self, delegateQueue: nil)

    init(credentials: CredentialStore = .shared) {
        self.credentials = credentials
    }

    func urlSession(_ session: URLSession, didReceive challenge: URLAuthenticationChallenge,
                    completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void) {
        NosPins.shared.handle(challenge, completion: completionHandler)
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest, completionHandler: @escaping (URLRequest?) -> Void) {
        completionHandler(nil)
    }

    // MARK: requests

    private func call(_ req: URLRequest, body: URL? = nil) throws -> (Data, HTTPURLResponse) {
        let done = DispatchSemaphore(value: 0)
        var result: Result<(Data, HTTPURLResponse), Error> = .failure(URLError(.unknown))
        let handler: (Data?, URLResponse?, Error?) -> Void = { data, resp, err in
            if let err = err {
                result = .failure(err)
            } else if let resp = resp as? HTTPURLResponse {
                result = .success((data ?? Data(), resp))
            }
            done.signal()
        }
        let task = body.map { session.uploadTask(with: req, fromFile: $0, completionHandler: handler) }
            ?? session.dataTask(with: req, completionHandler: handler)
        task.resume()
        done.wait()
        return try result.get()
    }

    /// Sends with the device token; after a 401, refreshes (once, shared) and sends again.
    private func send(_ build: (NosCredentials) -> URLRequest, body: URL? = nil) throws -> (Data, HTTPURLResponse) {
        guard let c = credentials.load() else { throw PairingEnded() }
        let first = try call(authorized(build(c), c), body: body)
        if first.1.statusCode != 401 { return first }
        switch try credentials.refreshAfter(c.deviceToken, refreshTokens) {
        case .refreshed(let next):
            return try call(authorized(build(next), next), body: body)
        case .ended:
            credentials.clear()
            throw PairingEnded()
        }
    }

    private func authorized(_ r: URLRequest, _ c: NosCredentials) -> URLRequest {
        var r = r
        r.setValue("Bearer \(c.deviceToken)", forHTTPHeaderField: "Authorization")
        return r
    }

    /// New tokens from the refresh token; nil when nOS refuses it.
    func refreshTokens(_ c: NosCredentials) throws -> (String, String)? {
        var r = URLRequest(url: URL(string: "\(c.serverUrl)/api/v1/sync/devices/refresh")!)
        r.httpMethod = "POST"
        r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        r.httpBody = try JSONSerialization.data(withJSONObject: ["refresh_token": c.refreshToken ?? ""])
        let (data, resp) = try call(r)
        if resp.statusCode == 401 { return nil }
        guard (200..<300).contains(resp.statusCode) else { throw HTTPError(what: "token refresh", status: resp.statusCode) }
        let o = try JSONSerialization.jsonObject(with: data) as? [String: Any]
        guard let t = o?["device_token"] as? String, let rt = o?["refresh_token"] as? String else { return nil }
        return (t, rt)
    }

    private func expect(_ r: (Data, HTTPURLResponse), _ what: String) throws -> Data {
        guard (200..<300).contains(r.1.statusCode) else { throw HTTPError(what: what, status: r.1.statusCode) }
        return r.0
    }

    static func seg(_ s: String) -> String {
        var allowed = CharacterSet.alphanumerics
        allowed.insert(charactersIn: "-._~")
        return s.addingPercentEncoding(withAllowedCharacters: allowed) ?? s
    }

    /// /dav/{share}/{path}, each segment encoded (as the app's davPath).
    static func dav(_ shareId: String, _ path: String, dir: Bool = false) -> String {
        let tail = path.split(separator: "/").map { seg(String($0)) }.joined(separator: "/")
        return "/dav/\(seg(shareId))/\(tail)\(dir && !tail.isEmpty ? "/" : "")"
    }

    private func request(_ c: NosCredentials, _ path: String, _ method: String = "GET") -> URLRequest {
        var r = URLRequest(url: URL(string: c.serverUrl + path)!)
        r.httpMethod = method
        return r
    }

    // MARK: OfflineApi

    func hashes(_ shareId: String, _ paths: [String]) throws -> [String: String] {
        if paths.isEmpty { return [:] }
        let body = try JSONSerialization.data(withJSONObject: ["paths": paths])
        let data = try expect(try send { c in
            var r = self.request(c, "/api/v1/sync/files/\(Self.seg(shareId))/metadata", "POST")
            r.setValue("application/json", forHTTPHeaderField: "Content-Type")
            r.httpBody = body
            return r
        }, "file hashes")
        let files = (try JSONSerialization.jsonObject(with: data) as? [String: Any])?["files"] as? [[String: Any]] ?? []
        var out: [String: String] = [:]
        for f in files where (f["is_dir"] as? Bool) != true {
            if let p = f["path"] as? String { out[String(p.drop { $0 == "/" })] = f["hash"] as? String ?? "" }
        }
        return out
    }

    func reportConflict(_ shareId: String, _ path: String, copy: String) throws {
        let body = try JSONSerialization.data(withJSONObject: ["share_id": shareId, "path": path, "copy_path": copy])
        _ = try expect(try send { c in
            var r = self.request(c, "/api/v1/sync/conflicts", "POST")
            r.setValue("application/json", forHTTPHeaderField: "Content-Type")
            r.httpBody = body
            return r
        }, "report the conflict on \(path)")
    }

    func list(_ shareId: String, _ folder: String) throws -> [RemoteEntry] {
        let data = try expect(try send { c in
            var r = self.request(c, Self.dav(shareId, folder, dir: true), "PROPFIND")
            r.setValue("1", forHTTPHeaderField: "Depth")
            return r
        }, "list \(folder)")
        return parsePropfind(String(decoding: data, as: UTF8.self), shareId: shareId, folder: folder)
    }

    func download(_ shareId: String, _ path: String, to dest: URL, progress: (Int) -> Void) throws {
        let data = try expect(try send { c in self.request(c, Self.dav(shareId, path)) }, "download \(path)")
        try data.write(to: dest, options: .atomic)
        progress(100)
    }

    func upload(_ shareId: String, _ path: String, from src: URL) throws {
        let put = { (c: NosCredentials) -> URLRequest in
            var r = self.request(c, Self.dav(shareId, path), "PUT")
            r.setValue("application/octet-stream", forHTTPHeaderField: "Content-Type")
            return r
        }
        var r = try send(put, body: src)
        if r.1.statusCode == 409 { // the folders aren't there yet
            try mkdirs(shareId, (path as NSString).deletingLastPathComponent)
            r = try send(put, body: src)
        }
        _ = try expect(r, "upload \(path)")
    }

    /// Whether a file of this size is already at path (camera upload skips it).
    func exists(_ shareId: String, _ path: String, size: Int64) throws -> Bool {
        let r = try send { c in self.request(c, Self.dav(shareId, path), "HEAD") }
        return (200..<300).contains(r.1.statusCode) && Int64(r.1.value(forHTTPHeaderField: "Content-Length") ?? "") == size
    }

    private func mkdirs(_ shareId: String, _ folder: String) throws {
        var at = ""
        for part in folder.split(separator: "/") {
            at = at.isEmpty ? String(part) : "\(at)/\(part)"
            let r = try send { c in self.request(c, Self.dav(shareId, at, dir: true), "MKCOL") }
            if !(200..<300).contains(r.1.statusCode) && r.1.statusCode != 405 {
                throw HTTPError(what: "make folder \(at)", status: r.1.statusCode)
            }
        }
    }
}
