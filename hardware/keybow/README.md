# Add a Keybow 2040 to your Pi phone

Keep your working Pi, ReSpeaker, headphones and Ahoy software. The keypad plugs into a USB port on the Pi. Load the included profile on the Keybow once. No separate Pico or hand wiring is needed. This keypad sits beside your Pi. The Grid R4 case takes a different keypad.

[Size check and key labels](Labels.pdf) · [Keybow profile](Keybow/code.py) · [Test keys and personalize labels](Bench.html)

## Parts for the 14-key layout

| Part | Quantity | Selection |
| --- | ---: | --- |
| [Keybow 2040 Bare, PIM567](https://thepihut.com/products/keybow-2040?variant=40247213818051) | 1 | £30 listed. Choose **Bare (No Switches/Keycaps)**. The board includes USB-C, an RP2040 and 16 hot-swap sockets. |
| [Kailh Speed Silver linear](https://mechanicalkeyboards.com/products/kailh-speed-silver-40g-linear) | 14 | Choose **Plate Mount SMD LED**, part CPG151101D212. Confirm the option and stock before ordering. Two spares are optional. |
| [Adafruit 5039 clear-top MX keycaps](https://www.adafruit.com/product/5039) | 2 packs of 10 | $4.95 per pack. Use 14 and keep six spares. Insert paper labels under the removable covers. |
| USB-A to USB-C data cable | 1 | Reuse one you have. A charge-only cable cannot carry the keystrokes. |

Prices checked 27 December 2026. Currency and delivery depend on your supplier. [Pimoroni](https://shop.pimoroni.com/en-us/products/keybow-2040) specifies MX-compatible switches with a recess underneath for the surface-mount LED. The linear switches help limit clicking near the microphones. The caps have an opaque base, so use the labels as the main cue. Test one switch and cap before fitting the rest.

With USB-C at the top, populate the three left columns and just the **bottom two positions** of the fourth column. Leave SW15 and SW14 empty. They are disabled in the profile. If you already own compatible switches and 1u caps, use those. The Keybow needs a different face opening from Grid R4. Its key spacing is too close for the wider R4 printed caps.

## Optional speaker

For hands-free testing, plug the [SparkFun Hamburger Mini Speaker, COM-14023](https://www.sparkfun.com/hamburger-mini-speaker.html) into the same 3.5 mm jack as the headphones. Listed at $7.95. It has its own amplifier and a rechargeable battery. The [speaker specification](https://cdn.sparkfun.com/datasheets/Components/General/hamburgerspeaker.pdf) gives Ø52 × 38 mm and about 1–2 hours of playback on a charge. This is a short test of hands-free calling. Check it still rings after sitting idle before depending on it for longer sessions.

The size sheet shows catalog footprints. The keys and grille are illustrative. Print at 100% and compare the 50 mm bar against a ruler. Treat the dimensions as a planning aid. Measure the actual parts and cable ends before designing a mount.

## Load the Keybow layout once

1. Use the original **Keybow 2040** and its [assembly instructions](https://shop.pimoroni.com/en-us/products/keybow-2040). This profile is specific to that board. Hold the USB connector at the top.
2. Connect to a computer with a data cable. Back up the contents of `CIRCUITPY`, especially its existing `code.py`, outside the drive. If the drive is missing, check your cable and the [Keybow 2040 CircuitPython page](https://circuitpython.org/board/pimoroni_keybow2040/). Use a standard board build with USB keyboard enabled.
3. Copy **only** [Keybow/code.py](Keybow/code.py) to `CIRCUITPY/code.py`. Leave the existing `lib` folder alone. Wait for the copy and reload to finish. The inputs use built-in CircuitPython modules. If the optional factory IS31FL3731 library is available, the program also lights the keys. Static colors identify functions. They cannot indicate call state.
4. Open [Bench.html](Bench.html) and keep that tab in front. Select **Keybow in order**. Follow the highlighted keys. The two unused keys should produce no event. Browser tests can see codes from any keyboard. A key sent to another program may type or erase text. **Print labels** lets you rename nine contacts locally. Print at 100% and try one paper insert before doing the rest. Contact assignment happens separately in Ahoy Helm.
5. Eject the drive and move the pad to the Pi. To undo the change, reconnect it to a computer and restore the original `code.py`.

```text
           USB-C
     1    2    3    —
     4    5    6    —
     7    8    9   CALL
     *    0    #   END
```

The [map](Map.csv) lists the USB codes. The [PMK guide](https://github.com/pimoroni/pmk-circuitpython) documents physical switch order. Star sends keypad multiply. Hash sends keypad divide. Call sends keypad Enter. End sends Backspace.

## Make a call

1. Open **Settings → Manage home phone** on a paired captain’s phone. Check who has key **1**. With headphones plugged in, press **1** to call that person. Press **End** to hang up. The square **Call** and **End** keys are at the bottom right.
2. Charge the speaker. Remove the headphones and connect the speaker to that same jack. Set the speaker to quiet and keep it on the desk away from the HAT microphones. Leave all Pi and HAT software settings alone for this first comparison.
3. Have your test contact call from another room. Confirm the ring is audible. Answer with Call or a digit and hang up with End. Try talking at the same time. If the other person hears their own voice, move the speaker farther away and turn it down. Check whether key taps are distracting. Keep another way to contact emergency services.

## Small internal speaker for a future print

The [DFRobot FIT0502](https://www.dfrobot.com/product-1506.html) in Grid R4 is a **different** kind of speaker. Its passive 8 Ω driver is intended for the amplified two-pin J2 connection in the [HAT V2.0 schematic, sheet 4](https://files.seeedstudio.com/wiki/ReSpeaker_2_Mics_Pi_HAT/202004059_ReSpeaker-2-Mics-Pi-HAT-V2.0_SCH_PDF_241121.pdf#page=4). The working headphone jack establishes audio on a separate output. Confirm actual connector fit and polarity with power disconnected and check J2 playback before relying on that route. Never connect either J2 terminal to ground. Keep the SparkFun unit on the 3.5 mm jack.

## Verification

Reference software commit `9c56c277f9d4246d90c241d589b695f40ba60c9a`. The switch-to-USB profile matches all fourteen codes from Grid R4 and the corresponding Ahoy [Linux input table](https://github.com/Fox-Hill-AI/ahoy/blob/9c56c277f9d4246d90c241d589b695f40ba60c9a/internal/hat/keys_linux.go). The profile has seven host tests with simulated pins and a USB report sink. Run `python -I -S -B Checks/test_profile.py`. The offline browser check in `Checks/test_bench.py` needs Playwright, local Chrome, PyMuPDF and a scratch path as its first argument. The selected switches, keycaps, board and speaker have not been physically tested together on a Pi. USB enumeration, physical fit, ringing and call quality remain to be checked.

[License](LICENSE) · [Name policy](TRADEMARKS.md) · [Figtree font license](Figtree-OFL.txt)
