import AppKit

@main
struct DSEIcon {
  static func main() throws {
    let dest = URL(fileURLWithPath: CommandLine.arguments[1])
    try FileManager.default.createDirectory(at: dest, withIntermediateDirectories: false)
    for unit in [16, 32, 128, 256, 512] {
      for scale in [1, 2] {
        let side = unit * scale
        let size = NSSize(width: side, height: side)
        guard
          let rep = NSBitmapImageRep(
            bitmapDataPlanes: nil, pixelsWide: side, pixelsHigh: side, bitsPerSample: 8,
            samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
            bytesPerRow: 0, bitsPerPixel: 0),
          let context = NSGraphicsContext(bitmapImageRep: rep)
        else { throw CocoaError(.fileWriteUnknown) }
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = context
        roomMark(
          NSRect(origin: .zero, size: size).insetBy(dx: size.width * 0.08, dy: size.height * 0.08))
        context.flushGraphics()
        NSGraphicsContext.restoreGraphicsState()
        let name = "icon_\(unit)x\(unit)" + (scale == 1 ? "" : "@2x") + ".png"
        try rep.representation(using: .png, properties: [:])!.write(
          to: dest.appendingPathComponent(name))
      }
    }
  }
}
