# The ready memory card

> For a home phone on an adapter, which is set aside since December 24, 2026. The card for the phone to build is in
> [deploy/hat](../hat/README.md).

One image for every family and for the Raspberry Pi 3B, 3B+, 4 and 5. Whoever writes it types nothing: no Wi-Fi, no user, no
password.

The home phone plugs into its adapter, the adapter into the Raspberry Pi, and the Pi goes on the home Wi-Fi. For that, the box
opens a small Wi-Fi of its own called Ahoy. The home phone rings and says so. A grown-up joins it on a cell phone, picks the
home Wi-Fi and types its password. The rest happens on the page of `ahoy box`, at http://ahoy.local.

```sh
deploy/card/build.sh 0.3.0 OUT      # OUT/ahoy-box-0.3.0.img.zip, about 85 MB
```

It needs Go, `mke2fs`, `e2fsck` and `zip`, and no special rights. The first time it also makes the program for the Wi-Fi, and
`supplicant/build.sh` says what that needs. Write the image with Raspberry Pi Imager: "Use custom", without unpacking it. Any
microSD card of 4 GB or more will do.

**It has run in an emulator only, never on a real board.** There it had a pretend adapter, a pretend router and a pretend cell
phone, on Linux's own pretend Wi-Fi. It went from power-on over a wrong password and the right one to "It works!", and a family
got it onto the Wi-Fi of a new router. The radio of a Raspberry Pi is another matter: see "Not solved yet".

> [!WARNING]
> **Writing a card erases everything on it**, also the family's people, rules and messages. Before you write a card again, save
> a copy in the Helm, under Settings. The new card brings it back with "I have a copy from my old box" on its first page.

## What is on it

The card is made with [gokrazy](https://gokrazy.org): the Linux kernel, Raspberry Pi's start files, and Go programs. There is
no shell, no package manager and no way to sign in.

| | |
|---|---|
| `keeper` | looks after Ahoy, see below |
| `ahoy box --data /perm/ahoy` | all of Ahoy: the server, the setup page and the home phone |
| `mooring` | the Wi-Fi and the network cable, see below |
| `ntp`, `randomd` | the clock, good random numbers |

gokrazy's own web page is off (`"NoPassword"`), so nothing but Ahoy answers on the network. The kernel has no sound drivers:
this card is for a phone on an adapter, not for a microphone on the board.

The fourth part of the card, `/perm`, is the family's own and has 2.4 GB. `build.sh` formats it, so the first start has nothing
left to do. Versions are pinned in `ahoy/builddir/go.mod`; `ahoy/builddir/parts.go` only keeps them there. After a change to the
main `go.mod`, run `go mod tidy` in `ahoy/builddir`.

## The mooring

Changing networks takes rights that a server on the internet shouldn't have. So `mooring/` does it as root, and Ahoy asks for it
over a socket that only the two can open. There are three things to ask: how are we doing, open our own Wi-Fi, and join this one.

**The cable.** The box asks on it for an address. If a router answers, the box is a guest there, and needs no Wi-Fi: both cables in
the router still work. If nobody answers, the phone adapter is on the other end. Then the box is 10.77.0.1, and gives an address
to adapters of the makers it knows and to nobody else. After a router was there, it waits four minutes before it believes that
there is none, so whoever moves the cable to the adapter has to wait that long too.

**The Wi-Fi.** There is one radio, so the box is either in the home Wi-Fi or has its own open.

- Its own is called Ahoy, has no password, and the address is 4.3.2.1. Every name leads there, so a cell phone opens the page by
  itself, as in a hotel. The page locks the home password with a key of the box before it sends it (NaCl), because everybody near
  can listen.
- In a box without a family it opens by itself. In a box with one, only somebody at the home phone can open it, with the # key,
  and only while calls don't get out. Otherwise a neighbor could wait until the router is off, and take the box into a Wi-Fi of
  theirs. It closes after 15 minutes, or after 30 while somebody is on it.
- On it, there is nothing to see but that page: no name, no phone, no family. It speaks IPv4 only.
- A network is remembered once it has given the box an address. After a power cut the box goes back there by itself.
- Phones with a dial have no # key. A family with only those needs any phone with push buttons once, or both cables in the router.

`supplicant/` builds `wpa_supplicant` 2.11 with Ubuntu's fixes and those for its newest advisories. gokrazy has a Wi-Fi program of
its own, but it knows neither WPA2 with mixed WPA3 nor a Wi-Fi of our own. The settings of the Broadcom driver are those of
Raspberry Pi OS: no roaming by itself, and the passwords stay with `wpa_supplicant`. So a Wi-Fi with WPA3 alone doesn't work, and
the page says what to change in the router.

## The keeper

Nobody can look at an error message on this box, so a small program stays next to Ahoy (`keeper/`):

- It runs Ahoy as an ordinary user, whose only extra right is to use port 80. Only the keeper itself is root.
- It starts Ahoy again whenever it ends, with any exit code. (gokrazy leaves a program alone that ends with 0 or 125.) Ahoy has
  a process space of its own, so nothing that it started is left over, and it ends when the keeper does.
- After three quick failures it shows a plain page in Ahoy's place, with the last error and without any line of the log. It keeps
  trying, at least once a minute.
- If the family's part of the card is missing or can't be written, the page says so.
- When Ahoy has fetched a newer version of itself, it tries that one, and goes back if it doesn't answer. See below.
- It starts the clock at the last known time. A Raspberry Pi has no clock that goes on without power, and until the internet
  answers it would be 1970: a parent's hours would be wrong, and new voice messages would look old enough to delete.

## Updates

A box can get a newer Ahoy without a new card, so the family's data stay. `internal/update` has both halves:

1. Ahoy looks for a newer version when a grown-up asks for it, and fetches it into `/perm/ahoy/update` (`update.Shop`). The list
   of versions is signed, and it names the size and the SHA-256 of each program. Then Ahoy ends once nobody is on the phone.
2. The keeper checks everything again and copies the program to `/perm/keeper`, where Ahoy can't change it. It also copies the
   family's database and the keys of the home phones (`update.Locker`).
3. The new program is on trial. The keeper asks `/healthz` every few seconds. Ahoy answers "ok" there only if its server and the
   telephones run too, not only its page. After three good minutes in a row the program stays, and the keeper makes a second copy
   of it. Any answer below 500 counts as good, so a later Ahoy can decide for itself what being well means.
4. If it ends or isn't well in three starts of ten minutes at most, the keeper puts the family's data back and starts the program
   from before. That version isn't offered to this box again.

What happened during the trial is lost when the box goes back: messages, new friends, changed hours. That is why nobody can bring
back a saved copy during a trial. Ahoy's other files, such as `adapters.json`, stay as the newer version left them, so older
versions have to be able to read them.

Memory cards wear out. The keeper has two copies of the program and of its notes, looks at both at every start, and makes a
damaged one again from the other. If something can't be read, it tries five times before it takes it for lost.

Without `AHOY_UPDATES` and `AHOY_UPDATE_KEY`, `build.sh` makes a card that takes no updates. The list looks like this, and next
to it is a file with the same name and `.sig`, made with `update.Sign`:

```json
{"version": "0.3.0", "notes": "Voice messages are louder.",
 "files": {"linux-arm64": {"url": "0.3.0/ahoy-linux-arm64", "size": 34472096, "sha256": "…"}}}
```

In the emulator a card has taken a good version and kept it, and has come back from one that spoiled the database.

## Not solved yet

- **A button for updates.** The keeper's part is done, but no page of Ahoy asks for updates yet. Still to decide: who holds the
  signing key, and where the files are kept. The kernel, the start files and the keeper itself only change with a new card.
  Before the first update, `/healthz` should learn two more things: that the way in from outside can't start (Tailscale's part
  goes on trying for ever and never ends), and that a part was broken before the update already, which isn't the new version's
  fault. Both are in Ahoy, not in the keeper, so they can come with the version that needs them.
- **Licenses.** The image holds the Linux kernel (GPL 2, with gokrazy's patches), Raspberry Pi's start files and the programs for its
  Wi-Fi chips, which may only be passed on for use with a Raspberry Pi. The texts for the Wi-Fi are on the card, in
  `/usr/share/licenses`. Before anybody can download it, it needs all the others next to it, the source of this kernel (linux-7.4,
  gokrazy's patches and its settings), and what `supplicant/build.sh` has downloaded: `wpa_supplicant` holds parts of libnl and
  glibc, and the LGPL lets people put newer ones in.
- **A real board**: how long it takes to start, how warm it gets, whether all four models start.
- **A real radio**: whether the box's own Wi-Fi opens on each model, how well it sees the networks around it, how fast it changes
  from one to the other, and how calls sound over Wi-Fi.
- **Real cell phones**: whether the page opens by itself on iPhones and on Android, and how fast they go back to the home Wi-Fi.
