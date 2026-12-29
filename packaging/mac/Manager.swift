import AppKit

let install = home.appendingPathComponent("Library/Application Support/DSE/Current")

func manager(checkOnly: Bool = false, preview: Bool = false) throws {
  let exe = install.appendingPathComponent("DSE.exe")
  guard files.isExecutableFile(atPath: wine.path),
        files.isReadableFile(atPath: exe.path),
        files.isReadableFile(atPath: install.appendingPathComponent("Mods").path) else {
    throw SetupError("Check CrossOver in ~/Applications and DSE.exe and Mods in \(install.path).")
  }
  if checkOnly { return }
  let task = Process()
  task.executableURL = wine
  task.currentDirectoryURL = install
  task.arguments = ["--bottle", preview ? "DSEContent" : "Steam", "--no-wait", exe.path, "--crossover"]
  if preview { task.arguments?.append("--content-preview") }
  let log = install.appendingPathComponent(preview ? "ContentPreview/launch.log" : "CrossOver-launch.log")
  try Data().write(to: log, options: .atomic)
  let writer = try FileHandle(forWritingTo: log)
  defer { try? writer.close() }
  task.standardInput = FileHandle.nullDevice
  task.standardOutput = writer
  task.standardError = writer
  try task.run()
  task.waitUntilExit()
  if task.terminationStatus != 0 { throw SetupError("Check \(log.path) for launch errors.") }
}

func openInstalledDSE() throws {
  let args = CommandLine.arguments
  if args.contains("--check") { return try manager(checkOnly: true) }
  let trial = home.appendingPathComponent("Library/Application Support/CrossOver/Bottles/DSEContent/drive_c/ContentGame")
  let profile = install.appendingPathComponent("ContentPreview")
  guard files.fileExists(atPath: profile.appendingPathComponent("Mods").path),
        files.fileExists(atPath: trial.deletingLastPathComponent().appendingPathComponent("ContentBase/game/itemDB.xml").path)
  else { return try manager() }
  for path in [trial, profile, trial.deletingLastPathComponent().appendingPathComponent("ContentBase"), trial.appendingPathComponent("expansion3/game"), trial.appendingPathComponent("expansion3/items"), trial.deletingLastPathComponent().appendingPathComponent("users/crossover/Documents/Gaslamp Games/Dungeons of Dredmor")] {
    guard path.resolvingSymlinksInPath().path == path.path else { throw SetupError("Unexpected preview profile link.") }
  }
  if args.contains("--content-preview") { return try manager(preview: true) }
  NSApplication.shared.setActivationPolicy(.accessory)
  let alert = NSAlert()
  alert.messageText = "Dredmor Script Extender"
  alert.informativeText = "Content test uses an isolated offline game. Enable trusted mods, choose Launch game, then Start DSE at the main menu. Steam saves stay separate."
  alert.addButton(withTitle: "Open DSE for Steam")
  alert.addButton(withTitle: "Content test")
  alert.addButton(withTitle: "Steam mods folder")
  alert.addButton(withTitle: "Content mods folder")
  alert.addButton(withTitle: "Cancel").keyEquivalent = "\u{1b}"
  NSApp.activate(ignoringOtherApps: true)
  switch alert.runModal() {
  case .alertFirstButtonReturn: try manager()
  case .alertSecondButtonReturn: try manager(preview: true)
  case .alertThirdButtonReturn: NSWorkspace.shared.open(install.appendingPathComponent("Mods"))
  case NSApplication.ModalResponse(rawValue: 1003): NSWorkspace.shared.open(profile.appendingPathComponent("Mods"))
  default: return
  }
}
