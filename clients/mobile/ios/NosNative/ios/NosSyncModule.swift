import React
import Foundation
import UIKit

/// src/native/sync.ts on iOS: the same methods as the Android module
/// (offline/NosSyncModule.kt).
@objc(NosSync)
final class NosSyncModule: NSObject {
    @objc static func requiresMainQueueSetup() -> Bool { false }

    private let io = DispatchQueue(label: "nos.sync.module")

    private func later(_ resolve: @escaping RCTPromiseResolveBlock, _ reject: @escaping RCTPromiseRejectBlock, _ fn: @escaping () throws -> Any?) {
        io.async {
            do { resolve(try fn()) } catch { reject("nos_sync", error.localizedDescription, error) }
        }
    }

    private func dict(_ c: NosCredentials) -> [String: Any] {
        ["serverUrl": c.serverUrl, "deviceToken": c.deviceToken, "refreshToken": c.refreshToken as Any, "serverKey": c.serverKey as Any]
    }

    @objc func loadCredentials(_ resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        later(resolve, reject) { CredentialStore.shared.load().map(self.dict) }
    }

    @objc func saveCredentials(_ c: NSDictionary, resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        later(resolve, reject) {
            guard let url = c["serverUrl"] as? String, let tok = c["deviceToken"] as? String else { throw PairingEnded() }
            try CredentialStore.shared.save(NosCredentials(serverUrl: url, deviceToken: tok, refreshToken: c["refreshToken"] as? String, serverKey: c["serverKey"] as? String))
            NosOfflineHost.schedule()
            return nil
        }
    }

    @objc func clearCredentials(_ resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        later(resolve, reject) {
            NosOfflineHost.forget()
            CredentialStore.shared.clear()
            return nil
        }
    }

    @objc func refreshAfter(_ sentWith: String, resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        later(resolve, reject) {
            switch try CredentialStore.shared.refreshAfter(sentWith, NosApi().refreshTokens) {
            case .refreshed(let c): return self.dict(c)
            case .ended: return nil
            }
        }
    }

    @objc func pinFile(_ shareId: String, path: String, resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        later(resolve, reject) {
            NosOfflineHost.store.pinFile(shareId, path)
            NosOfflineHost.syncNow()
            return nil
        }
    }

    @objc func pinFolder(_ shareId: String, path: String, resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        later(resolve, reject) {
            NosOfflineHost.store.pinFolder(shareId, path)
            NosOfflineHost.syncNow()
            return nil
        }
    }

    /// Removes the copies from this phone only; the files stay on the NAS.
    @objc func unpin(_ shareId: String, path: String, resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        later(resolve, reject) {
            let sync = NosOfflineHost.sync()
            for f in NosOfflineHost.store.unpin(shareId, path) { try? FileManager.default.removeItem(at: sync.localFile(f.shareId, f.path)) }
            return nil
        }
    }

    @objc func listPins(_ resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        later(resolve, reject) {
            let s = NosOfflineHost.store
            return [
                "files": s.files().map { f -> [String: Any] in
                    ["shareId": f.shareId, "path": f.path, "folder": f.folder, "size": f.size, "state": f.state.rawValue, "progress": f.progress, "message": f.message]
                },
                "folders": s.folders().map { ["shareId": $0.shareId, "path": $0.path] },
            ]
        }
    }

    @objc func syncNow(_ resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        NosOfflineHost.syncNow()
        resolve(nil)
    }

    @objc func getCameraUpload(_ resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        later(resolve, reject) {
            let s = CameraSettings.load()
            return [
                "enabled": s.enabled, "shareId": s.shareId, "folder": s.folder, "wifiOnly": s.wifiOnly, "uploaded": s.uploaded,
                "lastUploadAt": (s.lastUploadAt?.timeIntervalSince1970 ?? 0) * 1000, "message": s.message,
                "canReadMedia": NosCamera.canRead, "permission": "photos",
            ]
        }
    }

    @objc func setCameraUpload(_ c: NSDictionary, resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        let turnOn = (c["enabled"] as? Bool) == true
        let apply = {
            self.later(resolve, reject) {
                var s = CameraSettings.load()
                // Turned on now: what is already on the phone stays, only new ones go.
                if turnOn && !s.enabled && s.seenUpTo == .distantPast { s.seenUpTo = Date() }
                s.enabled = turnOn
                if let v = c["shareId"] as? String { s.shareId = v }
                if let v = c["folder"] as? String { s.folder = v }
                s.wifiOnly = (c["wifiOnly"] as? Bool) ?? true
                s.save()
                return nil
            }
        }
        if turnOn && !NosCamera.canRead {
            NosCamera.requestAccess { ok in
                if ok { apply() } else { reject("nos_sync", "Camera upload needs to read photos. Allow it in Settings, Privacy, Photos.", nil) }
            }
        } else {
            apply()
        }
    }

    /// Opens a pinned copy in another app (the share sheet); a copy changed
    /// there and saved back is uploaded by the next pass.
    @objc func openFile(_ shareId: String, path: String, resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
        let url = NosOfflineHost.sync().localFile(shareId, path)
        guard FileManager.default.fileExists(atPath: url.path) else {
            reject("nos_sync", "Not on this phone yet", nil)
            return
        }
        DispatchQueue.main.async {
            let sheet = UIActivityViewController(activityItems: [url], applicationActivities: nil)
            let scene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
            scene?.keyWindow?.rootViewController?.present(sheet, animated: true)
            resolve(nil)
        }
    }
}
