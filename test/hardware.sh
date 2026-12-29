#!/bin/sh
# Exercise the keypads without plugging in a USB device. Use the HID library
# shipped with Grid for the earlier prototypes, too.
set -eu
cd "$(dirname "$0")/.."
export PYTHONPATH="$PWD/hardware/grid/keypad/lib"
for kit in captain desk; do
	python3 -B -S "hardware/$kit/src/test_keys.py"
	python3 -B -S "hardware/$kit/src/test_hid.py"
done
python3 -I -B -S hardware/grid/src/test_hid.py
python3 -I -B -S hardware/keybow/Checks/test_profile.py
