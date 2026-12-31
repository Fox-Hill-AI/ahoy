# SPDX-License-Identifier: Apache-2.0
"""A sound card for the test of kit/python/phone.py: a hum for the microphone, and an ear that knows a few tones."""
import array
import math
import sys
import threading
import time


class RawStream:
    def __init__(self, samplerate, blocksize, channels, dtype, callback):
        assert (samplerate, blocksize, channels, dtype) == (8000, 160, 1, "int16")
        self.callback = callback

    def __enter__(self):
        threading.Thread(target=self.run, daemon=True).start()

    def __exit__(self, *_):
        pass

    def run(self):
        begin, last, was = time.monotonic(), array.array("h"), None
        for i in range(10**9):
            time.sleep(max(0, begin + i * .02 - time.monotonic()))
            mic = array.array("h", (int(9000 * math.sin(2 * math.pi * 600 * (160 * i + k) / 8000)) for k in range(160))).tobytes()
            out = bytearray(320)
            self.callback(mic, memoryview(out), 160, None, None)
            last.extend(array.array("h", bytes(out)))
            if len(last) >= 1600:
                now = " ".join(str(hz) for hz in (350, 440, 480, 900) if share(last, hz) > .2)
                if now != was:
                    print("hears", now or "nothing", file=sys.stderr, flush=True)
                last, was = array.array("h"), now


def share(b, hz):
    a = [2 * math.pi * hz * i / 8000 for i in range(len(b))]
    re, im, all = sum(v * math.cos(x) for v, x in zip(b, a)), sum(v * math.sin(x) for v, x in zip(b, a)), sum(v * v for v in b)
    return 2 * (re * re + im * im) / (len(b) * all) if all > 1e6 else 0
