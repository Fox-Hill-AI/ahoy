# Make a phone from any Linux computer

A Raspberry Pi, an old laptop, or a small office PC can be an Ahoy phone. You plug in a headset and a number pad, install one package,
and turn on one setting. The same computer can be your family's server.

Plan about an hour. You'll type a few commands, and this page shows all of them.

> [!WARNING]
> **Ahoy can't call 911 by itself.** Keep a phone in the house that can, and show your kid which one it is.

## What you need

| Part | |
|---|---|
| **A computer with Linux** | A Raspberry Pi 3 or newer, a Raspberry Pi Zero 2 W, or any 64-bit PC, with Raspberry Pi OS, Debian, or Ubuntu |
| **Something to talk into and listen to** | A USB speakerphone, the kind people use for meetings, rings so that the whole room hears it. A headset with a USB plug costs less and sounds best, but it also rings only in the headset. A PC can use the round sockets it already has. A Raspberry Pi has no microphone, so it needs USB |
| **A number pad with a USB cable** | The kind people add to a laptop, for $10 to $15. On some of the cheapest pads only the numbers work, and you want the star key, because it plays the messages. Any USB keyboard will do for a first try |

The keyboard that is built into a laptop doesn't count. You may still want to use it for something else.

## 1. Get the computer ready

Install the system without a desktop. A desktop has a sound program of its own, and it can get in the way.

- **Raspberry Pi:** in Raspberry Pi Imager, choose **Raspberry Pi OS (other)**, then **Raspberry Pi OS Lite**. For the host name, take
  anything but `ahoy`. The setup page uses that name. Imager also asks about **SSH**. Turn it on, and choose the password.
- **PC:** install Ubuntu Server, or Debian without a desktop. In the list of what to install, tick the **SSH server**. When Debian asks for a
  root password, leave it empty. Then your own password works for the commands on this page.

A laptop goes to sleep when you close it, and then nobody can call. [This stops it](#keep-a-laptop-awake). An old laptop also has an old
battery, so read [what to watch for](old-phones.md#what-you-need).

Then plug in the headset or the speakerphone, and the number pad.

## 2. Type the first command

You can type the commands on the computer you use every day. That's what SSH is for. Open **Terminal** on a Mac, or **PowerShell** on
Windows, and type this, with the user name you made up and the host name you chose:

```sh
ssh NAME@HOSTNAME.local
```

The first time, it asks whether you trust this computer. Type `yes`. Then type your password. You don't see it while you type. From now on,
what you type in this window happens on the other computer. `exit` brings you back.

If it can't find that name, use the number of the computer in its place, such as `ssh NAME@192.168.1.20`. With a screen and a keyboard on
that computer, `hostname -I` shows it. Your router has a list, too.

You can also use a screen and a USB keyboard. Once Ahoy runs as a phone, it takes the first letter you type, because it listens for
numbers. So press one letter and Backspace before you start.

## 3. Install Ahoy

The first line gets the newest package for this computer, and the second one installs it:

```sh
wget -O ahoyphone.deb https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/ahoyphone_$(dpkg --print-architecture).deb
sudo apt install ./ahoyphone.deb
```

## 4. Try the sound

This shows what Ahoy found:

```sh
sudo ahoy sound
```

```
Sound cards
  Headphones       bcm2835 Headphones                       plays
  Headset          USB Audio Headset                        plays and listens   <- the phone uses this one

Keypads
  USB Numpad
```

Now talk to it. It beeps, listens for four seconds, and plays back what you said:

```sh
sudo ahoy sound --try
```

Did the wrong sound card answer? Add the name of the right one, such as `--sound Headset`. In the next step, change the line `#AHOY_SOUND=`
to `AHOY_SOUND=Headset`.

## 5. Turn it into a phone

Open the settings:

```sh
sudo nano /etc/ahoy/box.conf
```

Find the line `#AHOY_PHONE=true` and take away the `#` at the start. A line counts only without it. Save the file with Ctrl+O and Enter,
and leave with Ctrl+X. Then start Ahoy:

```sh
sudo systemctl enable ahoy-box
sudo systemctl restart ahoy-box
```

It rings. Press any number on the number pad, and a voice says what to do next. From now on it starts by itself when the computer does.

## 6. Give it to your kid

Open [http://ahoy.local](http://ahoy.local) on your cell phone, on the same Wi-Fi. When that page says "the box," it means this computer.

- **This is your first Ahoy.** The page leads you to an address, and then to your controls. If you'd like to read along, go to
  **Get your address** in [Ahoy for parents](parents.md#set-it-up-together).
- **You already have an Ahoy, or your kid joins a friend's.** Go on to the page about the address. Under **We already have Ahoy**, type
  the address of that Ahoy, and press **Use it**. Then press any number on the new phone and listen. It reads out six numbers. Type them in
  the Helm, on your kid's page, under **Set up a phone**.

## The keys

| Key | |
|---|---|
| **1 to 9** | Call the crew, in the order you set in the Helm. While it rings, any of them answers |
| **0** | Help. It rings every grown-up in the home |
| **The star** | Plays the messages |
| **A phone number** | Calls somebody in the crew by their number, once your family has a [phone number](lines.md) of its own |
| **Enter** | Gives a dial tone |
| **Backspace** or **minus** | Hangs up |

It also hangs up by itself when the other side does.

## Change how it works

All of these are lines in `/etc/ahoy/box.conf`. A line counts only without the `#` at its start. After a change, run
`sudo systemctl restart ahoy-box`.

| Setting | |
|---|---|
| `AHOY_VOLUME=8` | How loud, from 1 to 10. The usual 6 is right for a headset. A bare speaker needs more |
| `AHOY_SOUND=Headset` | Which sound card to use, by its name in `sudo ahoy sound` |
| `AHOY_MIC=Webcam` | Another one for the microphone, if your speaker has none |
| `AHOY_EMERGENCY=999,112` | The emergency numbers where you live, if that isn't the US or Canada. The usual one comes first. If this phone joined another Ahoy, [set it there](install.md#outside-the-us-and-canada) |
| `AHOY_BUTTON=17` | A real button on a Raspberry Pi. See [Things to try](projects.md#add-a-big-button) |
| `AHOY_UPDATES=off` | Never ask GitHub for a newer Ahoy |

## When there's a newer Ahoy

The Helm tells you, on its first page. Press **Update now**. It works like on [the phone from the kit](build.md#when-theres-a-newer-ahoy). It's
for a computer that runs `ahoy-box` for your own family. On a computer that is only a phone, or that belongs to another Ahoy, install the
newer package instead, with the two commands from [step 3](#3-install-ahoy). Ahoy 0.1.0 has no such button yet, so there you do the same
once. If the second command asks about a file in `/etc/ahoy`, press Enter: that keeps your settings.

## Keep a laptop awake

A laptop goes to sleep when you close its lid, even on its charger. These two commands tell it not to:

```sh
sudo mkdir -p /etc/systemd/logind.conf.d
printf '[Login]\nHandleLidSwitch=ignore\n' | sudo tee /etc/systemd/logind.conf.d/ahoy.conf
```

Then restart it with `sudo reboot`. To undo it, delete that file and restart the laptop again.

## If this computer is a server already

This is for you if you set up Ahoy with [an address of your own](install.md#the-other-way-a-server-with-your-own-address), so the service
`ahoy` runs here. Leave `ahoy-box` off, because only one of the two can run. There's a third service that is only the phone:

1. Open its settings with `sudo nano /etc/ahoy/phone.conf`. Behind `AHOY_SERVER=`, write the address of your Ahoy, and take away the `#`.
2. Start it with `sudo systemctl enable --now ahoy-phone`.
3. Press any number on the number pad. It reads out six numbers. Type them in the Helm, on your kid's page, under **Set up a phone**.

It works the same way on a computer that is only a phone. You don't need the setup page then.

## If something doesn't work

| What happens | What to try |
|---|---|
| `ssh` can't connect | Is the computer on, and on the same network? Did you turn on SSH in step 1? |
| `ahoy sound` finds no sound card | Is the headset plugged in, and does it have a USB plug? One with a round plug doesn't work on a Raspberry Pi |
| It says that another program is using the sound card | Close what plays music or makes calls. On a system with a desktop, log out. If the phone is ringing, wait until it's quiet |
| It says that the sound card can't take 48000 numbers a second | Nearly all of them can, but some older microphones can't. Try another one |
| You hear the beep, but not yourself | Some headsets have a switch for the microphone on the cable |
| The keys do nothing | Pull the plug of the number pad out and put it back in. With a whole keyboard that also helps after somebody typed a letter: then Ahoy thinks you're working on the computer |
| It doesn't ring | A headset rings only in the headset, so hold it to your ear. To hear it in the room, get a USB speakerphone, or a speaker and a microphone of its own for `AHOY_MIC`. If it's quiet there, too, `sudo journalctl -u ahoy-box -n 30` shows what Ahoy says |
| It stops working when you close the laptop | It went to sleep. [This keeps it awake](#keep-a-laptop-awake) |
| The setup page says that this computer has another Ahoy | It's a server already. [This is the way](#if-this-computer-is-a-server-already) to make it a phone, too |
| `ahoy.local` opens another Ahoy | Two of them at home can't share the name. Type `hostname -I` on this computer, and open the first number in your browser |
