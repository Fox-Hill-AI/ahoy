# Ahoy on an emulated computer with a pretend board

A real Raspberry Pi with a 2-Mics Pi HAT can't be in a test. This comes close: an emulated 64-bit ARM computer with a
real Linux, whose kernel pretends to have a sound card (`snd-aloop`), a button (`gpio-sim`), lights (`spidev`) and a USB
number pad (`uinput`). A program next to Ahoy is the room around the board. It presses the button and the keys, hums into
the microphones, listens at the speaker, and lets the microphones hear the speaker, so that there is an echo to take out.

    test/hat/get.sh /tmp/hat                                          # once, and after every change of the program
    go build -o ahoy ./cmd/ahoy
    cd test && EMULATOR=/tmp/hat/boot.sh AHOY=../ahoy node hat/hat.mjs   # about a minute

With `KIND=phone` the same computer is an ordinary one with a headset: `--phone` instead of `--hat`, a sound card with 48,000 numbers a
second and one microphone, no lights, and a button on a pin.

`SHOW=1` also prints what the emulated computer says. It needs `qemu-system-aarch64`, `dtc`, `cpio`, `dpkg-deb`, `unzstd`,
and Playwright like the other tests in `test`. It isn't part of `test/all.sh`: the emulation is slow, and on a busy
computer the sound has holes, which a real Raspberry Pi shouldn't have. If the calls fail, try `NICE=-15` as root.

What it can't show: the sound chip, its driver and its volume, how loud a real speaker and a real room are, the speed of
a Raspberry Pi 3, and whether the lights shine.
