import CoreImage

struct ClickZoom {
    private var start = CGRect.zero
    private var focus = CGRect.zero
    private var clickedAt: TimeInterval?

    mutating func click(at point: CGPoint, time: TimeInterval, canvas: CGRect) {
        guard canvas.contains(point) else { return }
        start = viewport(at: time, canvas: canvas)
        let size = CGSize(width: canvas.width / 1.65, height: canvas.height / 1.65)
        focus = CGRect(x: min(max(canvas.minX, point.x - size.width / 2), canvas.maxX - size.width),
                       y: min(max(canvas.minY, point.y - size.height / 2), canvas.maxY - size.height),
                       width: size.width, height: size.height)
        clickedAt = time
    }

    func viewport(at time: TimeInterval, canvas: CGRect) -> CGRect {
        guard let clickedAt else { return canvas }
        let elapsed = max(0, time - clickedAt)
        if elapsed >= 2.5 { return canvas }
        if elapsed < 0.35 { return interpolate(start, focus, elapsed / 0.35) }
        if elapsed < 2 { return focus }
        return interpolate(focus, canvas, (elapsed - 2) / 0.5)
    }

    private func interpolate(_ a: CGRect, _ b: CGRect, _ progress: Double) -> CGRect {
        let t = CGFloat(progress * progress * (3 - 2 * progress))
        return CGRect(x: a.minX + (b.minX - a.minX) * t, y: a.minY + (b.minY - a.minY) * t,
                      width: a.width + (b.width - a.width) * t, height: a.height + (b.height - a.height) * t)
    }

    func apply(to image: CIImage, time: TimeInterval, canvas: CGRect) -> CIImage {
        let rect = viewport(at: time, canvas: canvas)
        guard rect != canvas else { return image }
        let scale = canvas.width / rect.width
        let transform = CGAffineTransform(a: scale, b: 0, c: 0, d: scale,
                                          tx: canvas.minX - rect.minX * scale, ty: canvas.minY - rect.minY * scale)
        return image.clampedToExtent().transformed(by: transform).cropped(to: canvas)
    }
}
