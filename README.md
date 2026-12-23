<picture>
  <source media="(prefers-color-scheme: dark)" srcset="brand/logo/lockup-on-dark.svg">
  <img src="brand/logo/lockup.svg" alt="Ahoy" height="72">
</picture>

**A phone for your kid that rings only for people you trust.** Ahoy is a free, open-source calling platform for families with
kids between 8 and 15. You decide who can call, when, and for how long. You run it in your own home, so the list of who calls
whom stays there, and there is nothing to pay each month.

![The phone app, a call and the parents' controls](docs/img/ahoy.png)

**If you're a parent, start with [Ahoy for parents](docs/parents.md).** It has what you need, what it costs, and eleven steps that you
and your kid do together. The rest of this page is for people who like to look inside.

- **Use the phones you have.** An ordinary home phone on an [Ahoy box](deploy/bridge/README.md), or an old cell phone, tablet or
  laptop with the page open. No app store, no phone number, no account for the kid.
- **You have the Helm, your controls.** Who is in the crew, school hours, quiet time, night, minutes with friends, days off, and a
  button that hushes everything.
- **Your kid has a real phone.** Their own flag, messages when nobody answers, and a way to ask you for more time or a new friend.
- **Friends' families keep their own rules.** Both families say yes, and both families' hours count.
- **It talks to other phone systems.** Connect a SIP line or your own PBX, and ordinary numbers can join a crew. See [Phone lines](docs/lines.md).
- **One program, one file of data.** No trackers, and nothing is sent to us.

> [!WARNING]
> **Ahoy can't call 911 by itself.** Keep a phone in the house that can, and show your kids which one it is.
> A phone line that you connect may be able to, once you have set the address with your phone company and made their test call.

## Is it ready?

Not for a family to rely on yet. This is what has been tried so far:

| Tried | Not tried |
|---|---|
| Calls between browsers (Chromium), also through the relay | Safari, Firefox, iPhones, real Android phones |
| Setting up a box from the first ring to the first call, and moving a family to a new box, with a pretend home phone and a pretend Tailscale | A real phone adapter, a real Raspberry Pi, a real home phone, the real Tailscale |
| The memory card for the box, in an emulator | The memory card in a real box |
| Ordinary numbers through a real Asterisk 20 | FreePBX, 3CX, Twilio or any phone company |
| A Raspberry Pi with a 2-Mics Pi HAT, emulated, with a pretend sound card | The real board, its sound and its echo |
| The Linux package, in a container | The Docker image, and home routers |

If you try something from the right side, please [tell us how it went](CONTRIBUTING.md).

## Three ways to start

| | Good for | Where |
|---|---|---|
| **Join somebody's Ahoy** | Most families. There is nothing to install | They send you a link from their Helm |
| **An Ahoy box** | A family that wants its own, with a home phone | [Ahoy for parents](docs/parents.md), and [the memory card](deploy/card/README.md) |
| **A server** | People who run one already, or want a name of their own | [Install Ahoy](docs/install.md) |

## Try it on your computer

You need [Go](https://go.dev/dl/) 1.27 or newer.

```sh
git clone https://github.com/Fox-Hill-AI/ahoy && cd ahoy
go run ./cmd/ahoy serve
```

It prints a link. Open it, name your home, and you are at the Helm. To see both ends of a call, add a kid, then open
`http://localhost:8080` in a private window and tap **This is a new phone**.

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
| No old phone, but a Raspberry Pi and a sound board | [A 2-Mics Pi HAT](deploy/hat/README.md) with a button to call, answer and hang up |

On a home phone the keys 1 to 9 call the crew, in the order you set. 0 rings every grown-up in the home at
any hour, and the star key plays messages.

## More

- [Ahoy for parents](docs/parents.md): what you need, the steps, the controls, and straight answers
- [Install Ahoy](docs/install.md): a box, a home server, Docker, backups, updates
- [Phone lines](docs/lines.md): connect Asterisk, FreePBX, Twilio or another SIP provider
- [How it works](docs/how-it-works.md): what runs where, what the server knows, what it can't know
- [Security](SECURITY.md): report a problem, and what Ahoy does and doesn't protect against
- [Contributing](CONTRIBUTING.md)

## License

The program is free under the [Apache License 2.0](LICENSE). Everything it contains from others is listed in
[THIRD_PARTY.md](THIRD_PARTY.md). The name Ahoy and the Captain Ring logo are [not part of the license](TRADEMARKS.md).
