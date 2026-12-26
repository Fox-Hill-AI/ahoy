# The phone kit's program

This is what runs in an Ahoy phone with a small chip, and in any phone you make yourself. The phone knows nothing about homes, crews and
hours. It tells Ahoy what a hand does, and it plays what it gets. **[Make your own phone](../docs/make-a-phone.md) explains how.**

| | |
|---|---|
| [`python`](python/phone.py) | a phone in one page, for a computer with a headset |
| [`core`](core/ahoy.h) | a phone in plain C, for any chip or computer. It needs no operating system and never asks for memory |
| [`linux`](linux/phone.c) | the core on a Linux computer. The shortest way to see how to use it |
| [`esp32`](esp32/README.md) | the core on an ESP32-S3: the program for the kit |
| `pretend` | hands, a microphone and an ear for tests, when there are no real ones |

## Try it

```sh
go test ./kit                                          # the core by itself, also with thousands of rounds of nonsense
cd kit/linux && make && ./phone 192.168.1.20           # a real phone, with this computer's microphone and speaker
```

The tests that make calls are `test/kit.test.mjs` and `test/python.test.mjs`, see [CONTRIBUTING](../CONTRIBUTING.md).
