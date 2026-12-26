# A home phone on Ahoy

> [!NOTE]
> **This is set aside for now.** The phone to build is in the [build guide](build.md). This page and its code stay here for a later
> version, and for people who'd like to try it anyway.

You plug an ordinary home phone into an adapter, plug the adapter into a Raspberry Pi, and put the Pi on your Wi-Fi. You don't have to
solder anything or write any code.

![A red home phone, a white phone adapter, and a small black Raspberry Pi, joined by two cables. The Pi is on Wi-Fi](img/line.webp)

> [!WARNING]
> **Ahoy can't call 911 by itself.** Keep a phone in the house that can, and show your kid which one it is.

**Nobody has built this with real parts yet.** So far it has only run in a simulation. You'd be the first, so something may not go
as written.

## What you need

| Part | Price |
|---|---|
| **A home phone.** Any ordinary one with push buttons, corded or cordless | Yours, or [a new one](https://telephones.att.com/pd/201/210M-White-Trimline-Corded-Phone) for about $20 |
| **A phone adapter,** the [Grandstream HT801 V2](https://www.thetelecomspot.com/products/grandstream-ht801-v2). It connects the phone to the Pi. Its power supply and the cable to the Pi are in the box | $36.99 |
| **A Raspberry Pi,** for example the [3 Model B+](https://www.pishop.us/product/raspberry-pi-3-model-b-plus/). It's a computer about the size of a deck of cards, and it runs Ahoy | $40.00 |
| **For the Pi:** a [power supply](https://www.pishop.us/product/raspberry-pi-12-5w-power-supply-us-white/), a [case](https://www.pishop.us/product/highpi-raspberry-pi-b23-case-black/), and a [32 GB memory card](https://www.pishop.us/product/microsd-card-32-gb-class-10-blank/) | $32.70 |

That's about $110 without the phone, before tax and shipping. There's no monthly bill, unless you add a real phone number. If you
already have a Raspberry Pi 3B, 3B+, 4, or 5, it should work too.

You also need a Windows or Mac computer that can read microSD cards. If it has no slot for them, a small USB reader does it.

Your kid's friends don't need any of this. They join yours.

**Is our phone the right kind?** Look under the phone, or under its base. If the label says REN, it's the right kind. An office
desk phone won't work, and neither will a cordless handset without its base. If the phone has an answering machine or a call
blocker, switch that off.

## Put Ahoy on the memory card

**Parent.** You do this once, at your computer.

1. Install [Raspberry Pi Imager](https://www.raspberrypi.com/software/). It's free.
2. Get the file for the memory card, `ahoy-box` with a version number and `.img.zip`. Leave it zipped. It isn't one of the downloads,
   because the home phone is set aside for now. Somebody who knows Go has to [build it](../deploy/card/README.md).
3. Put the memory card into the computer and open Imager.
4. Under **Device**, choose your Raspberry Pi.
5. Under **OS**, scroll down to **Use custom** and pick the file.
6. Under **Storage**, choose the memory card. Everything on it gets erased.
7. If Imager offers to set a name, a password, or Wi-Fi, skip that. Then press **Write**.

When it's done, take the card out. If Windows asks to format it, press **Cancel**.

**Kid.** While that runs, draw the keys 1 to 9 on a piece of paper. Who goes on which one?

## 1. Plug it in

**Together.** Your kid plugs, and you read the steps out loud. Nothing goes into the phone jack in the wall. Leave the adapter
closed, because the current that rings a phone can give you a jolt.

1. Put the Pi into its case and turn it over. Slide the memory card into the slot underneath, with the printed side facing you.
2. Plug the phone into the small socket on the adapter, the one marked **Phone**. Use the thin cord that would go into the wall.
   On a cordless phone, it's the one on the base.
3. Plug the adapter into the Pi with the cable from the adapter's box.
4. Plug in the power, first the Pi, then the adapter. The two power supplies look alike, so don't mix them up.

After a few minutes the phone rings. Pick it up, and a voice tells you what to do next. When it says "the box," it means the Pi.

## 2. Put it on your Wi-Fi

**Parent.** Have your Wi-Fi password ready, and use your own cell phone.

1. Open the Wi-Fi settings and join the network called **Ahoy**. If your cell phone says there's no internet, stay on it anyway.
2. A page opens. If it doesn't, tap **Ahoy** once more, or type `4.3.2.1` into your browser.
3. Pick your home Wi-Fi, type its password, and press **Connect**.

The page closes. Put your cell phone back on your home Wi-Fi. Most do that by themselves.

## 3. Answer the phone

**Kid.** After about a minute the phone rings again. Pick it up, and the voice says whether it worked. If it didn't, go back to
step 2.

**Parent.** Open [http://ahoy.local](http://ahoy.local) on your cell phone. That page is on the Pi in your house, and it shows you
what's next. If you'd like to read along, go to **Get your address** in [Ahoy for parents](parents.md#set-it-up-together). It goes all
the way to the first call and the first friend.

## If something doesn't work

| What happens | What to try |
|---|---|
| The phone doesn't ring | Pick it up anyway. If you hear the voice, all is well. If it's silent, check the two cords and the two power supplies. Then unplug the adapter for 10 seconds, give it five minutes, and pick up again |
| It's still silent | Do step 2 anyway, then open `http://ahoy.local`. The page may ask for the password on the adapter's label |
| It rings once and stops | An answering machine or a call blocker picked up. Switch it off, then pick up the phone yourself |
| There's no Wi-Fi called **Ahoy** | It goes away once the Pi is on your home Wi-Fi, so try `http://ahoy.local` first. If that doesn't open, unplug the Pi for 10 seconds and give it five minutes. If there's still nothing, put Ahoy on the memory card again |
| `http://ahoy.local` doesn't open | Your cell phone has to be on your home Wi-Fi, without a VPN. If it is, pick up the home phone. The voice also reads you the address in numbers |
| You have a new router or a new Wi-Fi password | Pick up the home phone. When the voice says that it can't reach your Wi-Fi, press **#**. Now you have 15 minutes to do step 2 again |
| The phone was fine, and now it's dead | Unplug the adapter for 10 seconds, plug it back in, and give it two minutes |
| You brought a saved copy to a new box | Unplug the adapter for 10 seconds, so that it finds the new one |

## Good to know

- Keys **1 to 9** call the crew, in the order you see in the Helm. **0** rings every grown-up in the home at any hour, and **★** plays
  the messages.
- When the internet is out, home phones on the same box can still call each other.
- The telephone itself can't encrypt anything. The sound is locked up to the box, and goes from there to the adapter as it is.
