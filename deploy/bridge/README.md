# Analog phone bridge

> [!NOTE]
> Work on the Grandstream adapter paused in December 2026. For a new home phone,
> [build the Pi with a ReSpeaker board](../../docs/build.md).

This prototype connects one analog telephone to a separate Ahoy server through a Grandstream HT801 V2 and a Pi.
Testing so far used a simulated adapter. The [experimental card](../card/README.md) combines the adapter and server on one Pi.

**Use a spare adapter on an isolated test network.** Provisioning changes settings and passwords.
Keep an adapter from an existing phone service off the test network.

## Try it without an adapter

On an isolated Linux development machine, [play.sh](../../internal/ata/play.sh) creates a private network with a simulated
adapter and handset. It requires root for network setup. Run `internal/ata/play.sh PROGRAM [ARGS]`.
Insert `shy` before the program to simulate an adapter that doesn’t announce itself.

## Build the files

Run `sh deploy/bridge/bundle.sh OUT` from the repository root.

| File | Purpose |
|---|---|
| `ahoy-phone-check.exe` | [Phone Check](linetest) tests the phone and adapter on Windows without a server. |
| `ahoy-card.zip` | Adds the bridge to Raspberry Pi OS. The ReSpeaker zip has a different name and purpose. |
| [vendor-data](vendor-data), [install.sh](install.sh), [files](files) | Install and run the bridge. |

## How an adapter gets its settings

1. **Direct Ethernet cable.** The Pi uses `10.77.0.1`, assigns the adapter an IP address, and supplies its settings on startup.
   A dedicated cable keeps this exchange away from other adapters.
2. **On a router.** An adapter may announce itself with SIP `SUBSCRIBE` to `224.0.1.75`.
   [hail.go](../../internal/ata/hail.go) replies with the settings URL. Only the first adapter gets automatic setup.
3. **With the label password.** If the device stays silent, the setup page can ask for the password on its label.
   `Settings.Find` locates the device. `Settings.Install` signs in, changes its password, applies settings, and restarts it.

Once configured, lifting the handset starts a call to the bridge. Ahoy supplies the dial tone and audio.
[settings.go](../../internal/ata/settings.go) explains the provisioned values.

## Phones

Start with one push-button analog phone or one cordless base. Check the
[HT801 V2 guide](https://documentation2.grandstream.com/knowledge-base/ht801-v2-quick-installation-guide/)
before connecting it. Leave wall wiring disconnected. Office IP phones and cordless handsets without a base won’t work here.

The file `phone.txt` controls adapter behavior. For example, `dial first = yes` lets the adapter supply dial tone
and collect digits. The Pi bundle includes it. For Phone Check, put it beside the program.

On Windows, Phone Check saves the adapter password in `%AppData%\Ahoy\adapters.json` with a log alongside it.
Keep both private. If the next test requires factory defaults, follow the
[manufacturer’s instructions](https://documentation.grandstream.com/knowledge-base/ht80x-v2-administration-guide/).
A reset erases the adapter’s settings.

## With Raspberry Pi OS

1. In Raspberry Pi Imager choose Raspberry Pi OS Lite (64-bit), a spare card, your region, a username,
   a password, and the test network. **Writing the card erases it.**
2. Reinsert the card. Extract `ahoy-card.zip` to `bootfs`. Look for `ahoy/` and `vendor-data` beside `config.txt`.
3. Start the Pi. Let the installer finish and restart before powering up the adapter.
   Check `ahoy/install-log.txt` on the card. The OS reads `vendor-data` only on the first boot.

On an existing **test** installation, copy the `ahoy/` folder over, run `sudo sh ahoy/install.sh`, and restart.

| File | What the bridge reads at startup |
|---|---|
| `ahoy.txt` | The server address. Without it, the Pi runs Phone Check. |
| `phone.txt` | Settings for the handset. |
| `wifi.txt` | A different WiFi network. The bridge clears the password from the file after reading it. |

`ahoy-bridge.service` runs [files/start](files/start) as `ahoy`. It can bind low ports and check the cable for another network.
If it finds a router there, it leaves that network alone. Both Phone Check and `ahoy bridge` share
`/var/lib/ahoy/adapters.json`. The optional KY-016 status light uses pins 9, 11, 13, and 15. See [internal/light](../../internal/light).

## What still needs a real HT801 V2

- Does the adapter ask for settings on a direct cable? On a router, does it require a password?
- Does it retain its new credentials over a restart?
- Do the older model’s values marked `*` in `settings.go` still apply?
- Do caller ID, cordless bases, and answering machines handle hang-up correctly?

[Share results without passwords, numbers, or phone records](../../CONTRIBUTING.md).
