"""Ahoy Grid R4. Copy as CIRCUITPY/code.py to an original RP2040 Pico.
Install adafruit_hid in CIRCUITPY/lib. Each normally open switch joins one
GP pin to GND. Wire in telephone order, then the two round keys. No matrix.
"""

class Dial:
    """Emit one tap per debounced down edge, ignoring keys held at startup."""

    def __init__(self, now):
        self.ready = now + 0.5
        self.held = set()

    def transition(self, key, down, now):
        if not 0 <= key < 14:
            return None
        if not down:
            self.held.discard(key)
        elif key not in self.held:
            self.held.add(key)
            if now >= self.ready:
                return key
        return None


def run():
    import board
    import keypad
    import time
    import usb_hid
    from adafruit_hid.keyboard import Keyboard
    from adafruit_hid.keycode import Keycode as K

    pins = (board.GP2, board.GP3, board.GP4, board.GP5, board.GP6,
            board.GP7, board.GP8, board.GP9, board.GP10, board.GP11,
            board.GP12, board.GP13, board.GP14, board.GP15)
    codes = (
        K.KEYPAD_ONE, K.KEYPAD_TWO, K.KEYPAD_THREE,
        K.KEYPAD_FOUR, K.KEYPAD_FIVE, K.KEYPAD_SIX,
        K.KEYPAD_SEVEN, K.KEYPAD_EIGHT, K.KEYPAD_NINE,
        K.KEYPAD_ASTERISK, K.KEYPAD_ZERO, K.KEYPAD_FORWARD_SLASH,
        K.KEYPAD_ENTER, K.BACKSPACE,
    )
    keyboard = Keyboard(usb_hid.devices)
    pad = keypad.Keys(pins, value_when_pressed=False, pull=True,
                      interval=0.010, debounce_threshold=3, max_events=64)
    dial = Dial(time.monotonic())
    while True:
        event = pad.events.get()
        if event is not None:
            key = dial.transition(event.key_number, event.pressed, time.monotonic())
            if key is not None:
                # send() emits a press followed immediately by the release.
                keyboard.send(codes[key])
        time.sleep(0.004)


if __name__ == "__main__":
    run()
