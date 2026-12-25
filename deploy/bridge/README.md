# Ahoy Bridge: an ordinary home phone on Ahoy

> Set aside since December 24, 2026, for a later version. The phone to build is in the [build guide](../../docs/build.md).

An Ahoy Bridge is a Raspberry Pi and a ready-made phone adapter, the Grandstream HT801 V2. An ordinary home phone plugs into
the adapter, the adapter into the Raspberry Pi, and the Pi is on the home Wi-Fi. **Nobody has built one yet.** Everything here
was tried with a pretend adapter on a PC and in an emulator, never with a real adapter or on a real Raspberry Pi.

There are two ways to make the memory card:

| | For whom | What it is |
|---|---|---|
| [`deploy/card`](../card) | **every family** | One ready image for everybody. It runs `ahoy box`: the server and the home phone in one program |
| this folder | people who like to tinker | Raspberry Pi OS, where you can sign in and change things, and a server somewhere else |

In this folder:

| | |
|---|---|
| `linetest/` | the **Phone Check**: tries out a phone and its adapter on a Windows PC, without Ahoy. `ahoy-phone-check.exe` for families |
| `bundle.sh OUT` | builds `ahoy-phone-check.exe`, and `ahoy-card.zip` for Raspberry Pi OS |
| `vendor-data`, `install.sh`, `files/` | the installation on Raspberry Pi OS |

## How an adapter gets its settings

1. **On the box's own cable.** The box is `10.77.0.1` there, and gives the adapter its address and its settings each time it
   starts. This is what we recommend, because the box can't mistake one adapter for another. The other two are for an adapter in
   the home router.
2. **By itself.** When a Grandstream adapter starts, it asks on the home network who will set it up (a SIP `SUBSCRIBE` to
   224.0.1.75). `internal/ata/hail.go` answers with the web address of its settings. Only the first adapter gets in without
   being asked for, so an adapter that belongs to another phone service is left alone.
3. **With the password from its label.** If it hasn't come after a few minutes, a grown-up types the password that is printed
   on the adapter. `Settings.Find` looks for the adapter, and `Settings.Install` logs in to its web page, gives it a
   password of its own, hands in the settings and restarts it.

After that the adapter calls the box when the handset goes up, so every tone and every word comes from us. The settings are in
`internal/ata/settings.go`, each with the reason for it.

## Phones

It should work with any phone that was made for an ordinary phone line: with a cord, on the wall, cordless with its base, with
an answering machine or caller ID. One phone or one cordless base for each adapter. Office phones, cordless handsets without
their base and phones from other countries are out. Phones with a dial are neither planned for nor kept out.

A text file called `phone.txt` helps with a stubborn phone: `ring = 55` rings harder, and `dial first = yes` lets the adapter
play its own dial tone and collect the number. For the Phone Check, make that file yourself in the same folder as the program.
On the card with Raspberry Pi OS it is there already.

The Phone Check gives the adapter a password of its own and keeps it in `%AppData%\Ahoy\adapters.json` on Windows, with a log
next to it. Reset the adapter before it goes to a box: pull its network cable but leave the power on, and press a paper clip
into the reset hole for seven seconds.

## Try it without an adapter

`internal/ata/play.sh PROGRAM [ARGS]` runs a program in a home network of its own, with a pretend adapter and a pretend phone
in it (Linux, as root). `internal/ata/play.sh shy PROGRAM [ARGS]` has an adapter that doesn't come by itself.

## To find out on a real HT801 V2

- Does a new one ask the box for its settings as soon as it gets an address on the cable, as its manual says?
- Does a new one in the router take the answer to its question on the home network, or does it want to see a password first?
- Do the settings survive a restart once its password has been changed? Two other projects say so.
- The numbers marked `*` in `internal/ata/settings.go` come from lists for the older model.
- Caller ID, a cordless base, an answering machine: does each phone notice that a call is over?

## With Raspberry Pi OS

1. In Raspberry Pi Imager 2 choose the board, "Raspberry Pi OS (other)", "Raspberry Pi OS Lite (64-bit)" and the card.
   Choose the capital city (that sets the country for the Wi-Fi) and fill in a user name with a password, the Wi-Fi name
   (SSID) and its password. Pick the system from Imager's own list: with a downloaded file it leaves all of this out.
2. Put the card in again. Unpack `ahoy-card.zip` onto the drive called `bootfs`, so that `ahoy` and `vendor-data` lie
   next to `config.txt`.
3. Put the card in the box and give it power, and give power to the adapter only when the light blinks blue, or after ten
   minutes. The box installs itself and restarts once. `ahoy/install-log.txt` on the card says how it went. The system looks
   for `vendor-data` only the very first time it starts, so after a mistake write the card again.

If a system is running already: copy the folder `ahoy` to it and run `sudo sh ahoy/install.sh`, then restart.

The box reads these files on the card each time it starts:

| | |
|---|---|
| `ahoy.txt` | the address of the family's Ahoy server. While it is missing, the box is a Phone Check and can't call anybody |
| `phone.txt` | what the phone needs, see above |
| `wifi.txt` | another Wi-Fi. The box forgets the password in it as soon as it has read it |

`ahoy-bridge.service` runs `files/start` as the user `ahoy`, with only two extra rights: low port numbers, and looking for other
networks on the cable. `start` picks `ahoy bridge` or `linetest`. Both keep the adapter's passwords in
`/var/lib/ahoy/adapters.json`, so changing from one to the other needs nothing new on the adapter. If the box is plugged into
the home router by mistake, it notices the router and stays silent. An optional light is a KY-016 module on the pins 9, 11, 13 and
15, see `internal/light`.
