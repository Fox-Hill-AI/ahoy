# How it works

```mermaid
flowchart LR
  A["A kid's phone<br>(browser)"] <-- "sound, encrypted all the way" --> B["A friend's phone<br>(browser)"]
  A -- "who, when, ringing" --> S["Ahoy server"]
  B -- "who, when, ringing" --> S
  O["Old phone"] --- G["Ahoy Bridge"]
  G -- "who, when, ringing" --> S
  G <-- "sound" --> A
  S <-- "SIP" --> P["Another phone system"]
```

The server is one program with everything in it: the phone app, the Helm, the rules, the ringing, and a relay for calls
that find no direct way. It keeps everything in one SQLite file.

## A call

1. A phone asks the server to ring somebody. It only names somebody in its crew. An old phone sends the digits that were dialed.
2. The server checks the rules of both homes: is each in the other's crew, is it a good hour, are there minutes left?
3. It rings every phone of that person. The first to answer gets the call.
4. The two phones find a way to each other (WebRTC). They try the home network, then the internet, then the server's relay.
5. The sound goes that way, encrypted from one phone to the other. The server isn't part of it.
6. The server ends the call when time is up. Phones can't stretch it.

The rules are in [`rules/rules.go`](../rules/rules.go). They use no clock, no file and no network, so all of them can be tested.

## Who knows what

| | The server | Other families on it | Phone company (only for a line) |
|---|---|---|---|
| Names and flags | yes | only of friends | no |
| Who called whom, and when | yes, as long as you choose | their own calls | calls over the line |
| Hours and limits | yes | only "around now" or not | no |
| What you say | no | no | yes |
| Voice messages | yes, until you delete them or their time is up | their own | no |
| Your internet address | yes | yes, during a call | no |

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

- **Captains** are the grown-ups of a home. All of them can do everything in it, including removing each other.
- **Kids** can change their own flag and look, and ask for people and for more time.
- **Guests** are grown-ups from outside. They can only reach the kid they were invited for.
- The home that set up the server owns it. Only its captains can connect lines and remove other families. They can't look into
  another family's Helm.

## Old phones

The [Ahoy Bridge](../deploy/bridge/README.md) runs `ahoy bridge`, the same program in another role. To the server it is a phone like
any other. It speaks where an app would show words, and plays the tones an old phone expects. The adapter between box and
telephone speaks SIP on a cable of its own, so nothing on your home network can reach it.

A Raspberry Pi with a [2-Mics Pi HAT](../deploy/hat/README.md) needs neither adapter nor telephone: `--hat` makes the board
one more telephone of `ahoy bridge` or `ahoy box`, and its button is the hook and the dial. A speaker and microphones in
the open need what a handset doesn't: `internal/hat` takes the speaker's sound out of what the microphones hear, so nobody
hears their own echo. The microphones are on only while it rings, while somebody has pressed the button to call or to listen,
and for a check of the sound, which somebody starts by holding the button while calls don't work yet. When nobody answers,
such a telephone doesn't offer to record a message: a microphone could stay on in a room that everybody has left.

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
| `internal/ata`, `internal/light`, `deploy/bridge` | the box: the phone adapter, its light, its installation |
| `internal/hat`, `deploy/hat` | the Raspberry Pi with a sound board on top |
| `web/app` | the phone app and the Helm, in plain JavaScript. There is no build step |
| `test` | whole families in real browsers, with real sound |
