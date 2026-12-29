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
// Only the signed core is managed. Never copy into Mods or Data.
func prepare(_ root: URL) throws {
  let core = Bundle.main.resourceURL!.appendingPathComponent("Core")
  let names = ["DSE.exe", "MODDING.md", "START HERE.txt", "Licenses/Go.txt", "Licenses/DSE.txt",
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
  // A newer core installed from GitHub belongs to this wrapper until
  // the user installs a new app bundle. Never silently undo that update.
  if let base = prior["base"], base == digest(try Data(contentsOf: core.appendingPathComponent("DSE.exe"))) {
    for name in names {
      guard digest(try Data(contentsOf: safe(name))) == prior[name] else {
        throw SetupError("Updated file changed or missing: " + name + ". Check Update backups before reinstalling.")
      }
    }
    return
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
  if prior != next { try JSONEncoder().encode(next).write(to: manifest, options: .atomic) }
}

do {
  if CommandLine.arguments.contains("--check-install") {
    let tmp = files.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? files.removeItem(at: tmp) }
    try prepare(tmp)
    guard try files.contentsOfDirectory(atPath: tmp.appendingPathComponent("Mods").path).isEmpty else { throw SetupError("Unexpected bundled mod") }
    let sentinel = tmp.appendingPathComponent("Mods/local.lua")
    try Data("keep".utf8).write(to: sentinel)
    try prepare(tmp)
    // Simulate a newer core installed by DSE. Reopening this wrapper
    // must preserve it and reject an unrecorded edit to the same file.
    let record = tmp.appendingPathComponent(".bundled.json")
    let exe = tmp.appendingPathComponent("DSE.exe")
    var updated = try JSONDecoder().decode([String:String].self, from: Data(contentsOf: record))
    updated["base"] = updated["DSE.exe"]
    let replacement = Data("test update".utf8)
    try replacement.write(to: exe, options: .atomic)
    updated["DSE.exe"] = SHA256.hash(data: replacement).map { String(format: "%02x", $0) }.joined()
    try JSONEncoder().encode(updated).write(to: record, options: .atomic)
    try prepare(tmp)
    guard try Data(contentsOf: exe) == replacement else { throw SetupError("Core reverted") }
    try Data("changed".utf8).write(to: exe, options: .atomic)
    guard (try? prepare(tmp)) == nil else { throw SetupError("Unrecorded edit accepted") }
    guard try Data(contentsOf: sentinel) == Data("keep".utf8) else { throw SetupError("Update failed") }
  } else {
    try prepare(install)
    try openInstalledDSE()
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
