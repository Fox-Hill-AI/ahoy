# The program for the kit's chip

An Ahoy phone on an ESP32-S3, a chip with WiFi that costs a few dollars. It has its own page to set up the WiFi, it checks the
certificate of your Ahoy, and it calls like any other phone.

> [!NOTE]
> **It makes calls on an emulated chip. No real one has run it yet.** What the emulator can't show is WiFi, the sound chips, the
> keypad and the lights. If you try it, please [tell us](../../CONTRIBUTING.md) what happened.

## What you need

Until the kit has a board of its own, we use one that you can buy, as a phone that talks into the room:

| | |
|---|---|
| [Waveshare ESP32-S3-AUDIO-Board](https://www.waveshare.com/esp32-s3-audio-board.htm) | with microphones, a sound chip and seven lights on it |
| A small speaker, 8 ohms | for the plug on the board |
| A keypad with 3 columns and 4 rows | for example [Adafruit 1824](https://www.adafruit.com/product/1824). You need it to call anybody, also for Help or 911: the board's own button only answers and hangs up |

| Keypad | Pin on the board |
|---|---|
| columns 1, 2, 3 | GPIO 3, 4, 5 |
| rows 1 2 3, 4 5 6, 7 8 9, \* 0 # | GPIO 6, 7, 8, 9 |

They are on the connector for a display. Look at the keypad's own data sheet for the order of its wires.

## Put the program on it

You need [Docker](https://docs.docker.com/get-docker/), and nothing else to build it:

```sh
./build.sh
```

Then write it to the board, connected with its USB cable. This is `pip install esptool` once, and then:

```sh
esptool --chip esp32s3 write_flash 0 build/board/ahoy-phone-whole.bin
```

That also erases what the phone remembers. If you have Espressif's ESP-IDF 5.5 on your computer, `idf.py build flash monitor` does it all.

## Set it up

1. The lights fade in and out in white. The phone has opened a WiFi of its own, called **Ahoy phone**.
2. Connect a cell phone or a laptop to it. A page opens. If it doesn't, go to `http://192.168.4.1`.
3. Choose your home WiFi and type its password. If your Ahoy isn't the box in this house, open **More** and type its address.
4. Press the first button. A voice reads out six numbers. Type them in the Helm.

If it only beeps, it can't find your Ahoy. Look at the address under **More** again.

To change the WiFi later, hold the button marked BOOT for five seconds. When the phone moves to another family, tick **This phone moves
to another Ahoy** under **More**. Then it makes a new secret, and the new Ahoy can't use the old one.

| Light | |
|---|---|
| All, white, in and out | It waits for the WiFi setup |
| One, orange, in and out | It can't get on the WiFi |
| One, blue, in and out | It's looking for Ahoy, or it belongs to nobody yet |
| One, dim green | Ready |
| All, green, blinking | Somebody calls |
| All, green | The microphone is on |

## Another board

Write one file like [`main/board_waveshare.c`](main/board_waveshare.c). It does what [`main/board.h`](main/board.h) lists: bring 20 ms from the
microphone, play 20 ms, look at the keys, and show how things are. Add it to `main/Kconfig.projbuild` and `main/CMakeLists.txt`.

## Without a board

The same program runs on a chip that a computer pretends to be, with pretend hands:

```sh
./build.sh pretend
./emulate.sh http://10.0.2.2:8080      # your own computer, as the chip sees it
```

Type `up`, `key 1` or `down`. The real tests do the same by themselves. From the top folder of Ahoy:

```sh
go build -o ahoy ./cmd/ahoy
(cd test && AHOY=../ahoy KIT=esp32 node --test kit.test.mjs)
```

## What's missing

- It can't update itself over WiFi yet. There is room for it: the memory has two places for the program.
- The chip has no clock that keeps the time, so it doesn't notice when a certificate has run out. It does check who made it, and for which name.
- The very first time, it finds the box in your house without https, so its secret crosses your WiFi once for everybody on it to read. After
  that it only takes ways with a certificate.
- The secret and the WiFi password are in the chip's memory, not locked. Somebody who holds the phone and has a cable can read them.
