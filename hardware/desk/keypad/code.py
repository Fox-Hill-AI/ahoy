"""Grid R3 / Raspberry Pi Pico (original, RP2040) / CircuitPython.
Copy as CIRCUITPY/code.py and add adafruit_hid to CIRCUITPY/lib.
Use the HAT switch to answer and end calls. GP14 through GP16 are free.
"""
MATRIX = False  # True for the 7-wire #419 membrane instead of the 12 direct keys


class Dial:
    """Translate debounced transitions. No HID output until the boot guard expires."""

    def __init__(self, matrix, now):
        self.matrix = matrix
        self.ready = now + 0.40
        self.held_hash = None
        self.pressed = set()

    def transition(self, key, down, now):
        if not 0 <= key < 12:
            return None
        if not down:
            self.pressed.discard(key)
            if key == 11 and self.held_hash is not None:
                duration = now - self.held_hash
                self.held_hash = None
                return 12 if duration >= 1 else 11
            return None
        if key in self.pressed:
            return None
        self.pressed.add(key)
        if now < self.ready:
            return None
        # Limit the undioded membrane to one closure at a time.
        if self.matrix:
            if len(self.pressed) > 1:
                self.held_hash = None
                return None
            if key == 11:
                self.held_hash = now
                return None
        return key

    def tick(self, now):
        if self.held_hash is not None and now - self.held_hash >= 1:
            self.held_hash = None
            return 12
        return None


def run():
    import board
    import keypad
    import time
    import usb_hid
    from adafruit_hid.keyboard import Keyboard
    from adafruit_hid.keycode import Keycode as K

    codes = (
        K.KEYPAD_ONE, K.KEYPAD_TWO, K.KEYPAD_THREE,
        K.KEYPAD_FOUR, K.KEYPAD_FIVE, K.KEYPAD_SIX,
        K.KEYPAD_SEVEN, K.KEYPAD_EIGHT, K.KEYPAD_NINE,
        K.KEYPAD_ASTERISK, K.KEYPAD_ZERO, K.KEYPAD_FORWARD_SLASH,
        K.BACKSPACE,
    )
    direct = (board.GP2, board.GP3, board.GP4, board.GP5, board.GP6, board.GP7,
              board.GP8, board.GP9, board.GP10, board.GP11, board.GP12, board.GP13)
    if MATRIX:
        pad = keypad.KeyMatrix(direct[:4], direct[4:7], interval=0.010, debounce_threshold=3)
    else:
        pad = keypad.Keys(direct, value_when_pressed=False, pull=True,
                          interval=0.010, debounce_threshold=3)
    computer = Keyboard(usb_hid.devices)
    dial = Dial(MATRIX, time.monotonic())
    while True:
        event = pad.events.get()
        if event is not None:
            idx = dial.transition(event.key_number, event.pressed, time.monotonic())
            if idx is not None:
                computer.send(codes[idx])
        idx = dial.tick(time.monotonic())
        if idx is not None:
            computer.send(codes[idx])
        time.sleep(0.004)


if __name__ == "__main__":
    run()
