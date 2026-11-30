import Foundation
import Security

/// The pairing: which nOS, and this device's tokens.
public struct NosCredentials: Codable, Equatable {
    public var serverUrl: String
    public var deviceToken: String
    public var refreshToken: String?
    public var serverKey: String?
}

/// The one copy of the pairing, in the Keychain (this device only, after
/// first unlock, so background sync can read it), shared by the app and the
/// background sync, with one guarded token refresh (as CredentialStore.kt).
final class CredentialStore {
    static let shared = CredentialStore()
    private let service = "com.nithron.sync.native"
    private let account = "pairing"
    private let lock = NSLock()

    private var query: [String: Any] {
        [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: account]
    }

    func load() -> NosCredentials? {
        lock.lock(); defer { lock.unlock() }
        return unlockedLoad()
    }

    private func unlockedLoad() -> NosCredentials? {
        var q = query
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let data = out as? Data else { return nil }
        return try? JSONDecoder().decode(NosCredentials.self, from: data)
    }

    func save(_ c: NosCredentials) throws {
        lock.lock(); defer { lock.unlock() }
        try unlockedSave(c)
    }

    private func unlockedSave(_ c: NosCredentials) throws {
        let data = try JSONEncoder().encode(c)
        SecItemDelete(query as CFDictionary)
        var add = query
        add[kSecValueData as String] = data
        add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        let status = SecItemAdd(add as CFDictionary, nil)
        guard status == errSecSuccess else {
            throw NSError(domain: "NosSync", code: Int(status), userInfo: [NSLocalizedDescriptionKey: "The pairing couldn't be saved on this device"])
        }
    }

    func clear() {
        lock.lock(); defer { lock.unlock() }
        SecItemDelete(query as CFDictionary)
    }

    enum Refresh { case refreshed(NosCredentials), ended }

    /// New tokens unless they changed since sentWith was used; refresh
    /// returns the new pair, or nil when the server refused (pairing over).
    func refreshAfter(_ sentWith: String, _ refresh: (NosCredentials) throws -> (String, String)?) throws -> Refresh {
        lock.lock(); defer { lock.unlock() }
        guard let current = unlockedLoad() else { return .ended }
        if current.deviceToken != sentWith { return .refreshed(current) }
        guard current.refreshToken != nil, let (token, rt) = try refresh(current) else { return .ended }
        var next = current
        next.deviceToken = token
        next.refreshToken = rt
        try unlockedSave(next)
        return .refreshed(next)
    }
}
