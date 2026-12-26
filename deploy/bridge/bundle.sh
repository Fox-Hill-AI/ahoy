#!/bin/sh
# Collects what a person needs, in OUT:
#   ahoy-phone-check.exe  tries out a home phone with the adapter and a Windows PC
#   ahoy-card.zip         goes onto the memory card of a box that uses Wi-Fi
# Usage: deploy/bridge/bundle.sh OUT
set -eu
cd "$(dirname "$0")/../.."
out=$(mkdir -p "$1" && cd "$1" && pwd)
card=$(mktemp -d)
trap 'rm -rf "$card"' EXIT
mkdir "$card/ahoy"
export CGO_ENABLED=0
GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$card/ahoy/linetest" ./deploy/bridge/linetest
GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$card/ahoy/ahoy" ./cmd/ahoy
cp -r deploy/bridge/install.sh deploy/bridge/files "$card/ahoy/"
cp internal/ata/phone.txt "$card/ahoy/files/"
cp deploy/bridge/vendor-data "$card/"
rm -f "$out/ahoy-card.zip"
(cd "$card" && zip -q -r -X "$out/ahoy-card.zip" ahoy vendor-data)
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$out/ahoy-phone-check.exe" ./deploy/bridge/linetest
ls -l "$out"
