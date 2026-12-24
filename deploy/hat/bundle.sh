#!/bin/sh
# Collects what goes onto the memory card in OUT/ahoy-hat-card.zip.
# Usage: deploy/hat/bundle.sh OUT [VERSION]
set -eu
cd "$(dirname "$0")/../.."
out=$(mkdir -p "$1" && cd "$1" && pwd)
card=$(mktemp -d)
trap 'rm -rf "$card"' EXIT
mkdir "$card/ahoy"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w -X main.version=${2:-test}" -o "$card/ahoy/ahoy" ./cmd/ahoy
cp -r deploy/hat/install.sh deploy/hat/files LICENSE THIRD_PARTY.md "$card/ahoy/"
rm "$card/ahoy/files/respeaker-2mic-v2_0.dts"
cp internal/hat/hat.txt "$card/ahoy/files/"
cp internal/hat/hat.txt deploy/hat/vendor-data "$card/"
rm -f "$out/ahoy-hat-card.zip"
(cd "$card" && zip -q -r -X "$out/ahoy-hat-card.zip" ahoy vendor-data hat.txt)
ls -l "$out/ahoy-hat-card.zip"
