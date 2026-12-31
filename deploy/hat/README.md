# Raspberry Pi phone and home hub

Use this installer with Raspberry Pi OS Lite (64-bit) and a ReSpeaker 2-Mics Pi HAT **V2.0**.
The board’s version matters. V1 has a different sound chip. The Pi 3B build has made calls on Ahoy and through Callcentric.

For the parts and the first call, start with the [build guide](../../docs/build.md).
These notes cover the files on the card, the controls, and the service on the Pi.

## Write a card

1. From the repository root, run `sh deploy/hat/bundle.sh /tmp/ahoy-preview`.
   You need Go 1.27.5 or newer and `zip`. The result is an ARM64 build called `ahoy-hat-card.zip`.
2. Use [Raspberry Pi Imager](https://www.raspberrypi.com/software/) to write Raspberry Pi OS Lite (64-bit)
   to a spare microSD card. Choose `ahoypi` as the hostname. Set a username, password, and WiFi details.
   Ethernet also works. Enable SSH if you want to use the commands here.
3. Reinsert the card. Extract the zip to `bootfs`. Look for `ahoy/`, `vendor-data`, and `hat.txt` next to `config.txt`.
4. Fit the board with the power disconnected. Insert the card, connect a speaker, and turn the Pi on.
   The Pi installs Ahoy, restarts, and rings. Continue at [ahoy.local](http://ahoy.local).

| File | What it does |
|---|---|
| [vendor-data](vendor-data) | Runs the installer on first boot. Writes `ahoy/install-log.txt` and requests a reboot on success. |
| [install.sh](install.sh) | Installs the binary at `/opt/ahoy/ahoy`, configures the board, and enables `ahoy-box.service`. |
| [ahoy-box.service](files/ahoy-box.service) | Runs `ahoy box --hat` as `ahoy`. Data lives in `/var/lib/ahoy`. Extra settings go in `/etc/ahoy/box.conf`. |
| [hat.txt](../../internal/hat/hat.txt) | Sets speaker and microphone levels from 1 to 10. The phone reads `/boot/firmware/hat.txt` before each call. Start low with headphones. |

The Pi uses `ahoypi.local` for SSH and `ahoy.local` for local setup. After pairing, open the family’s HTTPS address
for **Settings → Manage home phone**. [Set the order of the keys and add a backup number](../../docs/routing.md).

## Update an installed phone

For a regular release, open **Settings → New versions → Look now** in the Helm.
Starting with v0.4.0, you can also do this under **Manage home phone**.
[Read the update steps](../../docs/build.md#when-theres-a-newer-ahoy) before starting.
Use the steps below for a v0.1.0 card or to update the service, sound board files, and recovery program.

[Save a copy](../../docs/install.md#backups) before updating. Keep the old card or a separate copy from before the upgrade.
A newer program can change the database so an older version can’t read it.

For a working card, copy only the new `ahoy/` folder onto `bootfs`. Keep your existing `hat.txt` and OS configuration.
When nobody is on a call, sign in with `ssh NAME@ahoypi.local` and run the following on the Pi.

```sh
sudo sh /boot/firmware/ahoy/install.sh
sudo reboot
```

These commands also run the installer if first boot didn’t. After the restart, check the version and hardware
on [ahoy.local](http://ahoy.local). Confirm your key assignments in the Helm. Make an app call in both directions
before trying an ordinary number. Never start two boxes with the same restored identity.

To run the installer over SSH from the directory where you unpacked the bundle, use these commands.

```sh
scp -r ahoy NAME@ahoypi.local:
ssh -t NAME@ahoypi.local "sudo sh ahoy/install.sh && sudo reboot"
```

Check `sudo journalctl -u ahoy-keeper -b` on the Pi for progress.
`readlink /run/ahoy-keeper/ahoy` shows which program runs. The card supplies `/opt/ahoy/ahoy`.

## Your own builds

On an isolated development Pi, the installer accepts `--test-builds`. This enables
**Settings → New versions → Send a test build**. It takes the program from `ahoy-hat-card.zip`.

> [!WARNING]
> Any captain in the hosting home can then run an unsigned program as `ahoy` with access to the home’s data.
> Keep this off on the family phone.

The build stays until another test build, a newer release, or a manual install replaces it.
Remove `AHOY_TEST_BUILDS=true` from `/etc/ahoy/box.conf` to turn the feature off.
On restart the box returns to the installed program. If that program predates a database change,
install a compatible version first or restore a matching backup.

## The button and the lights

| What you see | What to do |
|---|---|
| Three green lights blink and the phone rings | Press once to answer. |
| Three green lights stay on | You’re on a call. Press once to hang up. |
| One dim green light | Press once for the first person, twice for the second, and so on. Pause to place the call. Hold for messages. |
| One light pulses blue | The phone is starting, looking for the server, or waiting for an owner. Press to hear what to do. |
| One light pulses orange | Check WiFi or plug in Ethernet. |
| One light pulses red | Check the sound board and open the local page for details. |

Before pairing, hold the button until the lights turn pink. Speak after the beep.
When one white light remains, you should hear your voice.

The speakerphone hangs up at the end of a call or message. It doesn’t offer to record an Ahoy message after a missed call.
A **carrier’s voicemail** can still pick up when you call an ordinary number.

## A keypad

Plug in a wired USB number pad. A keyboard’s number row also works. A wireless receiver can look connected even when its battery runs out.

| Key | What it does |
|---|---|
| Any number while ringing | Answer. |
| **1** through **9** | Call the first nine people in crew order. |
| **0** | Ring the captains on Ahoy at any hour. Help skips backup numbers. |
| `*` | Play messages. |
| A phone number | Call an approved number through a [phone line](../../docs/lines.md). |
| Enter or `+` | Start a dial tone, dial the digits you entered, or answer a call. |
| Backspace, `-`, Esc, or Delete | Hang up. |
| `/` or `.` | Send the `#` key. |

During a call, the other end hears keypad tones. Some automated menus need a different kind of signal.
The board button still works. If you press a digit right after the phone stops ringing, you get a dial tone.
Dial again to make a call.

The keypad normally belongs to Ahoy. To use a full keyboard for the Pi’s login, press a letter.
Ahoy releases that keyboard until you reconnect it or restart Ahoy.

> [!WARNING]
> The board button alone can’t dial Help or emergency services. A keypad still needs a [configured line](../../docs/lines.md#911)
> for emergency calls. Keep a separate working phone available.

## When something is wrong

Run these commands on the Pi. Start with the service, then check the hardware it can see.

```sh
systemctl status ahoy-box --no-pager
sudo journalctl -u ahoy-box -b -n 50 --no-pager
cat /proc/asound/cards
ls -l /dev/snd /dev/gpiochip0 /dev/spidev0.0
cat /proc/bus/input/devices
```

Look for `seeed2micvoicec` under sound cards and the USB pad under input devices. If the sound card is missing,
check that `/boot/firmware/config.txt` contains [the board settings](files/config.txt).
Use `sudo dmesg | grep -i -E 'aic3x|simple-card'` to check the driver.
A brief I2S or FIFO timeout between calls can happen when the sound chip’s clock pauses.

Keep logs private. Remove links, codes, device IDs, addresses, and phone numbers before [sharing a report](../../CONTRIBUTING.md).
