import AVFoundation
import CoreImage
import ScreenCaptureKit

struct RecordingError: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

struct CameraStyle {
    let shape: String
    let scale: CGFloat
    init(shape: String, size: String) throws {
        guard ["rectangle","circle","square","rounded"].contains(shape),
              let scale = ["small":CGFloat(0.17),"medium":0.24,"large":0.34][size] else {
            throw RecordingError("无效的摄像头样式")
        }
        self.shape = shape
        self.scale = scale
    }

    func box(in canvas: CGRect, camera: CGSize, position: CGPoint? = nil) -> CGRect {
        let margin = min(24, max(1, min(canvas.width, canvas.height) * 0.025))
        let ratio = shape == "rectangle" ? camera.width / camera.height : 1
        let width = min(canvas.width * scale, canvas.height * scale * ratio)
        let height = width / ratio
        let travelX = canvas.width - width, travelY = canvas.height - height
        let x = position.map { min(1, max(0, $0.x)) * travelX } ?? max(0, travelX - margin)
        let y = position.map { min(1, max(0, $0.y)) * travelY } ?? min(margin, travelY)
        return CGRect(x: canvas.minX + x, y: canvas.minY + y, width: width, height: height)
    }

    func radius(for box: CGRect) -> CGFloat {
        switch shape {
        case "circle": return box.width / 2
        case "rounded": return box.width * 0.19
        default: return 0
        }
    }

}

// All mutable sample and writer state belongs to queue.
final class Recorder: NSObject, SCStreamOutput, SCStreamDelegate,
    AVCaptureVideoDataOutputSampleBufferDelegate, AVCaptureAudioDataOutputSampleBufferDelegate {
    let queue = DispatchQueue(label: "omnicut.capture")
    private let context = CIContext(options: [.cacheIntermediates: false])
    private let session = AVCaptureSession()
    private var cameraPosition: CGPoint?
    private var previewNeedsUpdate = false

    func moveCamera(to position: CGPoint) {
        queue.sync { cameraPosition = position }
    }

    func previewFrame() -> (CGImage, CGRect)? {
        queue.sync {
            guard previewNeedsUpdate, let cameraFrame else { return nil }
            previewNeedsUpdate = false
            let camera = CIImage(cvPixelBuffer: cameraFrame)
            let box = style.box(in: canvas, camera: camera.extent.size, position: cameraPosition)
            let local = CGRect(origin: .zero, size: CGSize(width: ceil(box.width), height: ceil(box.height)))
            let overlay = Self.cameraPicture(camera, in: local, style: style)
            guard let image = context.createCGImage(overlay, from: local, format: .RGBA8, colorSpace: colorSpace) else { return nil }
            return (image, box)
        }
    }
    private var stream: SCStream?
    private var screenFrame: CVPixelBuffer?
    private var cameraFrame: CVPixelBuffer?
    private var failure: Error?
    private let writer: AVAssetWriter
    private let video: AVAssetWriterInput
    private let audio: AVAssetWriterInput?
    private let pixels: AVAssetWriterInputPixelBufferAdaptor
    private var clock = CMClockGetHostTimeClock()
    private var receivedMic = false
    private var origin: CMTime?
    private let canvas: CGRect
    private var pointerTarget: CaptureTarget?
    private var windowFrameOnScreen: CGRect?
    private var ray = MouseRay()
    private var showRay = false
    private var lastClickCount: UInt32?
    private var zoom = ClickZoom()
    private let camera: Bool
    private let style: CameraStyle
    private let colorSpace = CGColorSpace(name: CGColorSpace.sRGB)!

    init(url: URL, size: CGSize, camera: Bool, microphone: Bool, style: CameraStyle) throws {
        self.camera = camera
        self.style = style
        canvas = CGRect(origin: .zero, size: size)
        writer = try AVAssetWriter(url: url, fileType: .mp4)
        video = AVAssetWriterInput(mediaType: .video, outputSettings: [
            AVVideoCodecKey: AVVideoCodecType.h264,
            AVVideoWidthKey: Int(size.width), AVVideoHeightKey: Int(size.height),
            AVVideoCompressionPropertiesKey: [AVVideoAverageBitRateKey: 8_000_000,
                                               AVVideoExpectedSourceFrameRateKey: 30]])
        video.expectsMediaDataInRealTime = true
        pixels = AVAssetWriterInputPixelBufferAdaptor(assetWriterInput: video, sourcePixelBufferAttributes: [
            kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_32BGRA,
            kCVPixelBufferWidthKey as String: Int(size.width), kCVPixelBufferHeightKey as String: Int(size.height),
            kCVPixelBufferIOSurfacePropertiesKey as String: [:] as [String: Any]])
        audio = microphone ? AVAssetWriterInput(mediaType: .audio, outputSettings: [
            AVFormatIDKey: kAudioFormatMPEG4AAC, AVSampleRateKey: 48000,
            AVNumberOfChannelsKey: 1, AVEncoderBitRateKey: 96000]) : nil
        super.init()
        guard writer.canAdd(video) else { throw RecordingError("无法初始化 H.264 编码器") }
        writer.add(video)
        if let audio {
            audio.expectsMediaDataInRealTime = true
            guard writer.canAdd(audio) else { throw RecordingError("无法初始化麦克风音轨") }
            writer.add(audio)
        }
    }

    private func addDevice(_ type: AVMediaType, output: AVCaptureOutput) async throws {
        let name = type == .video ? "摄像头" : "麦克风"
        guard await AVCaptureDevice.requestAccess(for: type) else {
            throw RecordingError("请在系统设置的「隐私与安全性」中允许使用" + name)
        }
        guard let device = AVCaptureDevice.default(for: type) else { throw RecordingError("未找到" + name) }
        let input = try AVCaptureDeviceInput(device: device)
        guard session.canAddInput(input) else { throw RecordingError("无法打开" + name) }
        session.addInput(input)
        guard session.canAddOutput(output) else { throw RecordingError("无法读取" + name) }
        session.addOutput(output)
    }

    func start(target: CaptureTarget, mouseRay: Bool, clickZoom: Bool) async throws {
        if mouseRay || clickZoom { pointerTarget = target }
        showRay = mouseRay
        if camera {
            let output = AVCaptureVideoDataOutput()
            output.alwaysDiscardsLateVideoFrames = true
            output.setSampleBufferDelegate(self, queue: queue)
            try await addDevice(.video, output: output)
        }
        if audio != nil {
            let output = AVCaptureAudioDataOutput()
            output.setSampleBufferDelegate(self, queue: queue)
            try await addDevice(.audio, output: output)
        }
        if camera || audio != nil {
            session.startRunning()
            if let sourceClock = session.synchronizationClock { clock = sourceClock }
        }
        let config = SCStreamConfiguration()
        config.width = Int(canvas.width)
        config.height = Int(canvas.height)
        config.pixelFormat = kCVPixelFormatType_32BGRA
        config.showsCursor = true
        var isWindow = target.windowID != nil
        if #available(macOS 14, *) { isWindow = target.filter.style == .window }
        if pointerTarget != nil && isWindow {
            config.scalesToFit = true
            if #available(macOS 14.0, *) { config.ignoreShadowsSingleWindow = true }
        }
        config.minimumFrameInterval = CMTime(value: 1, timescale: 30)
        if let region = target.region { config.sourceRect = region }
        let stream = SCStream(filter: target.filter,
                              configuration: config, delegate: self)
        self.stream = stream
        try stream.addStreamOutput(self, type: .screen, sampleHandlerQueue: queue)
        try await stream.startCapture()
        if clickZoom {
            lastClickCount = CGEventSource.counterForEventType(.combinedSessionState, eventType: .leftMouseDown)
        }
    }

    func stream(_ stream: SCStream, didStopWithError error: Error) {
        queue.async { self.failure = error }
    }
    func stream(_ stream: SCStream, didOutputSampleBuffer sample: CMSampleBuffer, of type: SCStreamOutputType) {
        guard type == .screen, sample.isValid,
              let info = (CMSampleBufferGetSampleAttachmentsArray(sample, createIfNecessary: false)
                             as? [[SCStreamFrameInfo: Any]])?.first,
              info[.status] as? Int == SCFrameStatus.complete.rawValue,
              let frame = sample.imageBuffer else { return }
        if #available(macOS 14, *), pointerTarget?.filter.style == .window,
           let rect = info[.screenRect] as? CGRect, !rect.isEmpty {
            windowFrameOnScreen = rect
        }
        screenFrame = frame
    }
    func captureOutput(_ output: AVCaptureOutput, didOutput sample: CMSampleBuffer, from connection: AVCaptureConnection) {
        if output is AVCaptureVideoDataOutput {
            cameraFrame = sample.imageBuffer
            previewNeedsUpdate = true
        } else if let audio {
            receivedMic = true
            if let origin, audio.isReadyForMoreMediaData,
               sample.presentationTimeStamp >= origin, !audio.append(sample) {
                failure = writer.error ?? RecordingError("麦克风音轨写入失败")
            }
        }
    }

    static func compose(screen: CIImage, camera: CIImage?, canvas: CGRect, style: CameraStyle, position: CGPoint? = nil) -> CIImage {
        let background = screen.transformed(by: CGAffineTransform(scaleX: canvas.width / screen.extent.width,
                                                                 y: canvas.height / screen.extent.height))
        guard let camera else { return background }
        let box = style.box(in: canvas, camera: camera.extent.size, position: position)
        return cameraPicture(camera, in: box, style: style).composited(over: background)
    }

    static func cameraPicture(_ camera: CIImage, in box: CGRect, style: CameraStyle) -> CIImage {
        let width = box.width, height = box.height
        let scale = max(width/camera.extent.width, height/camera.extent.height)
        let scaled = camera.transformed(by: CGAffineTransform(scaleX: scale, y: scale))
        let picture = scaled.transformed(by: CGAffineTransform(translationX: box.midX-scaled.extent.midX,
                                                                y: box.midY-scaled.extent.midY)).cropped(to: box)
        if style.shape == "circle" || style.shape == "rounded" {
            let radius = style.radius(for: box)
            let mask = CIFilter(name: "CIRoundedRectangleGenerator", parameters: [
                "inputExtent": CIVector(cgRect: box), "inputRadius": radius, "inputColor": CIColor.white
            ])!.outputImage!
            return picture.applyingFilter("CIBlendWithAlphaMask", parameters: [
                kCIInputBackgroundImageKey: CIImage(color: .clear).cropped(to: box), kCIInputMaskImageKey: mask
            ]).cropped(to: box)
        }
        return picture
    }

    // Repeat the last screen frame when only the camera changes on a static desktop.
    func tick() throws -> Bool {
        try queue.sync {
            if let failure { throw failure }
            guard let screenFrame, !camera || cameraFrame != nil, audio == nil || receivedMic else { return false }
            return try writeFrame(screenFrame, cameraFrame)
        }
    }

    // Called serially on the sample queue, in the same clock domain as microphone samples.
    @discardableResult func writeFrame(_ screenFrame: CVPixelBuffer, _ cameraFrame: CVPixelBuffer?) throws -> Bool {
        let time = CMClockGetTime(clock)
        if origin == nil {
            guard writer.startWriting() else { throw writer.error ?? RecordingError("无法创建录屏") }
            writer.startSession(atSourceTime: time)
            origin = time
        }
        guard video.isReadyForMoreMediaData else {
            if let error = writer.error { throw error }
            return false
        }
        var buffer: CVPixelBuffer?
        guard let pool = pixels.pixelBufferPool,
              CVPixelBufferPoolCreatePixelBuffer(nil, pool, &buffer) == kCVReturnSuccess,
              let buffer else { throw RecordingError("无法分配录屏画面") }
        var screen = CIImage(cvPixelBuffer: screenFrame)
        if let target = pointerTarget {
            let point = (windowFrameOnScreen ?? target.pointerBounds()).flatMap { bounds in
                CGEvent(source: nil).flatMap { MouseRay.map($0.location, from: bounds, to: canvas) }
            }
            let now = ProcessInfo.processInfo.systemUptime
            if showRay, let overlay = ray.image(at: point, time: now, canvas: canvas) {
                screen = overlay.composited(over: screen).cropped(to: canvas)
            }
            if let previous = lastClickCount {
                let count = CGEventSource.counterForEventType(.combinedSessionState, eventType: .leftMouseDown)
                if previous != count, let point { zoom.click(at: point, time: now, canvas: canvas) }
                lastClickCount = count
                screen = zoom.apply(to: screen, time: now, canvas: canvas)
            }
        }
        let frame = Self.compose(screen: screen,
                                 camera: cameraFrame.map { CIImage(cvPixelBuffer: $0) }, canvas: canvas, style: style, position: cameraPosition)
        context.render(frame, to: buffer, bounds: canvas, colorSpace: colorSpace)
        guard pixels.append(buffer, withPresentationTime: time) else {
            throw writer.error ?? RecordingError("录屏画面写入失败")
        }
        return true
    }

    func finish() async throws {
        try? await stream?.stopCapture()
        if session.isRunning { session.stopRunning() }
        let started = queue.sync {
            guard origin != nil else { return false }
            origin = nil
            writer.endSession(atSourceTime: CMClockGetTime(clock))
            video.markAsFinished()
            audio?.markAsFinished()
            return true
        }
        guard started else { throw RecordingError("没有收到可保存的录屏画面") }
        await writer.finishWriting()
        guard writer.status == .completed else { throw writer.error ?? RecordingError("保存录屏失败") }
    }
}
