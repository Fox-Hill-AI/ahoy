# An analog telephone on Ahoy

> [!NOTE]
> This experiment is on hold. For the working Pi phone and home hub, [start with the build guide](build.md).
> For a computer with a USB headset, [use the Linux guide](any-computer.md).

Can a kid pick up a regular telephone and reach the same crew? The design uses a Grandstream HT801 V2
adapter between the telephone and a Raspberry Pi. The project has tested the setup in simulation.
A real adapter, handset, and WiFi radio still need testing together. Hold off on buying parts for it.

![An analog phone connects to a Grandstream adapter. An Ethernet cable runs from the adapter to the Pi.](img/line.webp)

> [!WARNING]
> Use spare equipment on an isolated test network. Setup changes the adapter’s settings and password.
> Keep the adapter closed. Connect the handset directly to the adapter’s phone socket. Leave wall jacks disconnected.
> Keep another phone for emergencies. [Ahoy needs separate emergency service](lines.md#911).

## What you need

- A push-button analog telephone, or a cordless phone with its base. Use a spare phone without call blocking
  or an answering machine for the first test. An office IP phone works differently.
- A Grandstream HT801 V2, its own power supply, a telephone cord, and an Ethernet cable.
  Check the [manufacturer’s guide](https://documentation2.grandstream.com/knowledge-base/ht801-v2-quick-installation-guide/).
- A Pi with Ethernet and WiFi, its power supply, a spare microSD card, and a computer with a card reader.

The steps below describe the [experimental all-in-one image](../deploy/card/README.md).
For an adapter on a Pi that joins a separate server, see [the bridge](../deploy/bridge/README.md).

## Put Ahoy on the memory card

1. [Build the adapter image](../deploy/card/README.md). Look for `ahoy-box-VERSION.img.zip`.
   It’s separate from the ReSpeaker card in the public downloads.
2. In [Raspberry Pi Imager](https://www.raspberrypi.com/software/), choose the Pi, then **Use custom**.
   Select the zipped image.
3. Choose the spare card. Check its name and capacity. **Writing erases everything on it.**
   Skip OS customization and write the image. Eject the card. Decline any later prompt to format it.

## 1. Plug it in

With the power disconnected, put the card in the Pi. Plug the handset or cordless base into **Phone** on the adapter.
Use the Ethernet cable between the adapter and the Pi. Give the Pi and adapter power from their own supplies.

The expected first sign is a ring. Pick up and listen. The voice calls the Pi “the box.”

## 2. Connect to a test network

On your cell, look for the temporary **Ahoy** WiFi network. It’s open. Use a separate lab network and test credentials.
If the setup page doesn’t open, go to `http://4.3.2.1`. Choose the test network, enter its password, and tap **Connect**.
Rejoin that network on your cell.

## 3. Answer the phone

Listen for the next ring. Pick up to hear whether the Pi connected. On the same network, open
[http://ahoy.local](http://ahoy.local) and [finish setup](parents.md#2-get-your-address).

Make a test call to a paired app. **1** through **9** call the crew in order.
**0** rings the captains in Ahoy without using their backup numbers. **✱** plays messages.
Check both directions and hang up from each end. The audio between the Pi and the adapter is unencrypted.

## If something doesn’t work

| Symptom | What to check |
|---|---|
| Silence | Pick up anyway. Check the cords and power supplies. The local page may ask for the password on the adapter’s label. |
| It rings once | Check whether another device answered. |
| No **Ahoy** network | Try `http://ahoy.local` first. The temporary network closes after the Pi joins WiFi. |
| The local page won’t open | Check which network your cell joined. Listen for the IP address on the handset. |
| You changed the router | If the voice says it can’t connect, press **#** to reopen setup. Join within 15 minutes. |
| You restored a copy on another Pi | With the old Pi off, restart the adapter and check the new Pi’s setup page. |

[Report what worked](../CONTRIBUTING.md) with the model and firmware version. Keep the adapter label and log private.
