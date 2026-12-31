# Contributing to Ahoy

A useful report can be as simple as “I pressed 1, Dad’s app rang, and I heard him but he couldn’t hear me.”
Tell us what you tried, what you expected, and what happened. Ideas from kids are welcome.

**[Report a problem](https://github.com/Fox-Hill-AI/ahoy/issues/new/choose)** or
[report a security issue privately](SECURITY.md). Leave out names, numbers, addresses, QR codes, setup links,
and passwords. Never upload a database, backup, or recording of a child.

## Try it at home

The most useful checks are short calls on real devices. Include the Ahoy version, Pi model,
sound board revision, keypad, browser, and OS when they matter.

1. [Build the phone](docs/build.md) or [pair a browser](docs/old-phones.md). Use test names.
2. Make an app call in both directions. Check the sound and hang up from each end.
3. If you already have a line, [test the same key with a backup number](docs/routing.md#try-it-while-youre-together).
   Try WiFi and mobile data. Say whether the app was open, closed, or on a locked screen.

Only call your own number or someone who agreed to help. Provider charges can apply.
Never call an emergency number to test a change.

## Run a development server

Use [Go](https://go.dev/dl/) 1.27.5 or newer. The web app is plain JavaScript embedded in the Go binary.
Use a new data directory so you won’t change a working home. Start the server in one terminal.

```sh
go run ./cmd/ahoy serve --listen 127.0.0.1:8080 --data "$(mktemp -d)"
```

Open the setup link it prints. In a second terminal, start a simulated home phone.

```sh
go run ./cmd/ahoy bridge --pretend --server http://localhost:8080 --data "$(mktemp -d)"
```

For a quick look at the screens, [run the demo](README.md#try-it-on-your-computer).
It uses the web app with a simulated server. Test changes to policy or calling against the real server too.

## Run the tests

The fast checks use Go. Rebuild after changing embedded assets.

```sh
go vet ./...
go test ./...
go test -race ./internal/server ./internal/store ./rules
```

For the full Linux suite, use a development machine with Node 24, npm, Chromium through Playwright,
`certutil` from `libnss3-tools`, OpenSSL, Asterisk, Python 3 with `websockets`, a C compiler, Git, `dpkg-deb`, `zip`, and `unzip`.
The phone tests start a private Asterisk on loopback. You don’t need a provider account.
Use a separate development environment if you already run a phone system.

```sh
npm install --prefix test --no-audit --no-fund
(cd test && npx playwright install --with-deps chromium)
./test/all.sh
```

The script checks formatting, runs vet and Go tests, builds the server, exercises families in Chromium,
and builds release downloads. Check for skipped phone tests when Asterisk is missing.
[GitHub Actions](.github/workflows/test.yml) also tries the Linux service and Docker image in the public repository.

To check calling and recovery on their own, run these commands from the repository root.

```sh
go build -o ahoy ./cmd/ahoy
(cd test && AHOY=../ahoy node --test --test-concurrency=1 routing.test.mjs firstcall.test.mjs)
```

| If you change | Check |
|---|---|
| Button, keypad, or sound | Run `sh test/hardware.sh` and [try the ARM emulator](test/hat/README.md). Say which physical hardware you tried. |
| Remote updates or packaging | Run `go test ./internal/update ./deploy/sign ./cmd/ahoy`. [Check the release downloads](docs/releasing.md) before publishing. |
| Setup or backups | [First call and restore](test/firstcall.test.mjs) and the [parent guide](docs/parents.md) |
| App and number routing | [Server policy](internal/server/fallback_test.go), [local line calls](test/routing.test.mjs), and the [one-key guide](docs/routing.md) |
| Phones that people make | [The string](internal/twine), [a page of Python](test/python.test.mjs), and [the kit’s program](test/kit.test.mjs). With `KIT=esp32`, the last one runs on [an emulated chip](kit/esp32/README.md). |
| The web app or the Helm | [Demo walkthrough](test/demo.test.mjs), a narrow screen, keyboard controls, and both color modes |

## Send a change

- Keep the Pi easy for one parent to run. Explain why a new dependency is worth adding.
- Enforce permissions on the server. Test what happens when a device goes away or a captain changes a rule.
- Give kids a phone they can put down. Leave out feeds, streaks, and counters that reward coming back.
- Use words a kid understands. Tell people what happened and what they can do next.
- Describe what you verified and what still needs a real device.
- Use code compatible with Apache-2.0. We can’t accept GPL or AGPL code.

Sign off your commits with `git commit -s`. Your sign-off means you wrote the change or can pass it on
under the [Developer Certificate of Origin](https://developercertificate.org). You keep your copyright.

Be kind. Kids read here, too.
