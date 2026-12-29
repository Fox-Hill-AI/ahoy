"""Simulated active-low switches. No USB reports leave this Python process."""
from pathlib import Path
from types import SimpleNamespace as NS
from unittest.mock import patch
import importlib.util
import sys
import unittest

root = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("test_pad", root / "Keybow/code.py")
pad = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pad)

# Logical order left to right, with USB-C at the top.
# The public PMK index diagram counts UP each column from bottom left.
ROWS = ((3, 7, 11, 15), (2, 6, 10, 14), (1, 5, 9, 13), (0, 4, 8, 12))
ORDER = [row[col] for row in ROWS for col in range(3)] + [ROWS[2][3], ROWS[3][3]]
EXPECTED = [89, 90, 91, 92, 93, 94, 95, 96, 97, 85, 98, 84, 88, 42]


class Done(Exception):
    pass


def scan(frames, optional=True, fail_on=None):
    tick = -1
    report_num = 0
    light = {}
    messages = []

    class Pin:
        def __init__(self, number):
            self.number = number

        def switch_to_input(self, pull):
            assert pull == "up"

        @property
        def value(self):
            return self.number not in frames[tick]

    def send(b):
        nonlocal report_num
        report_num += 1
        if report_num == fail_on:
            raise OSError("Simulate USB fault")
        assert len(b) == 8 and not any(b[:2]) and not any(b[3:])
        messages.append(b[2])

    def wait(seconds):
        nonlocal tick
        if tick == -1:
            assert seconds >= .5
        tick += 1
        if tick >= len(frames):
            raise Done()

    def write_led(x, y, r, g, b):
        light[x + 4 * y] = (r, g, b)

    board = NS(**{"SW" + str(i): i for i in range(16)}, I2C=lambda: None)
    target = NS(usage=6, usage_page=1, send_report=send)
    deps = {
        "time": NS(sleep=wait),
        "digitalio": NS(DigitalInOut=Pin, Pull=NS(UP="up")),
        "board": board,
        "usb_hid": NS(devices=(NS(usage=2, usage_page=1), target)),
        "adafruit_is31fl3731": NS(),
        "adafruit_is31fl3731.keybow2040":
            NS(Keybow2040=lambda bus: NS(pixelrgb=write_led)) if optional else None,
    }
    with patch.dict(sys.modules, deps):
        try:
            pad.run()
        except Done:
            pass
    return messages, light


class TestProfile(unittest.TestCase):
    def test_key_order_and_releases(self):
        seq = [()]
        for n in ORDER:
            seq.extend([(n,)] * 12 + [()] * 8)
        actual, led = scan(seq)
        self.assertEqual(actual, [v for code in EXPECTED for v in (code, 0)])
        self.assertEqual(len(led), 16)
        self.assertEqual(led[14], (0, 0, 0))
        self.assertEqual(led[15], (0, 0, 0))
        self.assertGreater(led[13][1], led[13][0])
        self.assertGreater(led[12][0], led[12][1])

    def test_blank_keys_never_type(self):
        self.assertEqual(scan([()] + [(14, 15)] * 70)[0], [])

    def test_no_optional_libraries(self):
        self.assertEqual(scan([()] + [(6,)] * 10, False), ([93, 0], {}))

    def test_boot_held_and_bounce(self):
        seq = [(6,)] * 32 + [()] * 12 + [(6,), ()] * 20 + [(6,)] * 100
        self.assertEqual(scan(seq)[0], [93, 0])

    def test_second_press_and_independent_hangup(self):
        seq = [()] + [(3,)] * 10 + [(3, 12)] * 6 + [()] * 8 + [(3,)] * 8
        self.assertEqual(scan(seq)[0], [89, 0, 42, 0, 89, 0])

    def test_failed_release_retried_without_redial(self):
        self.assertEqual(scan([()] + [(13,)] * 60, fail_on=2)[0], [88, 0])

    def test_no_usb_keyboard(self):
        with self.assertRaises(RuntimeError):
            pad.keyboard([NS(usage=2, usage_page=1)])


if __name__ == "__main__":
    unittest.main(verbosity=2)
