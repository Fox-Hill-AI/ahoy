#!/bin/sh
# Starts the emulated computer. Usage: boot.sh SERVER PORT, where PORT is one of ours that leads to its room.
# Without a server it only measures how fast the echo is taken out.
cd "$(dirname "$0")"
(cd root && find . | cpio -o -H newc --quiet) > initrd
exec nice -n "${NICE:-0}" qemu-system-aarch64 -M virt -cpu cortex-a53 -smp 4 -m 1024 -accel tcg,thread=multi -nographic -no-reboot \
	-kernel Image -initrd initrd -dtb virt.dtb -append "console=ttyAMA0 quiet panic=-1 ${1:+server=$1}" \
	-netdev "user,id=n,hostfwd=tcp:127.0.0.1:${2:-7000}-:7000" -device virtio-net-pci,netdev=n
