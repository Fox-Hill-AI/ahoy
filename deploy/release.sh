#!/bin/sh
# Builds everything a release needs, in OUT. The same source gives the same programs. The names of the files have no version,
# so that a link to the newest one always works. The files for a home phone on an adapter aren't here, because that is set
# aside: deploy/bridge/bundle.sh and deploy/card/build.sh make them.
# Usage: deploy/release.sh VERSION [OUT]
set -eu
cd "$(dirname "$0")/.."
version=$1
mkdir -p "${2:-dist}"
out=$(cd "${2:-dist}" && pwd)
export CGO_ENABLED=0
build() { # os arch name
	GOOS=$1 GOARCH=$2 go build -trimpath -ldflags="-s -w -X main.version=$version" -o "$3" ./cmd/ahoy
}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp LICENSE THIRD_PARTY.md "$work/"
for a in amd64 arm64 arm; do
	GOARM=7 build linux $a "$work/ahoy"
	tar -C "$work" -czf "$out/ahoy_linux_$a.tar.gz" ahoy LICENSE THIRD_PARTY.md
	[ $a = arm ] && deb=armhf || deb=$a
	sh deploy/server/deb.sh "$work/ahoy" $deb "$version" "$out"
done
for a in amd64 arm64; do
	build darwin $a "$work/ahoy"
	tar -C "$work" -czf "$out/ahoy_macos_$a.tar.gz" ahoy LICENSE THIRD_PARTY.md
done
build windows amd64 "$work/ahoy.exe"
(cd "$work" && rm -f "$out/ahoy_windows_amd64.zip" && zip -q -X "$out/ahoy_windows_amd64.zip" ahoy.exe LICENSE THIRD_PARTY.md)
sh deploy/hat/bundle.sh "$out" "$version"
# The list that boxes look at in the Helm. It needs the key of whoever makes releases, in AHOY_SIGNING_KEY.
rm -f "$out/update.json" "$out/update.json.sig"
go run ./deploy/sign "$version" "$out" deploy/news.txt
(cd "$out" && rm -f SHA256SUMS && sha256sum ./* > SHA256SUMS)
ls -l "$out"
