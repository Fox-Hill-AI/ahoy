# Build guide

**A home phone you build, with controls for you.** You press a sound board onto a Raspberry Pi, plug in a keypad and a speaker, and turn
it on. You don't have to solder anything or write any code. Do it with your kid, and give it an afternoon.

> [!WARNING]
> **Ahoy can't call 911 by itself.** Keep a phone in the house that can, and show your kid which one it is.

## What you need

| Part | |
|---|---|
| **A Raspberry Pi** | The [3 Model B](https://www.pishop.us/product/raspberry-pi-3-model-b-armv8-with-1g-ram/), about $35. It's a computer about the size of a deck of cards. It has Wi-Fi, and it runs Ahoy |
| **A sound board** | The [ReSpeaker 2-Mics Pi HAT **V2.0**](https://www.seeedstudio.com/ReSpeaker-2-Mics-Pi-HAT.html), about $13. The version is printed on it, and V1 doesn't work. It has two microphones, a button, and three lights |
| **A keypad** | A number pad with a USB cable, the kind people add to a laptop, for $10 to $15. The [Manhattan 176354](https://www.microcenter.com/product/689766/manhattan-numeric-wired-keypad) has every key you need. On some of the cheapest pads only the numbers work, and you want the star key, because it plays the messages. Don't get a wireless one: nobody notices when its battery is empty. To try things out, any USB keyboard will do |
| **A small speaker or headphones** | With a round plug. The sound board has no speaker of its own |
| **A memory card and a power supply** | For the Raspberry Pi |

The prices are from December 2026, before tax and shipping.

You also need a Windows or Mac computer that can read microSD cards. If it has no slot for them, a small USB reader does it.

Your kid's friends don't need any of this. They join yours.

## 1. Get the memory card ready

**Parent.** You do this once, at your computer. Everything on the card gets erased.

1. Install [Raspberry Pi Imager](https://www.raspberrypi.com/software/). It's free.
2. Download the files for the card, [ahoy-hat-card.zip](https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/ahoy-hat-card.zip).
3. In Imager, choose your Raspberry Pi. Then choose **Raspberry Pi OS (other)**, **Raspberry Pi OS Lite (64-bit)**, and your card.
4. Imager asks a few questions. For the host name, write `ahoypi`. Make up a user name and a password. Then give it the name and the
   password of your home Wi-Fi. If you'd like to do the [projects](projects.md) later, turn on SSH, too. Press **Write**.
5. Take the card out and put it back in. A drive called `bootfs` shows up. Unpack the zip file onto it, so that `ahoy`, `vendor-data`,
   and `hat.txt` lie next to `config.txt`.

**Kid.** While that runs, draw the keys 1 to 9 on a piece of paper. Who goes on which one?

## 2. Put the sound board on the Raspberry Pi

**Kid.** Nothing is plugged in yet, and that matters: never put the board on or take it off while there's power.

1. Slide the memory card into the slot underneath the Raspberry Pi.
2. Hold the sound board over the Raspberry Pi, so that it lies on top and doesn't stick out to the side.
3. Press it down onto the two rows of pins, all the way.

## 3. Connect the keypad and the speaker

**Kid.** The keypad goes into any USB socket. The speaker or the headphones go into the round socket on the sound board, not the one on
the Raspberry Pi.

## 4. Turn it on

**Together.** Plug in the power. The first time takes a few minutes, because it installs itself and restarts once. Then it rings and all
three lights blink green. Press any number key and listen. A voice says what to do next.

**Parent.** Open [http://ahoy.local](http://ahoy.local) on your cell phone. That page comes from the Raspberry Pi in your house, and it
shows you what's next. When it says "the box," it means the Raspberry Pi. If you'd like to read along, go to **Get your address** in
[Ahoy for parents](parents.md#set-it-up-together). It goes all the way to the first call and the first friend.

## What next

[Things to try](projects.md) has small science projects for the phone you built. The first one takes ten minutes, and you'll see your voice as
numbers.

## When there's a newer Ahoy

**Parent.** The Helm tells you, on its first page. Press **Update now**, and your phone does the rest:

- It gets the new version while everything goes on as before. It starts it when nobody is on the phone. That takes about a
  minute, and until then no calls get through, not even to 911.
- For the first few minutes, it tries the new version out. If something doesn't work, the one from before comes back by itself, with
  everything the way it was before the update. So wait five minutes before you change anything in the Helm.

You can also look for a new version yourself, under **Settings**, then **New versions**.

**No such button?** Your Ahoy is older than the button, so this one time you do it by hand:

1. In the Helm, under **Settings**, press **Save a copy**, and make up a password for it.
2. Get the memory card ready again, as in step 1.
3. Turn the phone on, open [http://ahoy.local](http://ahoy.local), and press **I have a copy from my old box**. Your family, the keys, and
   your address come back.

If you use SSH, there's a [quicker way](../deploy/hat/README.md#a-newer-program).

## If something doesn't work

| What happens | What to try |
|---|---|
| It doesn't ring | Give it ten minutes the first time. Is the speaker switched on, and is it plugged into the sound board? |
| A key does nothing | Pull the plug of the keypad out and put it back in. If it's a big keyboard, that also helps after somebody typed a letter: then Ahoy thinks you're working on the computer |
| It's too loud or too quiet | Turn the speaker up or down. If that isn't enough, unplug the power and put the card into your computer. The file `hat.txt` has the volume, from 1 to 10 |
| One light, slowly blinking orange | It can't find your home network. A network cable from the Raspberry Pi to your router works right away, and it can stay there |
| One light, slowly blinking red | The sound doesn't work. Unplug the power, press the board all the way down, and plug it in again. The page on your cell phone says why |
| The page doesn't open | Your cell phone has to be on your home Wi-Fi, without a VPN |

What all the lights mean, and what to do on a command line, is in [the notes about the sound board](../deploy/hat/README.md).
