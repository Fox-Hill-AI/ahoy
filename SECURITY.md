# Security

Ahoy is for kids, so please tell us quietly first. On GitHub, open **Security**, then **Report a vulnerability**. Don't open a
public issue for it, and don't try things out on somebody else's server.

Only the [newest version](https://github.com/Fox-Hill-AI/ahoy/releases/latest) gets fixes. Nobody outside the project has reviewed
the code.

## What Ahoy promises

- Nobody outside a kid's crew can make their phone ring or leave a message. The server decides, not the app.
- Two families are connected only after a grown-up in both has said yes. Either can end it at any time, at once.
- The server can't hear calls between Ahoy phones, and it has no way to record them. Phones that people make are different, the kit
  included: their sound [passes through the server](docs/how-it-works.md#phones-that-people-make). It has no way to record that either.
- One family can't see another's kids, hours, log or settings, apart from the friends they share.
- A phone that a captain removes stops working at once.
- A box takes a newer Ahoy only from us, signed, and only when a captain of its family says so. See
  [Updates](docs/how-it-works.md#updates). Only somebody with `sudo` on the box can let it take other programs.
- Strangers who find the server see a welcome page. They can't list who is on it. Guessing codes and links is slowed down.

If you can break one of these, that is a security problem.

## What it can't do

- **Call 911 by itself.** See the [front page](README.md).
- Prove who holds a phone. Whoever has an unlocked phone of a captain is that captain.
- Stop somebody with a fake caller ID on an ordinary [phone line](docs/lines.md).
- Protect you from the person who runs the server. See [Who knows what](docs/how-it-works.md#who-knows-what).
- Hide your internet address from a family you call.
- Encrypt the file with your data. Protect the computer, the box and the backups. The passwords of phone lines are in there, too.
  Copies that a box makes are locked with your password. What `ahoy backup` writes is not.
- Keep your home network honest. The page of a box is open to everybody on it, and calls travel from the box to a phone adapter without
  encryption. So do the secret and the calls of [a phone you made](docs/make-a-phone.md), when it uses `http`. A box that has no family yet
  belongs to whoever sets it up first.

## For people who run a server

- Set `AHOY_BEHIND_PROXY` only when a web server of yours really is in front.
- Open only the [two ports](docs/install.md#the-two-ports).
- Prefer phone lines that sign in, and TLS. A line that doesn't sign in trusts every packet that carries the provider's address.
- Keep the setup link from the log to yourself until you have used it.
