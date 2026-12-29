import CryptoKit
import AppKit

struct SetupError: LocalizedError {
  let description: String
  var errorDescription: String? { description }
  init(_ value: String) { description = value }
}

let files = FileManager.default
let home = files.homeDirectoryForCurrentUser
let wine = home.appendingPathComponent(
  "Applications/CrossOver.app/Contents/SharedSupport/CrossOver/bin/wine")
let install = home.appendingPathComponent("Library/Application Support/DSE/Current")

func manager(checkOnly: Bool = false) throws {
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
  task.arguments = ["--bottle", "Steam", "--no-wait", exe.path, "--crossover"]
  let log = install.appendingPathComponent("CrossOver-launch.log")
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

// Only the signed core is managed. The starter is an editable first-install copy.
func prepare(_ root: URL) throws {
  let core = Bundle.main.resourceURL!.appendingPathComponent("Core")
  let names = ["DSE.exe", "MODDING.md", "START HERE.txt", "Licenses/Go.txt",
               "Licenses/Notices.txt", "Licenses/golua.txt", "Licenses/x-image.txt", "Licenses/x-text.txt"]
  func safe(_ name: String) throws -> URL {
    let path = root.appendingPathComponent(name)
    if (try? files.destinationOfSymbolicLink(atPath: path.path)) != nil {
      throw SetupError("Unexpected symbolic link at " + path.path)
    }
    return path
  }
  for dir in ["", "Licenses", "Data", "Mods"] {
    try files.createDirectory(at: safe(dir), withIntermediateDirectories: true)
  }
  let manifest = try safe(".bundled.json")
  let prior = files.fileExists(atPath: manifest.path)
    ? try JSONDecoder().decode([String:String].self, from: Data(contentsOf: manifest)) : [:]
  var next = [String:String]()
  var changes = [(URL, Data)]()
  func digest(_ data: Data) -> String {
    SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
  }
  for name in names {
    let data = try Data(contentsOf: core.appendingPathComponent(name))
    let path = try safe(name)
    next[name] = digest(data)
    if files.fileExists(atPath: path.path) {
      let local = try Data(contentsOf: path)
      if local == data { continue }
      guard digest(local) == prior[name] else {
        throw SetupError("Local changes preserved. Move this file aside before updating " + path.path)
      }
    }
    changes.append((path, data))
  }
  for (path, data) in changes { try data.write(to: path, options: .atomic) }
  let marker = try safe(".starter-installed")
  let mods = try safe("Mods")
  if !files.fileExists(atPath: marker.path) {
    // Avoid conflicting with a template already installed under a different name.
    if try files.contentsOfDirectory(atPath: mods.path).filter({ !$0.hasPrefix(".") }).isEmpty {
      let staging = root.appendingPathComponent(UUID().uuidString)
      defer { try? files.removeItem(at: staging) }
      try files.copyItem(at: core.appendingPathComponent("Mods/trail-counter"), to: staging)
      try files.moveItem(at: staging, to: mods.appendingPathComponent("trail-counter"))
    }
    try Data().write(to: marker, options: .atomic)
  }
  if prior != next { try JSONEncoder().encode(next).write(to: manifest, options: .atomic) }
}

do {
  if CommandLine.arguments.contains("--check-install") {
    let tmp = files.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? files.removeItem(at: tmp) }
    try prepare(tmp)
    let sentinel = tmp.appendingPathComponent("Mods/trail-counter/main.lua")
    guard files.fileExists(atPath: sentinel.path) else { throw SetupError("Missing starter") }
    try Data("keep".utf8).write(to: sentinel)
    try prepare(tmp)
    guard try Data(contentsOf: sentinel) == Data("keep".utf8) else { throw SetupError("Update failed") }
    try files.removeItem(at: sentinel.deletingLastPathComponent())
    try prepare(tmp)
    guard !files.fileExists(atPath: sentinel.path) else { throw SetupError("Reinstalled starter") }
  } else {
    try prepare(install)
    try manager(checkOnly: CommandLine.arguments.contains("--check"))
  }
} catch {
  if CommandLine.arguments.count > 1 {
    fputs(error.localizedDescription + "\n", stderr)
  } else {
    NSApplication.shared.setActivationPolicy(.accessory)
    NSApp.activate(ignoringOtherApps: true)
    NSAlert(error: error).runModal()
  }
  exit(1)
}
