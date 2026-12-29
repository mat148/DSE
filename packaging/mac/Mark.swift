import AppKit

// The same icon generator handles the retina and small Finder sizes.
func roomMark(_ rect: NSRect) {
  let unit = rect.width / 40
  func paint(_ x: Int, _ y: Int, _ w: Int, _ h: Int, _ hex: Int, round: CGFloat = 0) {
    NSColor(srgbRed: CGFloat(hex >> 16) / 255, green: CGFloat(hex >> 8 & 255) / 255,
      blue: CGFloat(hex & 255) / 255, alpha: 1).setFill()
    let box = NSRect(x: rect.minX + CGFloat(x) * unit, y: rect.minY + CGFloat(y) * unit,
      width: CGFloat(w) * unit, height: CGFloat(h) * unit)
    NSBezierPath(roundedRect: box, xRadius: round * unit, yRadius: round * unit).fill()
  }
  paint(0, 0, 40, 40, 0x1b3442, round: 9)
  paint(3, 3, 34, 34, 0x126953, round: 7)
  for i in 0..<3 { paint(7 + 9*i, 7 + 9*i, 8, 8, 0xffce7b) }
}
