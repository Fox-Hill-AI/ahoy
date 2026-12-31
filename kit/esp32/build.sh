#!/bin/sh
# Builds the program for the kit's chip, in Espressif's own Docker image, so there is nothing to install but Docker.
#
#   ./build.sh            for the board, into build/board
#   ./build.sh pretend    for the emulated chip, see emulate.sh
#
# Without Docker: install ESP-IDF 5.5 as Espressif explains, then "idf.py build flash" in this directory.
#
# SPDX-License-Identifier: Apache-2.0
set -eu
cd "$(dirname "$0")"
image=${IDF_IMAGE:-espressif/idf:v5.5.7} what=${1:-board} defaults=sdkconfig.defaults
if [ "$what" = pretend ]; then
  defaults="$defaults;sdkconfig.pretend"
  # The emulated chip also trusts an authority of its own, so that a test can be a server with a certificate.
  mkdir -p build/ca
  [ -f build/ca/ca.pem ] || openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout build/ca/ca.key -out build/ca/ca.pem -subj /CN=Test -days 3650 2> /dev/null
fi
docker run --rm -v "$(cd .. && pwd):/kit" -w /kit/esp32 "$image" sh -c "
  idf.py -B build/$what -D SDKCONFIG=build/$what/sdkconfig -D SDKCONFIG_DEFAULTS='$defaults' build &&
  cd build/$what && python -m esptool --chip esp32s3 merge_bin -o ahoy-phone-whole.bin --flash_mode dio --flash_size 16MB --fill-flash-size 16MB @flash_args
  # The emulator wants to know which revision of the chip it is. That is written in its fuses.
  PYTHONPATH=\$IDF_PATH/tools python -c \"from idf_py_actions.qemu_ext import QEMU_TARGETS as t; open('fuses.bin', 'wb').write(t['esp32s3'].default_efuse)\"
  chown -R $(id -u):$(id -g) /kit/esp32/build"
ls -l "build/$what/ahoy-phone-whole.bin"
