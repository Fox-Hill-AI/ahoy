# SPDX-License-Identifier: Apache-2.0
"""Ahoy USB bench profile for Pimoroni Keybow 2040. Copy to CIRCUITPY/code.py.
USB-C at the top. One standard keyboard tap per deliberate press.
No Pi GPIO, network connection, separate Pico or extra library needed for input.
"""

# Each entry is (board switch number, USB HID Keyboard/Keypad usage).
# Layout when viewed from above. The two unassigned positions are inert.
LAYOUT = (
    (3, 89), (7, 90), (11, 91), (15, 0),    # 1  2  3   blank
    (2, 92), (6, 93), (10, 94), (14, 0),    # 4  5  6   blank
    (1, 95), (5, 96), (9, 97),  (13, 88),   # 7  8  9   call / keypad Enter
    (0, 85), (4, 98), (8, 84),  (12, 42),   # *  0  #   end / Backspace
)
# Ahoy understands keypad multiply as star and keypad divide as hash.
SAMPLES = 5
SAMPLE_SECONDS = 0.004
OFF = (0, 0, 0)


def tint(usage):
    if usage == 0:
        return OFF
    if usage == 88:
        return (0, 58, 12)
    if usage == 42:
        return (68, 2, 0)
    if usage in (85, 84):
        return (18, 5, 31)
    return (5, 12, 26)


def lights(board):
    # Optional factory library. The keyboard also works with plain CircuitPython.
    # These are static key colors. Only Ahoy on the Pi knows the call state.
    try:
        from adafruit_is31fl3731.keybow2040 import Keybow2040
        leds = Keybow2040(board.I2C())
        for number, usage in LAYOUT:
            r, g, b = tint(usage)
            leds.pixelrgb(number % 4, number // 4, r, g, b)
        return leds
    except (ImportError, AttributeError, ValueError, RuntimeError, OSError, TypeError):
        return None


class Button:
    def __init__(self, pin, usage):
        self.pin = pin
        self.usage = usage
        # A key down when plugged in must be released before it can type.
        self.down = not pin.value
        self.samples = 0

    def read(self):
        now = not self.pin.value
        if now == self.down:
            self.samples = 0
            return 0
        self.samples += 1
        if self.samples < SAMPLES:
            return 0
        self.samples = 0
        self.down = now
        return self.usage if now else 0


def keyboard(devices):
    for dev in devices:
        if dev.usage_page == 1 and dev.usage == 6:
            return dev
    raise RuntimeError("Enable the standard CircuitPython USB keyboard device.")


def run():
    import time
    import board
    import digitalio
    import usb_hid

    device = keyboard(usb_hid.devices)
    # Keep references to the optional display and all open inputs.
    display = lights(board)
    pins = []
    for number, usage in LAYOUT:
        if usage:
            pin = digitalio.DigitalInOut(getattr(board, "SW" + str(number)))
            pin.switch_to_input(pull=digitalio.Pull.UP)
            pins.append((pin, usage))
    time.sleep(0.55)
    keys = [Button(pin, usage) for pin, usage in pins]
    report = bytearray(8)
    released = bytearray(8)
    pending_release = False
    while True:
        if pending_release:
            try:
                device.send_report(released)
                pending_release = False
            except OSError:
                time.sleep(0.05)
        for key in keys:
            usage = key.read()
            if usage and not pending_release:
                report[2] = usage
                try:
                    device.send_report(report)
                    device.send_report(released)
                except OSError:
                    # Retry only the all-up report. Never replay a dial command.
                    pending_release = True
        time.sleep(SAMPLE_SECONDS)


if __name__ == "__main__":
    run()
