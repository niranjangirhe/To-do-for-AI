// Turns one of the drawings beside this file into a PNG:
//   swift apps/mac/Icon/draw-icon.swift <size> <in.svg> <out.png> [<size> <in.svg> <out.png> …]
// icon.svg gets the soft shadow Mac icons have. scripts/make-icon.sh runs this.
import AppKit

var args = Array(CommandLine.arguments.dropFirst())
while args.count >= 3 {
    let size = Int(args[0])!, svg = args[1], out = args[2]
    args.removeFirst(3)
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size,
                               bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                               colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    let context = NSGraphicsContext(bitmapImageRep: rep)!
    context.imageInterpolation = .high
    NSGraphicsContext.current = context
    if svg.hasSuffix("/icon.svg") {
        let s = CGFloat(size) / 1024
        context.cgContext.setShadow(offset: CGSize(width: 0, height: -12 * s), blur: 28 * s,
                                    color: NSColor.black.withAlphaComponent(0.28).cgColor)
        context.cgContext.beginTransparencyLayer(auxiliaryInfo: nil)
    }
    guard let image = NSImage(contentsOfFile: svg) else { fatalError("can't read \(svg)") }
    image.draw(in: NSRect(x: 0, y: 0, width: size, height: size))
    if svg.hasSuffix("/icon.svg") { context.cgContext.endTransparencyLayer() }
    try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: out))
}
