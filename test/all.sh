#!/bin/sh
# Every test that a computer can run by itself, in the order they fail fastest. Needs Go, Node, Asterisk and certutil, see
# CONTRIBUTING.md. While the repository is private, GitHub doesn't run them: run this before you push.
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

say "Families in real browsers"
go build -o ahoy ./cmd/ahoy
[ -d test/node_modules/playwright ] || NODE_PATH=${NODE_PATH:-$(npm root -g)}
export NODE_PATH="${NODE_PATH:-}"
(cd test && AHOY=../ahoy node --test --test-concurrency=1 *.test.mjs)

say "Downloads"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
deploy/release.sh 0.0.1 "$out" > /dev/null
ls "$out"
say "All good. Not tried here: the installed service and the Docker image (see the job 'install' in .github/workflows/test.yml)"
