#!/bin/sh
# Package only what is committed. A local print job or a family's custom labels
# in the working tree must never become part of a public download.
set -eu
cd "$(dirname "$0")/.."
mkdir -p "${1:-dist}"
out=$(cd "${1:-dist}" && pwd)
commit=$(git rev-parse --verify HEAD)

kit() {
	name="ahoy-$2"
	file="$out/$name.zip"
	git archive --format=zip --prefix="$name/" --output="$file" "$commit:hardware/$1"
	unzip -tq "$file"
	for entry in README.md LICENSE "$3"; do
		unzip -p "$file" "$name/$entry" >/dev/null
	done
}

kit grid grid-r4 Grid.html
kit keybow keybow Bench.html
kit desk desk-r3 Desk.html
kit captain captain-r2 Captain.html
