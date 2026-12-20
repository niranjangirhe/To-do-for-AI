// Draws the app icon (1024×1024 PNG) in the marketing site's colours:
//   swift apps/mac/Icon/draw-icon.swift out.png
// scripts/make-icon.sh turns it into AppIcon.icns.
import AppKit

let size: CGFloat = 1024
let out = CommandLine.arguments.count > 1 ? CommandLine.arguments[1] : "icon.png"

func color(_ hex: UInt32, _ a: CGFloat = 1) -> NSColor {
    NSColor(srgbRed: CGFloat((hex >> 16) & 0xff) / 255, green: CGFloat((hex >> 8) & 0xff) / 255,
            blue: CGFloat(hex & 0xff) / 255, alpha: a)
}
let paper = color(0xfffdf8), paper2 = color(0xf3eee2), ink = color(0x26231f)
let accent = color(0x3f9d6c), accentDark = color(0x1f5a3c), line = color(0xd9d2c3)

let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(size), pixelsHigh: Int(size),
                           bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                           colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
let ctx = NSGraphicsContext.current!.cgContext

// macOS icon grid: an 824×824 rounded square centred on the canvas.
let tile = NSRect(x: 100, y: 100, width: 824, height: 824)
let tilePath = NSBezierPath(roundedRect: tile, xRadius: 185, yRadius: 185)

// Drop shadow under the tile.
ctx.saveGState()
ctx.setShadow(offset: CGSize(width: 0, height: -12), blur: 28, color: NSColor.black.withAlphaComponent(0.28).cgColor)
paper.setFill(); tilePath.fill()
ctx.restoreGState()

// Paper with a soft top-to-bottom gradient and a thin ink edge.
NSGradient(starting: paper, ending: paper2)!.draw(in: tilePath, angle: -90)
ink.withAlphaComponent(0.85).setStroke()
let edge = NSBezierPath(roundedRect: tile.insetBy(dx: 9, dy: 9), xRadius: 177, yRadius: 177)
edge.lineWidth = 18; edge.stroke()

// Two list lines on the right.
line.setStroke()
for y in [604.0, 452.0] {
    let p = NSBezierPath(); p.move(to: NSPoint(x: 620, y: y)); p.line(to: NSPoint(x: 800, y: y))
    p.lineWidth = 44; p.lineCapStyle = .round; p.stroke()
}
let short = NSBezierPath(); short.move(to: NSPoint(x: 620, y: 300)); short.line(to: NSPoint(x: 720, y: 300))
short.lineWidth = 44; short.lineCapStyle = .round; short.stroke()

// The check, as in the favicon: dark under-stroke for depth, green on top.
func check() -> NSBezierPath {
    let p = NSBezierPath()
    p.move(to: NSPoint(x: 230, y: 500)); p.line(to: NSPoint(x: 345, y: 385)); p.line(to: NSPoint(x: 555, y: 640))
    p.lineCapStyle = .round; p.lineJoinStyle = .round
    return p
}
ctx.saveGState(); ctx.translateBy(x: 0, y: -10)
let under = check(); under.lineWidth = 96; accentDark.setStroke(); under.stroke()
ctx.restoreGState()
let top = check(); top.lineWidth = 96; accent.setStroke(); top.stroke()

// A four-point sparkle (the "AI") at the top right.
func sparkle(cx: CGFloat, cy: CGFloat, r: CGFloat) -> NSBezierPath {
    let p = NSBezierPath(); let k = r * 0.22
    p.move(to: NSPoint(x: cx, y: cy + r))
    p.curve(to: NSPoint(x: cx + r, y: cy), controlPoint1: NSPoint(x: cx + k, y: cy + k), controlPoint2: NSPoint(x: cx + k, y: cy + k))
    p.curve(to: NSPoint(x: cx, y: cy - r), controlPoint1: NSPoint(x: cx + k, y: cy - k), controlPoint2: NSPoint(x: cx + k, y: cy - k))
    p.curve(to: NSPoint(x: cx - r, y: cy), controlPoint1: NSPoint(x: cx - k, y: cy - k), controlPoint2: NSPoint(x: cx - k, y: cy - k))
    p.curve(to: NSPoint(x: cx, y: cy + r), controlPoint1: NSPoint(x: cx - k, y: cy + k), controlPoint2: NSPoint(x: cx - k, y: cy + k))
    p.close(); return p
}
accent.setFill(); sparkle(cx: 744, cy: 770, r: 70).fill()
accent.withAlphaComponent(0.7).setFill(); sparkle(cx: 832, cy: 690, r: 34).fill()

NSGraphicsContext.current = nil
try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: out))
print(out)
