# Build from source

Run commands from the DSE repository root. Install Go 1.25 or later. The first build needs network access for Go modules and the pinned Windows resource generator. Compilation does not need a game install, CrossOver, Python or external Lua.

## Windows player ZIP

On Windows PowerShell, macOS or Linux run the following.

```sh
go version
go mod verify
go run ./packaging
```

The builder cross-compiles a 32-bit Windows GUI executable using the events and alpha build tags. It places the portable player ZIP and a matching .sha256 file in dist. The archive contains DSE.exe, two guides, the MIT license and five notices. Keep the directory structure when extracting. No mod belongs in the archive.

Check the output in PowerShell using the following commands.

```powershell
Set-Location dist
$file = "DSE-0.40.0-alpha.10-win-x86.zip"
$expected = (Get-Content "$file.sha256" -Raw).Split(" ")[0]
if ((Get-FileHash $file -Algorithm SHA256).Hash -ne $expected) { throw "Checksum mismatch" }
```

A checksum detects a mismatch with the referenced build. Obtain the expected hash from a trusted source.

## Mac wrapper

Install the Xcode command line tools. Run from the root on the target architecture.

```sh
sh package-alpha.sh
stage=$(mktemp -d)
sh packaging/build-mac.sh "$stage"
"$stage/DSE.app/Contents/MacOS/DSE" --check-install
codesign --verify --deep --strict "$stage/DSE.app"
(cd dist && shasum -a 256 -c DSE-0.40.0-alpha.10-Mac-CrossOver.zip.sha256)
```

The wrapper embeds the verified Windows package. The isolated install check exercises a temporary directory. Normal launch manages the core under Application Support and leaves user mods and data alone. The Mac ZIP is architecture-specific. Record the build architecture when sharing with testers.

## Compare independent builds

Use a fresh checkout of the exact release commit. Record the commit, Go patch version and host architecture. Run the builder twice from separate clean directories with the same toolchain. Compare the ZIP hashes and inspect the file lists. Check the published checksum separately. The Mac ZIP contains an ad hoc signature and packaging metadata, so compare the embedded DSE.exe and guides against the Windows ZIP as well.

```sh
git rev-parse HEAD
go version
go mod verify
go test ./...
GOOS=windows GOARCH=386 go vet -tags 'events alpha' ./...
GOOS=windows GOARCH=386 govulncheck -tags 'events alpha' ./...
```

The last step requires the Go vulnerability scanner. Record its version and database date.

## Validate

Run the checks in [Contributing](../CONTRIBUTING.md), then the [acceptance checklist](ACCEPTANCE.md). This repository contains the player sources. The larger private regression harness, original game, isolated profiles and test saves are excluded. A successful build alone cannot verify live gameplay.
