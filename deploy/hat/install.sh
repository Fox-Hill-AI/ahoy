#!/bin/sh
# Turns a Raspberry Pi with a ReSpeaker 2-Mics Pi HAT V2.0 and Raspberry Pi OS Lite (64-bit) into a telephone and a small
# phone system of its own. Run it with sudo, or let the first start do it (see README.md). It can be run again at any
# time, for example with a newer program next to it: nothing the family has set up is lost.
#   sudo sh install.sh                 for a family
#   sudo sh install.sh --test-builds   for people who work on Ahoy: a captain can send programs to this box in the Helm that
#                                      nobody has signed
set -eu
here=$(cd "$(dirname "$0")" && pwd)
boot=/boot/firmware
say() { echo "ahoy: $*"; }
stop() { echo "ahoy: $*" >&2; exit 1; }
put() { install -D -m "$1" "$here/files/$2" "$3"; }

tests=no
case "$*" in
"") ;;
--test-builds) tests=yes ;;
*) stop "the only thing you can say here is --test-builds" ;;
esac
[ "$(id -u)" = 0 ] || stop "please run this with sudo"
[ "$(uname -m)" = aarch64 ] || stop "this needs the 64-bit system"
[ -f $boot/config.txt ] || stop "this is not Raspberry Pi OS: there is no $boot/config.txt"
[ -f "$here/ahoy" ] || stop "the program 'ahoy' is not next to this file"
for g in audio gpio spi input; do
	getent group $g > /dev/null || stop "this system has no group $g, is it Raspberry Pi OS?"
done

# A running program can't be written over, but it can be replaced.
install -D -m 755 "$here/ahoy" /opt/ahoy/ahoy.new
mv /opt/ahoy/ahoy.new /opt/ahoy/ahoy
ln -sf /opt/ahoy/ahoy /usr/local/bin/ahoy # so that a person can type "ahoy sound"
mkdir -p /etc/ahoy
if [ $tests = yes ] && ! grep -qs '^AHOY_TEST_BUILDS=true' /etc/ahoy/box.conf; then
	printf '\nAHOY_TEST_BUILDS=true\n' >> /etc/ahoy/box.conf
	say "a captain can send test builds in the Helm now"
fi
install -m 644 "$here/LICENSE" "$here/THIRD_PARTY.md" /opt/ahoy/
put 644 ahoy.sysusers /usr/lib/sysusers.d/ahoy.conf
put 644 ahoy-box.service /etc/systemd/system/ahoy-box.service
put 644 ahoy-keeper.service /etc/systemd/system/ahoy-keeper.service
put 644 networkmanager.conf /etc/NetworkManager/conf.d/ahoy.conf
systemd-sysusers ahoy.conf
systemctl daemon-reload
systemctl enable -q ahoy-box.service

[ -f $boot/hat.txt ] || install -m 644 "$here/files/hat.txt" $boot/hat.txt
put 644 respeaker-2mic-v2_0.dtbo $boot/overlays/respeaker-2mic-v2_0.dtbo
if ! grep -q '^dtoverlay=respeaker-2mic-v2_0' $boot/config.txt; then
	cat "$here/files/config.txt" >> $boot/config.txt
	say "the board on top is known now"
elif ! grep -q '^dtparam=.*spi=on' $boot/config.txt; then # somebody has followed the instructions of the board's maker
	printf '\n# Ahoy: the lights of the board on top\n[all]\ndtparam=spi=on\n' >> $boot/config.txt
	say "the lights are known now"
fi
sync
say "done. Restart now: sudo reboot"
