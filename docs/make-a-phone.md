# Make your own phone

Anything that has a microphone, a speaker and WiFi can be an Ahoy phone: a five-dollar chip in an old telephone, a laptop with a
headset, a robot. You make it, and Ahoy does the hard part. The dial tone, the voices, the keys for the crew, the hours, the calls: all
of that happens on the server. Your phone says "somebody picked me up," and plays what it gets.

We call the connection between the two **the string**, like the one between two tin cans.

> [!WARNING]
> **Ahoy can't call 911 by itself**, and a phone you made may stop working at any moment. Keep a phone in the house that can call 911.

You need an Ahoy that runs, v0.5.0 or later. [Try it on your computer](../README.md#try-it-on-your-computer), or use the one your family
has. The Helm shows its version under **Settings**, and [can bring a newer one](build.md#when-theres-a-newer-ahoy).

## Start with one page of Python

This makes a phone out of a Mac, a PC or a Linux computer with a headset. You need [Python](https://www.python.org/downloads/) 3.10 or newer.

1. Get [`kit/python/phone.py`](../kit/python/phone.py), open a terminal in the folder where it is, and get the two parts it needs:

   | | |
   |---|---|
   | Mac | `python3 -m venv ahoy`, then `ahoy/bin/pip install websockets sounddevice` |
   | Linux | `sudo apt install python3-venv libportaudio2`, then the same two as on a Mac |
   | Windows | `py -m pip install websockets sounddevice` |

2. Put on the headset. Without one, the other side hears itself.
3. Start it with the address of your Ahoy. On Windows, write `py` instead of `ahoy/bin/python`:

   | Your Ahoy | |
   |---|---|
   | is the box in this house | `ahoy/bin/python phone.py` |
   | runs on this same computer | `ahoy/bin/python phone.py http://localhost:8080` |
   | is somewhere else | `ahoy/bin/python phone.py https://` and the rest of its address |

4. Type `u` and press Enter. That picks up the phone. A voice tells you six numbers.
5. A captain opens the Helm, chooses whose phone it is, then **Set up a phone** and **Six numbers**, and types them.
6. You hear a dial tone. Type `1` and Enter, and the first friend on the list rings.

Type `d` to hang up. Now open the file and change something. It has about 120 lines, and nothing in it can break your Ahoy.

- Make it ring with your own voice instead of a line of text.
- Make it answer by itself, and you have a baby monitor. Tell everybody who might call it.
- Read a doorbell button instead of the letter `u`.

## How the string works

A phone opens one [WebSocket](https://developer.mozilla.org/en-US/docs/Web/API/WebSockets_API) to `/api/v1/line` on your Ahoy and keeps it
open. Two kinds of messages go over it. **Text** is one JSON object with a `type`. **Binary** is sound.

```mermaid
sequenceDiagram
  participant P as Your phone
  participant A as Ahoy
  P->>A: hello, this is my secret
  A->>P: is: new
  Note over P: somebody picks it up
  P->>A: lift
  A->>P: sound: "Ahoy! This telephone is new here..."
  Note over A: a captain types the six numbers
  A->>P: is: ready
  A->>P: sound: a dial tone
  P->>A: key 1
  A->>P: sound: it rings at June's
  P->>A: sound: "Hi, it's me!"
  Note over P: somebody puts it down
  P->>A: hang
```

### What your phone says

| Type | When | With |
|---|---|---|
| `hello` | first, every time it connects | see below |
| `lift` | somebody picks up the handset, or presses the button to talk | |
| `key` | a key goes down | `key`: `"0"` to `"9"`, `"*"` or `"#"` |
| `hang` | somebody puts down the handset, or presses the button again. Also when Ahoy has hung up first | |

This is a hello:

```json
{"type": "hello", "secret": "0f1e…32 letters and digits", "name": "Robot", "kind": "handset", "keys": true, "sound": "pcm", "up": false, "app": "robot 1"}
```

| | |
|---|---|
| `secret` | 32 random letters and digits. Your phone makes them once and keeps them: they are how Ahoy knows it again |
| `name` | what it's called in the Helm |
| `kind` | `handset` if it hangs up when you put it down. `speaker` if it talks into the room. Then nobody has to hang up: Ahoy does it when a call is over |
| `keys` | `true` if it has all twelve keys. Without them, the Helm tells the grown-ups that this phone can't call 911 or Help. A phone with only a button can send a `key`, too: two presses could be key 2 |
| `sound` | `ulaw` (what you get if you say nothing) or `pcm` |
| `up` | `true` if somebody is holding it right now. That's how a call survives a second of bad WiFi |
| `app` | your program and its version, for the log |

### What Ahoy says

| Type | What to do | With |
|---|---|---|
| `is` | Show it with a light, if you have one. `new`: it belongs to nobody yet. `ready`: calls work. `wait`: they don't right now | `state`, `at`, `near` |
| `ring` | Ring until `quiet` comes, somebody picks up, or the connection ends. Ahoy says it again when you're back | `name`, `number`, `pattern` |
| `quiet` | Stop ringing | |
| `hang` | The call is over, and Ahoy has hung up. A phone without a handset is now down | |
| `error` | Something was wrong with what your phone said. Then the connection ends | `say` |

`pattern` is 1 to 5, a rhythm that a kid can give to a friend. The kit's are in [`kit/core/sound.c`](../kit/core/sound.c).

`at` is the address of this Ahoy that works everywhere, such as `https://ahoy.example.ts.net`. A phone that you set up at home can remember
it and go on a trip. It's missing when this Ahoy has no `https` address. `near` is a shorter way to the same Ahoy while you're at home, such
as `192.168.1.20:443`. Only an Ahoy box says it, and only to a phone that belongs to somebody, so it can be missing, too. Connect there with
TLS and the name from `at`, and check that whoever answers has the certificate for that name. Both may come again and be different, so keep
the last ones.

New types and fields may come. Ignore what you don't know.

### The sound

8000 samples a second, one channel, like an ordinary phone line. A message from Ahoy is always 20 ms, so 160 samples. Send yours in the same
size, all the time while the phone is up. There are two ways to write a sample:

| | |
|---|---|
| `pcm` | a 16-bit whole number, the low byte first. Easy: nearly every sound library has it |
| `ulaw` | one byte, as on telephone lines since the 1970s ([G.711](https://en.wikipedia.org/wiki/%CE%9C-law_algorithm)). Half the data |

## Six habits of a good phone

1. **Keep the secret secret.** Whoever has it can be your phone. Don't print it, and don't put it in the code you share.
2. **Come back.** When the connection ends, wait a second or two, connect again and say hello. If you're back within ten seconds, the call goes on.
   Only a call to somebody's [backup number](routing.md) stops at once while it still rings, because it may cost money.
   A connection can also die without a word. Ahoy sends a WebSocket ping at least every 20 seconds, so if nothing at all has come for 45,
   end it yourself. Many libraries do this for you. Look for "ping," "keepalive" or "heartbeat."
3. **Wait a little before you play.** Sound arrives in clumps. Start when three messages are there, and the holes disappear.
4. **Never play old sound.** If more than ten messages are waiting, throw the oldest away. Otherwise you hear everything late, and it never gets
   better. Do the same with what you send. Throw all of it away when you hang up.
5. **Close the ear when nobody holds the phone.** Send sound only between `lift` and `hang`.
6. **Use `https` anywhere but at home.** Without it, everybody on the same WiFi can read the secret and hear the call.
   With the secret, somebody can be your phone. They can't open the Helm.

## Who can hear a call

Ahoy's app encrypts a call on one phone and opens it on the other. A tiny chip can't do that, so with a phone you made, **the server
opens the sound of that phone and locks it again** for the other side. With `https`, nobody else on the way can hear it, and the program
doesn't record it. But the sound is there, so whoever runs the server could change the program and listen. So could the company behind
[a tunnel](install.md#d-a-tunnel) such as Cloudflare's, because it opens the `https` on the way.

For your own family's Ahoy, that's you. If you take a phone like this to **another family's Ahoy**, you trust them with what is said on it.
The friend at the other end does too, even if they use the app. The app needs some of that trust as well: it comes from the same server.

## Other chips and other ideas

You don't have to start from nothing. Everything here is free to use and to change.

| | Good for | |
|---|---|---|
| [`kit/python`](../kit/python/phone.py) | Understanding it, and trying ideas | one page |
| [`kit/core`](../kit/core/ahoy.h) | Any chip or computer that speaks C | You bring a clock, a connection and 20 ms of sound at a time. It does the string, the bell, the keys, and the habits above |
| [`kit/linux`](../kit/linux/phone.c) | Seeing how to use the core | `cd kit/linux && make && ./phone` |
| [`kit/esp32`](../kit/esp32/README.md) | Chips with WiFi that cost a few dollars | The program for the Ahoy phone kit, with its own WiFi setup page. For another board you write one file |

There is also a phone in JavaScript: our tests [use one](../test/made.mjs).

Would rather build with a Raspberry Pi? It can run all of Ahoy, and the [build guide](build.md) shows how.

## If it doesn't work

| | |
|---|---|
| It can't connect | Open the same address in a browser on that computer. If you don't see Ahoy there, the phone can't reach it either |
| `CERTIFICATE_VERIFY_FAILED` on a Mac | Open the folder of Python in Applications and run `Install Certificates.command` |
| The answer is 403 | Your program sends an `Origin` header that isn't the address of your Ahoy. Browsers do that, and some libraries. Leave it out |
| `error` says the secret isn't good | It has to be 32 letters and digits. `python3 -c "import secrets; print(secrets.token_hex(16))"` makes one |
| `error` says too many new phones are waiting | Phones that belong to nobody count: 16 in one home, 4 from any other address. Add one in the Helm, or switch some off. A phone that says hello again and again without a break gets this too: wait a minute |
| `error` says it's more than a phone has to say | You send sound faster than it's spoken. 50 messages a second are right. One message can't be longer than 8 KB |
| It clicks, or sounds like a robot | The bytes are in the wrong order, or your sound card runs at another speed than 8000 |
| The other side hears itself | A speaker is close to a microphone. Use a handset or a headset, or say `"kind": "speaker"` and copy `manners` from [`kit/core/phone.c`](../kit/core/phone.c) |
| A captain removed it in the Helm | It stops at once, and starts over as a new phone |

## What has been tested

| Tried | Not tried |
|---|---|
| Real calls between the Python page, the C program, the emulated chip and browsers, on one computer. Bad WiFi, a power cut and a server that restarts, all pretend | Real microphones and speakers, a real chip, Windows and Mac |

Made one? [Tell us about it](../CONTRIBUTING.md). We'd love to see a picture.
