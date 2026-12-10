import AppKit
import AVFoundation
import ScreenCaptureKit

@main struct CaptureMain {
    @MainActor static func main() {
        let app = NSApplication.shared
        app.setActivationPolicy(.accessory)
        // This helper is launched by the editor with a pipe, not by Finder.
        // Let AppKit own event dispatch while capture tasks suspend between frames.
        let activity = ProcessInfo.processInfo.beginActivity(options: [.userInitiated, .automaticTerminationDisabled],
                                                             reason: "录屏")
        Task { @MainActor in
            let code = await record()
            ProcessInfo.processInfo.endActivity(activity)
            exit(code)
        }
        app.run()
    }

    @MainActor private static func record() async -> Int32 {
        do {
            let args = CommandLine.arguments
            guard (7...9).contains(args.count) else { throw RecordingError("缺少录屏参数") }
            let lock = DispatchQueue(label: "omnicut.stop")
            var stopped = false
            DispatchQueue.global().async {
                _ = readLine()
                lock.sync { stopped = true }
            }
            let style = try CameraStyle(shape: args[5], size: args[6])
            let preview = args[2] == "on" ? CameraPreview(style: style) : nil
            defer { preview?.close() }
            let target = try await recordingTarget(mode: args[4], previewID: preview?.windowID, stopped: { lock.sync { stopped } })
            let w = target.size.width, h = target.size.height
            let scale = min(1, 1920 / max(w,h))
            let size = CGSize(width: max(2, floor(w*scale/2)*2), height: max(2, floor(h*scale/2)*2))
            let recorder = try Recorder(url: URL(fileURLWithPath: args[1]), size: size,
                                        camera: args[2] == "on", microphone: args[3] == "on",
                                        style: style)
            try await recorder.start(target: target, mouseRay: args.count >= 8 && args[7] == "on",
                                     clickZoom: args.count == 9 && args[8] == "on")
            var recordingStart: TimeInterval?
            var lastSecond = 0
            var ready = false
            let deadline = ProcessInfo.processInfo.systemUptime + 12
            do {
                while !lock.sync(execute: { stopped }) {
                    if try recorder.tick(), !ready {
                        ready = true
                        recordingStart = ProcessInfo.processInfo.systemUptime
                        print("ready")
                        fflush(stdout)
                    }
                    if ready, let preview {
                        if let (image, box) = recorder.previewFrame() {
                            preview.display(image, box: box, bounds: target.screenBounds, outputSize: size,
                                            moved: recorder.moveCamera)
                        }
                    }
                    if let recordingStart {
                        let elapsed = Int(ProcessInfo.processInfo.systemUptime - recordingStart)
                        if elapsed > lastSecond { print("elapsed \(elapsed)"); fflush(stdout); lastSecond = elapsed }
                    }
                    if !ready && ProcessInfo.processInfo.systemUptime > deadline {
                        throw RecordingError("未收到采集数据，请检查录屏权限以及所选摄像头、麦克风是否可用")
                    }
                    try await Task.sleep(nanoseconds: 33_333_333)
                }
            } catch {
                try? await recorder.finish()
                throw error
            }
            try await recorder.finish()
            return 0
        } catch SelectionCancelled.cancelled {
            return 2
        } catch {
            FileHandle.standardError.write(Data((error.localizedDescription + "\n").utf8))
            return 1
        }
    }
}
