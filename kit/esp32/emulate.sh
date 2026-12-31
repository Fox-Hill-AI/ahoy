#!/bin/sh
# Runs the program on an emulated ESP32-S3. Build it first: ./build.sh pretend
#
#   ./emulate.sh http://10.0.2.2:8080 flash.bin
#
# 10.0.2.2 is this computer, as the chip sees it. flash.bin keeps what the phone remembers; delete it for a new phone.
# Then type "up", "key 1" or "down", see ../pretend/pretend.h. "setup" shows the page for the Wi-Fi, when there is a third
# argument: the port on this computer where it appears.
#
# SPDX-License-Identifier: Apache-2.0
set -eu
here=$(cd "$(dirname "$0")" && pwd) flash=${2:-/tmp/ahoy-flash.bin} web=${3:-0}
[ -f "$flash" ] || cp "$here/build/pretend/ahoy-phone-whole.bin" "$flash"
name=ahoy-chip-$$
trap 'docker kill "$name" > /dev/null 2>&1 || true' EXIT
trap 'exit' INT TERM
exec 3<&0
{ [ -z "${1:-}" ] || { sleep 4; echo "set typed $1"; }; cat <&3; } | docker run --rm -i --name "$name" --network host \
  -v "$(cd "$(dirname "$flash")" && pwd):/flash" -v "$here/build/pretend:/build:ro" "${IDF_IMAGE:-espressif/idf:v5.5.7}" \
  sh -c "cp /build/fuses.bin /tmp && exec qemu-system-xtensa -M esp32s3 -m 32M -nographic \
    -drive file=/flash/$(basename "$flash"),if=mtd,format=raw -drive file=/tmp/fuses.bin,if=none,format=raw,id=efuse \
    -global driver=nvram.esp32s3.efuse,property=drive,value=efuse \
    -global driver=timer.esp32s3.timg,property=wdt_disable,value=true \
    -nic user,model=open_eth$([ "$web" = 0 ] || echo ",hostfwd=tcp:127.0.0.1:$web-:80")" &
wait
