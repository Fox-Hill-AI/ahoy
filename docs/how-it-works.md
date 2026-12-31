# How it works

The Raspberry Pi on the counter runs one program. It reads the button and keypad, plays sound,
and serves the web app that parents use to manage the phone. It also decides whether a call can go through.

A browser uses the same server as the phone on the Pi. A [calling service](lines.md) comes into the picture
only for calls to or from ordinary phone numbers.

```mermaid
flowchart LR
  subgraph Pi["Raspberry Pi at home"]
    Phone["Button, keypad, speaker, and microphones"]
    Hub["Ahoy server and rules"]
    Data[("Family database")]
    Phone -->|Call Dad| Hub
    Hub --- Data
  end
  Parent["Dad’s web app"] <-->|Calls and the Helm| Hub
  Phone <-->|Encrypted app audio| Parent
  Hub <-->|Optional SIP line| Provider["Calling service"]
  Provider <-->|Phone call| Cell["Dad’s cell number"]
  Made["A phone you made"] <-->|Everything, over one string| Hub
```

## A call

1. Your kid presses **1**. The Pi looks up the first entry in that kid’s crew. A browser can send the entry ID directly.
2. The server checks both sides of the call. Each person must have permission to call or answer at that hour.
   It checks breaks, quiet time, and remaining minutes.
3. The server rings the person’s connected phones. It can also send a notification to a paired browser that’s closed.
4. The first phone to answer gets the call. The two phones use WebRTC to connect. They can talk directly or use
   an encrypted relay when a direct connection fails. For [a phone that somebody made](#phones-that-people-make),
   the server is one end of that connection.
5. The server tracks the time and ends the call at the limit.

The [rules](../rules/rules.go) take the time and prior use as inputs. A kid can change their browser’s clock
without changing the time the Pi uses for a call.

### When Dad has a backup number

The backup belongs to the same crew entry. The server stores a full number, the selected line,
and a separate permission for ordinary calls back. The phone gets a flag that says whether it can try the number.
It doesn’t need the digits.

A ready line gives this call one possible second attempt. The app gets up to 15 seconds of the usual 45 seconds.
If no app can ring or receive a notification, the server can try the line immediately. A notification address
indicates a way to reach a device. It doesn’t confirm that Dad saw the notification.

The same [call handler](../internal/server/hub.go) handles answers, declines, timeouts, and changes in the Helm.
Before dialing, it [checks the rules, destination, and line again](../internal/server/fallback.go).
It stops the app ring before dialing. A late answer can’t take over the call from the line.
The call keeps its ID, crew entry, and time limit. The history shows which route it used.

For ordinary outgoing calls, the captain’s log can show how long Ahoy tried the app and what the line reported.
The Pi plays two short tones while dialing. It waits for [SIP 180](https://www.rfc-editor.org/rfc/rfc3261.html#section-21.1.2)
before playing the ring again. [SIP 183](https://www.rfc-editor.org/rfc/rfc3261.html#section-21.1.5) reports progress
and can accompany an announcement. Neither response tells you what the person heard.

The call record stores timing, a numeric response, or a short error category. It leaves out the service’s
response text, which can contain account details. The report follows the same retention settings as the call.

Calling a backup doesn’t add a number to the dial pad’s list of allowed destinations.
Help and emergency calls have their own paths. [See the parent guide to backup numbers](routing.md).

## Who knows what

| Information | The computer running Ahoy | Other families in the app | A calling service |
|---|---|---|---|
| Names and flags | Stores them | See the friends they share | Can see caller ID on its line |
| Who called and when | Stores the history you choose to keep | See their side of shared calls | Sees calls through its line |
| Hours and limits | Checks them for each call | Can see availability for friends | Doesn’t get the schedule |
| Call audio | Normally relays encrypted packets for app calls if needed. A Pi that’s a phone or connects a line handles audio at that endpoint. So does the server for [a phone that somebody made](#phones-that-people-make). | People on the call hear it | Handles audio for line calls |
| Voice messages | Stores them until deleted or expired | Can access their own messages | May offer separate voicemail |
| Internet addresses | Sees connections to the server | Direct calls can reveal the other phone’s address | Sees the server’s connection |

The server introduces the phones and supplies the web app. Whoever runs it can change the software and read its files.
Join a family you trust. The Helm keeps families separate, even when they share one server.

Browser notifications travel through a push service. It can see delivery traffic.
Ahoy encrypts the payload, but the phone can display a caller’s name on the lock screen.
Ordinary phone calls use provider-supplied caller ID. [It can be forged](https://consumer.ftc.gov/consumer-alerts/2016/05/scammers-can-fake-caller-id-info).

## Phones and people

A phone pairs through a one-use link or six digits approved by a captain. The device keeps a secret.
The server stores its fingerprint. Remove a lost device in the Helm to revoke access.

- **Captains** manage the home. An earlier captain has protection against removal by a later one.
- **Kids** can change their flag, ask for more time, and ask to add someone.
- **Guests** can call the kids they were invited for. They have no parent controls.

The first home owns the server. Its captains can connect lines and remove other families.
They can’t open another family’s Helm.

## Home phones

The [ReSpeaker build](../deploy/hat/README.md) runs `ahoy box --hat`. The button can dial by counting presses.
A USB keypad adds individual keys. The microphones run during ringing, use, and a sound check.
The audio code reduces the sound of the speaker in the microphone signal.

If an Ahoy call goes unanswered, the board hangs up. It won’t leave the room microphone open to record an Ahoy message.
A carrier can still answer a line call with its own voicemail.

On [other Linux computers](any-computer.md), `--phone` uses a sound card and can resample audio to 8 kHz.
To add a phone to an existing hub, use `ahoy bridge`.

The [older adapter build](home-phone.md) connects a telephone to the hub over a cable or local network.
That local audio connection is unencrypted. Its setup WiFi and adapter provisioning are separate from the ReSpeaker build.

## Phones that people make

[Any phone you make yourself](make-a-phone.md), and [our program for a small chip](../kit/esp32/README.md), can’t do what a browser does.
So the server does it for them. The phone keeps one WebSocket open, the string. It says “lifted,” “key 1,” and “put down.”
It sends plain sound and plays what it gets. Inside the server, the same program that speaks for the keypad on a Pi speaks for this phone.
It plays the dial tone and the voices, and it makes the call.

That has a price. **The server opens the sound of such a phone and locks it again for the other side.** On the way to the server
it’s encrypted with https, except at `http://ahoy.local` in your own home. Nothing is recorded.
But whoever runs the server could change it and listen. In your own family that’s you.
On somebody else’s Ahoy you trust them with it, and so does the friend you call.

- **The secret.** Every phone makes its own, and the server stores its fingerprint. It’s good for the string and nothing else.
  Whoever steals it can be that phone, but can’t open the Helm. When a captain removes the phone, its string is cut right away.
- **At home.** The box also answers on the home network with the certificate of its public name.
  So the phone can check that it’s the right Ahoy, and its sound doesn’t go out to the internet and back.
- **Bad WiFi.** Both ends throw old sound away instead of playing it late. A phone that is gone for less than ten seconds keeps its call.
- **Strangers.** The server is on the internet, so anybody can knock. Phones that belong to nobody are few for each address
  and few altogether, and nobody can send more than a phone has to say.

## The box

- The [local setup page](http://ahoy.local) is open on your home network. It reports hardware and connection status.
  A link opens the secure Helm, where the paired phone’s permissions still apply.
- [Tailscale Funnel](https://tailscale.com/docs/features/tailscale-funnel) provides the public HTTPS address.
  The Pi holds the certificate key. You can also [use your own address](install.md).
- The application stores family data in SQLite. The box also keeps local files, including its network identity.
  A password-protected [box backup](install.md#backups) moves that identity and the family data to a fresh box.
  Only run one copy of the box at a time.

## Updates

The family that hosts an Ahoy box can [update it from the Helm](build.md#when-theres-a-newer-ahoy).
A captain starts the update. **Look now** checks for a release without installing it.
Standalone servers, Docker containers, and computers that run only the phone use [manual updates](install.md#updates).

1. **Look.** With the Helm open, the box can check GitHub once a day for a release list.
   GitHub sees your IP address. Set `AHOY_UPDATES=off` in `/etc/ahoy/box.conf` to stop automatic checks.
2. **Check.** The box checks the signature on the list and matches the program’s size and SHA-256 checksum.
   The installed supervisor, `ahoy keep`, copies and verifies the download before using it.
3. **Wait.** Calls and message recordings must finish, and nobody may be about to dial. The box also waits for internet access
   and for two hours to pass after an emergency call.
4. **Try.** The supervisor saves the family’s data. It looks for three consecutive healthy minutes
   on the new version. It checks the server, phones, and services that worked before the restart.
   A phone you made may be switched off meanwhile. If it’s there, it has to work.
5. **Recover.** Three failed starts or a 10-minute trial without recovery can trigger rollback.
   Offline time doesn’t count. Rollback waits for calls to end and restores the previous data.
   New messages, friends, and changes made during the trial can be lost.

After a failed or reversed update, the box normally waits for a newer release.
If a previously working service was temporarily missing, it may offer the same update again.
The [Pi notes](../deploy/hat/README.md#your-own-builds) explain the separate option for developer builds.

## The parts

| Source | Responsibility |
|---|---|
| [cmd/ahoy](../cmd/ahoy) | Commands and startup |
| [rules](../rules) and [protocol](../protocol) | Call policy and the messages phones exchange with the server |
| [internal/server](../internal/server) and [internal/store](../internal/store) | Homes, pairing, crews, routing, history, and the database |
| [internal/hat](../internal/hat) and [deploy/hat](../deploy/hat) | Audio, buttons, keypad, and Pi installation |
| [internal/bridge](../internal/bridge), [internal/media](../internal/media), and [line](../line) | Screenless phones and audio |
| [internal/twine](../internal/twine) and [kit](../kit) | Both ends of the string to phones that people make: the server’s, and the phone’s in C and Python |
| [internal/relay](../internal/relay) | Finding a path between phones and relaying sound |
| [internal/sipua](../internal/sipua) and [internal/sipline](../internal/sipline) | Accounts and calls through a phone system |
| [internal/gangway](../internal/gangway), [internal/outside](../internal/outside), and [internal/chest](../internal/chest) | Local setup, the public address, and backups |
| [internal/update](../internal/update) and [deploy/sign](../deploy/sign) | Box updates and the signed release list |
| [web/app](../web/app) and [demo](../demo) | The web app, the Helm, and the simulated family |
| [test](../test) | Browser calls, a local phone system, and an [emulated ARM phone](../test/hat/README.md) |
