**Dad’s cell didn’t ring?** Open **Calls** in the Helm. Find the call by time. You can see whether
Ahoy tried the [backup number](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/routing.md#if-the-number-stays-quiet),
how long it tried the app first, and what the calling service reported.

On the Pi, two short tones mean Ahoy is trying the number. They repeat while it waits.
The ring comes back when the service reports ringing. The old version could keep playing the app’s ring during the switch.

**Connected** in Settings means Ahoy reached your service. A provider can still refuse an outgoing call.
If that happens, look for a [short explanation or a code](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/lines.md#good-to-know).
Only captains see these details. They appear on new calls if you keep call history.
Your keys, calling rules, and permissions stay the same.

After this patch, **Settings** and **Manage home phone** will tell you when to reload an old tab.
If you don’t see **New versions** on an earlier version, save any edits, reload the page, and tap **Switch on** if asked.

### If you already have a Pi

[Save a copy before upgrading](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/install.md#backups).
Keep the old version and its backup together. This patch uses the same database format as v0.4.0.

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
