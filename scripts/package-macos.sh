#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
build="$PWD/build"
mkdir -p "$build"
staging=$(mktemp -d "${TMPDIR:-/tmp}/omnicut-package.XXXXXX")
trap 'rm -rf "$staging"' EXIT HUP INT TERM
app="$staging/omnicut.app"
contents="$app/Contents"
mkdir -p "$contents/MacOS" "$contents/Resources"
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -o "$contents/MacOS/omnicut" .

go run ./scripts/icon assets/icon.png "$contents/Resources/AppIcon.icns"
cp -R licenses "$contents/Resources/"

cat > "$contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.herlanai.omnicut</string>
<key>CFBundleName</key><string>omnicut</string>
<key>CFBundleDisplayName</key><string>omnicut</string>
<key>CFBundleExecutable</key><string>omnicut</string>
<key>CFBundleIconFile</key><string>AppIcon</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>0.2.0</string>
<key>CFBundleVersion</key><string>3</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
codesign --force --sign - "$app"
codesign --verify "$app"

mkdir "$staging/image"
ditto "$app" "$staging/image/omnicut.app"
ln -s /Applications "$staging/image/Applications"
ditto "$app" "$build/omnicut.app"
hdiutil create -volname omnicut -srcfolder "$staging/image" -ov -format UDZO "$build/omnicut-macOS-arm64.dmg"
