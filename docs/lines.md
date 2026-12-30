# Phone lines

Your kid can already call Dad in Ahoy. To reach Dad’s regular cell number when he misses the app,
connect a phone line and [put the number on Dad’s flag](routing.md).

A calling service supplies the line. It gives Ahoy a way to sign in as a telephone, called **SIP**.
You pay the provider directly. Check charges for the number, outgoing minutes, voicemail, and emergency service.
You can also use [a phone system you run](#your-own-phone-system).

Only captains in the family that runs the server can connect a line. A line lets the server make connections
on your network and place calls on your account.

> [!WARNING]
> **A working call to Dad tells you nothing about 911.** Keep another phone for emergencies.
> [Check the provider and address separately](#911). Never make a live emergency call to test the setup.

## A phone number for your family

Open **Settings → Get a phone number**. Choose **I bring my own** if you have a service,
or **Show me one that fits** for the Callcentric walkthrough in the US and Canada.

| Step | What to do | What to check |
|---|---|---|
| 1 | Choose a provider that lets you use your own SIP phone. | Ask about coverage, rates, spending limits, and emergency service at your address. |
| 2 | Order the services you need. Create a separate SIP login for Ahoy if you can. | You need outgoing service for backup calls. To receive calls, direct a phone number to this login. |
| 3 | Enter the SIP server, username, and password in Ahoy. | The credentials for a phone can differ from the ones for the website. Wait for the line to connect. |
| 4 | Enter your family’s phone number. Set the caller ID with the provider. | This is the number people dial to reach your home. Dad’s cell number goes in the crew later. |
| 5 | Follow [the emergency setup](#911) for your provider or choose **Do this later**. | Leave it off until you’ve checked service and the address. |
| 6 | Choose whose phones ring for incoming calls. | Check the crew of each person you select. |

Open the line in **Settings** to return to the guide. **Connected** means Ahoy reached the service.
Call a number you control to check that the phone rings and you can hear each other.

### Callcentric

A Raspberry Pi with Ahoy has made ordinary phone calls through Callcentric.
The [provider’s setup guide](https://www.callcentric.com/support/device/other) lists `sip.callcentric.net`.
Use the account number beginning with `1777` and its SIP password. Keep **Number shown to others** empty
and choose the caller ID in your provider account.

Incoming numbers and [outgoing plans](https://www.callcentric.com/rate/plans/north_america_basic/) are separate.
Check today’s prices and how to keep the plan paid. Confirm the physical address with the provider before enabling 911.

### Other providers

VoIP.ms documents [SIP subaccounts](https://wiki.voip.ms/article/Sub_Accounts) and [emergency service](https://wiki.voip.ms/article/E911).
Use the same server for the login and the incoming number. Confirm the test number with the provider.
Ahoy’s project tests cover local Asterisk and ordinary calls through Callcentric. Other providers need field testing.

## Put a number in the crew

- **Dad has Ahoy.** Tap his flag on your kid’s page. Choose **Add a backup number**. If you already have a separate
  Dad cell entry, [combine the two](routing.md#set-it-up) and recheck the keys.
- **Grandma only has a telephone.** Choose **Add somebody → A phone number**. Give her a name, a number, and a flag.
  Choose **A grown-up** or **A friend**. The app and speed dial now call that number directly.

Use a full international number such as `+1 505 555 0142`. This is an example for the form.
For a real test, use your own phone. The first nine places in the crew have speed dials.

An ordinary number in the crew can call in if the line and the crew allow it.
A backup number needs a separate **Allow calls from this number** permission on the same line.
[Caller ID can be faked](https://consumer.ftc.gov/consumer-alerts/2016/05/scammers-can-fake-caller-id-info).
Treat it as a label. It can’t prove who’s calling.

## Everything about a line on one page

If you have the SIP account details, go straight to **Settings → Connect a phone line**.
Enter the server, username, and password. Choose who rings and tap **Connect**.
To change a guided line later, open it and choose **All settings of this line**.

| Under **For people who know phone systems** | What to enter |
|---|---|
| **Connection** | Use the transport your provider supports. In Ahoy, TLS also requests encrypted audio with SRTP. The provider still handles the call. |
| **Sign in** | Leave this on unless your provider identifies your server by IP address. A line without registration needs to receive packets on UDP 5060. |
| **Sign-in name** | Fill this in if the authentication username differs from the line’s username. |
| **Number shown to others** | Set it only if the provider allows it. Check your caller ID with someone you know. |
| **Country code** | Use `1` for the US and Canada. For other countries, include `+` and the country code in every full number you save. |
| **Dial first** | A prefix for full numbers. Examples include `9` for an outside line or `+` for providers that require it. |

For a specific port, use a server like `sip.example.com:5080`. Otherwise Ahoy can use DNS SRV records.
It treats fewer than seven digits as a short number or extension and adds no prefix.
A backup needs a full number. Put extensions in the crew as ordinary phone numbers.

## Your own phone system

### Asterisk

Create a dedicated extension in `pjsip.conf` and give it a unique password. Limit the destinations allowed in
`from-ahoy`. [Asterisk’s examples](https://docs.asterisk.org/Configuration/Channel-Drivers/SIP/Configuring-res_pjsip/res_pjsip-Configuration-Examples/)
explain how the endpoint, authentication, and contact records fit together.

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
password=REPLACE_WITH_A_UNIQUE_PASSWORD

[ahoy]
type=aor
max_contacts=1
remove_existing=yes
qualify_frequency=60
```

Enter your Asterisk host and username `ahoy` in the Helm. In `extensions.conf`, use `Dial(PJSIP/ahoy)` to reach Ahoy.
The [local test system](../test/asterisk/conf/extensions.conf) answers sample numbers with a tone or an echo.
Keep the test dial plan separate from a real line.

### FreePBX

Use the details of a dedicated PJSIP extension. Check the outbound rules and inbound destination on your PBX.
This setup hasn’t been verified with FreePBX.

## 911

A line starts with emergency calling off. Only a captain can turn it on.
In the US and Canada, open step 5 of the guide or choose **Set up 911** on the line.

1. Confirm that the provider has activated emergency service for this number. Register the **street address where the phone sits**.
   The billing address can differ. [Read Callcentric’s service limits](https://www.callcentric.com/911/).
2. Check which test service your provider supports. [Callcentric documents **933**](https://www.callcentric.com/faq/23)
   for an activated account. For another service, open **I don’t hear my address** to set its test number or follow
   the provider’s instructions if it has no test line.
3. Use **Make the test call** only after checking that it dials the provider’s test service.
   A test that reads back only the number can’t verify the address. Check it with the provider.
4. Confirm in Ahoy only when the number, service, and physical address are right. Recheck them after moving,
   changing providers, or replacing the line. With several lines, check each line on its own page.

Ahoy sends the short codes 911 and 933 without a dialing prefix. A phone system in between must route them correctly.
The default emergency route favors an enabled, connected line with the most recent address confirmation.

For two hours after an emergency call, an unknown number on that line can ring the caller and captains
outside the usual crew and hours. A dispatcher may call back from a different number.

Power, internet, or provider problems can interrupt service. A phone away from the house can still give the provider
your **home** address. Use the cell phone’s own dialer in an emergency and be ready to
[tell the dispatcher where you are](https://www.911.gov/calling-911/frequently-asked-questions/).

A Pi with a button alone can’t dial an emergency number. A keypad still needs a configured line.
Outside the US and Canada, [set your local emergency numbers](install.md#outside-the-us-and-canada)
and check the provider’s support before enabling the feature.

## Good to know

If the line connects but a call fails, open **Calls** in the Helm. Look for the call time and a code such as **SIP 403**.
That code means the service [refused the call](https://www.rfc-editor.org/rfc/rfc3261.html#section-21.4.4).
Check which numbers your account can call. If you use Callcentric, compare the time with your
[account reports](https://www.callcentric.com/faq/18/105). Give the code and time to your provider if you need help.
Keep phone numbers and account details out of public bug reports.

| What happens | What to check |
|---|---|
| The line connects but an outgoing call fails | Ask how the provider expects digits. Ahoy normally sends `15055550142`. Check **Dial first**, your plan, and your balance. |
| Nobody can call in | Check that the provider routes the number to Ahoy’s login, the line rings the right person, and that person’s crew allows the caller. |
| Dad’s number doesn’t ring | [Check the backup settings](routing.md#if-the-number-stays-quiet). A backup never switches to a different line on its own. |
| An automated menu ignores keys | The Pi sends audible tones. Some menus need another format. The web app doesn’t send keypad tones during a call. |
| You run Ahoy in Docker | Use the host network as shown in [compose.yaml](../compose.yaml). |
