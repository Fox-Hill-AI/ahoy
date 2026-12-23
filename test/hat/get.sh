#!/bin/sh
# Makes a small emulated computer with a pretend sound card, button and lights, in OUT. It is a 64-bit ARM processor like
# the one of a Raspberry Pi 3, with the kernel of Ubuntu: Raspberry Pi's own needs the real hardware.
# Needs qemu-system-aarch64, dtc, cpio, dpkg-deb, unzstd and Go. Usage: test/hat/get.sh OUT
set -eu
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$1" && cd "$1"
at=https://ports.ubuntu.com/ubuntu-ports
if [ ! -f Image ]; then
	for d in noble noble-updates; do
		for part in main universe; do curl -fsS "$at/dists/$d/$part/binary-arm64/Packages.gz" | gunzip; done
	done | awk '$1=="Package:"{p=$2} $1=="Filename:"{print p, $2}' > list
	# Kernels from 7.0 on are packed in a way that this emulator can't start.
	kernel=$(awk '$1 ~ /^linux-image-6[0-9.-]*-generic$/ {sub(/^linux-image-/, "", $1); print $1}' list | sort -V | tail -1)
	for p in "linux-image-$kernel" "linux-modules-$kernel" "linux-modules-extra-$kernel" busybox-static; do
		f=$(awk -v p="$p" '$1==p{f=$2} END{print f}' list)
		[ -z "$f" ] || { curl -fsS -o p.deb "$at/$f" && dpkg-deb -x p.deb x; }
	done
	rm -f p.deb
	mkdir -p root/bin root/m root/dev root/etc root/proc root/sys root/tmp root/data
	cp "$(find x -name busybox -type f)" root/bin/
	for m in soundcore snd snd-timer snd-pcm snd-aloop snd-dummy dev-sync-probe gpio-sim spi-bitbang spi-gpio spidev; do
		f=$(find x -name "$m.ko*")
		case $f in *.zst) unzstd -q -f -o "root/m/$m.ko" "$f" ;; ?*) cp "$f" root/m/ ;; esac
	done
	# The lights are on a pretend SPI bus, on pins of the emulated board that go nowhere.
	qemu-system-aarch64 -M virt,dumpdtb=virt.dtb -cpu cortex-a53 -smp 4 -m 1024 -nographic -netdev user,id=n -device virtio-net-pci,netdev=n 2> /dev/null
	dtc -q -I dtb -O dts -o virt.dts virt.dtb
	gpio=$(sed -n '/pl061@/,/};/s/.*phandle = <\(0x[0-9a-f]*\)>.*/\1/p' virt.dts | head -1)
	sed -i '$d' virt.dts
	cat >> virt.dts <<-X
		spi {
			compatible = "spi-gpio";
			#address-cells = <1>;
			#size-cells = <0>;
			sck-gpios = <$gpio 0 0>;
			mosi-gpios = <$gpio 1 0>;
			cs-gpios = <$gpio 2 1>;
			num-chipselects = <1>;
			spidev@0 { compatible = "rohm,dh2228fv"; reg = <0>; spi-max-frequency = <1000000>; };
		};
	};
	X
	dtc -q -I dts -O dtb -o virt.dtb virt.dts
	gunzip -c "$(find x -name 'vmlinuz-*')" > Image
fi
cp "$here/init" root/
cp "$here/boot.sh" .
cd "$here/../.."
export CGO_ENABLED=0 GOARCH=arm64
go build -o "$OLDPWD/root/ahoy" ./cmd/ahoy
go test -c -tags emulator -o "$OLDPWD/root/room" ./internal/hat
