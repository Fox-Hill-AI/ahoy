#!/bin/sh
# Makes the memory card for an Ahoy box: one file that fits a Raspberry Pi 3B, 3B+, 4, 5 and Zero 2 W, and every family.
# Usage: deploy/card/build.sh OUT
# It needs Go, mke2fs (from e2fsprogs) and zip, and no special rights.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
out=$(mkdir -p "$1" && cd "$1" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
size=1610612736 # 1.5 GB: writing it takes a few minutes, and 0.4 GB are left for the family's own data
img=$work/ahoy-box.img

(cd "$here/ahoy/builddir" && CGO_ENABLED=0 go build -o "$work/gok" github.com/gokrazy/tools/cmd/gok)
"$work/gok" --parent_dir "$here" -i ahoy overwrite --full "$img" --target_storage_bytes $size >"$work/log" 2>&1 ||
	{ cat "$work/log" >&2; exit 1; }

# The fourth part of the card keeps what must survive an update. Formatted here, the first start needs no extra step.
# Its place is in the card's own table: 128 bytes for each part from byte 1024 on, or 16 bytes from byte 446 on.
word() { od -An -tu4 -j "$1" -N 4 "$img" | tr -d ' '; }
if [ "$(dd if="$img" bs=1 skip=512 count=8 2>/dev/null)" = "EFI PART" ]; then
	first=$(word $((1024 + 3 * 128 + 32))) last=$(word $((1024 + 3 * 128 + 40)))
	sectors=$((last - first + 1))
else
	first=$(word $((446 + 3 * 16 + 8))) sectors=$(word $((446 + 3 * 16 + 12)))
fi
[ "$first" -gt 2048 ] && [ $(((first + sectors) * 512)) -le $size ]
mke2fs -q -F -t ext4 -m 0 -L ahoy -E "offset=$((first * 512)),lazy_itable_init=0,lazy_journal_init=0" "$img" $((sectors / 2))k

rm -f "$out/ahoy-box.img.zip"
(cd "$work" && zip -q -X "$out/ahoy-box.img.zip" ahoy-box.img)
ls -l "$out/ahoy-box.img.zip"
(cd "$out" && sha256sum ahoy-box.img.zip)
