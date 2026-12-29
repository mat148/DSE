#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
stage="$1"
bundle="$stage/DSE.app"
assets="$bundle/Contents/Resources"
mkdir -p "$bundle/Contents/MacOS" "$assets"
cp packaging/mac/Info.plist "$bundle/Contents/"
archive=$(sed -n 's/^DSE_PACKAGE_TEST=\([^ ]*\) .*/\1/p' package-alpha.sh)
version=$(basename "$archive" | cut -d- -f2)
(cd dist && shasum -a 256 -c "$(basename "$archive").sha256")
ditto -x -k "$archive" "$stage/core"
mv "$stage/core/DSE $version" "$assets/Core"
plutil -replace CFBundleShortVersionString -string "$version" "$bundle/Contents/Info.plist"
plutil -replace CFBundleVersion -string "$version" "$bundle/Contents/Info.plist"
swiftc -O packaging/mac/Mark.swift packaging/mac/Icon.swift -o "$stage/mark"
"$stage/mark" "$stage/DSE.iconset"
iconutil -c icns "$stage/DSE.iconset" -o "$assets/DSE.icns"
swiftc -O -target "$(uname -m)-apple-macos13.0" packaging/mac/main.swift packaging/mac/Manager.swift -o "$bundle/Contents/MacOS/DSE"
codesign --force --sign - "$bundle"
codesign --verify --strict --deep "$bundle"
name=$(basename "$archive" -win-x86.zip)-Mac-CrossOver.zip
ditto -c -k --keepParent "$bundle" "$stage/$name"
mv "$stage/$name" "dist/$name"
(cd dist && shasum -a 256 "$name" > "$name.sha256")
