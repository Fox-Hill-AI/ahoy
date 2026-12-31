# Install Ahoy

For a Raspberry Pi with a ReSpeaker board, [write the phone card](build.md). That one install gives you
the home hub, telephone, and web app. Use this page to choose a different setup, operate an existing Pi,
or [save and restore a copy](#backups).

| What you’re setting up | What runs |
|---|---|
| [Pi phone and hub](../deploy/hat/README.md) | `ahoy box --hat` under `ahoy-box.service` |
| [Linux phone and hub with a USB headset](any-computer.md) | `ahoy box --phone` under `ahoy-box.service` |
| [Home hub with browser phones](#the-short-way-an-ahoy-box) | `ahoy box` |
| [Server with your own address](#the-other-way-a-server-with-your-own-address) | `ahoy serve` under `ahoy.service`, on its own, or in Docker |
| [Another phone on a server you already have](any-computer.md#if-this-computer-is-a-server-already) | `ahoy bridge --phone` under `ahoy-phone.service` |

Run only one server for a home. The box and standalone server can use the same data directory.
Keep the host awake and connected. [Browsers require a secure context for microphones](https://developer.mozilla.org/en-US/docs/Web/API/MediaDevices/getUserMedia).
Use HTTPS on other devices. Localhost works for development.

> [!WARNING]
> Ahoy depends on power and a network. Keep a separate phone for emergencies.
> [Connecting a line](lines.md#911) requires its own emergency setup.

## The short way (an Ahoy box)

The [Pi card](build.md) already installs the service. On a **different** computer running Raspberry Pi OS, Debian,
or Ubuntu, install the release package for your architecture.

```sh
wget -O ahoyphone.deb https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/ahoyphone_$(dpkg --print-architecture).deb
sudo apt install ./ahoyphone.deb
sudo systemctl enable --now ahoy-box
```

On another OS, [unpack the program](#any-other-computer) and run `ahoy box`.
Keep it running. If port 80 is taken, choose a different port with `--listen :8000` and include it in the local address.

### Two addresses for the same Pi

| Address | When to use it |
|---|---|
| [http://ahoy.local](http://ahoy.local) on the home network | First setup, connection status, sound board, keypad, and account recovery. This page is available to other people on your network. |
| Your family’s `https://…ts.net` address | Calls and the Helm. Save it on your phone. A paired captain in the hosting home can open **Settings → Manage home phone**. |

Open the local page on a trusted network. [Make the first call](parents.md#set-it-up-together).
The box uses [Tailscale Funnel](https://tailscale.com/docs/features/tailscale-funnel) for a public HTTPS address.
Friends don’t need Tailscale accounts. You don’t forward ports on your router.
The regular web app still asks a new phone to pair. Protect the first setup link and all invitations.

On the Pi, the following commands show whether the service started and what it reported.

```sh
systemctl status ahoy-box --no-pager
sudo journalctl -u ahoy-box -b -n 50 --no-pager
```

Keep the output private. Check [the board and audio devices](../deploy/hat/README.md#when-something-is-wrong)
if the Pi can’t ring. After editing `/etc/ahoy/box.conf`, restart with `sudo systemctl restart ahoy-box` when calls have ended.

## The other way (a server with your own address)

Use this path if you manage the network or already run a web server.
Choose the address first. Install the program and open the setup link.

## 1. Choose how phones reach it

### The two ports

For a server with its own public address, Ahoy uses **TCP 443** for the app, the Helm, ringing, and certificates.
It uses **UDP 3478** to help phones find each other and relay encrypted sound when a direct path fails.
Test a call across two networks. If it rings but has no sound, check the relay.

### A. At home, with your own name

1. Point a name such as `ahoy.example.com` at your public address. If it changes, set up dynamic DNS.
2. Give the host a stable address on your network. Forward TCP 443 and UDP 3478 to it.
3. Set `AHOY_DOMAIN=ahoy.example.com`. Ahoy requests a certificate from Let’s Encrypt.

If your provider shares an address across homes, you may need box mode or a rented server.
If the name works only outside your house, check your router’s NAT loopback or local DNS settings.

### B. A small rented server

Point the name at the server. Allow TCP 443 and UDP 3478 in its firewall. Set `AHOY_DOMAIN`.
The server needs its own network path to reach any phone system inside your home.

### C. Tailscale, family only

Use [Tailscale Serve](https://tailscale.com/docs/reference/tailscale-cli/serve) for an address limited to your private network.
Each phone needs access to that network. Enable HTTPS certificates in Tailscale first.

```sh
sudo tailscale serve --bg 8080
```

Use the HTTPS address it prints in the settings for Ahoy.

```sh
AHOY_BEHIND_PROXY=true
AHOY_URL=https://ahoy.your-tailnet.ts.net
```

### D. A tunnel

A [web tunnel](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/routing-to-tunnel/protocols/)
can send the app to `http://localhost:8080`. Give the UDP relay a separate DNS name that leads to your router.
Forward UDP 3478 to Ahoy.

```sh
AHOY_BEHIND_PROXY=true
AHOY_URL=https://ahoy.example.com
AHOY_RELAY_HOST=home.example.com
```

If you can’t forward UDP, configure another TURN relay with `AHOY_TURN`, `AHOY_TURN_USER`, and `AHOY_TURN_PASSWORD`.
Choose a tunnel provider you trust to handle the app’s traffic. It opens the https on the way, so it could read names, who calls whom,
and voice messages. It could also hear [a phone that somebody made](make-a-phone.md#who-can-hear-a-call).
Calls between two apps have their own encryption. But the app itself comes through the tunnel, too.

### E. A web server you already have

Set `AHOY_BEHIND_PROXY=true` and `AHOY_URL` only behind a proxy you control. Ahoy trusts the forwarded address.
Keep the listener at `127.0.0.1:8080`. Pass WebSockets through and provide a path to the UDP relay.

For [Caddy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy), use the following site block.

```text
ahoy.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

For [nginx](https://nginx.org/en/docs/http/websocket.html), supply your certificate, allow voice message uploads,
and keep the connection open for calls.

```nginx
server {
    listen 443 ssl;
    server_name ahoy.example.com;
    # ssl_certificate and ssl_certificate_key as for your other sites
    client_max_body_size 3m;
    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto https;
        proxy_read_timeout 1h;
    }
}
```

## 2. Install the program

Choose the [release](https://github.com/Fox-Hill-AI/ahoy/releases) for your system. Compare the file’s SHA-256
checksum with `SHA256SUMS` for that release. Choose v0.4.0 or later for backup numbers and updates from the Helm.

To build the downloads from a checkout on Linux, install Go 1.27.5 or newer, `dpkg-deb`, and `zip`.
Run `sh deploy/release.sh 0.0.1 /tmp/ahoy-build`. Use a fresh output directory.

### Raspberry Pi, Debian, Ubuntu

For a standalone server with your own address, use the `ahoy` service. Leave `ahoy-box` off.

```sh
wget -O ahoyphone.deb https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/ahoyphone_$(dpkg --print-architecture).deb
sudo apt install ./ahoyphone.deb
sudo nano /etc/ahoy/ahoy.conf
sudo systemctl enable --now ahoy
sudo journalctl -u ahoy -n 20
```

In the editor, set the options from step 1. After later edits, run `sudo systemctl restart ahoy`.
The service runs as `ahoy` with data in `/var/lib/ahoy`.

### Docker

On Linux, put your domain in [compose.yaml](../compose.yaml) under `AHOY_DOMAIN`.
The configuration uses [host networking](https://docs.docker.com/engine/network/drivers/host/) for phone lines
and a volume named `ahoy` for data.

```sh
docker compose up -d --build
docker compose logs ahoy
```

### Any other computer

Unpack the release for your OS and processor. From that directory, run
`./ahoy serve --domain ahoy.example.com` or `.\ahoy.exe serve --domain ahoy.example.com` on Windows.
Use `ahoy serve -h` to see all settings. A flag such as `--domain` also works as `AHOY_DOMAIN`.

## 3. Set up your home

Open the private setup link from the log. It works once. Your home owns the server.
Only its captains can connect lines and remove other families.

1. Choose **Add a kid**. Pick hours together.
2. Choose **Set up a phone**. [Pair the browser](old-phones.md#2-connect-it) and allow the microphone.
3. Make an app call before connecting a line. Choose **Add somebody** for a friend or guest.
4. Add another phone for yourself or choose **Settings → Add a grown-up** for another captain.

### Outside the US and Canada

Set your local emergency numbers on the server, with the usual one first. Verify them with your local authorities.
The settings here illustrate a region that uses 999 and 112.

| Setup | What to change |
|---|---|
| Pi phone or box | Set `AHOY_EMERGENCY=999,112` in `/etc/ahoy/box.conf`. Create the file if needed. Restart `ahoy-box`. |
| Standalone service | Set the same variable in `/etc/ahoy/ahoy.conf`. Restart `ahoy`. |
| Docker | Add `AHOY_EMERGENCY: "999,112"` under `environment`. Run `docker compose up -d`. |
| Command line | Run `ahoy box --emergency 999,112` or use the same flag with `ahoy serve`. |

A phone paired to another family’s server takes its settings from that server.
Recognizing these digits doesn’t activate service. [Confirm the line and address](lines.md#911).

## 4. Keep it running

### Backups

**For the Pi or another box**, choose **Settings → Save a copy** in the Helm.
Pick a password with at least 10 characters. Tap **Make the copy → Save it on this phone**.
Check your downloads for `ahoy-copy-YYYY-MM-DD.ahoy`. Store it away from the Pi and keep the password separately.
The encrypted file includes the family data, messages, line credentials, and Tailscale identity.
Save card settings such as `hat.txt` separately.

To restore, turn off the old box. On a fresh box, choose **I have a copy from my old box** on [ahoy.local](http://ahoy.local)
before setting up a home. Select the file and enter its password. Review every person, phone, backup number, and line.
Anything removed after the backup can come back. Check the time zone and make a call in both directions.

**For a standalone server**, make a database copy while the server runs.

```sh
sudo ahoy backup /root/ahoy-backup.db
```

This file is unencrypted and includes line passwords. Protect it and your service configuration separately.
To restore, stop the service. Set aside the existing database and its `-wal` and `-shm` files together.
Put the copy at `/var/lib/ahoy/ahoy.db`, owned by `ahoy` and accessible only to that user. Then start the service.

In Docker, copy the backup outside the volume.

```sh
docker compose exec ahoy /ahoy backup /data/backup.db
docker compose cp ahoy:/data/backup.db .
```

### Updates

Save a copy before each update. A new version can migrate the database on startup.
An older program may refuse to open the migrated file. Keep the matching old version and a pre-update backup together.

**Boxes.** From a captain’s phone in the hosting home, open **Settings → New versions → Look now**.
On a Pi you can also check under **Manage home phone**. [Read the Pi update steps](build.md#when-theres-a-newer-ahoy).
The box uses the newer of the installed package and the version installed through the Helm.

**Coming from v0.1.0?** That release needs one manual upgrade before you can update from the Helm.
For the Pi card, [follow the card instructions](build.md#if-you-dont-see-the-update-button).
If you installed a Debian package, repeat the `wget` and `sudo apt install` commands
[for a box](#the-short-way-an-ahoy-box). If asked about `/etc/ahoy/box.conf`, press Enter to keep your settings.

**Servers and separate phones.** Install the new package and restart the service. With Docker, rebuild the image.

### If every captain loses access

On a box, open **ahoy.local → I’ve lost all my phones** and complete the Tailscale check.
On a standalone server, run `sudo ahoy link`. In Docker, run `docker compose exec ahoy /ahoy link`.
Keep the recovery link private. Remove lost devices and set the four digits for the Helm again.

### Troubleshooting

| What happened | First check |
|---|---|
| No microphone | Use the secure address and check browser permissions. |
| The app rings away from home but has no audio | Check the relay. With your own domain, check UDP 3478. |
| The server can’t get a certificate | Check the public DNS address and TCP 443. |
| Another program uses UDP 3478 | Set `AHOY_RELAY_PORT=3479` and update the port forwarding. |
| An ordinary call fails | Check [your phone line](lines.md#good-to-know) and the [crew entry](routing.md). |
| You need more detail | Set `AHOY_DEBUG=true` for a short test. Keep the log private and turn debug off afterward. |
