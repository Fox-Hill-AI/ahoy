# Make a phone from a Linux computer

Plug a USB speakerphone and number pad into a Pi or an old laptop. Press **1** and you can call Dad.
That computer can run the whole home, or it can be another phone on your existing Ahoy.

**Have a ReSpeaker 2-Mics Pi HAT V2.0?** [Use the Pi card](build.md). It sets up the sound board and its button.
For a phone with a screen, [use the web app](old-phones.md).

> [!WARNING]
> Keep a separate phone for emergencies. A keypad alone doesn’t give Ahoy [emergency service](lines.md#911).

## What you need

| Part | What to look for |
|---|---|
| Linux computer | Raspberry Pi 3 or newer, Zero 2 W, or a 64-bit PC with Raspberry Pi OS, Debian, or Ubuntu |
| Microphone and speaker | A USB speakerphone rings out loud. A USB headset rings in your ears. For a Pi, use USB for the microphone. |
| USB number pad | Look for a star key for messages and a minus or Backspace key to hang up. An external USB keyboard works for a first try. |

Allow about an hour. Use a separate computer if yours already runs other services on port 80.
If this computer [already runs Ahoy](#if-this-computer-is-a-server-already), skip to the phone service.

## 1. Get the computer ready

Choose a system without a desktop. A desktop sound service can take control of the microphone.

- On a **Pi**, [use Raspberry Pi Imager](https://www.raspberrypi.com/documentation/computers/getting-started.html)
  to install Raspberry Pi OS Lite on a spare card. Writing the card erases it. Choose a hostname like `kitchen`.
  Leave `ahoy` free for the setup page.
- On a **PC**, use Ubuntu Server or Debian with an account that can run `sudo`.
  [Keep a laptop awake](#keep-a-laptop-awake) during calls.

Plug in the audio device and number pad. Use a monitor and keyboard, or
[enable SSH](https://www.raspberrypi.com/documentation/computers/remote-access.html) to work from another computer.
Keep the laptop ventilated and check [the battery](old-phones.md#what-you-need).

## 2. Type the first command

If you’re at the computer, sign in and go to step 3.
For SSH, open Terminal or PowerShell on your usual computer. Substitute the username and hostname you chose.

```sh
ssh NAME@HOSTNAME.local
```

On your first connection, [check the host key fingerprint](https://man.openbsd.org/ssh.1#VERIFYING_HOST_KEYS)
before accepting it. You can compare it with the one on the computer itself. For an Ed25519 host key, run
`ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` there. Type `exit` to leave SSH when you’re done.

If the name doesn’t work, look for the computer in your router’s list, or run `hostname -I` on the computer.
Use the address in place of the name, for example `ssh NAME@192.168.1.20`.

## 3. Install Ahoy

Download the [latest release](https://github.com/Fox-Hill-AI/ahoy/releases/latest) for your computer.
A release may have fewer features than this branch. [Build from source](../CONTRIBUTING.md#run-a-development-server)
to try changes that haven’t shipped yet.

```sh
wget -O ahoyphone.deb https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/ahoyphone_$(dpkg --print-architecture).deb
sudo apt install ./ahoyphone.deb
```

## 4. Try the sound

```sh
sudo ahoy sound
```

Look for a card that **plays and listens** and a USB keypad. A laptop’s built-in keyboard doesn’t count.

```text
Sound cards
  Headphones       bcm2835 Headphones                       plays
  Headset          USB Audio Headset                        plays and listens   <- the phone uses this one

Keypads
  USB Numpad
```

Turn the volume down before you listen. After the beep, speak for four seconds. You should hear your voice.

```sh
sudo ahoy sound --try
```

If you hear the wrong speaker, try `sudo ahoy sound --try --sound Headset`.
Use the card name from your list. Save it in the next step.

## 5. Turn it into a phone

Open the settings.

```sh
sudo nano /etc/ahoy/box.conf
```

Remove the `#` before `AHOY_PHONE=true`. If you picked a sound card, set `AHOY_SOUND=Headset` with its name.
Save with Ctrl+O, press Enter, and exit with Ctrl+X. Start the service and set it to run at boot.

```sh
sudo systemctl enable ahoy-box
sudo systemctl restart ahoy-box
```

When the phone rings, press a number key. Listen to the instructions.

## 6. Give it to your kid

On the same WiFi, open [http://ahoy.local](http://ahoy.local). The setup page calls this computer the box.

- **For your first phone**, [get the secure address and open the Helm](parents.md#2-get-your-address).
  Add your kid and connect the home phone.
- **For another phone**, enter your server’s address under **We already have Ahoy**. Choose **Use it**.
  Press a number key and listen for six digits. In the Helm, open the kid’s page and choose **Set up a phone**.

Call each other. If you’re hosting the home, open **Settings → Manage home phone** to check the keys.
[Put Dad’s cell number on the same key](routing.md) if you have an outgoing phone line.

## The keys

| Key | What it does |
|---|---|
| **1** through **9** | Call one of the first nine people in the crew. A number key also answers a ringing phone. |
| **0** | Help rings the captains on Ahoy. It never tries backup numbers. |
| **✱** | Play messages. |
| **Enter** | Get a dial tone. |
| **Backspace** or **−** | Hang up. The phone also hangs up when the other person does. |

With a [phone line](lines.md), you can dial ordinary numbers in the crew.
A backup number stays behind the person’s flag. Use their key to reach them.

## Change how it works

Edit `/etc/ahoy/box.conf`. Remove the leading `#` on each line you want.
When nobody’s on a call, run `sudo systemctl restart ahoy-box`.

| Setting | Purpose |
|---|---|
| `AHOY_VOLUME=6` | Set the volume from 1 to 10. Start low. |
| `AHOY_SOUND=Headset` | Choose the sound card by its name in `sudo ahoy sound`. |
| `AHOY_MIC=Webcam` | Use a different device as the microphone. |
| `AHOY_EMERGENCY=999,112` | Example only. [Configure local emergency numbers on the server](install.md#outside-the-us-and-canada). |
| `AHOY_BUTTON=17` | [Add a button](projects.md#add-a-big-button) to a Pi with a free GPIO 17. |

## When there’s a newer Ahoy

If you host the home with `ahoy-box`, [check for an update in the Helm](build.md#when-theres-a-newer-ahoy).
Set `AHOY_UPDATES=off` in `/etc/ahoy/box.conf` to disable automatic checks.

If you installed v0.1.0, [save a copy](install.md#backups) and [repeat step 3](#3-install-ahoy) once to get the updater.
If the installer asks about `/etc/ahoy/box.conf`, press Enter to keep your settings.
For a phone that connects to another hub, repeat step 3 for each update.

## Keep a laptop awake

Closing the lid can put the whole home phone system to sleep. On a dedicated laptop using systemd-logind,
leave the lid open or create this file if it doesn’t already exist.

```sh
sudo mkdir -p /etc/systemd/logind.conf.d
printf '[Login]\nHandleLidSwitch=ignore\n' | sudo tee /etc/systemd/logind.conf.d/ahoy.conf
```

Restart the laptop when nobody needs the phone. Close the lid and call from another room.
To undo the change, remove the file you created and restart.

## If this computer is a server already

If `ahoy.service` [runs your server](install.md#the-other-way-a-server-with-your-own-address), leave
`ahoy-box` off. Use `ahoy-phone` to add the handset. This also works on another Linux computer.

1. Open `sudo nano /etc/ahoy/phone.conf`. Set `AHOY_SERVER` to the secure address of your Ahoy. Remove the leading `#`.
2. Run `sudo systemctl enable --now ahoy-phone`.
3. Press a number key. In the Helm, open your kid’s page and enter the six digits under **Set up a phone**.

## If something doesn’t work

| What happens | What to try |
|---|---|
| No microphone | Check the mute switch and USB plug. For separate devices, set `AHOY_MIC`. |
| The sound card is busy | Finish the call, close audio apps, and log out of the desktop. |
| The card can’t handle 48 kHz | Try another USB audio device. |
| The keys stop working | Unplug the USB keypad and reconnect it. Typing letters on an external keyboard releases it for normal use. |
| No ring | Listen through the headset. Check `systemctl status ahoy-box` and `sudo journalctl -u ahoy-box -b -n 30`. Keep logs private. |
| It stops when the lid closes | [Keep the laptop awake](#keep-a-laptop-awake). |
| Another Ahoy is running | [Use the phone service](#if-this-computer-is-a-server-already). |
| `ahoy.local` opens the other Pi | Run `hostname -I` on this one and open its local IP address. |
