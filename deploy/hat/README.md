# Ahoy on a Raspberry Pi with a 2-Mics Pi HAT

A Raspberry Pi 3B with a ReSpeaker 2-Mics Pi HAT **V2.0** on top, and headphones or a speaker in its round socket. It is
the family's own phone system (`ahoy box`) and a telephone at the same time: no adapter, no home phone.

It made its first call on a real one on December 24, 2026. Long calls, echo with a loud speaker and the heat still have to
be tried there. Everything else was tried on emulated computers, see `test/hat`.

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

A newer program: copy the new `ahoy` folder over the old one on the card, and run the same two commands.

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

It has no keys, so **it can't call 911**, not even over a [phone line](../../docs/lines.md) that can. It has no
Help either, which is key 0 on a home phone. The Helm says so, too. Keep a phone in the house that can call for help.

`hat.txt` on the card has the volume. It is read before every call.

## When something is wrong

    systemctl status ahoy-box          # does it run?
    journalctl -u ahoy-box -b          # what does it say?
    cat /proc/asound/cards             # seeed2micvoicec has to be there
    ls -l /dev/snd /dev/gpiochip0 /dev/spidev0.0

Without `seeed2micvoicec`: does `/boot/firmware/config.txt` end with the lines from `files/config.txt`? Does
`dmesg | grep -i -E 'aic3x|simple-card'` say why? "I2S SYNC error" and "FIFO clear timed out" there can be harmless: they
also come when the sound chip's clock is off for a moment between two calls.
