# Ahoy on a Raspberry Pi with a 2-Mics Pi HAT

A Raspberry Pi 3B with a ReSpeaker 2-Mics Pi HAT **V2.0** on top, and headphones or a speaker in its round socket. It is
the family's own phone system (`ahoy box`) and a telephone at the same time: no adapter, no home phone. With a
[keypad](#a-keypad) it dials like any other phone.

It made its first call on a real one on December 24, 2026. Long calls, echo with a loud speaker, the heat and the keypad
still have to be tried there. Everything else was tried on emulated computers, see `test/hat`.

| | |
|---|---|
| `bundle.sh OUT` | builds `ahoy-hat-card.zip` for the memory card |
| `vendor-data` | the system runs this once, at the first start after the card was written |
| `install.sh`, `files/` | turn Raspberry Pi OS Lite (64-bit) into the telephone; can be run again at any time |

V1 of the board has another sound chip (WM8960) and doesn't work with this. V2.0 is printed on the board.

## Write a card

1. In Raspberry Pi Imager 2 choose the board, "Raspberry Pi OS (other)", "Raspberry Pi OS Lite (64-bit)" and the card. As the
   host name write `ahoypi`, not `ahoy`: that name belongs to the page that sets everything up. Fill in a user name with a
   password and your home Wi-Fi, and turn on SSH. Instead of the Wi-Fi, a network cable into the router works too.
2. Put the card in again. Unpack `ahoy-hat-card.zip` onto the drive called `bootfs`, so that `ahoy`, `vendor-data` and
   `hat.txt` lie next to `config.txt`.
3. Put the card into the Raspberry Pi and give it power. It installs itself, restarts once, and then rings.
   `ahoy/install-log.txt` on the card says how it went.

If it doesn't install itself: `ssh NAME@ahoypi.local`, then `sudo sh /boot/firmware/ahoy/install.sh` and `sudo reboot`.

## A newer program

A captain brings it over in the Helm, see [the build guide](../../docs/build.md#when-theres-a-newer-ahoy). What that changes on
the Raspberry Pi is [in the notes on how it works](../../docs/how-it-works.md#updates).

By hand, with the new `ahoy-hat-card.zip` unpacked on your computer, in the folder that has the `ahoy` folder in it:

```sh
scp -r ahoy NAME@ahoypi.local:
ssh -t NAME@ahoypi.local "sudo sh ahoy/install.sh && sudo reboot"
```

That also brings what never changes through the Helm: the services, the settings of the sound board, and the program it goes
back to when a new one doesn't run. Nothing the family has set up is lost.

## Your own builds

If you work on Ahoy, you can send your programs to your Raspberry Pi in the Helm. Switch it on once, with
`sudo sh ahoy/install.sh --test-builds` in the second line above. From then on there is **Send a test build** in the Helm, under
**Settings**, **New versions**. It takes the `ahoy-hat-card.zip` from `bundle.sh`, and it only looks at the program in there.

Nobody checks these programs, so whoever has a captain's phone can run what they want on your Raspberry Pi, as the user `ahoy`. That's
why it is off, and only somebody with `sudo` can switch it on. To switch it off again, take the line `AHOY_TEST_BUILDS=true` out
of `/etc/ahoy/box.conf`. The next start then goes back to the program that `install.sh` has put there. If your test build has changed
how Ahoy keeps the family's data, that one can't read them any more and says so in the log. Then run `install.sh` with a program
that is as new as your test build.

A test build stays until the next one, until a release above the version it was sent to, or until you run `install.sh` with
another program.

## The button and the lights

| | |
|---|---|
| it rings, all lights blink green | press to answer |
| during a call, all lights are green | press to hang up |
| one dim green light | press once to call the first person in the crew, twice for the second, up to nine. Hold it for messages |
| one slow blue light | starting, looking for the server, or it belongs to nobody yet. Press it to hear what to do next. Hold it until the lights turn pink, speak after the beep, and hear yourself |
| one slow orange light | no home network: check the name and password of the Wi-Fi, or plug in a network cable |
| one slow red light | the sound doesn't work. The page at http://ahoy.local says why |

It hangs up by itself when a call or a message is over. When nobody answers, it says so and hangs up. It doesn't offer to
record a message, as a telephone with a handset would: nobody would notice a microphone that stays on.

Without a keypad **it can't call 911**, not even over a [phone line](../../docs/lines.md) that can. It has no
Help either, which is key 0. The Helm says so, too. Keep a phone in the house that can call for help.

`hat.txt` on the card has the volume. It is read before every call.

## A keypad

Plug a USB number pad into the Raspberry Pi, any time. There is nothing to install and nothing to solder. A keyboard with a
number row works too, so you can try it with one you have.

Take a pad with a cable. A wireless one seems to be there as long as its receiver is, so nobody would notice an empty battery.

| Key | |
|---|---|
| any number while it rings | answers |
| 1 to 9 | calls the crew, in the order you set in the Helm |
| 0 | Help: rings every grown-up in the home |
| `*` | plays messages |
| a phone number | calls it over a [phone line](../../docs/lines.md), if you have one and allow it |
| Enter or `+` | dial tone. After a number: calls right away. While it rings: answers |
| Backspace, `-`, Esc or Delete | hangs up |
| `/` or `.` | the `#` key, which number pads don't have |

During a call the other side hears the tones of the keys. Many voice menus understand them, but not all: an
Asterisk that is set up as in our guide doesn't. The button does what it always did.

A number that you press just after it stopped ringing calls nobody, because it was probably meant to answer. You hear a
dial tone instead, so dial again.

If the phone rings while you need 911, just dial it. The 9 answers, and the rest calls 911 and ends the other call. Where the
phone can't call 911, you stay with whoever called. Later in a call, hang up first and then dial 911.

The keypad belongs to the phone alone: what you press doesn't reach the login of the Raspberry Pi. If you do want to type
there, press any letter on a keyboard. From then on the phone leaves that keyboard alone, until you plug it in again or
Ahoy starts anew.

A keypad doesn't make it call 911. Like every Ahoy phone, it can do that only over a phone line that you set up for it.

## When something is wrong

    systemctl status ahoy-box          # does it run?
    journalctl -u ahoy-box -b          # what does it say?
    journalctl -u ahoy-keeper          # how did an update go?
    readlink /run/ahoy-keeper/ahoy     # which program runs? /opt/ahoy/ahoy is the one from the card
    cat /proc/asound/cards             # seeed2micvoicec has to be there
    ls -l /dev/snd /dev/gpiochip0 /dev/spidev0.0
    cat /proc/bus/input/devices        # is the keypad there?

Without `seeed2micvoicec`: does `/boot/firmware/config.txt` end with the lines from `files/config.txt`? Does
`dmesg | grep -i -E 'aic3x|simple-card'` say why? "I2S SYNC error" and "FIFO clear timed out" there can be harmless: they
also come when the sound chip's clock is off for a moment between two calls.
