import AppKit

private final class CameraPictureView: NSView {
    let style: CameraStyle
    init(style: CameraStyle) {
        self.style = style
        super.init(frame: .zero)
    }
    required init?(coder: NSCoder) { return nil }

    var picture: CGImage?
    var moved: ((CGPoint) -> Void)?
    private var grabOffset = CGPoint.zero
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
    override var isOpaque: Bool { false }

    override func draw(_ dirtyRect: NSRect) {
        guard let ctx = NSGraphicsContext.current?.cgContext else { return }
        ctx.clear(bounds)
        guard let picture else { return }
        ctx.saveGState()
        defer { ctx.restoreGState() }
        switch style.shape {
        case "circle":
            ctx.addEllipse(in: bounds)
            ctx.clip()
        case "rounded":
            let radius = style.radius(for: bounds)
            ctx.addPath(CGPath(roundedRect: bounds, cornerWidth: radius, cornerHeight: radius, transform: nil))
            ctx.clip()
        default: break
        }
        ctx.draw(picture, in: bounds)
    }

    override func mouseDown(with event: NSEvent) {
        grabOffset = event.locationInWindow
    }

    override func mouseDragged(with event: NSEvent) {
        guard let window else { return }
        let cursor = window.convertPoint(toScreen: event.locationInWindow)
        moved?(CGPoint(x: cursor.x - grabOffset.x, y: cursor.y - grabOffset.y))
    }
}

@MainActor
final class CameraPreview {
    private let panel: NSPanel
    private let view: CameraPictureView
    var windowID: CGWindowID? { CGWindowID(exactly: panel.windowNumber) }

    init(style: CameraStyle) {
        _ = NSApplication.shared
        view = CameraPictureView(style: style)
        panel = NSPanel(contentRect: CGRect(x: 0, y: 0, width: 16, height: 16),
                        styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        panel.isReleasedWhenClosed = false
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = false
        panel.level = .floating
        panel.hidesOnDeactivate = false
        panel.sharingType = .none
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .ignoresCycle]
        panel.contentView = view
    }

    func display(_ image: CGImage, box: CGRect, bounds: CGRect, outputSize: CGSize, moved: @escaping (CGPoint) -> Void) {
        guard let primary = NSScreen.screens.first else { return }
        let origin = CGPoint(x: bounds.minX, y: primary.frame.maxY - bounds.maxY)
        let sx = bounds.width / outputSize.width, sy = bounds.height / outputSize.height
        let frame = CGRect(x: origin.x + box.minX * sx, y: origin.y + box.minY * sy,
                           width: box.width * sx, height: box.height * sy)
        if frame != panel.frame { panel.setFrame(frame, display: false) }
        view.moved = { [weak panel] requested in
            let dx = max(0, bounds.width - frame.width), dy = max(0, bounds.height - frame.height)
            let x = min(dx, max(0, requested.x - origin.x)), y = min(dy, max(0, requested.y - origin.y))
            panel?.setFrameOrigin(CGPoint(x: origin.x + x, y: origin.y + y))
            moved(CGPoint(x: dx > 0 ? x/dx : 0, y: dy > 0 ? y/dy : 0))
        }
        view.picture = image
        view.needsDisplay = true
        if !panel.isVisible { panel.orderFrontRegardless() }
        view.displayIfNeeded()
    }

    func close() {
        view.moved = nil
        panel.orderOut(nil)
        panel.close()
    }
}
