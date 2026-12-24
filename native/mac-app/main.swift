// Bag of Noids as an app to double-click: it starts the local server that is
// inside it, opens the page in the browser and stays in the menu bar until it is
// quit. When Bag of Noids already runs (make run, or the background service) it
// only opens the page. Built by scripts/build-app.mjs; see docs/MAC-APP.md.
import AppKit

// Runs on the main thread even while an alert or a quit is being waited for.
// DispatchQueue.main would not: its next block waits for the current one.
func onMain(after delay: TimeInterval = 0, _ work: @escaping () -> Void) {
    let modes: [RunLoop.Mode] = [.common, .modalPanel]
    if delay == 0 { RunLoop.main.perform(inModes: modes, block: work); CFRunLoopWakeUp(CFRunLoopGetMain()); return }
    let timer = Timer(timeInterval: delay, repeats: false) { _ in work() }
    for mode in modes { RunLoop.main.add(timer, forMode: mode) }
}

final class App: NSObject, NSApplicationDelegate {
    let port = ProcessInfo.processInfo.environment["BAG_OF_NOIDS_WEB_PORT"].flatMap(Int.init) ?? 4317
    var page: URL { URL(string: "http://127.0.0.1:\(port)/")! }
    var item: NSStatusItem?
    var server: Process?
    var quitting = false

    func applicationDidFinishLaunching(_ note: Notification) {
        answering { running in
            if running { self.open(); NSApp.terminate(nil); return }
            self.showMenu()
            self.start()
        }
    }
    // Opening the app again while it runs shows the page.
    func applicationShouldHandleReopen(_ app: NSApplication, hasVisibleWindows: Bool) -> Bool { open(); return false }

    // Whether Bag of Noids, and not something else, has the port.
    func answering(_ done: @escaping (Bool) -> Void) {
        var request = URLRequest(url: page, timeoutInterval: 2)
        request.cachePolicy = .reloadIgnoringLocalCacheData
        URLSession.shared.dataTask(with: request) { data, response, _ in
            let ours = (response as? HTTPURLResponse)?.statusCode == 200 && data.map { String(decoding: $0, as: UTF8.self).contains("<title>Bag of Noids") } == true
            onMain { done(ours) }
        }.resume()
    }

    func showMenu() {
        let menu = NSMenu()
        menu.addItem(withTitle: "Open Bag of Noids", action: #selector(open), keyEquivalent: "o").target = self
        menu.addItem(.separator())
        menu.addItem(withTitle: "Quit Bag of Noids", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        item?.button?.image = NSImage(systemSymbolName: "scribble.variable", accessibilityDescription: "Bag of Noids")
        item?.menu = menu
    }

    func start() {
        let inside = Bundle.main.resourceURL!
        var environment = ProcessInfo.processInfo.environment
        let home = NSHomeDirectory()
        // Apps start with a bare PATH. The person's own tools come first, and the
        // Codex inside the app is for those who have none.
        environment["PATH"] = [home + "/.local/bin", "/opt/homebrew/bin", "/usr/local/bin", environment["PATH"] ?? "/usr/bin:/bin:/usr/sbin:/sbin", inside.appendingPathComponent("codex/bin").path].joined(separator: ":")
        environment["BAG_OF_NOIDS_PREBUILT"] = "1"
        let process = Process()
        process.executableURL = inside.appendingPathComponent("node")
        process.arguments = [inside.appendingPathComponent("app/web/main.mjs").path]
        process.currentDirectoryURL = URL(fileURLWithPath: home)
        process.environment = environment
        let log = logFile()
        process.standardOutput = log
        process.standardError = log
        process.terminationHandler = { _ in onMain { if !self.quitting { self.failed() } } }
        do { try process.run(); server = process } catch { failed(); return }
        waitForPage(tries: 60)
    }
    func logFile() -> FileHandle {
        let folder = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Logs/Bag of Noids")
        try? FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let file = folder.appendingPathComponent("app.log")
        FileManager.default.createFile(atPath: file.path, contents: nil, attributes: [.posixPermissions: 0o600])
        return (try? FileHandle(forWritingTo: file)) ?? .nullDevice
    }
    func waitForPage(tries: Int) {
        answering { ready in
            if ready { self.open(); return }
            if tries == 0 || self.server?.isRunning != true { if !self.quitting { self.failed() }; return }
            onMain(after: 0.5) { self.waitForPage(tries: tries - 1) }
        }
    }
    func failed() {
        quitting = true
        let alert = NSAlert()
        alert.messageText = "Bag of Noids could not start"
        alert.informativeText = "Something else may be using it, or a file is missing. The details are in Library → Logs → Bag of Noids. Try opening it again."
        NSApp.activate(ignoringOtherApps: true)
        alert.runModal()
        NSApp.terminate(nil)
    }
    @objc func open() {
        if ProcessInfo.processInfo.environment["BAG_OF_NOIDS_NO_BROWSER"] == nil { NSWorkspace.shared.open(page) }
    }
    // The server saves and stops its tasks before the app goes.
    func applicationShouldTerminate(_ app: NSApplication) -> NSApplication.TerminateReply {
        quitting = true
        guard let server, server.isRunning else { return .terminateNow }
        server.terminationHandler = { _ in onMain { app.reply(toApplicationShouldTerminate: true) } }
        server.terminate()
        onMain(after: 20) { if server.isRunning { app.reply(toApplicationShouldTerminate: true) } }
        return .terminateLater
    }
}

let app = NSApplication.shared
let delegate = App()
app.delegate = delegate
app.setActivationPolicy(.accessory)
// Quit cleanly when the computer or a test asks.
signal(SIGTERM, SIG_IGN)
let asked = DispatchSource.makeSignalSource(signal: SIGTERM, queue: .global())
asked.setEventHandler { onMain { app.terminate(nil) } }
asked.resume()
app.run()
