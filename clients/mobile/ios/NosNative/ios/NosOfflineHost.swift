import BackgroundTasks
import CryptoKit
import Foundation
import Network

/// The app's offline parts and the background task: the pinned files pass
/// and camera upload, every 15 minutes at the earliest (iOS decides when),
/// and on "Sync now" (as OfflineWork.kt on Android).
@objc(NosOfflineHost)
public final class NosOfflineHost: NSObject {
    static let refreshTask = "com.nithron.sync.refresh"
    private static let queue = DispatchQueue(label: "nos.offline")

    static var support: URL {
        let u = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        try? FileManager.default.createDirectory(at: u, withIntermediateDirectories: true)
        return u
    }

    static let store = OfflineStore(file: support.appendingPathComponent("pins.tsv"))
    /// Local copies; Documents/offline, so they show in the Files app.
    static var root: URL {
        FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0].appendingPathComponent("offline")
    }

    static func sha256(_ url: URL) throws -> String {
        let h = FileHandle(forReadingAtPath: url.path)
        guard let handle = h else { throw CocoaError(.fileReadNoSuchFile) }
        defer { try? handle.close() }
        var hasher = SHA256()
        while let chunk = try handle.read(upToCount: 1 << 16), !chunk.isEmpty { hasher.update(data: chunk) }
        return hasher.finalize().map { String(format: "%02x", $0) }.joined()
    }

    static func sync() -> OfflineSync {
        OfflineSync(api: NosApi(), store: store, root: root, hash: sha256)
    }

    /// Wi-Fi (or wired) now, for camera upload with "Wi-Fi only".
    static func onWifi() -> Bool {
        let monitor = NWPathMonitor()
        let done = DispatchSemaphore(value: 0)
        var wifi = false
        monitor.pathUpdateHandler = { path in
            wifi = path.status == .satisfied && !path.isExpensive && !path.isConstrained
            done.signal()
        }
        monitor.start(queue: DispatchQueue(label: "nos.net"))
        _ = done.wait(timeout: .now() + 2)
        monitor.cancel()
        return wifi
    }

    /// One pass: the pins, then camera upload when it is on.
    static func runOnce() {
        guard CredentialStore.shared.load() != nil else { return }
        do {
            _ = try sync().run()
            let cam = CameraSettings.load()
            if cam.enabled && (!cam.wifiOnly || onWifi()) { try NosCamera.uploadNew(NosApi()) }
        } catch is PairingEnded {
            forget()
        } catch {
            var cam = CameraSettings.load()
            if cam.enabled {
                cam.message = error.localizedDescription
                cam.save()
            }
        }
    }

    static func syncNow() { queue.async { runOnce() } }

    /// From AppDelegate, before launching ends.
    @objc public static func registerBackgroundTask() {
        BGTaskScheduler.shared.register(forTaskWithIdentifier: refreshTask, using: nil) { task in
            schedule()
            let work = DispatchWorkItem { runOnce() }
            task.expirationHandler = { work.cancel() }
            queue.async(execute: work)
            work.notify(queue: queue) { task.setTaskCompleted(success: !work.isCancelled) }
        }
        if CredentialStore.shared.load() != nil { schedule() }
    }

    static func schedule() {
        let r = BGAppRefreshTaskRequest(identifier: refreshTask)
        r.earliestBeginDate = Date(timeIntervalSinceNow: 15 * 60)
        try? BGTaskScheduler.shared.submit(r)
    }

    /// Unpairing: no copies, no pins, no camera upload left.
    static func forget() {
        BGTaskScheduler.shared.cancel(taskRequestWithIdentifier: refreshTask)
        store.clear()
        try? FileManager.default.removeItem(at: root)
        CameraSettings.clear()
    }
}
