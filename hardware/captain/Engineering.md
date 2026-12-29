# Captain R2 bench notes

Start with the [build book](Build-book.pdf). These notes cover mechanical assumptions and ways to change the fit. Dimensions are in millimetres. All tests so far are digital.

## Check your stack

Fox's notes provide estimated HAT positions and heights. The [Pi 3B mechanical drawing](https://pip-assets.raspberrypi.com/categories/520-raspberry-pi-3-model-b/documents/RP-008335-DS-1-raspberry-pi-3-b-mechanical-drawing.pdf) supplies the board and mounting datums. Check the [Seeed V2 guide](https://wiki.seeedstudio.com/respeaker_2_mics_pi_hat_raspberry_v2/) and [schematic, sheets 3 and 4](https://files.seeedstudio.com/wiki/ReSpeaker_2_Mics_Pi_HAT/202004059_ReSpeaker-2-Mics-Pi-HAT-V2.0_SCH_PDF_241121.pdf) against your actual parts.

- Face the keypad. X increases right, Y away, Z upward. The hull bottom is Z0. The Pi's front left corner is (−52.5,115). Its 85 × 56 board rests at Z9.4 on 5 mm posts above the 4.4 mm floor. Screw centers are X ±29, Y 118.5 and 167.5. Use only the Pi's micro-USB power input. Leave the HAT power port empty. Check the [Pi supply rating](https://www.raspberrypi.com/documentation/computers/sbcs.html).
- Estimated HAT top Z24.3. Mic centers near X −29.9 and 30 at Y123.4. Check both Ø5.6 openings and the lights with the paper template. Punch the eye holes out of the decals and leave the smile open. K1 is intentionally covered. Access K1, the SD and auxiliary port by removing the cover with power disconnected. Normal calls use USB keys.
- Ceiling Z40.6 in the center. Measure from the Pi underside to the actual highest plugged-in feature, including any heatsink, and allow 2 mm headroom. Rear jack notch X −34.3 to −12.7 up to Z36.8. Power/HDMI notch X −11 to +33 up to Z20.5. Test J5 before closing. The right-angle #1700 boot is unmeasured. If it fouls another component, use a slim straight stereo TRS pigtail. The illustration shows a color option. The straight plug gauge cannot establish right-angle fit.
- USB/LAN are recessed on the left. Attach large plugs with the case open. Use the bare [Pico, drawing p. 4](https://pip-assets.raspberrypi.com/categories/610-raspberry-pi-pico/documents/RP-008308-DS-1-pico-product-brief.pdf) without pin headers. It measures 51 × 21 with a 47 × 11.4 hole grid. Its Micro-B plug body should start outboard of X −64.5 to clear the mounting posts in this model. Check the plug reaches fully and heads clear the USB shell and solder. Never bend either board to match the holes.

**Buy small heads for the Pico.** Its 11.4 mm mounting row spacing around an 8 mm connector leaves 1.7 mm from each hole center to the connector envelope. A [3.2 × 1.3 mm head on an M2 × 5 screw](https://www.icshop.com.tw/en/products/368011300342) leaves just 0.10 mm nominal side clearance at the USB end. Measure both screw and socket. Check the drive bit fits too. Any contact with a connector, trace or solder is a stop. Outside this size range, use a different fastener. Never force the board or let the screw bend the USB shell.

## Fit the printer

Print [first_plate.3mf](print/00_start/first_plate.3mf) once, using 0.15 mm layers and the production material. Disable rearrangement. Mark the caps L/M/R as they come off the bed. With strip notch left and pilots near you, the tight column is left. Insert switches from the flat side so the clips engage in the larger rear recess. Try M first. Choose each of the five fits independently.

| Coupon | Switch square | Socket enlargement | M2 pilot | M2.5 pilot | M3 pilot |
|---|---:|---:|---:|---:|---:|
| L | 14.00 | 0.02 | 1.55 | 2.00 | 2.40 |
| M, supplied | 14.15 | 0.12 | 1.65 | 2.10 | 2.50 |
| R | 14.30 | 0.22 | 1.75 | 2.20 | 2.60 |

Keep the terminal pair on the receiver side of the switch center as viewed from above. Follow the **recommended PCB layout** at the bottom of the switch drawing. The smaller drawing of the switch at the top is turned 90 degrees relative to that layout. Point the notch on the underside rim of each printed cap toward the receiver. The short hook cap has a through notch. In this orientation the nominal vertical bar of the cross is 1.10 wide and the horizontal bar is 1.30 thick before fit compensation. The inside roof clears the central boss by 0.60 vertically on each visible key. Use the same orientation for the coupons with the metal pins on the notch side of the cap. Check the switch itself before pressing.

The socket offset adds to the total 4.00 span and 1.10/1.30 arms, from the [Kailh drawing, sheet 1](https://cdn-shop.adafruit.com/product-files/4952/4952_CPG1511F01S04-1-BOX_Red.pdf). The Ø5.52 post enters 3.15 into the shroud. Check full travel and retention. If the round post rubs, changing the cross alone will not help. Adjust the post diameter or buy compatible full-height caps. Avoid glue. Choc and optical switches use different mechanics.

The switch shoulders are 1.5 thick with 18.6 mm backside relief. The 3.4 mm plate has four Ø3.05 clearances. The cover provides about 2.6 mm screw engagement for M2.5 × 6. Hull screws engage about 5.6. Tap the empty parts and check depth before use. Remove chips and first-layer flare. Secure feet to solid areas. Check the actual 134 mm center distance between the cups against the seats. The Ø57.8 discs have 0.85 radial clearance at each guard. Lift by the base when moving.

### Refit example

Use the five letters in table order. MRMMM keeps the middle switch, opens the cross one step and leaves the pilots alone. Run these PowerShell commands in the captain folder. Use a fresh output folder to preserve the originals. Do not scale the Pi pattern to adjust a key.

~~~powershell
py -3.11 -m venv .venv
.venv\Scripts\python.exe -m pip install -r src\requirements.txt
.venv\Scripts\python.exe src\captain.py --fit MRMMM --out ..\captain-refit
.venv\Scripts\python.exe src\fit.py ..\captain-refit\.work --package ..\captain-refit
~~~

The calibration strip keeps its reference sizes after refitting. Print just one production key to verify the new setting before printing the full batch.

## Switches

Use [Artwork.pdf page 4](Artwork.pdf#page=4) as a mirrored bench map. The dark lines show which pins share ground. Dress the actual wires around the fasteners. Check physical pin numbers against the [official Pico diagram](https://datasheets.raspberrypi.com/pico/Pico-R3-A4-Pinout.pdf). Use only Pico GP pins for the harness. The Pi header stays dedicated to the sound board. Solder one terminal of each normally open direct switch to its input. Join all other terminals to Pico GND, for example physical pin 3. No supply wire. Insulate every joint. Test with a meter before connecting USB. Leave slack to open the cover.

| Top view | Pico GPIO | Linux action |
|---|---|---|
| 1 2 3 | GP2 GP3 GP4 | Keypad 1 2 3 |
| 4 5 6 | GP5 GP6 GP7 | Keypad 4 5 6 |
| 7 8 9 | GP8 GP9 GP10 | Keypad 7 8 9 |
| Star 0 Hash | GP11 GP12 GP13 | Keypad multiply, 0, slash |
| Answer, End | GP14, GP15 | Keypad Enter, Backspace |
| Cradle | GP16 | Release sends Enter, press sends Backspace if enabled |

For the [419 membrane](https://cdn-learn.adafruit.com/assets/assets/000/089/977/medium800/raspberry_pi_PID419_Pinout.jpg?1585342767), pins 1–4 are rows on GP2–5 and 5–7 are columns on GP6–8. **None of those seven wires goes to ground.** Feed the tail down through the 28 × 7.5 slot before adhering the pad. Secure the connector and allow a gentle bend. Use one key at a time. MATRIX = True enables the one-second # hold for hang-up.

Use [stable CircuitPython for Pico](https://circuitpython.org/board/raspberry_pi_pico/), its matching [Adafruit HID bundle](https://circuitpython.org/libraries) and [our code.py](keypad/code.py). The repo example has a different hook polarity and pin map. The first 400 ms suppress startup events. The receiver closes a normally open switch when docked. With HOOK enabled, keys other than End are suppressed while docked. Test in an empty editor on a separate host with Num Lock on. If return is unreliable, disable HOOK and use the manual keys. The Pi interprets slash as #. See the [Linux key table](https://github.com/Fox-Hill-AI/ahoy/blob/9c56c277f9d4246d90c241d589b695f40ba60c9a/internal/hat/keys_linux.go) and [call logic](https://github.com/Fox-Hill-AI/ahoy/blob/9c56c277f9d4246d90c241d589b695f40ba60c9a/internal/hat/keys.go).

## Handset and sound

- **Listen on the left.** Meter tip, ring and sleeve on the unplugged TRS lead. Wire tip through 330 ohms to the [28 mm PUI driver's](https://api.puiaudio.com/filename/AS02832MR-2-R.pdf) positive pad, sleeve to negative, ring insulated separately. Never bridge channels. Use J5 HEADSET. Leave J2 SPEAKER empty. The host [duplicates mono playback](https://github.com/Fox-Hill-AI/ahoy/blob/9c56c277f9d4246d90c241d589b695f40ba60c9a/internal/hat/form.go). Talk near the base. The cable carries no microphone signal.
- **Protect the driver.** Point its solder pads toward the exit and cone toward the grille. The recess is Ø29. The rear retaining ring lands 6.2 above the mounting surface. Start with a thin annular gasket around 0.6 compressed. Measure the remaining space above the rear rim. The 4.4 overall driver height includes the magnet. The rim is shallower. Add insulating foam only where the retaining ring bears. Keep pads, ports and diaphragm clear. Reject rattling or a bowed disc.
- **Protect the cord.** Restrain the insulated resistor outside the retaining ring between posts. Fit a jacket stop larger than the 4.8 × 5.2 exit, ease edges and tug-test the jacket. Ensure the joints see no strain. Recesses for the six screw heads are Ø6.15 × 2.4. Reject any projecting heads.
- **Check output.** The resistor is a starting experiment. A resistive model gives roughly −21 dB voltage attenuation from 32/(330+32). This cannot establish an acoustic limit. Set volume = 1 in the existing hat.txt before power-up and verify it took effect. Keep the experimental receiver off ears until speech, ring and startup sounds have been checked with calibrated equipment. Never turn it up to compensate for a quiet docked ringer. Use working headphones for the initial call.
- **Test the hook.** The right seat supports the star cover 9.6 above the face. A 2.4 cap atop the nominal 10 mm free slider projects 12.4. Target compression is 2.8, between the cited 1.8 ± 0.3 actuation and 3.6 ± 0.3 full travel. The 129 g handset plastic estimate gives no assurance it will operate the switch. Weight distribution and cable tension matter. Test at least 20 slow and quick returns with a meter. Require a stable change each way, no bottoming and no additional force. If it misses, disable pickup. Avoid loose ballast.

## Rebuild

The [STEP assembly](cad/captain.step) contains printable solids in working position. The separate meshes are in bed orientation. Reference electronics, wire, feet, stickers and ink are for illustration. After the Python setup above, these commands rebuild nominal outputs in place. Use --out as above to keep the originals separate.

~~~powershell
.venv\Scripts\python.exe src\captain.py
.venv\Scripts\python.exe src\fit.py .work
.venv\Scripts\python.exe src\fixtures.py .work
.venv\Scripts\python.exe -B src\test_keys.py
.venv\Scripts\python.exe -m pip install --no-deps adafruit-circuitpython-hid==6.1.10
.venv\Scripts\python.exe -B src\test_hid.py
.venv\Scripts\python.exe src\slice.py "C:\path\to\prusa-slicer-console.exe"
.venv\Scripts\python.exe src\printmap.py
~~~

The optional studio and viewer rebuild uses the bundled Figtree font from Ahoy’s web/app/fonts and its OFL notice. Pass a different font directory after .work for pack_view.py and book.py if needed. Tested with the following versions.

~~~powershell
.venv\Scripts\python.exe -m pip install bpy==4.5.18 reportlab==5.2.0 fonttools==4.69.1 brotli==1.2.1 imageio-ffmpeg==0.8.2
npm install --no-save --no-package-lock three@0.188.0 esbuild@0.28.2
.venv\Scripts\python.exe src\options.py .work
.venv\Scripts\python.exe src\pack_view.py .work
$shots = @('hero reef 2140 52','hero sunrise 1650 36','top moon 1490 30','exploded reef 1500 40','under reef 1320 24','rear reef 1480 24','parts reef 1460 26','paper reef 1240 25','film reef 1240 25')
foreach ($shot in $shots) {
    $fields = $shot.Split(' ')
    .venv\Scripts\python.exe src\studio.py .work @fields
}
.venv\Scripts\python.exe src\book.py .work
.venv\Scripts\python.exe src\motion.py .work motion reef 1080 18
Copy-Item .work\hero-reef.png views\Reef.png
Copy-Item .work\hero-sunrise.png views\Mango.png
Copy-Item .work\top-moon.png views\Moon.png
Copy-Item .work\paper-reef.png views\Crew.png
Copy-Item .work\exploded-reef.png views\Exploded.png
~~~

The viewer and the PDF share the symbol geometry in options.py. Custom drawings are kept locally in memory and applied to display surfaces. The video shows an illustrative assembly order. Its audio track is intentionally absent. For a preview render, add frame numbers in the range 0–239 after the final sample count. The video expects the static fonts from the book step. The renderer uses OptiX on a supported GPU and falls back to CPU rendering otherwise.

## Evidence and limits

- [Geometry](checks/solids.json) covers the CAD solids and exported meshes. Each single part has one watertight, consistently wound positive-volume body. The grouped plates were independently read and checked for overlaps. STEP re-import yielded 23 valid solids with combined 512.22 cm³ volume before infill.
- [Fit](checks/fit.json) tests assembly meshes with bounding boxes and solid intersections at a 0.001 mm³ reporting threshold. The 7,072 comparisons include broad-phase rejections, four key depressions per visible key and six lift positions. They omit screws, moving switch internals, wiring, solder, real plug contours, cable flex, tolerance stacks, forces and wear. The electronics use simplified envelopes including a slider travel well. Purchased keypad options show illustrative size references. The tight, middle and loose calibration presets were separately regenerated and checked.
- [Fasteners and stems](checks/fixtures.json) independently check the nominal assembled meshes. Head cylinders, full-size through-hole gauges, reduced thread-core probes, 60 mm straight driver approaches, the four feet and a USB plug box cleared. Driver access assumes the cover is off when mounting the Pi and Pico, and the handset is separate when fitting cups. The check caught interference at both rear perch screws. The revised pair is at X ±59 and Y181. A 3.8 mm Pico head deliberately failed the USB check. All 15 nominal key sockets admitted the drawing's maximum-material cross gauge and rejected the same nominal pattern turned 90 degrees. This test omits the moving shroud, threads, head tolerances, electrical clearance and solder. Test real parts.
- [Slicing](checks/slices.json) used PrusaSlicer 2.9.8 with 1.27 g/cm³ density and generic geometry settings. Only nominal files were sliced. No printer-ready G-code is provided. Supply your machine's own profile, temperature and speed. Check clearance, thermal behavior, adhesion and strength on the real build.
- [Five logic tests](src/test_keys.py) include one host source check that skips outside the repo. [Three report tests](src/test_hid.py) run the firmware loop with simulated pins, Adafruit HID 6.1.10 and an in-memory receiver. No real USB signaling, GPIO activity or connected call is implied. Local Chrome was used to exercise the viewer and review desktop and mobile-width layouts. The designer's test PDF contained 12 squares each at 11, 13 and 15 mm and 18 at 17 mm for the cards. The 50 mm scale line measured 50.006 mm digitally. Check physical scaling on paper.

Reviewed archive Ahoy-R1.zip SHA-256 983fedb5d5a1c0ef8331ea2e99e69d5ca2ac81c07cca359e5ee6f6d5fb94e31b. The input remains unchanged.
