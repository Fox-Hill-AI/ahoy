<picture>
  <source media="(prefers-color-scheme: dark)" srcset="brand/logo/lockup-on-dark.svg">
  <img src="brand/logo/lockup.svg" alt="Ahoy" height="72">
</picture>

**A home phone you build, with controls for you.**

Ahoy is an alternative to handing your kid a smartphone with a screen. They call their friends and the people you trust. You decide who,
when, and for how long. It's free and open source, and it runs on a small computer in your own home.

![The phone app, a call, and the parents' controls](docs/img/ahoy.png)

**If you're a parent, start with [Ahoy for parents](docs/parents.md).** This page is for people who like to look inside.

- **You choose the phone.** Build one with a Raspberry Pi, make one from an old computer and a headset, or put together our kit. An old
  tablet or cell phone works too, right in the browser.
- **It's a project.** You and your kid find out how a phone works, and there are [experiments](docs/projects.md) to go on with.
- **You have the controls.** We call them the Helm. Pick the crew, set school hours and bedtime, limit the time with friends, or hush
  everything with one button.
- **Your kid has a real phone.** They get their own flag, and messages when they miss a call. In the app, they can also ask you for more
  time or a new friend.
- **Friends' parents keep their own rules.** Both families say yes first, and both families' hours count.
- **It can have a real phone number.** Bring [your own calling service](docs/lines.md), and Grandma can call from any phone.
- **It stays at home.** Ahoy is one program with one file of data. It has no trackers, and nothing is sent to us.

> [!WARNING]
> **Ahoy can't call 911 by itself.** Keep a phone in the house that can, and show your kids which one it is.
> A phone line that you connect may be able to, once you have set the address with your calling service and made their test call.

## Three ways to start

| | Good for | Where |
|---|---|---|
| **Join somebody's Ahoy** | Most families. There's nothing to install | They send you a link from their Helm |
| **The phone you build** | A family that wants its own | [Ahoy for parents](docs/parents.md), and the [build guide](docs/build.md) |
| **A server** | People who run one already, or want a name of their own | [Install Ahoy](docs/install.md) |

## Pick your hardware

Ahoy isn't tied to one device. [Choose your hardware](docs/hardware.md) compares all of these, with prices.

| Phone | Guide |
|---|---|
| A Raspberry Pi with a sound board and a keypad | [Build guide](docs/build.md) |
| Any Linux computer with a USB headset and a USB number pad | [Make a phone from any Linux computer](docs/any-computer.md) |
| An old cell phone, a tablet, or a laptop | [Use an old cell phone or tablet](docs/old-phones.md) |
| The Ahoy kit: a small board, a handset and twelve keys, without soldering | [Its program](kit/esp32/README.md) |
| Anything with Wi-Fi, a microphone and a speaker | [Make your own phone](docs/make-a-phone.md) |
| Your own ideas | [Things to try](docs/projects.md) |

The server runs on any of these computers, too, on Linux, macOS, or Windows. It needs about 256 MB of memory.

## Try it on your computer

Download the program for your computer from the [newest release](https://github.com/Fox-Hill-AI/ahoy/releases/latest). Unpack
it, and run `./ahoy serve` in that folder. Or build it yourself with [Go](https://go.dev/dl/) 1.27 or newer:

```sh
git clone https://github.com/Fox-Hill-AI/ahoy && cd ahoy
go run ./cmd/ahoy serve
```

It prints a link. Open it, name your home, and you are at the Helm. To see both ends of a call, add a kid, then open
`http://localhost:8080` in a private window and tap **Show the numbers**.

Only want to look? `sh demo/build.sh /tmp/try && python3 -m http.server --directory /tmp/try 8000` gives you a page with two
kids' phones and the Helm, all pretend.

For other devices the server needs a secure address (https), because browsers don't allow a microphone without one.
`ahoy box` takes care of that with a free Tailscale account, and [Install Ahoy](docs/install.md) shows the other ways.

## Add phones

| Who | How |
|---|---|
| Your kid | In the Helm: **Add a kid**, then **Set up a phone** on their page. Open the link on the phone, or point its camera at the picture |
| A friend | **Add somebody**, then **A friend**. Their parent gets the link and says yes for their family |
| Grandma, or a neighbor | **Add somebody**, then **A grandparent or grown-up**. They get a link and call from their own phone |
| Somebody with an ordinary phone | **Add somebody**, then **A phone number**. Needs a [phone line](docs/lines.md) |
| The phone you built | It shows up in the Helm by itself. You say whose it is |
| [Any phone you make](docs/make-a-phone.md) | Pick it up. It reads out six numbers, and you type them in the Helm |

On the phone you built, the keys 1 to 9 call the crew, in the order you set. 0 rings every grown-up in the home at
any hour, and the star key plays messages.

## What has been tested

This page and the guides describe the finished Ahoy. It has made its first real call, but no family uses it every
day yet. If you try something from the right side, please
[tell us how it went](CONTRIBUTING.md).

| Tried | Not tried |
|---|---|
| Calls between browsers (Chromium), also through the relay | Safari, Firefox, iPhones, real Android phones |
| Setting up a box from the first ring to the first call, and moving a family to a new box, with a pretend home phone and a pretend Tailscale | A real phone adapter, a real home phone, and a move with the real Tailscale |
| The memory card for the box in an emulator, from its own Wi-Fi to the home Wi-Fi and to the Wi-Fi of a new router | The memory card in a real box, with real Wi-Fi and real cell phones |
| Ordinary numbers through a real Asterisk 20, and real phone calls over Callcentric | VoIP.ms or any other calling service, FreePBX, 3CX, and the test call for 911 at Callcentric |
| A real Raspberry Pi 3 with a 2-Mics Pi HAT: the setup with the real Tailscale, the first calls, dialing on the number keys of a USB keyboard, and real phone calls over Callcentric. All other calls on an emulated one | Long calls and many calls on the real one, its echo with a loud speaker, and a number pad of its own |
| Phones that people make: a page of Python, and the kit's program on an emulated chip, with bad Wi-Fi and power cuts | The kit's program on a real chip, with a real microphone and speaker |
| A phone from any Linux computer, on two emulated ones: an ordinary PC with the package installed, and an ARM computer with a headset | A real USB headset, speakerphone, or number pad, a real button, and the keypad made of a Raspberry Pi Pico |
| Updating a box from the Helm: a good version, a broken one, and one that never answers, on a computer with Linux | An update on a real Raspberry Pi, and one from a published release |
| The Linux package and the Docker image: installed and started on GitHub's computers. The package also on an emulated PC | A family that runs Ahoy with Docker, and home routers |

## More

- [Ahoy for parents](docs/parents.md): what you need, the steps, the controls, and straight answers
- [Choose your hardware](docs/hardware.md): every kind of phone and server, with prices
- [Build guide](docs/build.md): the parts, the memory card, and putting it together
- [Make your own phone](docs/make-a-phone.md): out of a laptop, a chip that costs a few dollars, or anything else
- [Things to try](docs/projects.md): five small science projects with a phone
- [Install Ahoy](docs/install.md): a box, a home server, Docker, backups, updates
- [Phone lines](docs/lines.md): a phone number for your family with your own calling service, or Asterisk, FreePBX and other SIP systems
- [How it works](docs/how-it-works.md): what runs where, what the server knows, what it can't know
- [A home phone on Ahoy](docs/home-phone.md): an ordinary home phone, through an adapter. Set aside for now
- [Security](SECURITY.md): report a problem, and what Ahoy does and doesn't protect against
- [Contributing](CONTRIBUTING.md)

## License

The program is free under the [Apache License 2.0](LICENSE). Everything it contains from others is listed in
[THIRD_PARTY.md](THIRD_PARTY.md). The name Ahoy and the Captain Ring logo are [not part of the license](TRADEMARKS.md).
