import Foundation
import Photos

/// Camera upload settings and progress (as CameraSettings on Android).
struct CameraSettings: Codable {
    var enabled = false
    var shareId = ""
    var folder = "Camera"
    var wifiOnly = true
    /// Creation date of the newest photo or video uploaded or skipped.
    var seenUpTo: Date = .distantPast
    var uploaded = 0
    var lastUploadAt: Date?
    var message = ""

    private static let key = "nos.camera-upload"

    static func load() -> CameraSettings {
        guard let d = UserDefaults.standard.data(forKey: key), let s = try? JSONDecoder().decode(CameraSettings.self, from: d) else { return CameraSettings() }
        return s
    }

    func save() {
        if let d = try? JSONEncoder().encode(self) { UserDefaults.standard.set(d, forKey: Self.key) }
    }

    static func clear() { UserDefaults.standard.removeObject(forKey: key) }
}

enum NosCamera {
    static var canRead: Bool {
        let s = PHPhotoLibrary.authorizationStatus(for: .readWrite)
        return s == .authorized || s == .limited
    }

    /// Asks for the photos (the system's prompt), answers whether they may be read.
    static func requestAccess(_ done: @escaping (Bool) -> Void) {
        PHPhotoLibrary.requestAuthorization(for: .readWrite) { s in done(s == .authorized || s == .limited) }
    }

    /// <folder>/YYYY/MM/<name>, the month it was taken.
    static func path(_ folder: String, _ name: String, _ taken: Date) -> String {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyy/MM"
        let dir = folder.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        return (dir.isEmpty ? "" : dir + "/") + f.string(from: taken) + "/" + name
    }

    /// Uploads what's new, oldest first; never deletes from the phone. seenUpTo
    /// moves past each item once it is on the NAS.
    static func uploadNew(_ api: NosApi) throws {
        var s = CameraSettings.load()
        guard s.enabled, !s.shareId.isEmpty else { return }
        guard canRead else {
            s.message = "NithronSync may not read photos. Allow it in Settings, Privacy, Photos."
            s.save()
            return
        }
        let opts = PHFetchOptions()
        opts.predicate = NSPredicate(format: "creationDate > %@", s.seenUpTo as NSDate)
        opts.sortDescriptors = [NSSortDescriptor(key: "creationDate", ascending: true)]
        let assets = PHAsset.fetchAssets(with: opts)
        var items: [PHAsset] = []
        assets.enumerateObjects { a, _, _ in items.append(a) }
        for asset in items {
            guard let res = PHAssetResource.assetResources(for: asset).first(where: { $0.type == .photo || $0.type == .video || $0.type == .fullSizePhoto }),
                  let taken = asset.creationDate else { continue }
            let tmp = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
            defer { try? FileManager.default.removeItem(at: tmp) }
            try write(res, to: tmp)
            let size = ((try? FileManager.default.attributesOfItem(atPath: tmp.path))?[.size] as? NSNumber)?.int64Value ?? 0
            let target = path(s.folder, res.originalFilename, taken)
            if try !api.exists(s.shareId, target, size: size) {
                try api.upload(s.shareId, target, from: tmp)
                s.uploaded += 1
                s.lastUploadAt = Date()
            }
            s.seenUpTo = taken
            s.message = ""
            s.save()
        }
    }

    private static func write(_ res: PHAssetResource, to url: URL) throws {
        let done = DispatchSemaphore(value: 0)
        var failure: Error?
        let o = PHAssetResourceRequestOptions()
        o.isNetworkAccessAllowed = true // an iCloud photo is fetched first
        PHAssetResourceManager.default().writeData(for: res, toFile: url, options: o) { err in
            failure = err
            done.signal()
        }
        done.wait()
        if let f = failure { throw f }
    }
}
