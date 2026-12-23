# Phone lines

A phone line connects Ahoy to another calling platform over SIP, the language that phone systems speak. Ahoy signs in there
like a telephone. Then an ordinary phone number, or an extension of your own phone system, can be somebody in a crew.

What doesn't change: **a phone rings only for its crew.** Kids can't dial any number they like, only the ones a captain has
added. Callers whose number isn't in the crew never make a phone ring. They land in the log, where a captain can see them.

> [!NOTE]
> Tried with Asterisk 20: calls both ways, sound, UDP, TCP and TLS, and encrypted sound. **No phone company and no
> other phone system has been tried yet.** If you do, please [tell us](../CONTRIBUTING.md).

## Connect one

Only captains of the home that set up the server can do this, because a line opens connections from its network.

1. In the Helm: **Home**, **Phone lines**, **Connect a line**.
2. Fill in the server, user name and password you got from your phone company or made in your phone system.
3. Choose who rings when somebody calls in.
4. It says **Ready** when the other side let Ahoy in. If not, it says why.
5. On a kid's page: **Add to the crew**, **A phone number**.

| Under "More settings" | |
|---|---|
| Connection | UDP works nearly everywhere. Take TLS if they offer it: then the calls to them are encrypted too, sound included |
| Sign in | Switch it off only for providers that recognize you by your address. They then need to reach UDP port 5060 of the server |
| Sign-in name | Some systems use another name for the password than for the line |
| Number shown to others | Only if your provider lets you choose it |
| Country code | Makes `555 010 0199` and `+1 555 010 0199` the same person |
| Dial first | Goes in front of every full number, such as `9` for an outside line, or `+` |

Numbers with fewer than seven digits are extensions and are dialed as they are.

## Your own phone system

### Asterisk

Give Ahoy an extension in `pjsip.conf`. This is close to what our tests use:

```ini
[ahoy]
type=endpoint
context=from-ahoy
disallow=all
allow=ulaw
auth=ahoy
aors=ahoy
rtp_symmetric=yes
force_rport=yes
rewrite_contact=yes
dtmf_mode=rfc4733

[ahoy]
type=auth
auth_type=userpass
username=ahoy
password=a-long-random-password

[ahoy]
type=aor
max_contacts=1
remove_existing=yes
qualify_frequency=60
```

In the Helm the server is the address of your Asterisk, and the user name is `ahoy`. In `extensions.conf`, the context
`from-ahoy` decides what Ahoy may dial, and `Dial(PJSIP/ahoy)` rings it.

### FreePBX

Make an extension under **Applications**, **Extensions**, **Add New PJSIP Extension**. The extension number is the user
name, and **Secret** is the password. **Submit**, then **Apply Config**. Not tried yet.

### Others

3CX, Cisco, a FRITZ!Box: anything that lets a plain SIP phone sign in and speaks G.711 should work the same way.

## A phone company

You need a "SIP trunk" or "SIP line" that signs in with a user name and a password.

**Twilio** calls it SIP registration. Follow [their guide](https://www.twilio.com/docs/voice/api/sip-registration): a SIP
domain with registration switched on, a credential list with a user, and a small TwiML that passes the call on. In the Helm:

| | |
|---|---|
| Server | `your-domain.sip.twilio.com` |
| User name, password | from the credential list |
| Dial first | `+` |

Before you put money on an account, set a spending limit there.

## 911

Ahoy refuses 911 on every phone until a captain switches it on for a line: open the line, then **911 on this line**.
Do that only after your phone company has set your street address for emergencies and their test call read it back.
Even then it fails when the power or the internet is out, and it always gives the address you set, wherever the phone is.

Outside the USA, tell the server your own numbers first: `AHOY_EMERGENCY=112,999`.

After a call to 911 the emergency services can call back for a while, whatever the hours say.

## Good to know

- **A caller's number can be faked.** Anybody can pretend to call from Grandma's number. For people your kids talk to often,
  the app is safer: there, nobody can pretend.
- Calls over a line are encrypted between the phone and your server, and beyond it only with TLS. Your phone company
  can always listen.
- Everybody in the home shares one number.
- Dialing keys during a call ("press 1 for") don't reach the other side yet.
- In Docker, lines need `network_mode: host`, as in our `compose.yaml`.
- Up to 30 calls at once on each line.
