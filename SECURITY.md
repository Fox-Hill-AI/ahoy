# Security

**[Report a vulnerability privately](https://github.com/Fox-Hill-AI/ahoy/security/advisories/new).**
On GitHub, open **Security → Report a vulnerability**. Please keep security details out of public issues.
Use a test family on a computer you control. Leave real children, accounts, and phone lines out of the report.

Include the Ahoy version, the setup you used, what happened, and what you expected.
Use made-up names and numbers. Remove addresses, device IDs, links, QR codes, and credentials from screenshots and logs.
Never attach a family database, backup, or voice message.

Only the [latest release](https://github.com/Fox-Hill-AI/ahoy/releases/latest) receives fixes.
The project has had no independent security review.

## What to report

- A phone bypasses a crew permission, a break, a time limit, or a parent’s decision.
- A kid or a guest can change phone lines, read a private backup number, or turn on calls from that number.
- A phone dials a backup after the server accepted a decline or hang-up, or it switches to a line the captain didn’t choose.
- A family can read another family’s settings, unrelated contacts, or call history in the app.
- A removed device can still use its old access, or an expired invitation lets another phone join.
- Someone can reach private data from the public welcome page or local status page.

[Help, emergency calls, and dispatcher callbacks](docs/lines.md#911) have separate rules.
For two hours after an emergency call, an unknown caller on that line can reach the caller and captains.
**Never test with an emergency number on a real line.**

## What families should know

- The server checks call permissions. A friend connection needs both families’ approval. Either family can end it.
- A paired phone acts as its owner. Lock the device, protect the Helm with four digits, and remove lost phones promptly.
- Adding a backup number authorizes outgoing calls that may cost money. Incoming calls from that number start off.
  [Caller ID can be faked](https://consumer.ftc.gov/consumer-alerts/2016/05/scammers-can-fake-caller-id-info).
- Ahoy has no live listening or call recording control. A calling service handles line audio.
  Direct app calls can reveal the phones’ internet addresses. [See who can access each kind of data](docs/how-it-works.md#who-knows-what).
- The server opens the sound of [a phone that somebody made](docs/how-it-works.md#phones-that-people-make) and locks it again
  for the other side. It doesn’t record it. Whoever runs the server could change that.
- Whoever controls the server can change its software and read its files. The database includes phone line credentials.
  The Helm’s `.ahoy` copy is password protected. The output of `ahoy backup` is unencrypted.
- The Pi’s setup page is available to people on the local network. Set up a new box on a network you trust.
  Protect your Tailscale account. A fresh box belongs to whoever completes setup first.

## Software updates

A captain in the hosting home can request [a signed update](docs/how-it-works.md#updates).
The box checks the release signature and the downloaded program. Keep unsigned test builds off on a family phone.
Only an administrator on the Pi should change that setting. [Read the Pi notes](deploy/hat/README.md#your-own-builds).

## For people who run a server

- Keep setup and recovery links private, including the log where a link first appears.
- Box mode needs no router port forwarding. Keep the local setup page off the public internet.
- For a server with your own domain, review [the two ports](docs/install.md#the-two-ports).
  Set `AHOY_BEHIND_PROXY` only behind a proxy you control.
- Prefer a dedicated SIP account with registration and TLS when your provider supports it.
  An unregistered line relies on the source address. Limit charges and available destinations with the provider.
- The [older telephone adapter](docs/home-phone.md) carries unencrypted audio on its local connection.
  So does [a phone you made](docs/make-a-phone.md) if it uses `http`. Its secret travels that way, too.
- [Back up](docs/install.md#backups) before updating. After a restore, review the phones, invitations, and crew that came back.
