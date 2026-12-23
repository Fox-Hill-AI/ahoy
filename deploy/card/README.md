# The ready memory card

One image for every family and for the Raspberry Pi 3B, 3B+, 4, 5 and Zero 2 W (which has no network socket of its own).
Whoever writes it types nothing: no Wi-Fi, no user, no password. The box gets its address from the router, and the rest
happens on the page of `ahoy box`.

```sh
deploy/card/build.sh 0.2.0 OUT      # OUT/ahoy-box-0.2.0.img.zip, about 75 MB, in about a minute
```

It needs Go, `mke2fs`, `e2fsck` and `zip`, and no special rights. Write it with Raspberry Pi Imager: "Use custom", without
unpacking it. Any microSD card of 4 GB or more will do.

**It has started in an emulator, also as a Raspberry Pi 3 Model B, but never on a real board.** There a pretend adapter came
by itself, the phone rang, and the voice read out where to go on. An empty card has brought back a family from its copy, also
when the power went right after.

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
| `dhcp`, `ntp`, `randomd` | the address, the clock, good random numbers |

gokrazy's own web page is off (`"NoPassword"`), so nothing but Ahoy answers on the network. The kernel has no sound drivers:
this card is for a phone on an adapter, not for a microphone on the board.

The fourth part of the card, `/perm`, is the family's own and has 2.4 GB. `build.sh` formats it, so the first start has nothing
left to do. Versions are pinned in `ahoy/builddir/go.mod`; `ahoy/builddir/parts.go` only keeps them there. After a change to the
main `go.mod`, run `go mod tidy` in `ahoy/builddir`.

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
- **Licenses.** The image holds the Linux kernel (GPL 2, with gokrazy's patches) and Raspberry Pi's start files, which may only be
  passed on for use with a Raspberry Pi. Before anybody can download it, it needs all license texts next to it, and the source of
  this kernel: linux-7.4, gokrazy's patches and its settings.
- **A real board**: how long it takes to start, how warm it gets, whether all five models start.
