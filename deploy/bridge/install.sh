#!/bin/sh
# Turns a Raspberry Pi with Raspberry Pi OS Lite (64-bit, "trixie") into an Ahoy Bridge.
# Run it with sudo, or let the first start do it (see README.md). It can be run again at any time.
#
# If the program "ahoy" is next to this file, the box becomes a real Ahoy Bridge. If only "linetest" is there, it
# becomes a line test: dial tone, digits, bell and sound, without any calling service.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=${AHOY_ROOT:-}              # only for trying this out in a folder
boot=$root/boot/firmware
say() { echo "ahoy: $*"; }
stop() { echo "ahoy: $*" >&2; exit 1; }
put() { install -D -m "$1" "$here/files/$2" "$root$3"; }

program=ahoy
[ -f "$here/ahoy" ] || program=linetest
if [ -z "$root" ]; then
	[ "$(id -u)" = 0 ] || stop "please run this with sudo"
	[ "$(uname -m)" = aarch64 ] || stop "this needs the 64-bit system"
	[ -d /sys/class/net/eth0 ] || stop "this board has no network socket named eth0"
fi
[ -f "$here/$program" ] || stop "the program '$program' is not next to this file"

install -D -m 755 "$here/$program" "$root/opt/ahoy/$program"
put 644 ahoy.sysusers /usr/lib/sysusers.d/ahoy.conf
put 644 light.rules /etc/udev/rules.d/90-ahoy-light.rules
put 644 ahoy-bridge.service /etc/systemd/system/ahoy-bridge.service
put 644 ahoy-linetest.service /etc/systemd/system/ahoy-linetest.service
put 644 ahoy-wifi.service /etc/systemd/system/ahoy-wifi.service
put 755 ahoy-wifi /opt/ahoy/ahoy-wifi
put 644 networkmanager.conf /etc/NetworkManager/conf.d/ahoy.conf
put 600 ahoy-phone.nmconnection /etc/NetworkManager/system-connections/ahoy-phone.nmconnection
put 644 sysctl.conf /etc/sysctl.d/90-ahoy.conf
put 644 journald.conf /etc/systemd/journald.conf.d/ahoy.conf

# The light on the front: three pins become lights of the kernel. It blinks blue until the program takes over.
if ! grep -q '^# Ahoy light' "$boot/config.txt"; then
	cat "$here/files/light.txt" >> "$boot/config.txt"
	say "light added"
fi
install -D -m 644 "$here/files/wifi.txt" "$root/opt/ahoy/wifi.txt"
for f in wifi.txt phone.txt; do
	[ -f "$boot/$f" ] || install -m 644 "$here/files/$f" "$boot/$f"
done

[ -z "$root" ] || exit 0

# An early trixie image can lose its Wi-Fi after a power cut (raspberrypi/trixie-feedback issue 99).
nm=$(dpkg-query -W -f '${Version}' network-manager)
if dpkg --compare-versions "$nm" lt 1.52.1-1+rpt5; then
	say "updating the network software"
	if ! { apt-get update -q && DEBIAN_FRONTEND=noninteractive apt-get install -q -y --only-upgrade network-manager; }; then
		say "that did not work, please run this again later"
	fi
fi

systemd-sysusers ahoy.conf
systemctl daemon-reload
systemctl enable -q ahoy-wifi.service
if [ $program = ahoy ]; then
	systemctl disable -q ahoy-linetest.service 2>/dev/null || true
	systemctl enable -q ahoy-bridge.service
else
	systemctl disable -q ahoy-bridge.service 2>/dev/null || true
	systemctl enable -q ahoy-linetest.service
fi
sync
say "done. Restart the box now: sudo reboot"
