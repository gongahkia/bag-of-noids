import AppKit
import CoreServices
import Foundation
import UserNotifications

private struct Notice: Codable {
    let title: String
    let body: String
    let path: String
    let kind: String
    let id: String
    let conversation: String?

    var valid: Bool {
        guard path.hasPrefix("/"), path.hasSuffix("/bag-of-noids/notification-web.json") || path.hasSuffix("/hot-cross-buns/notification-web.json") else { return false }
        switch kind {
        case "update":
            return id.range(of: #"^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$"#, options: .regularExpression) != nil
        case "review":
            return id.range(of: #"^[a-f0-9]{64}$"#, options: .regularExpression) != nil
                && conversation?.range(of: #"^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$"#, options: .regularExpression) != nil
        default:
            return false
        }
    }
}

private struct WebHost: Decodable {
    let profile: String
    let port: Int
    let node: String?
    let workspace: String?
    let userData: String?
    let binary: String?
    let environment: [String: String]?

    static func load(_ path: String) -> Self? {
        var info = stat()
        guard lstat(path, &info) == 0, info.st_uid == getuid(), info.st_mode & 0o170000 == 0o100000,
              info.st_mode & 0o077 == 0, (1...8192).contains(info.st_size),
              let data = try? Data(contentsOf: URL(fileURLWithPath: path)), data.count <= 8192,
              let value = try? JSONDecoder().decode(Self.self, from: data),
              (1...65535).contains(value.port),
              value.profile.range(of: #"^[a-f0-9]{64}$"#, options: .regularExpression) != nil else { return nil }
        return value
    }

    var address: URL { URL(string: "http://127.0.0.1:\(port)")! }

    func destination(for notice: Notice) -> URL? {
        guard var components = URLComponents(url: address, resolvingAgainstBaseURL: false) else { return nil }
        var target = URLComponents()
        target.queryItems = [
            URLQueryItem(name: "noids-notice", value: notice.kind),
            URLQueryItem(name: "id", value: notice.id),
            URLQueryItem(name: "profile", value: profile),
        ]
        if let conversation = notice.conversation { target.queryItems?.append(URLQueryItem(name: "chat", value: conversation)) }
        components.percentEncodedFragment = target.percentEncodedQuery
        return components.url
    }

    func start(stateDirectory: String) -> Process? {
        guard let node, node.hasPrefix("/"), let workspace, workspace.hasPrefix("/"),
              let userData, userData.hasPrefix("/"), let binary, binary.hasPrefix("/") else { return nil }
        let main = Bundle.main.bundleURL.deletingLastPathComponent().deletingLastPathComponent().appendingPathComponent("web/main.mjs")
        guard FileManager.default.isReadableFile(atPath: main.path) else { return nil }
        let process = Process()
        process.executableURL = URL(fileURLWithPath: node)
        process.arguments = [main.path]
        process.currentDirectoryURL = main.deletingLastPathComponent().deletingLastPathComponent()
        var env = ProcessInfo.processInfo.environment
        for key in ["PATH", "BAG_OF_NOIDS_CONFIG_DIR", "XDG_CONFIG_HOME", "CODEX_HOME", "BAG_OF_NOIDS_CODEX_ORCHESTRATOR_MODEL", "BAG_OF_NOIDS_CODEX_ORCHESTRATOR_EFFORT"] {
            if let value = environment?[key] { env[key] = value }
        }
        env["BAG_OF_NOIDS_STATE_DIR"] = stateDirectory
        env["BAG_OF_NOIDS_WEB_PORT"] = String(port)
        env["BAG_OF_NOIDS_WEB_WORKSPACE"] = workspace
        env["BAG_OF_NOIDS_WEB_USER_DATA"] = userData
        env["BAG_OF_NOIDS_WEB_BINARY"] = binary
        process.environment = env
        process.standardOutput = FileHandle.nullDevice
        process.standardError = FileHandle.nullDevice
        do { try process.run(); return process }
        catch { return nil }
    }
}

private final class LocalRequests: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest, completionHandler: @escaping (URLRequest?) -> Void) {
        completionHandler(nil)
    }
}

private final class NotificationApp: NSObject, NSApplicationDelegate, UNUserNotificationCenterDelegate {
    private let center = UNUserNotificationCenter.current()
    private var responding = false

    func applicationWillFinishLaunching(_ notification: Notification) { center.delegate = self }

    func applicationDidFinishLaunching(_ notification: Notification) {
        if CommandLine.arguments.dropFirst().first == "--deliver" {
            deliver()
        } else {
            DispatchQueue.main.asyncAfter(deadline: .now() + 8) {
                if !self.responding { NSApp.terminate(nil) }
            }
        }
    }

    private func deliver() {
        guard let bytes = try? readInput(), bytes.count <= 16384,
              let notice = try? JSONDecoder().decode(Notice.self, from: bytes), notice.valid,
              WebHost.load(notice.path) != nil else { exit(1) }
        center.requestAuthorization(options: [.alert, .sound]) { granted, error in
            if let failure = error as NSError? {
                fputs("Notification authorization failed (\(failure.domain) \(failure.code)).\n", stderr)
                exit(3)
            }
            guard granted else { exit(2) }
            let content = UNMutableNotificationContent()
            content.title = String(notice.title.prefix(160))
            content.body = String(notice.body.prefix(640))
            content.sound = .default
            content.userInfo = ["notice": bytes]
            let request = UNNotificationRequest(identifier: notice.kind + ":" + notice.path + ":" + notice.id, content: content, trigger: nil)
            self.center.add(request) { error in
                if let failure = error as NSError? {
                    fputs("Notification handoff failed (\(failure.domain) \(failure.code)).\n", stderr)
                    exit(3)
                }
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                    if !self.responding { exit(0) }
                }
            }
        }
    }

    private func readInput() throws -> Data {
        var bytes = Data()
        while bytes.count <= 16384 {
            guard let chunk = try FileHandle.standardInput.read(upToCount: min(4096, 16385 - bytes.count)), !chunk.isEmpty else { break }
            bytes.append(chunk)
        }
        return bytes
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification,
                                withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void) {
        completionHandler([.banner, .list, .sound])
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
                                withCompletionHandler completionHandler: @escaping () -> Void) {
        defer { completionHandler() }
        guard response.actionIdentifier == UNNotificationDefaultActionIdentifier,
              let bytes = response.notification.request.content.userInfo["notice"] as? Data,
              let notice = try? JSONDecoder().decode(Notice.self, from: bytes), notice.valid else { return }
        DispatchQueue.main.async {
            self.responding = true
            Task { @MainActor in
                await self.open(notice)
                NSApp.terminate(nil)
            }
        }
    }

    @MainActor private func open(_ notice: Notice) async {
        guard let host = WebHost.load(notice.path), let destination = host.destination(for: notice) else {
            showUnavailable("Open Bag of Noids to see this notification.")
            return
        }
        let configuration = URLSessionConfiguration.ephemeral
        configuration.timeoutIntervalForRequest = 1
        configuration.timeoutIntervalForResource = 2
        configuration.connectionProxyDictionary = [:]
        let session = URLSession(configuration: configuration, delegate: LocalRequests(), delegateQueue: nil)
        defer { session.finishTasksAndInvalidate() }
        func matchesProfile() async -> Bool {
            guard let (data, response) = try? await session.data(from: host.address.appendingPathComponent("api/notification-profile")),
                  (response as? HTTPURLResponse)?.statusCode == 200, data.count <= 128,
                  let value = try? JSONDecoder().decode([String: String].self, from: data) else { return false }
            return value["profile"] == host.profile
        }
        if await matchesProfile() { NSWorkspace.shared.open(destination); return }
        if notice.kind == "update" {
            let state = URL(fileURLWithPath: notice.path).deletingLastPathComponent().deletingLastPathComponent().path
            if let process = host.start(stateDirectory: state) {
                let deadline = Date().addingTimeInterval(20)
                while process.isRunning && Date() < deadline {
                    try? await Task.sleep(nanoseconds: 500_000_000)
                    if await matchesProfile() { NSWorkspace.shared.open(destination); return }
                }
                // A second click may have launched the server first.
                if await matchesProfile() { NSWorkspace.shared.open(destination); return }
            }
        }
        showUnavailable(notice.kind == "review" ? "This action review is no longer available." : "Start Bag of Noids to open this saved update.")
    }

    @MainActor private func showUnavailable(_ message: String) {
        let alert = NSAlert()
        alert.messageText = "Bag of Noids"
        alert.informativeText = message
        NSApp.activate(ignoringOtherApps: true)
        alert.runModal()
    }
}

let application = NSApplication.shared
// The supervisor launches this executable directly. Register its bundle so
// Launch Services can start it again when the user opens a notification.
_ = LSRegisterURL(Bundle.main.bundleURL as CFURL, false)
private let delegate = NotificationApp()
application.setActivationPolicy(.accessory)
application.delegate = delegate
application.run()
