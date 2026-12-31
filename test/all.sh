#!/bin/sh
# Every test that a computer can run by itself, in the order they fail fastest. Needs Go, Node, Asterisk and certutil, see
# CONTRIBUTING.md. GitHub runs them again on every pull request. This way you know sooner.
set -eu
cd "$(dirname "$0")/.."
say() { printf '\n== %s\n' "$*"; }

say "Format and vet"
test -z "$(gofmt -l . | tee /dev/stderr)"
go vet ./...
GOOS=windows go vet ./cmd/ahoy ./deploy/bridge/linetest
GOOS=darwin go vet ./cmd/ahoy

say "Program"
go test "$@" ./...

say "Keypads"
sh test/hardware.sh

say "Families in real browsers"
go build -o ahoy ./cmd/ahoy
[ -d test/node_modules/playwright ] || NODE_PATH=${NODE_PATH:-$(npm root -g)}
export NODE_PATH="${NODE_PATH:-}"
(cd test && AHOY=../ahoy node --test --test-concurrency=1 *.test.mjs)

say "Downloads"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
if git rev-parse --verify HEAD:hardware/grid >/dev/null 2>&1; then
	sh deploy/kits.sh "$out"
fi
deploy/release.sh 0.0.1 "$out" > /dev/null
(cd "$out" && sha256sum -c SHA256SUMS)
ls "$out"
say "All good. Only GitHub tries the installed service and the Docker image (the job 'install' in .github/workflows/test.yml)"
