#!/bin/sh
# Makes the memory card for an Ahoy box: one file that fits a Raspberry Pi 3B, 3B+, 4, 5 and Zero 2 W, and every family.
# Usage: deploy/card/build.sh VERSION OUT, for example deploy/card/build.sh 0.2.0 /tmp/card
# It needs Go, mke2fs and e2fsck (from e2fsprogs) and zip, and no special rights. The program that does the Wi-Fi comes from
# the folder in AHOY_SUPPLICANT, or else supplicant/build.sh makes it, which needs more.
# For a card that can get updates, set AHOY_UPDATES to the web address of the signed list and AHOY_UPDATE_KEY to the public
# key of whoever makes releases, in base64.
set -eu
[ $# = 2 ] || { sed -n 3p "$0" >&2; exit 1; }
version=$1 # an update has to know what it replaces, so it must be a plain number
echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "the version has to look like 0.2.0" >&2; exit 1; }
here=$(cd "$(dirname "$0")" && pwd)
top=$(cd "$here/../.." && pwd)
out=$(mkdir -p "$2" && cd "$2" && pwd)
zip=$out/ahoy-box-$version.img.zip
rm -f "$zip"
work=$(mktemp -d)
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
trap 'exit 1' INT TERM HUP
export TMPDIR="$work" TZ=UTC
size=3758096384 # 3.5 GB: fits every card of 4 GB or more, and 2.4 GB are left for the family's own data
img=$work/ahoy-box.img

# We build a copy, in a folder with a short name: what gok writes on the card names the folder it worked in.
cp -r "$here/ahoy" "$work/ahoy"
ln -s "$top" "$work/src"
flags="-s -w -X main.version=$version"
if [ -n "${AHOY_UPDATES:-}${AHOY_UPDATE_KEY:-}" ]; then
	[ "$(printf %s "${AHOY_UPDATE_KEY:-}" | base64 -d | wc -c)" = 32 ] || { echo "AHOY_UPDATE_KEY isn't a public key" >&2; exit 1; }
	echo "${AHOY_UPDATES:-}" | grep -Eq '^https?://[A-Za-z0-9./_~%:-]+$' || { echo "AHOY_UPDATES isn't a web address" >&2; exit 1; }
	flags="$flags -X main.updates=$AHOY_UPDATES -X main.updateKey=$AHOY_UPDATE_KEY -X github.com/Fox-Hill-AI/ahoy/internal/update.makers=$AHOY_UPDATE_KEY"
fi
sed -i "s|-s -w|$flags|" "$work/ahoy/config.json"
[ "$(grep -c "main.version=$version" "$work/ahoy/config.json")" = 3 ] # Ahoy, the keeper and the mooring
extra=$work/ahoy/extra
mkdir -p "$extra/firmware" "$extra/mooring" "$extra/licenses"
wpa=${AHOY_SUPPLICANT:-}
[ -n "$wpa" ] || { wpa=$work/wpa; "$here/supplicant/build.sh" "$wpa" >&2; }
install -m 755 "$wpa/wpa_supplicant" "$extra/mooring/"
cp "$wpa"/licenses/* "$extra/licenses/"
cd "$work/ahoy/builddir"
go mod edit -replace github.com/Fox-Hill-AI/ahoy=../../src
# What runs on the chips of Raspberry Pi's Wi-Fi, and what each country allows, come from Raspberry Pi and from Linux.
wifi=$(go list -m -f '{{.Dir}}' github.com/gokrazy/wifi)
tar -xf "$wifi/_gokrazy/extrafiles.tar" -C "$extra/firmware" --strip-components=2 --no-same-owner lib/firmware
for l in firmware wireless-regdb; do cp "$wifi/LICENSE.$l" "$extra/licenses/$l.txt"; done
chmod -R u+w "$extra"
# gok would copy the list of certificate authorities from the computer that builds, and with it those of a company or of a
# virus scanner. Without the places to look for it, it takes Mozilla's, in the version that go.mod names.
tools=$(go list -f '{{.Dir}}' github.com/gokrazy/tools/internal/packer)
cp -r "${tools%/internal/packer}" "$work/tools"
chmod -R u+w "$work/tools"
printf 'package packer\n\nvar certFiles []string\n' >"$work/tools/internal/packer/cacerts_linux.go"
go mod edit -replace github.com/gokrazy/tools=../../tools
CGO_ENABLED=0 go build -o "$work/gok" github.com/gokrazy/tools/cmd/gok
cd "$work"
GOFLAGS=-trimpath ./gok --parent_dir . -i ahoy overwrite --full "$img" --target_storage_bytes $size >"$work/log" 2>&1 ||
	{ cat "$work/log" >&2; exit 1; }
grep -q 'x509roots/fallback' "$work/log" || { cat "$work/log" >&2; echo "the card has the certificate list of this computer" >&2; exit 1; }

# The fourth part of the card keeps the family's data. Formatted here, the first start needs no extra step. A newer Ahoy
# leaves it alone, but writing this image again erases it.
# Its place is in the card's own table: 128 bytes for each part from byte 1024 on, or 16 bytes from byte 446 on.
word() { od -An -tu4 -j "$1" -N 4 "$img" | tr -d ' '; }
if [ "$(dd if="$img" bs=1 skip=512 count=8 2>/dev/null)" = "EFI PART" ]; then
	first=$(word $((1024 + 3 * 128 + 32))) last=$(word $((1024 + 3 * 128 + 40)))
	sectors=$((last - first + 1))
else
	first=$(word $((446 + 3 * 16 + 8))) sectors=$(word $((446 + 3 * 16 + 12)))
fi
if [ "$first" -le 2048 ] || [ $(((first + sectors) * 512)) -gt $size ]; then
	echo "the card has a layout we don't know: its fourth part starts at $first and has $sectors sectors" >&2
	exit 1
fi
mke2fs -q -F -t ext4 -m 0 -L ahoy -E "offset=$((first * 512)),lazy_itable_init=0,lazy_journal_init=0" "$img" $((sectors / 2))k
e2fsck -fn "$img?offset=$((first * 512))" >"$work/log" 2>&1 || { cat "$work/log" >&2; exit 1; }

(cd "$work" && zip -q -X "$zip" ahoy-box.img)
ls -l "$zip"
(cd "$out" && sha256sum "${zip##*/}")
echo "For our own boxes only. Before anybody else may have it, it needs the licenses: see deploy/card/README.md."
