import CryptoKit
import Foundation
import Security
#if canImport(NosOffline)
import NosOffline
#endif

/// nOS's web certificate is self-signed, so the app trusts the server's key
/// from the pairing link instead of certificate authorities, as on Android
/// (pinning/KeyPin.kt): the SHA-256 of the certificate's
/// SubjectPublicKeyInfo, hex. A host without a pin gets the system's check.
@objc(NosPins)
public final class NosPins: NSObject {
    @objc public static let shared = NosPins()
    private let key = "nos.pins"
    private let lock = NSLock()

    private var pins: [String: String] {
        get { UserDefaults.standard.dictionary(forKey: key) as? [String: String] ?? [:] }
        set { UserDefaults.standard.set(newValue, forKey: key) }
    }


    @objc public func setPin(_ host: String, _ pin: String) {
        lock.lock(); defer { lock.unlock() }
        var p = pins
        p[host.lowercased()] = normalizePin(pin)
        pins = p
    }

    @objc public func clearPin(_ host: String) {
        lock.lock(); defer { lock.unlock() }
        var p = pins
        p.removeValue(forKey: host.lowercased())
        pins = p
    }

    @objc public func clearAll() {
        lock.lock(); defer { lock.unlock() }
        pins = [:]
    }

    func pin(for host: String) -> String? {
        lock.lock(); defer { lock.unlock() }
        return pins[host.lowercased()]
    }

    /// Answers a server-trust challenge: a pinned host must present that key
    /// (and nothing else is checked: it is self-signed); others get the
    /// default handling.
    @objc public func handle(_ challenge: URLAuthenticationChallenge,
                             completion: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void) {
        guard challenge.protectionSpace.authenticationMethod == NSURLAuthenticationMethodServerTrust,
              let trust = challenge.protectionSpace.serverTrust,
              let want = pin(for: challenge.protectionSpace.host) else {
            completion(.performDefaultHandling, nil)
            return
        }
        guard let chain = SecTrustCopyCertificateChain(trust) as? [SecCertificate],
              let leaf = chain.first,
              let spki = subjectPublicKeyInfo(SecCertificateCopyData(leaf) as Data),
              Self.hex(SHA256.hash(data: spki)) == want else {
            completion(.cancelAuthenticationChallenge, nil)
            return
        }
        completion(.useCredential, URLCredential(trust: trust))
    }

    static func hex<D: Sequence>(_ d: D) -> String where D.Element == UInt8 {
        d.map { String(format: "%02x", $0) }.joined()
    }

}
