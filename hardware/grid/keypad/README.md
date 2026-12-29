# Wire and test the Grid keypad

[Illustrated underside map, page 6](../Build.pdf#page=6) · [Exact pin and event list](Pins.csv) · [1:1 leg positions, page 3](../Templates.pdf#page=3) · [Offline key tester](../Grid.html)

Use an **original Raspberry Pi Pico with RP2040, micro-USB and no headers**. It reads all fourteen switches directly. Nothing on this keypad connects to the Pi GPIO header. The Pico uses its USB connection to get power and send key taps. This keeps the phone application independent of the keypad firmware.

## 1. Set up the Pico

1. Save existing work on the board. Verify the board type and get the stable UF2 from the [original Pico CircuitPython page](https://circuitpython.org/board/raspberry_pi_pico/). If an existing CircuitPython board already supports `keypad` and USB HID, you can use it for the bench test.
2. Hold BOOTSEL while plugging the Pico into a computer with a USB data cable. Release it. Copy the UF2 to `RPI-RP2`. Wait for `CIRCUITPY`.
3. On an empty board, copy [lib](lib/) into `CIRCUITPY`, then copy [code.py](code.py) to its root. If there is an existing `lib` folder, preserve its other contents. Back up an existing `code.py` or `adafruit_hid` before replacing it. Use only one version of the library at once.
4. Verify the files below. Eject and unplug before soldering. Use a single USB host at a time.

```text
CIRCUITPY/
  code.py
  lib/
    adafruit_hid/
      __init__.py
      keyboard.py
      keycode.py
      LICENSE
```

The three unchanged library modules come from [Adafruit CircuitPython HID 6.1.10](https://pypi.org/project/adafruit-circuitpython-hid/6.1.10/) under the [MIT license](lib/adafruit_hid/LICENSE). The full [matching CircuitPython library bundle](https://circuitpython.org/libraries) is an alternative if your board requires it. The UF2 is board-specific and is not included.

## 2. Start with one switch

An experienced adult handles the electronics. Check the [official pinout](https://datasheets.raspberrypi.com/pico/Pico-R3-A4-Pinout.pdf) and the [Pico physical drawing](https://datasheets.raspberrypi.com/pico/pico-product-brief.pdf) before soldering.

- **On the face** the order is `1 2 3`, `4 5 6`, `7 8 9`, `* 0 #`. Green is left of red.
- **Underneath** roll the body toward you without spinning it sideways. The front row is now at the top and the power exit is bottom left. The Pico components are visible with USB pointing right. Physical pin 1 is top right. Count left along that row toward pin 20. Pin 3 is ground. Do not count the three little debug pads on the end.
- Seat the switches before wiring. The conductor pair on each switch points toward the power edge. Follow the blue and black dots on sheet 3 of Templates.pdf. Use insulated flexible wire and label each end. Leave enough slack to lift the Pico. Keep joints short, clear of the posts, top of the Pi and speaker. Never solder with power connected.
- For **5**, one terminal goes to **GP6, physical pin 9**. The other goes to **GND, pin 3**. Either switch lug can carry the signal. Keep the same orientation on all 14. Confirm an open circuit at rest and continuity only when pressed, using the isolated switch before attachment. Inspect for bridged pads. No switch connects to 3V3, VBUS or VSYS.

## 3. Test the circuit

1. Open [Grid.html](../Grid.html) in a current browser. Click **Test Pico**. Keep the tab focused and connect the Pico by USB. It appears as a keyboard and can type into the focused app. Release all keys at startup.
2. Press 5 once. Look for **Numpad5 · GP6**. A held key should send a single tap. Disconnect before every wiring change. Join the remaining returns to one continuous ground chain and each signal to its own pin. The scanner enables internal pull-ups.
3. For a pin lookup, tap a key on the model in **Test Pico**. Only keyboard events can count toward a test. With all fourteen switches wired, choose **Check in order**. Press the highlighted key on the real phone each time. The order is 1 through 9, star, 0, hash, Call and End. If you press 5 and see “Got 6”, compare GP6 on pin 9 and GP7 on pin 10. Retry the indicated key first. If the mismatch persists, unplug before tracing the leads. **Start over** repeats the current test. **Free test** returns to single-key testing. Any keyboard sending these codes can trigger the page, so use the Pico alone.

| Top of phone | Pico GP numbers | Physical pins |
| --- | --- | --- |
| 1 · 2 · 3 | 2 · 3 · 4 | 4 · 5 · 6 |
| 4 · 5 · 6 | 5 · 6 · 7 | 7 · 9 · 10 |
| 7 · 8 · 9 | 8 · 9 · 10 | 11 · 12 · 14 |
| Star · 0 · Hash | 11 · 12 · 13 | 15 · 16 · 17 |
| Answer · End | 14 · 15 | 19 · 20 |
| All returns | GND | 3 |

4. Unplug from the computer. With the Pi shut down and unplugged, connect the internal USB-A to micro-B lead. Follow the [assembly sequence](../Build.pdf#page=8). Try the phone with a consenting test contact before closing.

## What the code sends

A [CircuitPython keypad scanner](https://docs.circuitpython.org/en/latest/shared-bindings/keypad/index.html) samples each pin every 10 ms with debounce threshold 3. The first 500 ms after initialization suppresses new presses. A press emits one USB report followed by release. Another down event on a held key is ignored until release.

The buttons send keypad digits, keypad multiply for star, keypad divide for hash, keypad Enter for green, and Backspace for red. The Linux Ahoy input driver maps these to telephone events. Other applications may display different characters. Backspace may erase text.

If no key arrives, check a known data cable, the correct UF2 and the paths on the drive. Check the CircuitPython console for a missing module. If several keys fail together, inspect the common ground. If a single key misbehaves, disconnect and inspect its specific wire, switch and solder joint.
