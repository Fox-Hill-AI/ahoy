# Phone lines

A phone line connects Ahoy to another calling platform over SIP, the language that phone systems speak. Ahoy signs in there
like a telephone. Then an ordinary phone number, or an extension of your own phone system, can be somebody in a crew.

What doesn't change: **a phone rings only for its crew.** Kids can't dial any number they like, only the ones a captain has
added. Callers whose number isn't in the crew never make a phone ring. They land in the log, where a captain can see them.

> [!NOTE]
> Tried with Asterisk 20: calls both ways, sound, UDP, TCP and TLS, and encrypted sound. **No phone company and no
> other phone system has been tried yet**, Callcentric included: its guide was tested with an Asterisk that plays its part.
> If you do, please [tell us](../CONTRIBUTING.md).

## A phone number for your family

The Helm has a guide for this: **Settings**, **Get a phone number**. Your family has its own account at
[Callcentric](https://www.callcentric.com/), a phone company on the internet, in the US and Canada. You pay them, not Ahoy.

| Step | Where |
|---|---|
| 1. Open an account | Callcentric |
| 2. Order a number and a plan for calling out that includes 911, with the address where the phones are | Callcentric |
| 3. Type in the number that starts with 1777, and the password | Ahoy |
| 4. Type in your new phone number from their email, and set it as the caller ID | Ahoy, Callcentric |
| 5. Make the test call for 911 and say if the address was right | Ahoy |
| 6. Choose who rings, and add Grandma | Ahoy |

In December 2026 the number was $5.95 a month and the smallest plan $1.95, plus tax, and about $7.50 once. Pay by card:
with PayPal you have to put in money yourself every month, or the number and 911 stop.

You can stop after any step. The guide looks for itself what already works, and goes on from there.

If you'd rather fill in the form yourself, the server is `sip.callcentric.net`, with UDP. Leave "Number shown to others"
empty: Callcentric uses the caller ID that you choose on their website, under **Extensions**, **Modify**.

## Connect any other line

Only captains of the home that set up the server can do this, because a line opens connections from its network.

1. In the Helm: **Settings**, **Connect a phone line**.
2. Fill in the server, user name and password you got from your phone company or made in your phone system.
3. Choose who rings when somebody calls in.
4. It says **Works** when the other side let Ahoy in. If not, it says why.
5. On a kid's page: **Add somebody**, **A phone number**.

| Under "For people who know phone systems" | |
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

## Another phone company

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

Ahoy refuses 911 on every phone until a captain has switched it on for a line. The guide for Callcentric does that after
the test call. For another line, open it, then **911 on this line**.

The test call goes to **933**, not to 911. A voice reads out the address that 911 would get, and nobody comes. Many phone
companies in the US have it. In Canada, ask your phone company first. Make the call from the Helm, or dial 933 on any phone
in your home, an old home phone too. Switch 911 on only if the address was right.

When you move, change the address at your phone company first, then in Ahoy, and make the test call again.

Even then it fails when the power or the internet is out, or when the phone company isn't paid. It always gives the address
you set, wherever the phone is. Teach your kids to say it: the person at 911 asks for it.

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
