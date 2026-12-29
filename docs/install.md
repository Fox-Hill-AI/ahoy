# Install Ahoy

**Setting up a phone for your kid, and computers aren't your thing? Read [Ahoy for parents](parents.md) instead.** This page is for
people who are at home on a command line.

Ahoy is one program. It needs a computer that is always on, such as a Raspberry Pi, a home server or a small rented one,
and a secure address (https). Without https, browsers don't let a page use the microphone.

## The short way: an Ahoy box

This is for a computer at home that is always on. [Choose your hardware](hardware.md#pick-a-server) helps you find one.

**On a Raspberry Pi, Debian, or Ubuntu**, the first line gets the newest package for that computer:

```sh
wget -O ahoyphone.deb https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/ahoyphone_$(dpkg --print-architecture).deb
sudo apt install ./ahoyphone.deb
sudo systemctl enable --now ahoy-box
```

**On any other computer**, [get the program](#any-other-computer), run it, and keep it running:

```sh
ahoy box
```

Then open [http://ahoy.local](http://ahoy.local) on a cell phone or computer on the same network, or the address of that computer. The page
leads you through the rest: a phone on that computer if it is one, a secure address by way of a free Tailscale account, and the link that
makes you captain. You forward no port and need no domain name, and other families need nothing from Tailscale. Later the same page says
what works. It uses port 80. If something else has that port, choose another one with `--listen :8000`.

The settings of the package are in `/etc/ahoy/box.conf`. A line counts only without the `#` at its start. One of them turns the same computer [into a phone](any-computer.md). A Raspberry
Pi with a sound board and a keypad gets all this from the card in the [build guide](build.md). There is also a
[memory card](../deploy/card/README.md) for a [home phone on an adapter](home-phone.md), which is set aside for now.

This way calls that find no direct path go through Tailscale's servers, still encrypted. Tailscale calls this feature (Funnel) a
beta and limits how much goes through, without saying how much. We've tried it with one
real Tailscale account and a first call, and otherwise with a pretend one.

## The other way: a server with your own address

1. [Choose how phones reach it](#1-choose-how-phones-reach-it)
2. [Install the program](#2-install-the-program)
3. [Set up your home](#3-set-up-your-home)
4. [Keep it running](#4-keep-it-running): backups, updates, a lost phone

> [!WARNING]
> **Ahoy can't call 911 by itself.** It needs power and internet, too. Keep a phone in the house that can call for help.

## 1. Choose how phones reach it

| | Good when | You need |
|---|---|---|
| **A. At home, with your own name** | You want everything in your house | A domain name, and a router that can forward two ports |
| **B. A small rented server** | You want the least to set up | A domain name and any small Linux server |
| **C. Tailscale, family only** | No other family will ever join | The Tailscale app on every phone |
| **D. A tunnel** | Your router can't forward the website's port, and you want your own name | A tunnel for the website, and one forwarded port |
| **E. A web server you already have** | You run Caddy, nginx or the like | One more site in its settings |

Two families called each other with a certificate in Ahoy itself (as in A and B) and through the nginx and Caddy settings
below (E), all on one computer with a test certificate. Real routers, Let's Encrypt, Tailscale and tunnels still wait for
somebody to try them. Those parts follow the makers' own guides.

### The two ports

| Port | What for |
|---|---|
| **443 TCP** | The app, the Helm, and ringing. Also gets the certificate |
| **3478 UDP** | Helps two phones on different networks find each other, and carries a call when they can't. Calls are encrypted before they get here |

Both must reach the computer that runs Ahoy. When a phone away from home rings but no sound ever connects, 3478 is
almost always why.

### A. At home, with your own name

1. Point a name at your home, such as `ahoy.example.com`. If your internet provider changes your address now and then,
   use your router's dynamic DNS.
2. In your router, forward TCP 443 and UDP 3478 to the computer that runs Ahoy. Give that computer a fixed address there.
3. Set `AHOY_DOMAIN=ahoy.example.com`. Ahoy gets its own certificate from Let's Encrypt.

Some providers share one address among many homes ("carrier-grade NAT"). Then nothing can be forwarded: use B or C.
If phones at home can't open the name while phones outside can, your router lacks "NAT loopback" (also called hairpin NAT).
Give the name the computer's home address in your router's DNS.

### B. A small rented server

Point the name at the server, open TCP 443 and UDP 3478 in its firewall, and set `AHOY_DOMAIN`. Everything works except
reaching a phone system inside your house, such as a FreePBX, unless you connect the two networks.

### C. Tailscale, family only

Every phone gets the Tailscale app, and Ahoy stays invisible to everyone else. No port to forward. Turn on HTTPS
certificates in your Tailscale settings first. Friends' families
can't join this way, and an [old phone's box](../deploy/bridge/README.md) would need Tailscale too.

```sh
sudo tailscale serve --bg 8080
```

It prints the address, such as `https://ahoy.your-tailnet.ts.net`. Then set:

```sh
AHOY_BEHIND_PROXY=true
AHOY_URL=https://ahoy.your-tailnet.ts.net
```

### D. A tunnel

A tunnel, such as Cloudflare Tunnel, brings the website to you without an open port. It doesn't carry UDP 3478, so forward that
one port yourself, and tell Ahoy a name that leads to your router directly. (With Tailscale Funnel, use `ahoy box` instead. It needs no
port at all.)

```sh
AHOY_BEHIND_PROXY=true
AHOY_URL=https://ahoy.example.com
AHOY_RELAY_HOST=home.example.com
```

With Cloudflare, send the tunnel to `http://localhost:8080`, and make the relay's name a plain DNS record (not proxied).
If you can't forward a port at all, use a TURN server somewhere else with `AHOY_TURN`, `AHOY_TURN_USER` and
`AHOY_TURN_PASSWORD`. The tunnel company opens the https on the way. So it could read what the app and the server tell each
other, such as names, who calls whom, and voice messages, and it could hear [a phone that somebody made](make-a-phone.md#who-can-hear-a-call).
It can't hear calls between two apps.

### E. A web server you already have

Set `AHOY_BEHIND_PROXY=true` and `AHOY_URL`. Ahoy then listens only on `127.0.0.1:8080`, and your web server passes
everything on, including WebSockets. Forward UDP 3478 to Ahoy as in A.

Caddy needs no more than this:

```
ahoy.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

nginx needs WebSockets, longer waits, the visitor's address and room for voice messages:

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

Only set `AHOY_BEHIND_PROXY` when a web server of yours really stands in front. Ahoy then believes what it says about
who is calling.

## 2. Install the program

Every download is on the page of the [newest release](https://github.com/Fox-Hill-AI/ahoy/releases/latest), and `SHA256SUMS` there has
their checksums. You can also build all of them yourself, with [Go](https://go.dev/dl/) 1.27, `dpkg-deb`, and `zip`:
`deploy/release.sh 0.1.0` puts them into `dist/`.

### Raspberry Pi, Debian, Ubuntu

The first line gets the newest package for your computer, whichever of these it is.

```sh
wget -O ahoyphone.deb https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/ahoyphone_$(dpkg --print-architecture).deb
sudo apt install ./ahoyphone.deb
sudo nano /etc/ahoy/ahoy.conf     # your choice from step 1
sudo systemctl enable --now ahoy
sudo journalctl -u ahoy -n 20     # shows the link that sets up your home
```

It runs as its own user, `ahoy`, and keeps everything in `/var/lib/ahoy`. After a change to the settings:
`sudo systemctl restart ahoy`. The package holds two services for a server, `ahoy` for this way and `ahoy-box` for the short one. Turn on only
one of them. A third one, `ahoy-phone`, makes the same computer or another one
[a phone](any-computer.md#if-this-computer-is-a-server-already).

### Docker

On Linux. In [`compose.yaml`](../compose.yaml), write your name behind `AHOY_DOMAIN`, then:

```sh
docker compose up -d
docker compose logs ahoy          # shows the link that sets up your home
```

It uses the computer's own network, because phone lines need it. Everything Ahoy remembers is in the volume `ahoy`.

### Any other computer

Get the file for your system from the [newest release](https://github.com/Fox-Hill-AI/ahoy/releases/latest), and unpack it. For a
Mac with an Apple chip, that's `ahoy_macos_arm64.tar.gz`, and for an older one `ahoy_macos_amd64.tar.gz`. In a terminal in that folder,
the commands on this page start with `./ahoy` instead of `ahoy`.

A Mac and a Windows PC warn you the first time, because the program isn't registered with Apple or Microsoft. On a Mac,
[open it anyway](https://support.apple.com/guide/mac-help/open-a-mac-app-from-an-unidentified-developer-mh40616/mac). On Windows, press
**More info**, then **Run anyway**.

`ahoy serve --domain ahoy.example.com` is all there is. `ahoy serve -h` lists every setting. Each one can also come from
the environment: `--domain` is `AHOY_DOMAIN`.

## 3. Set up your home

Open the link from the log. It works once. You become the first captain, and your home owns this server: only its captains
can connect [phone lines](lines.md) and remove other families.

Then, in the Helm:

1. **Add a kid.** They start with sensible hours for a school week. Change them on their page with **Change hours**.
2. **Set up a phone** on their page. Open the link on the new phone, or point its camera at the picture.
3. On the new phone, pick a flag, and let it use the microphone.
4. **Add somebody** to the crew. The family is in it from the start, and nobody else can call until you do this.
5. **Add a grown-up** under **Settings**, or keep a phone of your own as a spare. A captain without any phone needs the server to get back in.

To make an old cell phone or tablet a kid's phone, follow [Use an old cell phone or tablet](old-phones.md).

### Outside the US and Canada

Tell Ahoy the emergency numbers where you live, the usual one first. This is what it looks like for 999 and 112:

| Your Ahoy | Where it goes |
|---|---|
| The phone you build, or the package with `ahoy-box` | `AHOY_EMERGENCY=999,112` in `/etc/ahoy/box.conf`, then `sudo systemctl restart ahoy-box`. If that file isn't there yet, make it |
| The package with `ahoy` | `AHOY_EMERGENCY=999,112` in `/etc/ahoy/ahoy.conf`, then `sudo systemctl restart ahoy` |
| Docker | `AHOY_EMERGENCY: "999,112"` in `compose.yaml`, under `AHOY_DOMAIN`, then `docker compose up -d` |
| You start it yourself | `ahoy box --emergency 999,112`, or the same with `ahoy serve` |

Set it where your family's Ahoy runs. A phone that joined another Ahoy takes the numbers from there. The ready memory card can't do that
yet. Ahoy refuses these numbers and tells the kid to use another phone, until a captain has confirmed
the first one for a [phone line](lines.md#911).

## 4. Keep it running

**Back up a box.** In the Helm under **Settings**, press **Save a copy**. The file is locked with a password you choose, and holds
the family's data, the settings of the box and its address at Tailscale. To bring it back, open the page of a box without a family and
press **I have a copy from my old box**. Switch the old box off first: two boxes can't share an address. Everything is as it was on the day of the copy, so look over the
phones and people afterward. The file is an ordinary
[age](https://age-encryption.org) file with a tar archive in it, so you can also open it by hand: `age -d copy.ahoy | tar xz`.

**Back up a server.** It can keep running:

```sh
sudo ahoy backup /root/ahoy-backup.db
```

The copy holds everything: your family, messages, and the passwords of your phone lines. Keep it somewhere safe. To
restore, stop Ahoy, put the copy in place of `/var/lib/ahoy/ahoy.db`, delete `ahoy.db-wal` and `ahoy.db-shm` next to it, make
it belong to the user `ahoy`, and start again.

**Update a box.** The Helm tells you when there's a newer Ahoy. Press **Update now**, and the box starts it when nobody is on the phone. If it
doesn't run well, the one from before comes back by itself, together with your data. See [how that works](how-it-works.md#updates). When
you install a newer package by hand, the box takes whichever of the two is newer.

**Update a server.** Install the newer package the same way as the first one. In Docker, build the new image. Your data is brought up to
date by itself, but an older version can't read it afterward, so back up first.

**Every captain's phone is gone?** On a box, open its page at home and press **I've lost all my phones**. On a server, this prints a
link that signs a captain in again. Both also take the four digits off the Helm:

```sh
sudo ahoy link
```

**In Docker** the same two are:

```sh
docker compose exec ahoy /ahoy link
docker compose exec ahoy /ahoy backup /data/backup.db && docker compose cp ahoy:/data/backup.db .
```

**Something doesn't work.**

| | |
|---|---|
| The page opens, but the phone can't use the microphone | The address must start with `https://` |
| It rings, but there is no sound, only away from home | UDP 3478 doesn't reach Ahoy |
| No certificate | TCP 443 doesn't reach Ahoy, or the name leads somewhere else |
| Another program has port 3478 | `AHOY_RELAY_PORT=3479`, and forward that one |
| The log says too little | `AHOY_DEBUG=true` |
