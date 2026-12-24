<picture>
  <source media="(prefers-color-scheme: dark)" srcset="brand/logo/lockup-on-dark.svg">
  <img src="brand/logo/lockup.svg" alt="Ahoy" height="72">
</picture>

**An ordinary home phone, with controls for you.**

Ahoy is an alternative to handing your kid a smartphone with a screen. They pick up, press a key, and call their friends and the
people you trust. You decide who, when and for how long. It's free and open source, and it runs on a small box in your own home.

![The phone app, a call and the parents' controls](docs/img/ahoy.png)

**If you're a parent, start with [Ahoy for parents](docs/parents.md).** This page is for people who like to look inside.

- **Use the phone you have.** Plug it into an adapter, and the adapter into a Raspberry Pi. The Pi joins your Wi-Fi. An old tablet or
  cell phone works too, right in the browser.
- **You have the controls.** We call them the Helm. Pick the crew, set school hours and bedtime, limit the time with friends, or hush
  everything with one button.
- **Your kid has a real phone.** They get their own flag, messages when nobody answers, and a way to ask you for more time or a new friend.
- **Friends' parents keep their own rules.** Both families say yes first, and both families' hours count.
- **It can have a real phone number.** Bring [your own calling service](docs/lines.md), and Grandma can call from any phone.
- **It stays at home.** Ahoy is one program with one file of data. It has no trackers, and nothing is sent to us.

> [!WARNING]
> **Ahoy can't call 911 by itself.** Keep a phone in the house that can, and show your kids which one it is.
> A phone line that you connect may be able to, once you have set the address with your calling service and made their test call.

## Three ways to start

| | Good for | Where |
|---|---|---|
| **Join somebody's Ahoy** | Most families. There is nothing to install | They send you a link from their Helm |
| **An Ahoy box** | A family that wants its own, with a home phone | [Ahoy for parents](docs/parents.md), and the [build guide](docs/build.md) |
| **A server** | People who run one already, or want a name of their own | [Install Ahoy](docs/install.md) |

## Try it on your computer

You need [Go](https://go.dev/dl/) 1.27 or newer.

```sh
git clone https://github.com/Fox-Hill-AI/ahoy && cd ahoy
go run ./cmd/ahoy serve
```

It prints a link. Open it, name your home, and you are at the Helm. To see both ends of a call, add a kid, then open
`http://localhost:8080` in a private window and tap **Show the numbers**.

Only want to look? `sh demo/build.sh /tmp/try && python3 -m http.server --directory /tmp/try 8000` gives you a page with two
kids' phones and the Helm, all pretend.

For other devices the server needs a secure address (https), because browsers don't allow a microphone without one.
`go run ./cmd/ahoy box` takes care of that with a free Tailscale account, and [Install Ahoy](docs/install.md) shows the other ways.

## Add phones

| Who | How |
|---|---|
| Your kid | In the Helm: **Add a kid**, then **Set up a phone** on their page. Open the link on the phone, or point its camera at the picture |
| A friend | **Add somebody**, then **A friend**. Their parent gets the link and says yes for their family |
| Grandma, or a neighbor | **Add somebody**, then **A grandparent or grown-up**. They get a link and call from their own phone |
| Somebody with an ordinary phone | **Add somebody**, then **A phone number**. Needs a [phone line](docs/lines.md) |
| A home phone on the box | It shows up in the Helm by itself. You say whose it is |
| No home phone, but a Raspberry Pi and a sound board | [A 2-Mics Pi HAT](deploy/hat/README.md) with a button to call, answer and hang up |

On a home phone the keys 1 to 9 call the crew, in the order you set. 0 rings every grown-up in the home at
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
| Ordinary numbers through a real Asterisk 20 | Callcentric, VoIP.ms or any other calling service, FreePBX, 3CX |
| A real Raspberry Pi 3 with a 2-Mics Pi HAT: the setup with the real Tailscale, and a first call. All other calls on an emulated one | Long calls and many calls on the real one, and its echo with a loud speaker |
| The Linux package, in a container | The Docker image, and home routers |

## More

- [Ahoy for parents](docs/parents.md): what you need, the steps, the controls, and straight answers
- [Build guide](docs/build.md): the parts, the memory card, and plugging it together
- [Install Ahoy](docs/install.md): a box, a home server, Docker, backups, updates
- [Phone lines](docs/lines.md): a phone number for your family with your own calling service, or Asterisk, FreePBX and other SIP systems
- [How it works](docs/how-it-works.md): what runs where, what the server knows, what it can't know
- [Security](SECURITY.md): report a problem, and what Ahoy does and doesn't protect against
- [Contributing](CONTRIBUTING.md)

## License

The program is free under the [Apache License 2.0](LICENSE). Everything it contains from others is listed in
[THIRD_PARTY.md](THIRD_PARTY.md). The name Ahoy and the Captain Ring logo are [not part of the license](TRADEMARKS.md).
