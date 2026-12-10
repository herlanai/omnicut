import AppKit
import ScreenCaptureKit

struct CaptureTarget {
    let filter: SCContentFilter
    let size: CGSize
    let region: CGRect?
    let screenBounds: CGRect
    var windowID: CGWindowID? = nil

    func pointerBounds() -> CGRect? {
        guard let windowID else { return screenBounds }
        guard let windows = CGWindowListCopyWindowInfo(.optionIncludingWindow, windowID) as? [[String: Any]],
              let info = windows.first, info[kCGWindowIsOnscreen as String] as? Bool == true,
              let bounds = info[kCGWindowBounds as String] as? NSDictionary else { return nil }
        return CGRect(dictionaryRepresentation: bounds)
    }
}

enum SelectionCancelled: Error { case cancelled }

private final class SelectionPanel: NSPanel {
    override var canBecomeKey: Bool { true }
}

private final class RegionView: NSView {
    var selection = CGRect.zero
    private var anchor = CGPoint.zero
    override var acceptsFirstResponder: Bool { true }
    override var isFlipped: Bool { true }
    override func resetCursorRects() { addCursorRect(bounds, cursor: .crosshair) }
    private func point(_ event: NSEvent) -> CGPoint {
        let p = convert(event.locationInWindow, from: nil)
        return CGPoint(x: max(0,min(bounds.width,p.x)), y: max(0,min(bounds.height,p.y)))
    }
    override func mouseDown(with event: NSEvent) {
        anchor = point(event)
        selection = CGRect(origin: anchor, size: .zero)
        needsDisplay = true
    }
    override func mouseDragged(with event: NSEvent) {
        let p = point(event)
        selection = CGRect(x: min(anchor.x,p.x), y: min(anchor.y,p.y),
                           width: abs(p.x-anchor.x), height: abs(p.y-anchor.y)).integral.intersection(bounds)
        needsDisplay = true
    }
    override func mouseUp(with event: NSEvent) {
        mouseDragged(with: event)
        if selection.width >= 16 && selection.height >= 16 { NSApp.stopModal(withCode: .OK) }
    }
    override func keyDown(with event: NSEvent) {
        if event.keyCode == 53 { NSApp.abortModal() } else { super.keyDown(with: event) }
    }
    override func draw(_ dirtyRect: NSRect) {
        let shade = NSBezierPath(rect: bounds)
        shade.appendRect(selection)
        shade.windingRule = .evenOdd
        NSColor.black.withAlphaComponent(0.42).setFill()
        shade.fill()
        NSColor.systemMint.setStroke()
        NSBezierPath(rect: selection).stroke()
        ("拖动选择录制区域，松开开始 · Esc 取消" as NSString).draw(at: CGPoint(x: 24, y: 24),
            withAttributes: [.foregroundColor: NSColor.white, .backgroundColor: NSColor.black,
                             .font: NSFont.systemFont(ofSize: 18)])
    }
}

@MainActor
func selectCaptureTarget(mode: String, content: SCShareableContent, stopped: @escaping () -> Bool) throws -> CaptureTarget {
    guard let display = content.displays.first(where: { $0.displayID == CGMainDisplayID() }) else {
        throw RecordingError("找不到主显示器")
    }
    let helperApps = content.applications.filter { $0.processID == ProcessInfo.processInfo.processIdentifier }
    let full = SCContentFilter(display: display, excludingApplications: helperApps, exceptingWindows: [])
    if mode == "screen" { return CaptureTarget(filter: full, size: display.frame.size, region: nil, screenBounds: display.frame) }
    let app = NSApplication.shared
    app.setActivationPolicy(.accessory)
    app.activate(ignoringOtherApps: true)
    // Also dismiss a picker if Stop is clicked in the editor or its pipe closes.
    let timer = Timer(timeInterval: 0.15, repeats: true) { _ in
        if stopped() { NSApp.abortModal() }
    }
    RunLoop.main.add(timer, forMode: .modalPanel)
    defer { timer.invalidate() }
    if mode == "window" {
        let windows = content.windows.filter { $0.windowLayer == 0 && $0.frame.width >= 16 && $0.frame.height >= 16 && $0.owningApplication != nil }
        guard !windows.isEmpty else { throw RecordingError("没有可录制的窗口") }
        let popup = NSPopUpButton(frame: NSRect(x: 0,y: 0,width: 380,height: 28))
        for w in windows {
            let name = w.owningApplication?.applicationName ?? ""
            popup.menu?.addItem(withTitle: "\(name) · \(w.title ?? "")  (#\(w.windowID))", action: nil, keyEquivalent: "")
        }
        popup.selectItem(at: 0)
        let alert = NSAlert()
        alert.messageText = "选择录制窗口"
        alert.accessoryView = popup
        alert.addButton(withTitle: "录制此窗口")
        alert.addButton(withTitle: "取消").keyEquivalent = "\u{1b}"
        guard alert.runModal() == .alertFirstButtonReturn, !stopped(), windows.indices.contains(popup.indexOfSelectedItem) else { throw SelectionCancelled.cancelled }
        let w = windows[popup.indexOfSelectedItem]
        return CaptureTarget(filter: SCContentFilter(desktopIndependentWindow: w), size: w.frame.size, region: nil, screenBounds: w.frame, windowID: w.windowID)
    }
    guard mode == "region", let screen = NSScreen.screens.first(where: {
        ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == display.displayID
    }) else { throw RecordingError("无法选择屏幕区域") }
    return try selectRegion(screen: screen, bounds: display.frame, filter: full, stopped: stopped)
}

@MainActor
func selectRegion(screen: NSScreen, bounds: CGRect, filter: SCContentFilter, stopped: @escaping () -> Bool) throws -> CaptureTarget {
    let app = NSApplication.shared
    app.activate(ignoringOtherApps: true)
    let timer = Timer(timeInterval: 0.15, repeats: true) { _ in
        if stopped() { NSApp.abortModal() }
    }
    RunLoop.main.add(timer, forMode: .modalPanel)
    defer { timer.invalidate() }
    let panel = SelectionPanel(contentRect: screen.frame, styleMask: [.borderless], backing: .buffered, defer: false)
    panel.isOpaque = false
    panel.backgroundColor = .clear
    panel.level = .screenSaver
    panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
    let view = RegionView(frame: CGRect(origin: .zero, size: screen.frame.size))
    panel.contentView = view
    panel.makeKeyAndOrderFront(nil)
    panel.makeFirstResponder(view)
    defer { panel.orderOut(nil) }
    guard app.runModal(for: panel) == .OK, !stopped() else { throw SelectionCancelled.cancelled }
    return CaptureTarget(filter: filter, size: view.selection.size, region: view.selection,
                         screenBounds: view.selection.offsetBy(dx: bounds.minX, dy: bounds.minY))
}
