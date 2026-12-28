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

# Give changed artwork a new resource URL so Finder can distinguish builds.
icon_hash=$(shasum -a 256 assets/icon.png | cut -c1-12)
icon_file="omnicut-$icon_hash.icns"
go run ./scripts/icon assets/icon.png "$contents/Resources/$icon_file"
cp -R licenses "$contents/Resources/"

# Pin the self-contained arm64 executable so Finder launches need no system FFmpeg.
python3 -m pip download --disable-pip-version-check --no-deps --only-binary=:all: \
  --platform macosx_12_0_arm64 --require-hashes -r scripts/ffmpeg-macos-arm64.txt -d "$staging"
wheel=$(find "$staging" -name 'imageio_ffmpeg-*.whl')
mkdir -p "$contents/Helpers"
unzip -p "$wheel" 'imageio_ffmpeg/binaries/ffmpeg-macos-aarch64-*' > "$contents/Helpers/ffmpeg"
unzip -p "$wheel" '*/licenses/LICENSE' > "$contents/Resources/licenses/imageio-ffmpeg-LICENSE.txt"
chmod 755 "$contents/Helpers/ffmpeg"
codesign --force --sign - "$contents/Helpers/ffmpeg"
"$contents/Helpers/ffmpeg" -L > "$contents/Resources/licenses/FFmpeg-notice.txt" 2>&1

sh scripts/package-speech.sh "$contents" "$staging"
sh scripts/package-voice.sh "$contents" "$staging"

cat > "$contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.herlanai.omnicut</string>
<key>CFBundleName</key><string>omnicut</string>
<key>CFBundleDisplayName</key><string>omnicut</string>
<key>CFBundleExecutable</key><string>omnicut</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>0.5.0</string>
<key>CFBundleVersion</key><string>14</string>
<key>NSCameraUsageDescription</key><string>在录屏右下角叠加摄像头画面。</string>
<key>NSMicrophoneUsageDescription</key><string>录制视频讲解的麦克风旁白。</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
plutil -insert CFBundleIconFile -string "$icon_file" "$contents/Info.plist"
cp "$contents/Info.plist" "$staging/recorder.plist"
plutil -replace CFBundleIdentifier -string com.herlanai.omnicut.recorder "$staging/recorder.plist"
plutil -replace CFBundleExecutable -string omnicut-recorder "$staging/recorder.plist"
xcrun swiftc -O -swift-version 5 -parse-as-library -target arm64-apple-macos12.3 \
  -module-cache-path "$staging/swift-cache" -Xlinker -sectcreate -Xlinker __TEXT \
  -Xlinker __info_plist -Xlinker "$staging/recorder.plist" scripts/recorder/*.swift \
  -o "$contents/Helpers/omnicut-recorder"
codesign --force --sign - "$contents/Helpers/omnicut-recorder"
codesign --force --sign - "$app"
codesign --verify "$app"

mkdir "$staging/image"
ditto "$app" "$staging/image/omnicut.app"
ln -s /Applications "$staging/image/Applications"
ditto "$app" "$build/omnicut.app"
hdiutil create -volname omnicut -srcfolder "$staging/image" -ov -format UDZO "$build/omnicut-macOS-arm64.dmg"
