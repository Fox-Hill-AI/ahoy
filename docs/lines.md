# Phone lines

A phone line connects Ahoy to another calling platform over SIP, the language that phone systems speak. Ahoy signs in there
like a telephone. Then an ordinary phone number, or an extension of your own phone system, can be somebody in a crew.

What doesn't change: **a phone rings only for its crew.** Kids can't dial any number they like, only the ones a captain has
added. Callers whose number isn't in the crew never make a phone ring. They land in the log, where a captain can see them.

> [!NOTE]
> Tried with Asterisk 20: calls both ways, sound, UDP, TCP and TLS, and encrypted sound. Real phone calls work over
> Callcentric, too, end to end, with a real Raspberry Pi. **Not confirmed yet: the test call for 911 at Callcentric. No other
> calling service or phone system has been tried.** If you try one, please [tell us](../CONTRIBUTING.md).

## A phone number for your family

You bring your own calling service. That's a company that gives you a phone number over the internet. You pay that company
directly, usually every month, and none of it goes to Ahoy.

**Any one works that lets a phone of your own sign in,** and takes families, not only businesses. They call it SIP, or "bring
your own device". It should also:

- have 911 for your address, best with a test line. Without it, everything else works, but your Ahoy phones can't call 911
- let you limit what it costs. Somebody who finds out the password could make calls on your bill

The Helm walks you through it: **Settings**, **Get a phone number**, **I bring my own**.

| Step | What you do | Where |
|---|---|---|
| 1 | Choose a calling service | Their website |
| 2 | Get a number, a way to pay for calls out, a login for a phone, and, if they have it, 911 for the address where the phones are. Send calls to your number to that login | Their website |
| 3 | Type in the server, the user name and the password of that login | Ahoy |
| 4 | Type in your phone number, and set it as the caller ID of the login. At many services, 911 needs that, too | Ahoy, their website |
| 5 | Make the test call for 911 and say if the address was right | Ahoy |
| 6 | Choose who rings, and add Grandma | Ahoy |

You can stop after any step. The guide looks for itself what already works, and goes on from there.

If your kid can't call out, ask them how a number has to look when you dial it. Ahoy dials `15055550142`. If they want a `+`
in front, type it at **Dial first**. If nobody can call in, look on their website that calls to your number go to the login
that Ahoy uses, on the server you typed in.

### No calling service yet? Callcentric, button by button

In the guide, choose **Show me one that fits**. It's the same six steps, with every button on the website of
[Callcentric](https://www.callcentric.com/), for homes in the US and Canada.

In December 2026 the number was $5.95 a month and the smallest plan $1.95, plus tax, and about $7.50 once.
After the 20th you pay for the rest of the month and for the next one at once. Pay by card: with PayPal you have to put in
money yourself every month, or the number and 911 stop.

If you'd rather fill in the form yourself, the server is `sip.callcentric.net`, with UDP. The user name is the number that
starts with 1777. Leave "Number shown to others" empty: Callcentric uses the caller ID that you choose on their website,
under **Extensions**, **Modify**.

### Another example: VoIP.ms

[VoIP.ms](https://voip.ms/) takes homes, too. Their website has more switches, and they may ask new customers for an ID.

| Step | At VoIP.ms |
|---|---|
| 2 | **Sub Accounts**, **Create Sub Account**: SIP, with a user name and a password. Then **DID Numbers**, **Order DID(s)**: choose a number, your sub account as **Main Routing**, and the server nearest to you as **Point of Presence** |
| 2, for 911 | **DID Numbers**, **Emergency Services**: check your number and type in your address. Wait for their email |
| 3 | The server is the one you chose as Point of Presence, such as `newyork.voip.ms`. With another one, nobody can call you. The user name is the whole name of the sub account, such as `123456_ahoy` |
| 4 | **Sub Accounts**, **Manage Sub Accounts**, **Edit**, **CallerID Number**: the ten digits of your number |
| 5 | Their test line isn't at 933. In Ahoy, open **I don't hear my address** and type `1 555 555 0911`. It reads out your number and says if 911 works, so check the address on their website |

In December 2026 a number was $1.10 a month, and 911 $1.50 a month and $1.50 once. Calls were about a cent a minute, and you
start with $15.
([login](https://wiki.voip.ms/article/Sub_Accounts), [number](https://wiki.voip.ms/article/Order_a_DID_Number),
[911](https://wiki.voip.ms/article/E911))

### Others we have read about

From their own pages in December 2026. We haven't tried any of them.

| | |
|---|---|
| [VoIP Much](https://www.voipmuch.com/home-phone) | For homes in the US and Canada, 911 included. They send you the server, user name and password. Instead of a test line you [call 611](https://www.voipmuch.com/signup.asp), and their staff confirms the address. In Ahoy, type `611` under **I don't hear my address** |
| [Telnyx](https://telnyx.com/) | Server `sip.telnyx.com`. Many steps, and they ask for a business email. The test line is 933 |
| [Twilio](https://www.twilio.com/docs/voice/api/sip-registration) | Only for businesses and trades, by [their terms](https://www.twilio.com/en-us/legal/tos), and you write two small scripts. Server `your-domain.sip.twilio.com`, your number with a `+` as the user name, and `+` at **Dial first**. The test line is 933 |

These don't fit: Google Voice gives you no server, user name and password for a phone. Localphone has no 911, and at JMP.chat it's off. Freephoneline can
block an account that signs in more often than once an hour, and Ahoy does that.

## Everything about a line on one page

If you know what a SIP account is, you can skip the guide. Only captains of the home that set up the server can connect a
line, because it opens connections from its network.

1. In the Helm: **Settings**, **Connect a phone line**.
2. Fill in the server, user name and password you got from your calling service or made in your phone system.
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

Numbers with fewer than seven digits are extensions and are dialed as they are, and so are 911 and 933. A port goes behind
the server, such as `sip.example.com:5080`. Without one, Ahoy also looks for the servers that many services list in DNS (SRV).
When a name stands for several servers, Ahoy stays with one for as long as that one answers.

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

## 911

Ahoy refuses 911 on every phone until a captain has switched it on for a line. There's one way to do that, for every calling
service and every phone system: step 5 of the guide. For a phone system at home, open the line and press **Set up 911**.

The test call goes to **933**, not to 911. A voice reads out the address that 911 would get, and nobody comes. Many calling
services have it, most of them in the US. Type in your address and make the call from the Helm, or press **Or dial 933 on a
home phone** and dial it there. Say yes only if the address was right.

If you don't hear your address, open **I don't hear my address**:

- 911 may not be on yet. Ask your calling service.
- Their test line may have another number. Type it in. From then on, 933 reaches it from every phone in your home. If it
  doesn't read out the address, look it up on their website before you say yes.
- They may have no test line. Then they have to confirm that 911 is on for your number, and which address it gets.

**Never call 911 to try it.** Without 911 on your account, that call can cost $75 or more.

Ahoy dials 911 and 933 just like that, with nothing in front, not even what stands at **Dial first**. Your own phone system
has to pass them on as they are.

When you move, change the address at your calling service first, then in Ahoy, and make the test call again. The same when you
get another number. With several lines, a phone calls 911 over the one that works and that you checked last, and 933 tests
that one. To test another one, make the call from its page in the Helm.

Even then it fails when the power or the internet is out, or when the calling service isn't paid. It always gives the address
you set, wherever the phone is. Teach your kids to say it: the person at 911 asks for it.

The phone you build calls 911 with its keypad, whether it's a [Raspberry Pi with a sound board](build.md) or
[any Linux computer](any-computer.md). While no keypad is plugged in, it can't, because it has no keys to dial with. The Helm says so.

Outside the US and Canada, tell the server your own numbers first: `AHOY_EMERGENCY=999,112`. [Install Ahoy](install.md#outside-the-us-and-canada)
says where that goes. The guide then speaks of the first one. There's no test call for it: your calling service has to confirm
that it's on for your number, and which address it gets. Start every phone number with a `+` and the country, the ones in the
crew, too.

After a call to 911 the emergency services can call back for a while, whatever the hours say.

## Good to know

- **A caller's number can be faked.** Anybody can pretend to call from Grandma's number. For people your kids talk to often,
  the app is safer: there, nobody can pretend.
- Calls over a line are encrypted between the phone and your server, and beyond it only with TLS. Your calling
  service can always listen.
- Everybody in the home shares one number.
- Keys that you press in the app during a call ("press 1 for") don't reach the other side yet. On the phone you build, the
  other side hears their tones, and many menus understand them.
- In Docker, lines need `network_mode: host`, as in our `compose.yaml`.
- Up to 30 calls at once on each line.
