# A telephone keypad for Ahoy, made of a Raspberry Pi Pico and a keypad with twelve keys.
# To the computer it is a number pad with a USB plug. See docs/projects.md.
import time

import board
import keypad
import usb_hid
from adafruit_hid.keyboard import Keyboard
from adafruit_hid.keycode import Keycode as Key

ROWS = (board.GP2, board.GP3, board.GP4, board.GP5)
COLUMNS = (board.GP6, board.GP7, board.GP8)
HOOK = board.GP9  # a switch to ground that closes when the handset is lifted. Without one, nothing happens

KEYS = (
    Key.KEYPAD_ONE, Key.KEYPAD_TWO, Key.KEYPAD_THREE,
    Key.KEYPAD_FOUR, Key.KEYPAD_FIVE, Key.KEYPAD_SIX,
    Key.KEYPAD_SEVEN, Key.KEYPAD_EIGHT, Key.KEYPAD_NINE,
    Key.KEYPAD_ASTERISK, Key.KEYPAD_ZERO, Key.KEYPAD_FORWARD_SLASH,  # Ahoy reads the slash as #
)
HASH = 11  # the last one in the list, counted from 0
HOLD = 1  # second. After that, # hangs up, for a keypad without a hook switch

keys = keypad.KeyMatrix(ROWS, COLUMNS)
hook = keypad.Keys((HOOK,), value_when_pressed=False, pull=True)
computer = Keyboard(usb_hid.devices)

held = None  # since when somebody holds #
while True:
    event = keys.events.get()
    if event and event.key_number == HASH:
        if event.pressed:
            held = time.monotonic()
        elif held is not None:  # let go in time, so it is an ordinary #
            computer.send(KEYS[HASH])
            held = None
    elif event and event.pressed:
        computer.send(KEYS[event.key_number])
    if held is not None and time.monotonic() - held >= HOLD:
        computer.send(Key.BACKSPACE)
        held = None
    event = hook.events.get()
    if event:
        computer.send(Key.KEYPAD_ENTER if event.pressed else Key.BACKSPACE)
