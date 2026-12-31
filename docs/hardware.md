# Choose your hardware

Start with what your kid will press to call you. You can build a phone with one button, add a number pad,
or give them an old tablet with a flag for each person.

Ahoy needs a **phone** to pick up sound and play it, and a **server** to keep your family’s rules and connect calls.
A Raspberry Pi can do both jobs. If another family hosts your account, you only need the phone.

## Pick a phone

| If you want to… | Use | What you get |
|---|---|---|
| Build a phone without a screen | [Pi 3 Model B and ReSpeaker 2-Mics Pi HAT V2.0](build.md) | Microphones, lights, and a button. Plug in a speaker or headphones. The same Pi hosts your family. |
| Give each person a key | Add a wired USB number pad to the Pi | Keys **1** through **9** call the crew. **0** rings the captains in Ahoy. **✱** plays messages. |
| Use equipment you own | [A Linux computer, USB headset, and number pad](any-computer.md) | A phone and server in one, or another phone on an existing Ahoy. |
| Let your kid see who’s calling | [An old phone, tablet, or laptop](old-phones.md) | The web app shows flags, hours, and requests. It needs an Ahoy server. |
| Build a keypad together | [A small electronics project](projects.md) | A chance to wire your own keys and see how they work. |
| Make a phone out of something else | [A laptop, a small ESP32 board, or anything with WiFi, a microphone, and a speaker](make-a-phone.md) | A phone that is your own design, in any programming language. It needs an Ahoy server. |

Try a USB keyboard before buying a separate keypad. If you use the board button alone, press once for the first person,
twice for the second, and so on. You can print the names and flags from **Settings → Manage home phone**.

Want a key for each name? [Try the hardware previews](../hardware/README.md) on your computer.
The Keybow plugs into USB. Grid R4 combines the speaker, keypad, and Pi in a printable case.
Both are prototypes. Start with the audio setup you know works.

[Our program for a small ESP32-S3 board](../kit/esp32/README.md) turns it into a phone with a speaker and twelve keys.
So far it has made its calls on an emulated chip. A real board comes next.

You can mix these. A kid’s Pi and tablet can ring for the same call.
Dad can use [one flag for his app and cell number](routing.md) on both.

> [!WARNING]
> Keep a phone that can call emergency services. Ahoy can’t do that by itself.
> With only a button, the Pi can’t dial Help or an emergency number.

## Pick a server

Choose a computer you can leave on. Ethernet is useful if the router is nearby. WiFi also works.

- **Pi with a sound board.** The [build guide](build.md) installs the phone and server together. You need no second computer after setup.
- **A computer you already own.** Use [box mode](install.md#the-short-way-an-ahoy-box) on Linux, macOS, or Windows.
  [Keep a laptop awake](any-computer.md#keep-a-laptop-awake) if you close the lid.
- **A separate server.** Run [Ahoy with your own address](install.md#1-choose-how-phones-reach-it) on an always-on computer or a rented server.
  Allow for the cost of the server and domain name.

The [ordinary handset and adapter](home-phone.md) is an older experiment. The ReSpeaker build needs neither.

## Before you buy

Check the [tested hardware](../README.md#what-has-been-tested), particularly the version printed on the sound board.
Allow for the card, power supply, speaker, and any cables. A [calling service](lines.md) is a separate expense
only if you want to call regular phone numbers.
