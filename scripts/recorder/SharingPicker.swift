import AppKit
import ScreenCaptureKit

@MainActor
func recordingTarget(mode: String, previewID: CGWindowID? = nil, stopped: @escaping () -> Bool) async throws -> CaptureTarget {
    if #available(macOS 14, *) {
        let app = NSApplication.shared
        app.setActivationPolicy(.accessory)
        app.activate(ignoringOtherApps: true)
        let selection = SharingSelection()
        let filter = try await selection.choose(window: mode == "window", previewID: previewID, stopped: stopped)
        guard !stopped() else { throw SelectionCancelled.cancelled }

        var bounds = filter.contentRect
        var windowID: CGWindowID?
        var displayID: CGDirectDisplayID?
        if #available(macOS 15.2, *) {
            if mode == "window", let window = filter.includedWindows.first {
                bounds = window.frame
                windowID = window.windowID
            } else if let display = filter.includedDisplays.first {
                bounds = display.frame
                displayID = display.displayID
            }
        }
        guard !bounds.isEmpty else { throw RecordingError("所选录制范围为空，请重新选择") }
        if mode == "region" {
            guard let screen = NSScreen.screens.first(where: { screen in
                guard let id = screen.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber else { return false }
                return displayID.map { id.uint32Value == $0 } ?? (CGDisplayBounds(id.uint32Value) == bounds)
            }) else { throw RecordingError("无法定位所选显示器，请重新选择") }
            return try selectRegion(screen: screen, bounds: bounds, filter: filter, stopped: stopped)
        }
        return CaptureTarget(filter: filter, size: bounds.size, region: nil, screenBounds: bounds, windowID: windowID)
    }

    if !CGPreflightScreenCaptureAccess() {
        let defaults = UserDefaults.standard
        let requested = "didRequestLegacyScreenRecordingAccess"
        let firstRequest = !defaults.bool(forKey: requested)
        if firstRequest { defaults.set(true, forKey: requested) }
        guard firstRequest && CGRequestScreenCaptureAccess() else {
            throw RecordingError("请在系统设置 → 隐私与安全性 → 屏幕录制中开启 omnicut，然后退出并重新打开应用")
        }
    }
    let content = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
    return try selectCaptureTarget(mode: mode, content: content, stopped: stopped)
}

@available(macOS 14, *)
private final class SharingSelection: NSObject, SCContentSharingPickerObserver {
    @MainActor private var pending: CheckedContinuation<SCContentFilter, Error>?

    @MainActor func choose(window: Bool, previewID: CGWindowID?, stopped: @escaping () -> Bool) async throws -> SCContentFilter {
        let picker = SCContentSharingPicker.shared
        var config = SCContentSharingPickerConfiguration()
        config.allowedPickerModes = window ? .singleWindow : .singleDisplay
        config.allowsChangingSelectedContent = false
        if let previewID { config.excludedWindowIDs = [Int(previewID)] }
        picker.defaultConfiguration = config
        picker.add(self)
        defer { picker.remove(self) }
        picker.isActive = true
        let cancellation = Task { @MainActor in
            while !Task.isCancelled {
                if stopped() {
                    finish(.failure(SelectionCancelled.cancelled))
                    return
                }
                try? await Task.sleep(nanoseconds: 150_000_000)
            }
        }
        defer { cancellation.cancel() }
        return try await withCheckedThrowingContinuation { continuation in
            pending = continuation
            picker.present(using: window ? .window : .display)
        }
    }

    @MainActor private func finish(_ result: Result<SCContentFilter, Error>) {
        let continuation = pending
        pending = nil
        continuation?.resume(with: result)
    }

    func contentSharingPicker(_ picker: SCContentSharingPicker, didUpdateWith filter: SCContentFilter, for stream: SCStream?) {
        Task { @MainActor in finish(.success(filter)) }
    }
    func contentSharingPicker(_ picker: SCContentSharingPicker, didCancelFor stream: SCStream?) {
        Task { @MainActor in finish(.failure(SelectionCancelled.cancelled)) }
    }
    func contentSharingPickerStartDidFailWithError(_ error: Error) {
        Task { @MainActor in finish(.failure(error)) }
    }
}
