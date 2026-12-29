# Experimental image for an analog telephone

> [!NOTE]
> This image belongs to the [adapter prototype](../../docs/home-phone.md). Work paused in December 2026.
> For the Pi phone with a ReSpeaker board, [use the current installer](../hat/README.md).

This is a complete disk image. It runs the server and connects a telephone through an adapter.
It has **no sound drivers** for a microphone board. It doesn’t run Raspberry Pi OS.

The setup has run in an emulator with a simulated adapter, router, phone, and WiFi radio.
The tests covered a wrong password, a successful connection, and a change of router.
A physical Pi and an HT801 V2 still need testing together.

## Build a test card

Use Linux with Go, `mke2fs`, `e2fsck`, and `zip`. The first build also runs
[supplicant/build.sh](supplicant/build.sh). Check its Ubuntu and cross-compiler requirements first.
Set `AHOY_SUPPLICANT` to reuse an existing build.

From the repository root, use a three-part version number and an output directory.

```sh
deploy/card/build.sh 0.3.0 OUT
```

This example writes `OUT/ahoy-box-0.3.0.img.zip`. In Raspberry Pi Imager, choose **Use custom** and select
the zip. Skip OS customization. Use a spare microSD card of at least 4 GB.

> [!WARNING]
> Writing erases the entire card. [Save a copy](../../docs/install.md#backups) before replacing one.
> Restore it on the first setup page before creating a new home. Only run one copy of a home at a time.

## What is on it

[gokrazy](https://gokrazy.org) packages the Linux kernel, Pi boot files, and Go programs.
Its web interface is off. There’s no shell, package manager, or login.

| Program | Job |
|---|---|
| [keeper](keeper) | Start Ahoy, check it, and handle a failed update |
| `ahoy box --data /perm/ahoy` | Run the server, local setup page, and adapter phone |
| [mooring](mooring) | Manage WiFi and Ethernet |
| `ntp`, `randomd` | Set the clock and supply randomness |

The fourth partition, `/perm`, gives the home about 2.4 GB. [build.sh](build.sh) formats it.
[ahoy/builddir/go.mod](ahoy/builddir/go.mod) pins the versions. After changing the main `go.mod`,
run `go mod tidy` in `ahoy/builddir`.

## The mooring

The network manager runs as root. Ahoy can ask it for status, open setup WiFi, or join a network over a private socket.

**Ethernet.** If a router offers an address, the Pi uses it. Otherwise the Pi uses `10.77.0.1`
and offers an address to recognized adapters only. Allow four minutes after moving the cable from a router to an adapter.

**WiFi.** One radio serves either the home network or setup. The temporary network is called **Ahoy**.

- A new box opens it on first boot. After setup, someone at the handset has to press **#** while the box can’t connect.
  The network closes after 15 minutes, or 30 minutes with a client connected.
- This IPv4 network is open. DNS directs the phone to `4.3.2.1`. Only setup is available there.
  The page encrypts the WiFi password to a key provided by the box. Use an isolated test network.
- Once the box gets an address, it remembers the network for the next start.
  Switch the cell back to that network and open [ahoy.local](http://ahoy.local).
- For a dial without **#**, use a push-button phone for setup or connect both devices to a router.

The [supplicant build](supplicant/build.sh) handles access point mode and mixed WPA2/WPA3 networks.
WPA3-only networks don’t work with this configuration.

## The keeper

The supervisor runs Ahoy as an unprivileged user with permission to bind port 80.
It restarts Ahoy on any exit and cleans up child processes.

- After three quick failures it shows the last error on a local page and continues retrying at least once a minute.
- If `/perm` is missing or read-only, the page says so.
- It restores the last known time on startup. A badly wrong clock can apply the wrong hours or expire new messages.
- It keeps two copies of the program and its records. It retries reads and repairs a damaged copy from the other one.

## Updates

This section describes the prototype’s [update code](../../internal/update). The standard ReSpeaker installer
[has its own procedure](../hat/README.md#update-an-installed-phone).

The image needs both `AHOY_UPDATES` and `AHOY_UPDATE_KEY` at build time to take updates.
The first points to the version list. The second holds its public verification key in base64.
This example shows the format. Put the signature from `update.Sign` beside the list with a `.sig` extension.

```json
{"version": "0.3.0", "notes": "Voice messages are louder.",
 "files": {"linux-arm64": {"url": "0.3.0/ahoy-linux-arm64", "size": 34472096, "sha256": "…"}}}
```

1. `update.Shop` can fetch a signed update into `/perm/ahoy/update`. Ahoy waits for calls to finish before it exits.
2. The keeper checks the files again. It copies the program to `/perm/keeper` and saves the database and phone keys.
3. The keeper checks `/healthz`. It accepts responses below 500 for three consecutive minutes before keeping the program.
4. After three failed starts of up to 10 minutes each, it restores the old program and saved data.
   It won’t offer that version again.

**A rollback loses changes made during the trial**, including new messages and changes to the crew.
You can’t restore a backup during a trial. Other files such as `adapters.json` stay at the newer version.
Keep older readers compatible. The emulator has tested both a successful update and recovery after a damaged database.

## Not solved yet

- **Distribution.** The [standard Pi installer](../../docs/how-it-works.md#updates) supports signed updates from the Helm.
  This experimental image still needs a configured release list and key, plus a test on a physical card.
  Updating the kernel, boot files, or keeper still takes a new card.
- **Licenses and source.** Before distribution, review the kernel, gokrazy patches, firmware, WiFi files,
  and dependencies in the supplicant build. Preserve the exact source, configuration, patches, and license texts.
  The WiFi notices are in `/usr/share/licenses`. Keep the supplicant source cache.
- **Physical devices.** Check boot time, temperature, radio behavior, and call quality on each Pi model.
  Try setup on iPhone and Android. Record whether each phone returns to the right network.
