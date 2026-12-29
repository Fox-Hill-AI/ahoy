# Test a Pi phone without a Pi

Run a Linux ARM64 phone under QEMU. Pair it with a browser, place a call in each direction,
and check the button, keypad, and sound. With local Asterisk, one more call tries Dad’s app,
waits for it to go unanswered, and reaches his backup number over the test line.

The host runs the Ahoy server and Chromium. The guest runs the phone. This tests the hardware interface
separately from [the combined Pi service](../../deploy/hat/README.md).

## Run the tests

Use Linux with Go, Node, [the browser test dependencies](../../CONTRIBUTING.md#run-the-tests),
`qemu-system-aarch64`, `dtc`, `cpio`, `dpkg-deb`, `unzstd`, and `curl`.
The first run downloads an Ubuntu kernel and modules. Asterisk runs on loopback.
The backup test skips if the test harness can’t find it. No provider account is needed.

From the repository root, build the guest and host after each code change.

```sh
test/hat/get.sh /tmp/hat
go build -o ahoy ./cmd/ahoy
cd test
EMULATOR=/tmp/hat/boot.sh AHOY=../ahoy node --test hat/hat.mjs
```

To test the generic Linux phone, stay in `test` and run it again.

```sh
KIND=phone EMULATOR=/tmp/hat/boot.sh AHOY=../ahoy node --test hat/hat.mjs
```

Run one at a time. Asterisk tests share local ports. Add `SHOW=1` to print the guest log.

## What to look for

- **Board mode** uses the ReSpeaker path with simulated button, LEDs, keypad, and audio.
- **Phone mode** uses a 48 kHz sound card like a USB headset, one microphone, and a GPIO button.
- The guest kernel provides `snd-aloop`, `gpio-sim`, `spidev`, and `uinput`. A second program acts as the room.
  It plays sounds into the microphones, measures the speaker, and feeds some sound back to test echo cancellation.
- The backup call checks two tones in sequence, the number reached on the test system, and hang-up.
  [The browser suite](../routing.test.mjs) also checks callbacks, declines, and phone number privacy.

This suite runs separately from `test/all.sh`. A busy host can leave gaps in simulated sound.
For a failure, keep the packet count, echo and voice readings, and any “hole in the sound” messages.
Repeat on an idle host before drawing conclusions about a real board.

The emulator can’t verify the physical driver, wiring, speaker levels, room acoustics, LED brightness,
or the speed of a particular Pi. [Check the hardware](../../docs/build.md) before relying on it.
