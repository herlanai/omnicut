#!/bin/sh
set -eu
contents=$1
work=$2/voice
cache=$PWD/build/voice-cache
mkdir -p "$work" "$cache" "$contents/Frameworks"
fetch() {
  if ! printf '%s  %s\n' "$2" "$cache/$1" | shasum -a 256 -c - >/dev/null 2>&1; then
    curl -fsSL --retry 3 -H "Accept: $3" "$4" -o "$work/download"
    printf '%s  %s\n' "$2" "$work/download" | shasum -a 256 -c -
    mv "$work/download" "$cache/$1"
  fi
}
api=https://api.github.com/repos/k2-fsa/sherpa-onnx
fetch runtime.tar.bz2 9a4eed2cc5315d1de1edd5bba8c826605f1c2e319410c50c900f1b5df172751c application/octet-stream "$api/releases/assets/855364224"
fetch c-api.h 584fab7e0a2e5efc2655fcf181f5949bf2fb506fbec0994c042cdf57b3ed277b application/vnd.github.raw+json "$api/contents/sherpa-onnx/c-api/c-api.h?ref=v2.0.4"
tar -xjf "$cache/runtime.tar.bz2" -C "$work" --strip-components 1
for lib in libonnxruntime.dylib libsherpa-onnx-c-api.dylib; do
  cp "$work/lib/$lib" "$contents/Frameworks/"
  codesign --force --sign - "$contents/Frameworks/$lib"
done
xcrun clang++ -std=c++17 -O2 -target arm64-apple-macos12.3 -I"$cache" scripts/voice.cpp \
  -L"$contents/Frameworks" -lsherpa-onnx-c-api -Wl,-rpath,@executable_path/../Frameworks -o "$contents/Helpers/omnicut-tts"
codesign --force --sign - "$contents/Helpers/omnicut-tts"
