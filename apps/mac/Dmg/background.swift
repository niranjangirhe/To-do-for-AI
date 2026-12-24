// Draws the disk image's background: swift background.swift <out.tiff>
// Run by scripts/make-dmg-background.sh; the result is in the repository.
import AppKit

let size = NSSize(width: 640, height: 400)

func draw() {
    NSColor(srgbRed: 0.984, green: 0.973, blue: 0.945, alpha: 1).setFill()  // the website's paper
    NSRect(origin: .zero, size: size).fill()
    // From the app towards Applications, level with the middle of the icons.
    let green = NSColor(srgbRed: 0.122, green: 0.416, blue: 0.263, alpha: 1)
    let y: CGFloat = 400 - 180
    let arrow = NSBezierPath()
    arrow.lineWidth = 5
    arrow.lineCapStyle = .round
    arrow.lineJoinStyle = .round
    arrow.move(to: NSPoint(x: 276, y: y)); arrow.line(to: NSPoint(x: 364, y: y))
    arrow.move(to: NSPoint(x: 342, y: y + 20)); arrow.line(to: NSPoint(x: 364, y: y)); arrow.line(to: NSPoint(x: 342, y: y - 20))
    green.setStroke()
    arrow.stroke()

    let center = NSMutableParagraphStyle()
    center.alignment = .center
    ("Drag to Applications" as NSString).draw(
        in: NSRect(x: 0, y: 56, width: size.width, height: 30),
        withAttributes: [.font: NSFont.systemFont(ofSize: 19, weight: .semibold), .paragraphStyle: center,
                         .foregroundColor: NSColor(srgbRed: 0.149, green: 0.137, blue: 0.122, alpha: 1)])
}

// One picture in two sizes, so it is sharp on every display.
let reps = [1, 2].map { scale -> NSBitmapImageRep in
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(size.width) * scale, pixelsHigh: Int(size.height) * scale,
                               bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                               colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    rep.size = size
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    draw()
    NSGraphicsContext.restoreGraphicsState()
    return rep
}
let tiff = NSBitmapImageRep.representationOfImageReps(in: reps, using: .tiff, properties: [.compressionMethod: NSBitmapImageRep.TIFFCompression.lzw.rawValue])!
try tiff.write(to: URL(fileURLWithPath: CommandLine.arguments[1]))
