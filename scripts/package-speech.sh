#!/bin/sh
# Build the pinned, CPU-only arm64 recognizer; cache downloads between packages.
set -eu
contents=$1
staging=$2
cache=${OMNICUT_SPEECH_CACHE:-"$PWD/build/speech-cache"}
mkdir -p "$cache"
fetch() {
  url=$1
  dest=$2
  digest=$3
  if ! printf '%s  %s\n' "$digest" "$dest" | shasum -a 256 -c - >/dev/null 2>&1; then
    curl --fail --location --silent --show-error --retry 2 "$url" -o "$staging/download"
    printf '%s  %s\n' "$digest" "$staging/download" | shasum -a 256 -c -
    cp "$staging/download" "$dest"
  fi
}
fetch https://codeload.github.com/ggml-org/whisper.cpp/tar.gz/refs/tags/v1.8.2 "$cache/whisper.tar.gz" bcee25589bb8052d9e155369f6759a05729a2022d2a8085c1aa4345108523077
fetch https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-tiny.bin "$cache/ggml-tiny.bin" be07e048e1e599ad46341c8d2a135645097a538221678b7acdd1b1919c6e1b21
tar -xzf "$cache/whisper.tar.gz" -C "$staging"
src="$staging/whisper.cpp-1.8.2"
cmake -S "$src" -B "$staging/whisper-build" -DCMAKE_BUILD_TYPE=Release -DCMAKE_OSX_ARCHITECTURES=arm64 -DCMAKE_OSX_DEPLOYMENT_TARGET=12.0 -DBUILD_SHARED_LIBS=OFF -DWHISPER_BUILD_TESTS=OFF -DGGML_BLAS=OFF -DGGML_ACCELERATE=OFF -DGGML_METAL=OFF -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF
cmake --build "$staging/whisper-build" --config Release --target whisper-cli --parallel 6
cp "$staging/whisper-build/bin/whisper-cli" "$contents/Helpers/"
codesign --force --sign - "$contents/Helpers/whisper-cli"
cp "$cache/ggml-tiny.bin" "$contents/Resources/"
cp "$src/LICENSE" "$contents/Resources/licenses/whisper.cpp.txt"
