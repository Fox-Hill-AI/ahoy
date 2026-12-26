# Contributing

The most useful thing right now is **trying it on real things** and telling us what happened, good or bad: an iPhone, an old tablet,
Safari, your router, your phone company, a phone from the attic. Open an issue with what you used and what you saw. Please leave
out names, phone numbers and addresses, and look through a log before you paste it.

Kids' ideas count. Say so if one of them had it.

## Change something

You need Go 1.27 or newer. The app is plain JavaScript without a build step.

```sh
go run ./cmd/ahoy serve --data /tmp/ahoy     # a server to play with, at http://localhost:8080
go run ./cmd/ahoy bridge --pretend --server http://localhost:8080   # an old phone made of text
go vet ./... && go test ./...
```

To see a change without setting up a home, build the try-out page: the real app three times, with a pretend server around it.

```sh
sh demo/build.sh /tmp/try && python3 -m http.server --directory /tmp/try 8000   # then open http://localhost:8000
```

Some tests talk to a real Asterisk of their own. They need the program, not a running one:
`sudo apt install asterisk && sudo systemctl disable --now asterisk`. The browser tests need Node, and `certutil` from `libnss3-tools`:

```sh
go build -o ahoy ./cmd/ahoy
cd test && npm install && npx playwright install chromium
AHOY=../ahoy node --test --test-concurrency=1 *.test.mjs
```

Two of them try phones that people make. `python.test.mjs` needs `pip install websockets`, or it's skipped. `kit.test.mjs` runs the phone
kit's program as a Linux program, and needs a C compiler. With `KIT=esp32` the same tests run it on an emulated chip, see
[kit/esp32](kit/esp32/README.md).

`test/firstcall.test.mjs` is the one that parents depend on: a new box, from the first ring of the home phone to calls in both
directions and a move to another box. Change it together with [the guide for parents](docs/parents.md).

`test/all.sh` runs everything in one go. Please run it before you send a change. GitHub runs the tests by itself only while the
repository is public, because that is free there.

## What we look for

- **It must stay simple enough for one parent to run.** One program, one file, no other services. New dependencies need a very good reason.
- **The rules decide on the server.** An app can be changed by whoever holds it.
- **Phones ring, people call.** No feeds, no streaks, no counters that make kids come back.
- **Plain words.** Every kid should understand the app, and nobody should find it childish. Tell people what happened and what they can do.
- Say what you tested, and what you didn't.
- Code from elsewhere must allow Apache-2.0. We can't take code under the GPL or AGPL.

Sign off your commits (`git commit -s`). That says you wrote it or may pass it on, as in the
[Developer Certificate of Origin](https://developercertificate.org). You keep your copyright.

By taking part you agree to be kind. Kids read here, too.
