#!/usr/bin/env bash
# Builds the Android app into dist/ChainReaction.apk. It needs a JDK, and
# ANDROID_HOME and ANDROID_NDK_HOME pointing at the Android SDK and NDK. Set
# KEYSTORE and KEYSTORE_PASSWORD to sign with the release key.
set -euo pipefail
cd "$(dirname "$0")/.."

ebiten=$(go list -m -f '{{.Version}}' github.com/hajimehoshi/ebiten/v2)
mkdir -p android/app/libs dist
# Devices with 16 kB memory pages need libraries aligned to match.
go run "github.com/hajimehoshi/ebiten/v2/cmd/ebitenmobile@$ebiten" bind \
	-target android/arm64,android/arm,android/amd64 -androidapi 23 \
	-javapkg io.github.gearboxgit.chainreaction -trimpath \
	-ldflags "-s -w -extldflags=-Wl,-z,max-page-size=16384" \
	-o android/app/libs/bridge.aar ./android/bridge
(cd android && ./gradlew --no-daemon --console=plain assembleRelease)
cp android/app/build/outputs/apk/release/app-release.apk dist/ChainReaction.apk
echo "Built dist/ChainReaction.apk"
