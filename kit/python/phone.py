#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""A phone for Ahoy in one page of Python, for a Mac, a PC or a Linux computer with a headset.

    python3 -m venv ahoy                                        a place for the two parts it needs
    ahoy/bin/pip install websockets sounddevice
    ahoy/bin/python phone.py                                    your Ahoy box is in this house
    ahoy/bin/python phone.py https://ahoy.example.ts.net        it is somewhere else

On Windows: py -m pip install websockets sounddevice, and then py phone.py

Type u and Enter to pick up, d and Enter to hang up. 0 to 9, * and # are the keys.
It is here to be changed: docs/make-a-phone.md explains every line of it.
"""
import asyncio
import collections
import json
import pathlib
import secrets
import sys
import threading

import sounddevice
import websockets

FRAME = 160  # samples in 20 ms, when there are 8000 in a second. Two bytes each

# The secret makes this the same phone tomorrow. Whoever knows it can be this phone, so nobody else may read the file.
kept = pathlib.Path.home() / ".ahoy-python-phone"
if not kept.exists():
    kept.touch(mode=0o600)
    kept.write_text(secrets.token_hex(16))

at = sys.argv[1] if len(sys.argv) > 1 else "http://ahoy.local"
string = at.rstrip("/").replace("http", "ws", 1) + "/api/v1/line"

up = False                    # is somebody holding the phone?
heard = collections.deque()   # sound that waits for the speaker
flows = False
say = asyncio.Queue()         # what waits to go to Ahoy


def sound(mic, speaker, frames, time, status):
    """The sound card calls this every 20 ms. It brings what the microphone heard, and wants something for the speaker."""
    global flows
    if len(heard) > 10:       # there was a hole, and now everything comes at once: what is old isn't worth hearing
        while len(heard) > 4:
            heard.popleft()
    flows = len(heard) > 0 if flows else len(heard) >= 3   # wait a little before you begin, so small holes don't show
    speaker[:] = heard.popleft() if flows and up else bytes(2 * FRAME)
    if up:
        loop.call_soon_threadsafe(send, bytes(mic))


def send(message):
    if isinstance(message, bytes) and say.qsize() > 10:
        return                # the way is blocked, and nobody wants to hear this later
    say.put_nowait(message if isinstance(message, bytes) else json.dumps(message))


def press(key):
    """What a hand does. On a real phone this is a hook and a keypad."""
    global up
    if key == "u" and not up:
        up = True
        send({"type": "lift"})
    elif key == "d" and up:
        up = False
        heard.clear()
        send({"type": "hang"})
    elif key in "0123456789*#" and up:
        send({"type": "key", "key": key})


def hands():
    for line in sys.stdin:
        for key in line.strip():
            loop.call_soon_threadsafe(press, key)


async def talk(ws):
    while True:
        await ws.send(await say.get())


async def phone():
    rings = False
    while True:
        try:
            async with websockets.connect(string, compression=None) as ws:
                while not say.empty():
                    say.get_nowait()
                await ws.send(json.dumps({"type": "hello", "secret": kept.read_text().strip(), "name": "Python phone",
                                          "keys": True, "sound": "pcm", "up": up, "app": "phone.py"}))
                talking = asyncio.create_task(talk(ws))
                try:
                    async for message in ws:
                        if isinstance(message, bytes):
                            heard.append(message.ljust(2 * FRAME, b"\0")[:2 * FRAME])
                            continue
                        message = json.loads(message)
                        if message["type"] == "is":
                            print({"new": "Hello! Type u to pick up, and listen.", "ready": "Ready for calls.",
                                   "wait": "Not ready yet."}.get(message["state"]))
                        elif message["type"] == "ring":
                            rings = True
                            print(f"\aRing ring! {message.get('name', 'Somebody')} is calling. Type u to answer.")
                        elif message["type"] == "quiet" and rings:
                            rings = False
                            print("The bell stops.")
                        elif message["type"] == "hang":
                            print("Ahoy has hung up.")
                            press("d")        # nobody has to come and put a handset down
                        elif message["type"] == "error":
                            print("Ahoy says:", message["say"])
                finally:
                    talking.cancel()
        except (OSError, websockets.WebSocketException) as e:
            print("No way to Ahoy:", e)
        await asyncio.sleep(2)


async def main():
    global loop
    loop = asyncio.get_running_loop()
    threading.Thread(target=hands, daemon=True).start()
    with sounddevice.RawStream(samplerate=8000, blocksize=FRAME, channels=1, dtype="int16", callback=sound):
        await phone()

asyncio.run(main())
