<picture>
  <source media="(prefers-color-scheme: dark)" srcset="brand/logo/lockup-on-dark.svg">
  <img src="brand/logo/lockup.svg" alt="Ahoy" height="72">
</picture>

**Build a home phone for your kids with one Raspberry Pi.**

Your kid presses **1** to call Dad. Dad can answer in the Ahoy web app on his phone.
If he misses it, the Pi can try his cell number. Your kid only has to remember **1**.

The Pi is the phone and the server. Plug in a speaker, add a board with microphones, and use the button or a USB number pad.
From your own phone, you choose who your kid can call, when, and for how long.

<p>
  <img src="docs/img/crew.png" alt="Juniper picks Dad from her crew" width="225">
  <img src="docs/img/switched.png" alt="The call to Dad switches to his phone number" width="225">
  <img src="docs/img/home.png" alt="Dad can see who is on each key and change the order" width="225">
</p>

**[Build the phone](docs/build.md)** · [Make the first call](docs/parents.md) · [Set up Dad’s backup number](docs/routing.md) · [Try the demo](#try-it-on-your-computer)

Ahoy is free and open source. Calls between Ahoy phones need no phone plan.
To call a cell number or landline, connect [your own calling service](docs/lines.md). Its rates apply.

> [!WARNING]
> **Keep a phone that can call emergency services and show your kids where it is.**
> Ahoy needs power and a network. It can’t call 911 on its own. On a keypad, **0** rings your family’s captains in Ahoy.

## Start here

| What you have | Where to start |
|---|---|
| A Raspberry Pi and a spare microSD card | [Pick the parts and write the card](docs/build.md). The Pi runs everything Ahoy needs at home. |
| An Ahoy phone that already rings | Open [ahoy.local](http://ahoy.local) on your home WiFi. Use the secure link there for your family’s app. |
| A Pi that’s ready for a keypad or a case | [Try the Keybow or print a Grid](hardware/README.md). You can try the controls in a browser before buying parts. |
| An invitation from another family | Open their link on your phone. [Set up a tablet or old phone](docs/old-phones.md) for your kid. Their computer hosts your family’s data. |
| An old laptop or spare PC | [Use Linux and a USB headset](docs/any-computer.md), or [run the server](docs/install.md) and use a browser as the phone. |
| Anything with WiFi, a microphone, and a speaker | [Make your own phone](docs/make-a-phone.md). Start with one page of Python, or put [our program](kit/esp32/README.md) on a small ESP32 board. |

**Already running Ahoy?** Open **Settings → New versions → Look now** on a paired captain’s phone.
If you’re on v0.1.0, [upgrade the card once](docs/build.md#if-you-dont-see-the-update-button).
From v0.4.0 on, you can [install a signed release](docs/build.md#when-theres-a-newer-ahoy) from your phone.
See the [latest downloads](https://github.com/Fox-Hill-AI/ahoy/releases/latest).

## Run the phone from your cell

The **Helm** is the part of the app where parents manage the phone. A parent with these controls is a **captain**.
The people a kid can call are their **crew**.

- Open **Settings → Manage home phone** to see the Pi, change the speed dials, print a card, or check for updates.
- Tap Dad’s flag and choose **Add a backup number**. The Pi tries his app for up to 15 seconds. If there’s no connected app or notification address, it can try the number right away. [See exactly when it dials](docs/routing.md).
- If Dad’s cell stays quiet, open **Calls**. Starting with v0.4.1, you can [check whether Ahoy tried the number](docs/routing.md#if-the-number-stays-quiet) and see what the calling service reported.
- Open your kid’s page to set school hours, bedtime, and time with friends. For calls between families, both families have a say.
- Use **Settings → Save a copy** before you change the card. [Keep the file and its password](docs/install.md#backups).

Your Pi stores the crew, rules, messages, and call history. The standard setup uses Tailscale to give the app a public HTTPS address.
[See what leaves the house](docs/how-it-works.md) and [how to protect the phone](SECURITY.md).

## Try it on your computer

The demo puts two kids’ phones and a parent’s controls on one page. You can call Dad, let it ring, and watch the number take over.
The demo uses pretend calls. It won’t dial a number or ask for your microphone.

From a checkout with a POSIX shell and Python 3, run the following commands.

```sh
sh demo/build.sh /tmp/ahoy-demo
python3 -m http.server --bind 127.0.0.1 --directory /tmp/ahoy-demo 8000
```

Open [the demo](http://127.0.0.1:8000). Stop it with Ctrl+C.

For a real call on the same computer, use [Go](https://go.dev/dl/) 1.27.5 or newer.

```sh
git clone https://github.com/Fox-Hill-AI/ahoy
cd ahoy
go run ./cmd/ahoy serve --listen 127.0.0.1:8080 --data "$(mktemp -d)"
```

This starts a new home in a temporary folder on your computer. Open the setup link the program prints.
Name your home and add a kid.
Open [the phone](http://localhost:8080) in a private window and tap **Show the numbers**.
On your kid’s page, choose **Set up a phone → Six numbers** and enter those digits.
For a phone on another device, [give the server an HTTPS address](docs/install.md).

## What has been tested

| Where | What worked | Still worth testing |
|---|---|---|
| A Raspberry Pi 3 with a ReSpeaker 2-Mics Pi HAT V2.0 | Setup with Tailscale, calls, USB keyboard dialing, and phone calls through Callcentric | Long calls, loudspeaker echo, and a dedicated number pad |
| Chromium, the Ahoy server, and a local Asterisk phone system | Answering in the app, trying the backup number, calling back with permission, and checking a refused call from key 9 | A real cell on WiFi and mobile data, carrier voicemail, and calls with a locked screen |
| A Raspberry Pi and a Linux test box | Installing a test build from the Helm on the Pi, plus [automatic rollback](docs/how-it-works.md#updates) on Linux when the new program fails or stops responding | Recovery on a physical Pi after a failed update |
| Grid and Keybow prototypes | Offline previews, keypad programs with simulated switches, and printed label dimensions | Physical fit, a real USB keypad, and the speaker in the printed case |
| An emulated ARM computer | The button, keypad, audio, and echo control with simulated hardware | Different boards, speakers, and microphones |
| Phones that people make | A page of Python, and our program on an emulated ESP32 chip, with bad WiFi and power cuts | A real chip with a real microphone and speaker, and 911 from one of these phones |
| Automated setup and recovery | A first call and a move to a replacement box with simulated hardware and Tailscale | Restoring a family to a second physical Pi |
| Other setups | Chromium calls through a relay, Linux packages, and Docker startup | Other browsers, providers, home routers, and day-to-day use |

The real Callcentric calls and the automated backup-number tests are separate.
[Help test a setup](CONTRIBUTING.md) or [report a security issue privately](SECURITY.md).

## More guides

- [Compare hardware](docs/hardware.md), [try a project with your kid](docs/projects.md), or [make your own phone](docs/make-a-phone.md).
- [Run your own server](docs/install.md), [connect a phone line](docs/lines.md), or [read the Pi installation notes](deploy/hat/README.md).
- [Look inside Ahoy](docs/how-it-works.md) or read about the [older phone adapter experiment](docs/home-phone.md).

## License

Ahoy uses the [Apache License 2.0](LICENSE). See [third-party notices](THIRD_PARTY.md) for the work it includes.
The [Ahoy name and Captain Ring logo](TRADEMARKS.md) have separate terms.
