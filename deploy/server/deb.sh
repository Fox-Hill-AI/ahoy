#!/bin/sh
# Makes the package for Debian, Ubuntu and Raspberry Pi OS from a finished program.
# Usage: deploy/server/deb.sh PROGRAM ARCHITECTURE VERSION OUT
#   ARCHITECTURE is amd64, arm64 or armhf
set -eu
program=$1 arch=$2 version=${3#v} out=$4
here=$(cd "$(dirname "$0")" && pwd)
tree=$(mktemp -d)
trap 'rm -rf "$tree"' EXIT
chmod 755 "$tree"
put() { install -D -m "$1" "$2" "$tree$3"; }
put 755 "$program" /usr/bin/ahoy
put 644 "$here/ahoy.service" /usr/lib/systemd/system/ahoy.service
put 644 "$here/ahoy-box.service" /usr/lib/systemd/system/ahoy-box.service
put 644 "$here/ahoy-keeper.service" /usr/lib/systemd/system/ahoy-keeper.service
put 644 "$here/ahoy-phone.service" /usr/lib/systemd/system/ahoy-phone.service
put 644 "$here/ahoy.sysusers" /usr/lib/sysusers.d/ahoy-server.conf
put 640 "$here/ahoy.conf" /etc/ahoy/ahoy.conf
put 640 "$here/box.conf" /etc/ahoy/box.conf
put 640 "$here/phone.conf" /etc/ahoy/phone.conf
put 644 "$here/../../LICENSE" /usr/share/doc/ahoyphone/copyright
put 644 "$here/../../THIRD_PARTY.md" /usr/share/doc/ahoyphone/THIRD_PARTY.md
mkdir -m 755 "$tree/DEBIAN"
cat > "$tree/DEBIAN/control" <<END
Package: ahoyphone
Version: $version
Architecture: $arch
Maintainer: The Ahoy project <root@localhost>
Section: comm
Priority: optional
Depends: systemd
Installed-Size: $(du -sk "$tree" | cut -f1)
Homepage: https://github.com/Fox-Hill-AI/ahoy
Description: private phone system for your family
 A server that lets kids call the people their family has said yes to, from
 a phone app in the browser or a phone the family has built. With a headset
 and a number pad, this computer can be such a phone itself.
END
printf '%s\n' /etc/ahoy/ahoy.conf /etc/ahoy/box.conf /etc/ahoy/phone.conf > "$tree/DEBIAN/conffiles"
cat > "$tree/DEBIAN/postinst" <<'END'
#!/bin/sh
set -e
[ "$1" = configure ] || exit 0
systemd-sysusers ahoy-server.conf
[ -d /run/systemd/system ] || exit 0
systemctl daemon-reload
if [ -z "$2" ]; then
	# The first time, a person decides which one starts.
	cat <<'NEXT'
Ahoy is installed. There are two ways to go on:
  At home, set up from a cell phone:   sudo systemctl enable --now ahoy-box
  A server with an address you have:   sudo nano /etc/ahoy/ahoy.conf, then sudo systemctl enable --now ahoy
Should this computer be a phone, too? Say so in /etc/ahoy/box.conf first.
NEXT
else
	systemctl try-restart ahoy.service ahoy-box.service ahoy-phone.service
fi
END
cat > "$tree/DEBIAN/prerm" <<'END'
#!/bin/sh
set -e
if [ "$1" = remove ] && [ -d /run/systemd/system ]; then
	systemctl disable --now ahoy.service ahoy-box.service ahoy-phone.service || true
fi
END
cat > "$tree/DEBIAN/postrm" <<'END'
#!/bin/sh
set -e
[ ! -d /run/systemd/system ] || systemctl daemon-reload
# "purge" keeps /var/lib/ahoy: it is a family's data, and only a person should delete it. The other folder has only programs.
[ "$1" != purge ] || rm -rf /var/lib/ahoy-keeper
END
chmod 755 "$tree/DEBIAN/postinst" "$tree/DEBIAN/prerm" "$tree/DEBIAN/postrm"
mkdir -p "$out"
# xz, because an older Debian can't open what Ubuntu packs by itself.
dpkg-deb -Zxz --root-owner-group --build "$tree" "$out/ahoyphone_$arch.deb" >/dev/null
echo "$out/ahoyphone_$arch.deb"
