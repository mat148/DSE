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
  guard args.contains("--content-preview") else { return try manager() }
  let trial = home.appendingPathComponent("Library/Application Support/CrossOver/Bottles/DSEContent/drive_c/ContentGame")
  let profile = install.appendingPathComponent("ContentPreview")
  guard files.fileExists(atPath: profile.appendingPathComponent("Mods").path),
        files.fileExists(atPath: trial.deletingLastPathComponent().appendingPathComponent("ContentBase/game/itemDB.xml").path)
  else { throw SetupError("The isolated content test profile is not installed.") }
  for path in [trial, profile, trial.deletingLastPathComponent().appendingPathComponent("ContentBase"), trial.appendingPathComponent("expansion3/game"), trial.appendingPathComponent("expansion3/items"), trial.deletingLastPathComponent().appendingPathComponent("users/crossover/Documents/Gaslamp Games/Dungeons of Dredmor")] {
    guard path.resolvingSymlinksInPath().path == path.path else { throw SetupError("Unexpected preview profile link.") }
  }
  try manager(preview: true)
}
