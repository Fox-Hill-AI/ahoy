<picture>
  <source media="(prefers-color-scheme: dark)" srcset="brand/logo/lockup-on-dark.svg">
  <img src="brand/logo/lockup.svg" alt="Ahoy" height="72">
</picture>

**Your own phone company, for the people you trust.** Ahoy is a free, open-source calling platform for families with
kids between 8 and 15. A phone in Ahoy rings only for its crew: the people somebody in the family has said yes to.
You run it yourself, so the list of who calls whom stays with you.

![The phone app, a call and the parents' controls](docs/img/ahoy.png)

- **Any old phone, tablet or laptop becomes a phone.** It runs in the browser. No account, no phone number, no app store.
- **So does the phone from Grandma's attic.** The [Ahoy Bridge](deploy/bridge/README.md) is a Raspberry Pi with a phone
  adapter. Lift, dial 2, and Mia's phone rings.
- **Kids get a real phone.** Their own flag, a dial, sounds to play into a call, messages when nobody answers.
- **Parents get the Helm.** Who is in the crew, school hours, quiet time, night, minutes a day, and a button that hushes everything.
- **Friends' families keep their own rules.** Both families say yes, and both families' hours count.
- **It talks to other phone systems.** Connect a SIP line or your own PBX, and ordinary numbers can join a crew. See [Phone lines](docs/lines.md).
- **One program, one file of data.** No cloud and no trackers.

> [!WARNING]
> **Ahoy can't call 911 by itself.** Keep a phone in the house that can, and show your kids which one it is.
> A phone line that you connect may be able to, once you have set the address with your phone company and made their test call.

## Is it ready?

Not for a family to rely on yet. This is what has been tried so far:

| Tried | Not tried |
|---|---|
| Calls between browsers (Chromium), also through the relay | Safari, Firefox, iPhones, real Android phones |
| Ordinary numbers through a real Asterisk 20 | FreePBX, 3CX, Twilio or any phone company |
| The client for old phones, with a simulated adapter | A real phone adapter, a real Raspberry Pi, a real old phone |
| A Raspberry Pi with a 2-Mics Pi HAT, emulated, with a pretend sound card | The real board, its sound and its echo |
| The Linux package, in a container | The Docker image, and home routers |

If you try something from the right side, please [tell us how it went](CONTRIBUTING.md).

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
[Install Ahoy](docs/install.md) shows five ways to get there, from a Raspberry Pi at home to a small rented server.

## Add phones

| Who | How |
|---|---|
| Your kid | In the Helm: **Add a kid**, then **Add a phone** on their page. The new phone shows six numbers, and you type them in |
| Grandma, or a neighbor | **Add to the crew**, then **A grown-up**. You send a link |
| A friend from another family | **Add to the crew**, then **A friend from another family**. A parent of theirs gets the link and says yes too |
| Somebody with an ordinary phone | **Add to the crew**, then **A phone number**. Needs a [phone line](docs/lines.md) |
| An old home phone | [Ahoy Bridge](deploy/bridge/README.md). Lift the handset and it reads out six numbers |
| No old phone, but a Raspberry Pi and a sound board | [A 2-Mics Pi HAT](deploy/hat/README.md) with a button to call, answer and hang up |

On an old phone the keys 1 to 9 call the crew, in the order you set. 0 rings every grown-up in the home at
any hour, and the star key plays messages.

## More

- [Install Ahoy](docs/install.md): a Raspberry Pi, a home server, Docker, backups, updates
- [Phone lines](docs/lines.md): connect Asterisk, FreePBX, Twilio or another SIP provider
- [How it works](docs/how-it-works.md): what runs where, what the server knows, what it can't know
- [Security](SECURITY.md): report a problem, and what Ahoy does and doesn't protect against
- [Contributing](CONTRIBUTING.md)

## License

The program is free under the [Apache License 2.0](LICENSE). Everything it contains from others is listed in
[THIRD_PARTY.md](THIRD_PARTY.md). The name Ahoy and the Captain Ring logo are [not part of the license](TRADEMARKS.md).
