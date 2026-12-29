Your kid presses **1** to call Dad. Ahoy rings his app first. If he misses it, the Pi can try his cell number.
Dad keeps one flag and one key.

On a paired captain’s phone, open **Settings → Manage home phone** to change the keys, print a card,
or check for updates. [Add a backup number](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/routing.md)
to a grown-up’s flag. If Dad appears twice, combine the entries. He keeps the earlier spot.
You’ll need an outgoing line. Your provider can charge for these calls. Calls from the number need separate permission.

The Helm also waits until you lift your finger before it refreshes the page, so it won’t miss your tap.

### If you already have a Pi

[Save a copy before upgrading](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/install.md#backups).
This version changes the database. Keep the old version and its backup together.

- **If you see New versions in Settings**, tap **Look now**, then **Update now**. The Pi waits for calls to finish.
  Keep another phone handy during the restart. Wait for the trial to finish before changing settings.
- **If you have v0.1.0**, [upgrade the Pi card](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/build.md#if-you-dont-see-the-update-button)
  or [install the new Debian package](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/install.md#updates).
  If the installer asks about `box.conf`, press Enter to keep your settings. After this one manual upgrade,
  you can install signed releases from the Helm on your box.

### Downloads

| What you have | What to download |
|---|---|
| Pi and ReSpeaker 2-Mics Pi HAT V2.0 | **ahoy-hat-card.zip** and the [build guide](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/build.md) |
| Debian, Ubuntu, or Raspberry Pi OS | [Choose the right package](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/install.md) for a server or [USB phone](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/any-computer.md) |
| Mac | **ahoy_macos_arm64.tar.gz** for Apple silicon or **ahoy_macos_amd64.tar.gz** for Intel |
| Windows PC with an x64 processor | **ahoy_windows_amd64.zip** |
| A keypad or a 3D printer | [Compare the hardware kits](https://github.com/Fox-Hill-AI/ahoy/tree/main/hardware). Try **ahoy-keybow.zip** for a USB keypad or **ahoy-grid-r4.zip** for a printed phone. Desk R3 and Captain R2 are earlier prototypes. |

Compare your download’s SHA-256 checksum with its entry in **SHA256SUMS**.

The Pi reads **update.json** and **update.json.sig** itself. [How it checks the download and rolls back](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/how-it-works.md#updates).

> [!WARNING]
> Keep another phone for emergencies. Help rings the captains in Ahoy. It never calls backup numbers or emergency services.
> [Check emergency calling separately](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/lines.md#911).

[Make your first call](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/parents.md) · [See what’s been tested](https://github.com/Fox-Hill-AI/ahoy#what-has-been-tested) · [Report a problem](https://github.com/Fox-Hill-AI/ahoy/blob/main/CONTRIBUTING.md)
