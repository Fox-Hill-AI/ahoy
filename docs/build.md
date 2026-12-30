# Build a home phone with a Raspberry Pi

One Pi runs the phone, keeps your family’s settings, and connects calls. The ReSpeaker board adds microphones,
a button, and three lights. Plug in a speaker and you can call someone with one press.

Allow an afternoon for your first build. The released card files need no programming or soldering.
If you already have a working Pi, [save a copy before changing it](#when-theres-a-newer-ahoy).

> [!WARNING]
> **Keep another phone for emergencies.** Ahoy can’t call 911 on its own. A button without a keypad can’t dial
> Help or an emergency number, even with a phone line.

## What you need

| Part | What to look for |
|---|---|
| Raspberry Pi | The [Pi 3 Model B](https://www.raspberrypi.com/products/raspberry-pi-3-model-b/) has made real calls with this build. Use WiFi or plug it into your router. |
| Sound board | [ReSpeaker 2-Mics Pi HAT](https://www.seeedstudio.com/ReSpeaker-2-Mics-Pi-HAT.html). Check for **V2.0** on the board. V1 uses a different sound chip. |
| Speaker or headphones | Use the round audio jack on the sound board. The board has no speaker of its own. |
| Power and storage | Use a power supply for your Pi and a spare microSD card. You’ll need a computer with a card reader. |
| Optional keypad | Start with a USB keyboard or a wired number pad. Look for **0**, **✱**, and **−** as well as the digits. |

You’ll also need a phone with a browser. The usual setup uses a Tailscale account for the app’s address.
You can call other Ahoy phones without buying a phone line. [Compare other builds](hardware.md) if you already have a headset or tablet.

## 1. Get the memory card ready

**Writing an image erases the card.** Check which drive you selected. Leave the card from a working phone alone.

1. Install [Raspberry Pi Imager](https://www.raspberrypi.com/software/).
2. Download [ahoy-hat-card.zip](https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/ahoy-hat-card.zip)
   or [build the files from your checkout](#build-the-card-files-from-source).
3. In Imager, choose your Pi. Under **Raspberry Pi OS (other)**, choose **Raspberry Pi OS Lite (64-bit)**.
   Select your spare card.
4. Set the hostname to `ahoypi`. Ahoy uses `ahoy.local` for its own setup page. Choose a username and password.
   Enter your home WiFi details or plan to use Ethernet. Enable SSH only if you want [command-line access](../deploy/hat/README.md).
   [Check the Imager settings](https://www.raspberrypi.com/documentation/computers/getting-started.html) and write the card.
5. Remove the card and reinsert it. Open the drive called `bootfs`. Unpack the **contents** of the zip there.
   Check that these items sit together at the top of the drive.

```text
bootfs/
  ahoy/
    ahoy
    install.sh
    files/
  config.txt
  hat.txt
  vendor-data
```

If you see a folder called `ahoy-hat-card` around those files, move its contents up one level. Then eject the card.

## 2. Put the sound board on the Raspberry Pi

Leave the power disconnected. Slide the card into the slot underneath the Pi.
Line up the connector on the sound board with both rows of pins. Check both ends before pressing it down evenly.

## 3. Connect the keypad and the speaker

Plug the keypad into a USB port on the Pi. Plug the speaker or headphones into the round jack **on the sound board**.
Start with the volume low.

## 4. Turn it on

Connect power. The Pi installs Ahoy and restarts once. Give it a few minutes.
When the three green lights blink and the phone rings, press the button or a number key. You should hear a voice.

Open [ahoy.local](http://ahoy.local) on your home WiFi and follow the sound check.
Then [get your address and make the first call](parents.md#set-it-up-together).

## What next

- Put Dad on key **1**. [Add a backup number](routing.md) if he should get a call on his cell when he misses the app.
- Open **Settings → Manage home phone → Print a card** to make a speed dial card. **Include key labels** adds a flag and digit for each active key.
- [Try a Keybow or a printed Grid](../hardware/README.md). You can test the layout in a browser before buying parts.
- [Try a project together](projects.md). You can see what a microphone hears.

## When there’s a newer Ahoy

Use a captain’s phone paired with the family that runs the Pi. Your Pi needs an internet connection.
It can check for signed releases when you open the Helm. You decide when to install one.

1. Open **Settings → Manage home phone**. Under **New versions**, tap **Look now**.
   You’ll find the same controls in **Settings**. When a release is available, its name and notes appear here.
2. [Save a copy](install.md#backups) and keep the password. Have another phone ready for emergencies.
3. Tap **Update now**. You can close the page. The Pi waits until calls and recordings finish.
   Calls, including emergency calls, won’t work during the restart, which takes about a minute.
4. Reopen the Helm. Tap **Load it** if prompted. Wait for the [trial](how-it-works.md#updates) to finish before changing settings.
   If the new version fails, the box can go back to its earlier program and data. Changes during the trial can be lost.
5. Check the version under **Manage home phone**. Check who’s on each key and call each other.

This updates Ahoy. Use the [Pi installer](../deploy/hat/README.md#update-an-installed-phone) to update
the startup service, recovery program, or sound board files.

### If you don’t see the update button

**Look now** without **Update now** means there’s no release to install yet. If the last check failed,
check the Pi’s internet connection and try again. **Send a test build** is for developers.
You can leave it off for regular releases.

If **New versions** is missing, save any edits and reload the page. Tap **Switch on** if asked.
A tab you left open can show the new version number with the old controls.
If you still don’t see **New versions**, check that you’re a captain in the home that runs the Pi.
The v0.1.0 card needs a one-time manual upgrade to get the updater.

1. Compare the version in **Settings** with the [release notes](https://github.com/Fox-Hill-AI/ahoy/releases/latest).
   A custom build can be ahead of the newest public download.
2. [Save a copy](install.md#backups) and check that you have the downloaded file and its password.
   Save any volume changes in `hat.txt` separately.
3. Prepare a **spare** card with the new version. Turn off the old phone before you use the copy.
4. Start the Pi with the new card. Open [ahoy.local](http://ahoy.local) and choose **I have a copy from my old box**.
   Follow the instructions before making a new family.
5. Check the people, devices, and phone lines that came back. Call both ways. Print a new card if the order changed.

Keep the original card until you know the new one works. Run only one copy of your family at a time.
For an in-place update over SSH, [read the Pi notes](../deploy/hat/README.md#update-an-installed-phone).

### Build the card files from source

Use a POSIX shell with Go 1.27.5 or newer and `zip`. From the repository root, run this command.

```sh
sh deploy/hat/bundle.sh /tmp/ahoy-preview
```

You should get `/tmp/ahoy-preview/ahoy-hat-card.zip`. Use it in step 1.
The script builds an ARM64 program and the installer files. You still write Raspberry Pi OS with Imager.

## If something doesn’t work

| What happens | What to try |
|---|---|
| It never rings | Give the first boot ten minutes. Check power and the speaker jack. Look for `ahoy/install-log.txt` on the card. |
| One light blinks orange | Plug the Pi into your router with an Ethernet cable. Check the WiFi details. |
| One light blinks red | Check **ahoy.local**. With power disconnected, check that the board sits on both rows of pins. |
| The sound is too loud or quiet | Use the speaker control first. With the Pi shut down, adjust `volume` in `hat.txt` on the card. Values run from 1 to 10. |
| A key does nothing | Unplug the keypad and plug it back in. Typing a letter on a full keyboard releases it from Ahoy until you reconnect it. |
| The page won’t open | Use the same home network as the Pi. Try `http://ahoy.local` with the `http://`. A guest network can keep devices apart. |

The [Pi notes](../deploy/hat/README.md) explain every light and show how to check the service, keypad, and sound driver.
