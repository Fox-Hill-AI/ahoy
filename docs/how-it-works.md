# How it works

```mermaid
flowchart LR
  A["A kid's phone<br>(browser)"] <-- "sound, encrypted all the way" --> B["A friend's phone<br>(browser)"]
  A -- "who, when, ringing" --> S["Ahoy server"]
  B -- "who, when, ringing" --> S
  G["The phone you build<br>(keypad, no screen)"] -- "who, when, ringing" --> S
  G <-- "sound, encrypted all the way" --> A
  M["A phone you made<br>(the kit, any chip)"] <-- "everything, over one string" --> S
  S <-- "SIP" --> P["Another phone system"]
```

The server is one program with everything in it: the phone app, the Helm, the rules, the ringing, and a relay for calls
that find no direct way. It keeps everything in one SQLite file.

## A call

1. A phone asks the server to ring somebody. It only names somebody in its crew. A phone with a keypad sends the digits that were dialed.
2. The server checks the rules of both homes: is each in the other's crew, is it a good hour, are there minutes left?
3. It rings every phone of that person. The first to answer gets the call.
4. The two phones find a way to each other (WebRTC). They try the home network, then the internet, then the server's relay.
5. The sound goes that way, encrypted from one phone to the other. The server isn't part of it, except for [a phone that
   somebody made](#phones-that-people-make).
6. The server ends the call when time is up. Phones can't stretch it.

The rules are in [`rules/rules.go`](../rules/rules.go). They use no clock, no file and no network, so all of them can be tested.

## Who knows what

| | The server | Other families on it | Calling service (only for a line) |
|---|---|---|---|
| Names and flags | yes | only of friends | no |
| Who called whom, and when | yes, as long as you choose | their own calls | calls over the line |
| Hours and limits | yes | only "around now" or not | no |
| What you say | no | no | yes |
| What you say in a call with [a phone somebody made](#phones-that-people-make) | it passes through, and isn't kept | no | |
| Voice messages | yes, until you delete them or their time is up | their own | no |
| Your internet address | yes | yes, during a call | yes, if the server is at your home |

Two things to know before you invite somebody:

- **A direct call shows each family the other's internet address.** That is how the sound gets there without a detour.
- **Whoever runs the server could cheat.** The server introduces the phones to each other, so a changed server could put itself
  in the middle of a call. For your own family that's you. If you join somebody else's server, you trust them. Signing the
  introduction with a key that never leaves the phone is planned.

When an app is closed, the server wakes it through the push service of the browser's maker (Google, Mozilla, Apple). That
company sees that something came from your server, but not what it says.

## Phones and people

There are no passwords. Every phone holds its own key, and the server stores only its fingerprint. A phone gets in with six
numbers that a captain types, or with a link that works once. A captain can remove any phone, and it stops at once.

- **Captains** are the grown-ups of a home. All of them can do everything in it. Only nobody can remove a captain who was there before them.
- **Kids** can change their own flag and look, and ask for people and for more time.
- **Guests** are grown-ups from outside. They can only reach the kid they were invited for.
- The home that set up the server owns it. Only its captains can connect lines and remove other families. They can't look into
  another family's Helm.

## Home phones

[A home phone on an adapter](home-phone.md) is set aside for now, but its code is here and works in our tests. The phone plugs
into an adapter that you can buy, and the adapter plugs into the box. It can also plug into the router. The program tells the adapter what to do, and to the server the telephone is a phone like any other. It speaks where an app
would show words, and plays the tones a home phone expects. The telephone itself can't encrypt anything, so its calls are
unlocked in the box and travel from there to the adapter as they are, on your home network or on the cable.

`ahoy bridge` is the same thing without a server: a box for a home phone that joins somebody else's Ahoy.

## Phones that people make

The Ahoy phone kit, and [any phone you make yourself](make-a-phone.md), have a small chip that can't do what a browser does. So the server
does it for them. The phone keeps one WebSocket open, the string. It says "lifted," "key 1," "put down," and it sends and plays plain
sound. Inside the server, the same program that speaks for a home phone speaks for this one: it plays the dial tone and the voices, and
it makes the call.

That has a price. **The server opens the sound of such a phone, and locks it again for the other side.** On the way to the server it's
encrypted with https, except at `http://ahoy.local` in your own home, and nothing is recorded. But whoever runs the server could change it
and listen. In your own family that's you. On somebody else's Ahoy you trust them with it, and so does the friend you call.

- **The secret.** Every phone makes its own, and the server stores only its fingerprint. It's good for the string and for nothing else, so
  whoever steals it can be that phone, but can't open the Helm. When a captain removes the phone, its string is cut in the middle of a word.
- **At home** the box also answers on the home network, with the certificate of its public name. So the phone can check that it's the right
  Ahoy, and its sound doesn't go out to the internet and back.
- **On bad Wi-Fi** both ends throw old sound away instead of playing it late. A phone that is gone for less than ten seconds keeps its call.
- **Strangers** can knock, because the server is on the internet. Phones that belong to nobody are few for each address and few altogether,
  and nobody can send more than a phone has to say.

## The box

`ahoy box` is the server, a phone and a setup page in one, for a family that wants its own. The phone you build runs it.

- **The Wi-Fi.** For now this belongs to the memory card for a home phone. The phone you build gets its Wi-Fi while you write its card.
  A Raspberry Pi has no screen, so somebody has to tell it the password of the home Wi-Fi. It opens a
  small Wi-Fi of its own called Ahoy, with one page on it, and a grown-up types the password there on a cell phone. The page locks the
  password before it sends it. Once a family lives in the box, only somebody at the home phone can open that Wi-Fi again, with the # key,
  and only while calls don't get out. A program of its own does this, `deploy/card/mooring`, because Ahoy itself has no right to change networks.
- **The setup page** is at `http://ahoy.local`, only on the home network, and open to everybody there. So it never shows names or
  calls, and what could hurt needs more: a captain who lost every phone has to sign in to the family's Tailscale account again.
  Until they have, the other captains hear of it, and no other browser at home sees the page to sign in.
- **The address** comes from Tailscale's Funnel, which is built in. Phones outside reach the box through it. Tailscale passes on what
  it can't read: the certificate and its key are on the box.
- **A copy of everything** can be saved in the Helm and is always locked with a password. A box brings one back only while it has no family.
  Then it is as it was on that day, with phones and people that have been removed since. So the Helm asks a captain to look them over.

A Raspberry Pi with a [2-Mics Pi HAT](../deploy/hat/README.md) needs neither adapter nor telephone: `--hat` makes the board
one more telephone of `ahoy bridge` or `ahoy box`, and its button is the hook and the dial. With a USB number pad it
dials like any other phone. A speaker and microphones in the open need what a handset doesn't: `internal/hat` takes the
speaker's sound out of what the microphones hear, so nobody hears their own echo. The microphones are on only while it rings,
while somebody has pressed the button or a key to call or to listen, and for a check of the sound, which somebody starts by
holding the button while calls don't work yet, or with `ahoy sound --try`. When nobody answers, such a telephone doesn't offer to record a message: a microphone could stay on in a room that everybody has left.

Any other Linux computer can do the same with `--phone`, see [the guide](any-computer.md). It uses the sound card it finds. That one
has to do 48,000 numbers a second, as nearly all of them can, or another multiple of 8,000. Ahoy turns them into the 8,000 of a
telephone. A sound card that can both play and listen comes first, and one with a USB plug before one that is built in.

## The parts

| | |
|---|---|
| `cmd/ahoy` | the program and its commands |
| `rules` | who may call whom, when, and how long |
| `protocol` | what phones, the Helm and the server say to each other |
| `internal/server` | homes, crews, ringing, invites |
| `internal/store` | the SQLite file |
| `internal/relay` | STUN and TURN, on UDP and inside https |
| `internal/sipua`, `internal/sipline` | SIP, and lines to other phone systems |
| `internal/bridge`, `internal/media`, `line` | the client without a screen, and its sound |
| `internal/gangway`, `internal/outside`, `internal/chest` | the box: its setup page, its address, and the copy of everything |
| `internal/ata`, `internal/light`, `deploy/bridge`, `deploy/card` | the box: the phone adapter, its light, its installation, its memory card |
| `internal/mooring`, `internal/dhcp` | the box: its Wi-Fi, and the addresses it gives out |
| `internal/hat`, `deploy/hat` | a computer that is a phone itself: the Raspberry Pi with a sound board on top, or any other with a headset |
| `internal/twine` | the server's end of the string to phones that people make |
| `kit` | the other end: the phone kit's program, the same in C for any chip or computer, and one page of Python |
| `web/app` | the phone app and the Helm, in plain JavaScript. There is no build step |
| `test` | whole families in real browsers, with real sound |
