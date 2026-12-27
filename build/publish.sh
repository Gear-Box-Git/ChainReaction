#!/usr/bin/env bash
# Puts the builds in dist behind the download links, which lead to the files on
# the download branch. CI runs it for main once every check has passed.
#
# The Android app is signed here with the release key: KEYSTORE_BASE64 (the .p12
# file as base64) and KEYSTORE_PASSWORD. Without them only Windows is published,
# because an app signed with any other key could not update the installed one.
set -euo pipefail
cd "$(dirname "$0")/.."

# SHA-256 of the release key's certificate.
certificate=920f44cc6f070cead05f0439e36a6ea8936c5f2e90298c36c70e48e6c57ee6aa

commit=$(git rev-parse HEAD)
git fetch --quiet --depth=1 origin main
if [ "$(git rev-parse FETCH_HEAD)" != "$commit" ]; then
	echo "::notice::main has moved on, so its newer build will be published instead"
	exit 0
fi

work=$(mktemp -d)
root=$PWD
trap 'cd "$root"; git worktree remove --force "$work/download" 2>/dev/null || true; rm -rf "$work"' EXIT
git fetch --quiet --depth=1 origin download
git worktree add --quiet --detach "$work/download" FETCH_HEAD
download=$work/download

contents=Windows
install -m 755 dist/ChainReaction.exe "$download/ChainReaction.exe"
rm -f "$download/ChainReaction-windows.zip"
(cd "$download" && zip -q -9 ChainReaction-windows.zip ChainReaction.exe)

if [ -n "${KEYSTORE_BASE64:-}" ]; then
	(umask 077 && base64 -d <<<"$KEYSTORE_BASE64" >"$work/release.p12")
	tools=$(find "$ANDROID_HOME/build-tools" -mindepth 1 -maxdepth 1 | sort -V | tail -1)
	"$tools/apksigner" sign --ks "$work/release.p12" --ks-pass env:KEYSTORE_PASSWORD \
		--out "$work/signed.apk" dist/ChainReaction.apk
	signer=$("$tools/apksigner" verify --print-certs "$work/signed.apk")
	if [[ $signer != *"SHA-256 digest: $certificate"* ]]; then
		echo "::error::KEYSTORE_BASE64 is not the key the released app was signed with"
		exit 1
	fi
	install -m 644 "$work/signed.apk" "$download/ChainReaction-android.apk"
	contents="Windows and Android"
else
	echo "::warning::The Android download was left as it is: the KEYSTORE_BASE64 and KEYSTORE_PASSWORD secrets are not set"
fi

cd "$download"
git add --all
git -c user.name="github-actions[bot]" \
	-c user.email="41898282+github-actions[bot]@users.noreply.github.com" \
	commit --quiet -m "$contents build of ${commit:0:7}"
git push origin HEAD:refs/heads/download
echo "::notice::Published: $contents build of ${commit:0:7}"
