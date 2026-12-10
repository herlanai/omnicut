import CoreImage

struct MouseRay {
    private var samples: [(point: CGPoint, time: TimeInterval)] = []
    private let lifetime: TimeInterval = 0.28

    // Quartz global coordinates start at the top left. Core Image uses the bottom left.
    static func map(_ point: CGPoint, from source: CGRect, to canvas: CGRect) -> CGPoint? {
        guard !source.isEmpty, source.contains(point) else { return nil }
        let scale = min(canvas.width / source.width, canvas.height / source.height)
        return CGPoint(x: canvas.midX + (point.x - source.midX) * scale,
                       y: canvas.midY - (point.y - source.midY) * scale)
    }

    mutating func image(at point: CGPoint?, time: TimeInterval, canvas: CGRect) -> CIImage? {
        guard let point else {
            samples.removeAll(keepingCapacity: true)
            return nil
        }
        samples.removeAll { time - $0.time >= lifetime }
        samples.append((point, time))
        guard let first = samples.first, samples.contains(where: { $0.point != first.point }) else { return nil }

        let width = max(3, min(canvas.width, canvas.height) * 0.005)
        var bounds = CGRect(origin: first.point, size: .zero)
        for sample in samples { bounds = bounds.union(CGRect(origin: sample.point, size: .zero)) }
        bounds = bounds.insetBy(dx: -width, dy: -width).integral.intersection(canvas)
        guard !bounds.isEmpty, let ctx = CGContext(data: nil, width: Int(bounds.width), height: Int(bounds.height),
            bitsPerComponent: 8, bytesPerRow: 0, space: CGColorSpaceCreateDeviceRGB(),
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue) else { return nil }
        ctx.translateBy(x: -bounds.minX, y: -bounds.minY)
        ctx.setLineCap(.round)
        for (a, b) in zip(samples, samples.dropFirst()) where a.point != b.point {
            let strength = CGFloat(1 - (time - b.time) / lifetime)
            let stroke = width * (0.4 + 0.6 * strength)
            let segment = [a.point, b.point]
            ctx.setStrokeColor(red: 0.04, green: 0.15, blue: 0.13, alpha: 0.75 * strength)
            ctx.setLineWidth(stroke + 2)
            ctx.strokeLineSegments(between: segment)
            ctx.setStrokeColor(red: 0.22, green: 1, blue: 0.70, alpha: strength)
            ctx.setLineWidth(stroke)
            ctx.strokeLineSegments(between: segment)
        }
        return ctx.makeImage().map { CIImage(cgImage: $0).transformed(by:
            CGAffineTransform(translationX: bounds.minX, y: bounds.minY)) }
    }
}
