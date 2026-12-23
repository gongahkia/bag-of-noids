import AppKit
import AVFoundation
import Carbon
import WebKit

struct Shortcut {
    let key: UInt32
    let modifiers: UInt32

    init?(_ value: String) {
        let parts = value.lowercased().split(separator: "+", omittingEmptySubsequences: false)
            .map { $0.trimmingCharacters(in: .whitespaces) }
        let keys = [
            "a": kVK_ANSI_A, "b": kVK_ANSI_B, "c": kVK_ANSI_C, "d": kVK_ANSI_D, "e": kVK_ANSI_E,
            "f": kVK_ANSI_F, "g": kVK_ANSI_G, "h": kVK_ANSI_H, "i": kVK_ANSI_I, "j": kVK_ANSI_J,
            "k": kVK_ANSI_K, "l": kVK_ANSI_L, "m": kVK_ANSI_M, "n": kVK_ANSI_N, "o": kVK_ANSI_O,
            "p": kVK_ANSI_P, "q": kVK_ANSI_Q, "r": kVK_ANSI_R, "s": kVK_ANSI_S, "t": kVK_ANSI_T,
            "u": kVK_ANSI_U, "v": kVK_ANSI_V, "w": kVK_ANSI_W, "x": kVK_ANSI_X, "y": kVK_ANSI_Y,
            "z": kVK_ANSI_Z, "space": kVK_Space,
        ]
        let flags = ["cmd": cmdKey, "ctrl": controlKey, "option": optionKey, "shift": shiftKey]
        guard let last = parts.last, let key = keys[last], parts.count > 1 else { return nil }
        var modifiers: UInt32 = 0
        for name in parts.dropLast() {
            guard let flag = flags[name], modifiers & UInt32(flag) == 0 else { return nil }
            modifiers |= UInt32(flag)
        }
        guard modifiers & UInt32(cmdKey | controlKey | optionKey) != 0 else { return nil }
        self.key = UInt32(key)
        self.modifiers = modifiers
    }
}

final class VoicePanel: NSPanel {
    override var canBecomeKey: Bool { true }
}

final class VoicePopup: NSObject, NSApplicationDelegate, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler {
    private let url: URL
    private let popupURL: URL
    private let shortcut: Shortcut
    private let panel: VoicePanel
    private let view: WKWebView
    private var hotkey: EventHotKeyRef?
    private var handler: EventHandlerRef?
    private var ready = false
    private var presented = false
    private var presentation = 0

    init(url: URL, shortcut: Shortcut) {
        self.url = url
        popupURL = url.appendingPathComponent("voice-popup")
        self.shortcut = shortcut
        let configuration = WKWebViewConfiguration()
        configuration.websiteDataStore = .nonPersistent()
        configuration.mediaTypesRequiringUserActionForPlayback = []
        view = WKWebView(frame: .zero, configuration: configuration)
        panel = VoicePanel(contentRect: NSRect(x: 0, y: 0, width: 346, height: 76),
                           styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        super.init()
        view.underPageBackgroundColor = .clear
        view.setValue(false, forKey: "drawsBackground")
        view.navigationDelegate = self
        view.uiDelegate = self
        view.configuration.userContentController.add(self, name: "voicePopup")
        panel.title = "Bag of Noids Voice"
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = false
        panel.isFloatingPanel = true
        panel.hidesOnDeactivate = false
        panel.level = .statusBar
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .ignoresCycle]
        panel.animationBehavior = .none
        panel.contentView = view
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        var event = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyReleased))
        let target = GetApplicationEventTarget()
        let opaque = Unmanaged.passUnretained(self).toOpaque()
        let installed = InstallEventHandler(target, { _, _, context in
            guard let context else { return OSStatus(eventNotHandledErr) }
            Unmanaged<VoicePopup>.fromOpaque(context).takeUnretainedValue().toggle()
            return noErr
        }, 1, &event, opaque, &handler)
        let registered = installed == noErr
            ? RegisterEventHotKey(shortcut.key, shortcut.modifiers, EventHotKeyID(signature: 0x48434256, id: 1), target, 0, &hotkey)
            : installed
        guard registered == noErr else {
            fail("Could not register the voice shortcut (\(registered)). Choose another shortcut.")
        }
        view.load(URLRequest(url: popupURL))
        // The launcher owns this helper through a pipe. EOF also tears it down
        // when the host exits without first handling a termination signal.
        FileHandle.standardInput.readabilityHandler = { file in
            if file.availableData.isEmpty {
                file.readabilityHandler = nil
                DispatchQueue.main.async { NSApp.terminate(nil) }
            }
        }
    }

    func applicationWillTerminate(_ notification: Notification) {
        if let hotkey { UnregisterEventHotKey(hotkey) }
        if let handler { RemoveEventHandler(handler) }
    }

    private func toggle() {
        if presented { dismiss(); return }
        presentation += 1
        presented = true
        let pointer = NSEvent.mouseLocation
        if let screen = NSScreen.screens.first(where: { $0.frame.contains(pointer) }) ?? NSScreen.main {
            let frame = screen.visibleFrame
            panel.setFrameOrigin(NSPoint(x: frame.midX - panel.frame.width / 2, y: frame.minY + 14))
        }
        panel.ignoresMouseEvents = false
        panel.orderFrontRegardless()
        if ready { view.evaluateJavaScript("window.noidsVoicePopup.show()", completionHandler: nil) }
    }

    private func dismiss() {
        guard presented else { return }
        presented = false
        let closing = presentation
        panel.ignoresMouseEvents = true
        if ready { view.evaluateJavaScript("window.noidsVoicePopup.hide()", completionHandler: nil) }
        let delay: TimeInterval = NSWorkspace.shared.accessibilityDisplayShouldReduceMotion ? 0 : 0.17
        DispatchQueue.main.asyncAfter(deadline: .now() + delay) { [weak self] in
            guard let self, self.presentation == closing, !self.presented else { return }
            self.panel.orderOut(nil)
        }
    }

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
        guard message.frameInfo.isMainFrame, message.frameInfo.request.url == popupURL,
              let command = message.body as? String else { return }
        switch command {
        case "ready":
            ready = true
            if presented { view.evaluateJavaScript("window.noidsVoicePopup.show()", completionHandler: nil) }
        case "close": dismiss()
        case "open-chat":
            dismiss()
            NSWorkspace.shared.open(url)
        case "expand", "compact":
            guard presented else { return }
            var frame = panel.frame
            frame.size.height = command == "expand" ? 134 : 76
            if frame != panel.frame { panel.setFrame(frame, display: true) }
        default: break
        }
    }

    func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        decisionHandler(navigationAction.targetFrame?.isMainFrame == true && navigationAction.request.url == popupURL ? .allow : .cancel)
    }

    func webView(_ webView: WKWebView, requestMediaCapturePermissionFor origin: WKSecurityOrigin,
                 initiatedByFrame frame: WKFrameInfo, type: WKMediaCaptureType,
                 decisionHandler: @escaping (WKPermissionDecision) -> Void) {
        let allowed = presented && type == .microphone && frame.isMainFrame && frame.request.url == popupURL
            && origin.protocol == url.scheme && origin.host == url.host && origin.port == url.port
        guard allowed else { decisionHandler(.deny); return }
        switch AVCaptureDevice.authorizationStatus(for: .audio) {
        case .authorized:
            decisionHandler(.grant)
        case .notDetermined:
            let requested = presentation
            AVCaptureDevice.requestAccess(for: .audio) { [weak self] granted in
                DispatchQueue.main.async {
                    decisionHandler(granted && self?.presented == true && self?.presentation == requested ? .grant : .deny)
                }
            }
        default:
            decisionHandler(.deny)
        }
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        fail("Could not open the local voice popup: \(error.localizedDescription)")
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        ready = false
        dismiss()
        webView.load(URLRequest(url: popupURL))
    }
}

func fail(_ message: String) -> Never {
    FileHandle.standardError.write(Data((message + "\n").utf8))
    exit(EXIT_FAILURE)
}

let args = CommandLine.arguments
guard args.count == 3, let url = URL(string: args[1]), url.scheme == "http", url.host == "127.0.0.1",
      url.port != nil, url.user == nil, url.password == nil, url.path.isEmpty, url.query == nil, url.fragment == nil else {
    fail("Start the voice popup with make run-voice.")
}
guard let shortcut = Shortcut(args[2]) else {
    fail("Use cmd, ctrl or option with a letter or space for the voice shortcut, for example cmd+shift+space.")
}
let app = NSApplication.shared
app.setActivationPolicy(.accessory)
let popup = VoicePopup(url: url, shortcut: shortcut)
app.delegate = popup
app.run()
