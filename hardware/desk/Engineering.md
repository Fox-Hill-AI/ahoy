# Ahoy Desk R3 · Fit and bench notes

[Start here](README.md) · [Assembly sequence](Build.pdf) · [1:1 patterns](Templates.pdf) · [Print routes](Print-map.csv) · [Parts](Parts.csv)

## What is fixed and what to measure

The target comes from the Fox R1 build notes and the Ahoy checkout at `9c56c277f9d4246d90c241d589b695f40ba60c9a`. The R1 photos of the specific unit were not in that archive. Dimensions below are in millimeters. The only physical fit evidence will come from your bench.

| Reference | What the design uses | Check on your unit |
|---|---|---|
| [Pi 3 Model B V1.2 drawing](https://pip-assets.raspberrypi.com/categories/520-raspberry-pi-3-model-b/documents/RP-008335-DS-1-raspberry-pi-3-b-mechanical-drawing.pdf) | Board 85 × 56, mounting rectangle 58 × 49. GPIO edge nearest you, USB left, power away. | Remove the loose case. Check card, cooler, connector shells, board thickness and solder clearances. |
| [Seeed revision guide](https://wiki.seeedstudio.com/how-to-distinguish-respeaker_2-mics_pi_hat-hardware-revisions/) and [V2 setup](https://wiki.seeedstudio.com/respeaker_2_mics_pi_hat_raspberry_v2/) | 65 × 30 V2.0 board with TLV320AIC3104. Positions combine R1 estimates and a check against Seeed's revision image. | Use the four-hole paper drawing and test saddle. The photograph is oblique. K1, mic ports, LEDs and connector bodies are approximate. |
| [FIT0502 listing](https://www.dfrobot.com/product-1506.html) and [speaker drawing](https://raw.githubusercontent.com/Arduinolibrary/DFRobot_Stereo_Enclosed_Speaker/master/3070_8R3W.pdf) | Conservative 70.2 × 31.2 × 16 box. Four holes at 24 × 63.3, nominal Ø3.0, ears 3.7 thick. | Listing gives 63, drawing 63.6, depth also varies. Measure both pitches, ear thickness, screw holes, lead exit, plug and actual diaphragm position. |
| [Kailh switch drawing](https://cdn-shop.adafruit.com/product-files/4952/4952_CPG1511F01S04-1-BOX_Red.pdf) | Grid MX targets full-height BOX Red CPG1511F01S04. | Fit a real switch in the sample, then press and release a sample cap through full travel. |

Face up, the Pi front left corner is X0 Y0. Z0 is the open rim. X increases right, Y away, Z up. Board support planes are Z9.60 and Z22.90. The Pi bottom is Z8.00. Power is near X74.4. The HAT runs along the near edge, X20 to X85 and Y0 to Y30. If a dimension differs, do not scale the entire case.

## First_fit plate

Use `print/04_one_job/First_fit.3mf` or the separate button and speaker samples in `print/00_test`. Face-down print orientation is already encoded. The test saddle reproduces the mounting stack but omits the outer walls. Use it loose on a clean, nonconductive work surface with the power disconnected. Wear eye protection for cutting and tapping, and keep chips away from electronics.

1. Confirm V2.0, set up Wi-Fi and test the existing working Pi and headphones on HAT J5. Leave the working card intact. Shut down, disconnect power and unplug J5. For a speakerphone the HAT stays fully seated on its header.
2. Measure **G**, the clear distance from the Pi upper surface to the underside of the HAT. Two insulating tubes surround the shared front screw shanks in that gap. The current model uses **11.70**. A tube cut longer than the real gap can lift the HAT. A short one can let it bend. Measure **H**, the height of the unpressed button above the HAT PCB. The model uses **5.10**. Both PCBs are assumed 1.60. A different thickness needs a datum edit.
3. The two mic bores are Ø4.85 near (23.4, 9.1) and (81.65, 9.1). The short shrouds stop at Z27.4. Check the [top-ported microphone packages](https://files.seeedstudio.com/products/107990055/MicSpecification.pdf), adjacent joints and header pins. Do not put adhesive over a port. The light window is 14.8 × 5 at (52.5, 12.2). A frosted, nonconductive scrap up to 0.3 thick behind it is optional. Keep it clear of the spring and light path.
4. The leaf is 12 wide and 2.10 thick, with a 0.95 perimeter gap. Check free movement before mounting. The crossbar should have **1.30 clearance** to the tip at rest. Check the bridge for sag. With a generic 0.2 mm slicing profile, seven overhang paths crossed about 14.9 mm at Z3.6 in the test. Verify your own preview. Discard a fused or cracked test.
5. The peg over K1 centers on (69.3, 12.5). Its end is Z29.35 before the soft dot. Use a firmly bonded Ø5 silicone dot with measured thickness **D** including adhesive. Nominal **1.10** leaves a **0.25** rest gap. For the two 1.6 PCBs, adjust the tip with `--nose = 11.20 + G + H + D + 0.25`. A **larger** Z shortens the peg. Rebuild with both `--gap` and `--nose` if G changes. Check free return, one clean click from the receiver end, an unambiguous hold and no activation when moving the case. A jammed or preloaded control could call someone. Test without a live contact first.
6. Check the four speaker holes on the smaller frame. A 0.3 difference in long pitch is 0.15 per side when centered. It consumes most of a 3 mm hole’s clearance on an M2.5 screw. Refit `--pitch` if necessary. Test the actual flange, screw heads, lead and opening. Never force the frame or stretch the box to line up.

## Printing and closing

Use PETG as the trial material. The flexure has no demonstrated cycle life. Slice 3MF or its STL alternative at 100% with a 0.4 mm nozzle, 0.20 mm layers, four perimeters, five top and bottom layers and 22% gyroid. Use 0.15 mm for cap plates. The underside of the button stop is a short bridge. Check it in preview. Avoid supports inside the spring, bores or sockets. Use plate adhesion and cooling appropriate to the material, surface and printer. Check your actual printable margins before enabling any brim. Print grouped objects **by layer**. No machine G-code is supplied.

The [full Band plate](print/04_one_job/Band_full.3mf) is a convenience layout. It duplicates the two standalone prints. It will give both parts the same color on a single spool. The darker back in the render is a finish option. Each STEP has the same assembly origin, so import the case and its matching back in place. For a bought or cut 2 mm insulating sheet use the PDF or the matching `art/*_back.svg` at 1:1, outside view. Cut paths are stroke centerlines without kerf compensation. Dashed circles on the paper pattern are adhesive feet, not bores. Cover the underside before handling. Four Ø10 × 4 feet lift the case above the screw heads.

Prepare the empty shell with a hand tap and depth stop. Use a controlled bottoming tap for blind holes. The depth below is the maximum designed pilot, including the tap lead. Leave clearance at the bottom. Confirm an undersized FDM hole with a gauge, then clear only the needed diameter and depth. A screw should engage cleanly without bottoming. No powered drivers. The Ø2.10 pilots take M2.5 × 0.45. Use [DIN 912 M2.5 socket caps](https://www.spaldingfasteners.co.uk/PARENT348) with 2 mm hex drive, nominal Ø4.5 × 2.5 heads. Check that no metal contacts circuitry beyond the mounting pads.

| Location | Count and under-head length | Grip | Engagement | Blind pilot depth |
|---|---|---:|---:|---:|
| Pi near GPIO, through Pi + tube + HAT | 2 × M2.5 × 20 | 14.9 | 5.1 | 7.6 |
| Pi rear, power edge | 2 × M2.5 × 6 | 1.6 | 4.4 | 7.6 |
| Speaker ears | 4 × M2.5 × 8 | 4.1 | 3.9 | 5.0 |
| Back | 4 × M2.5 × 6 | 2 | 4.0 | 7.6 |
| Pico on either Grid, Ø1.65 pilots | 4 × M2 × 5 | 1 | 4.0 | 6.4 |

**Speaker pilots end only 0.8 below the face.** Check screw penetration with the actual ear and compressed pad thickness. A thinner flange may require a shorter screw. Install the speaker first with the driver facing the grille. Fit a thin 0.4 compressed isolator between each ear and its boss. The foam ring contacts the fixed rim, 3 mm compressed. The suggested opening is 47 × 28.3. Adapt it to clear the offset cone, port and every active hole. Keep the loose cable and the feet clear of the vents. No acoustic seal or isolation performance is assumed.


## Audio, power and routing

Read sheet 4 of [Seeed's V2 schematic](https://files.seeedstudio.com/wiki/ReSpeaker_2_Mics_Pi_HAT/202004059_ReSpeaker-2-Mics-Pi-HAT-V2.0_SCH_PDF_241121.pdf). The [TPA2005D1](https://www.ti.com/product/TPA2005D1) bridge amplifier drives **J2 SPEAKER pin 1 SPK+ and pin 2 SPK−**. Connect the two terminals of one passive 8 ohm speaker across those two pins. **Never tie either lead to ground, another output or J5.** Do not use the Grove sockets. With power off verify polarity, contact spacing, insertion direction and retention on the board. Connector numbering is electrical. Do not infer it from a left or right view.

The drawing calls the header A2001WF-02A. The speaker is advertised with a [PH 2.0](https://www.jst-mfg.com/product/pdf/eng/ePH.pdf) plug. Mating is unproven. A shared pitch is insufficient evidence. Keep the factory plug if it fits and the connections match. Otherwise obtain a verified mating lead and have an experienced adult terminate and insulate it. Do not force the latch. The model tests a 9 mm wide plug envelope. A 13 mm wide boot interfered with the neighboring Grove model. A straight J5 headset plug hits a support, so headphones are for the open-board check only.

Connect J2 with power off **before** lowering the paired Pi and HAT. See page 7 of [Build.pdf](Build.pdf) for routes. The 42 cm lead will have slack. Make a loose, flat bundle behind the enclosed speaker. Secure the insulated jacket, provide strain relief and keep it off the cone, moving paddle, board underside, hot components and ventilation openings. The model checks a 4 mm lead corridor to a 52 × 28 × 8 space behind the speaker. It omits the actual strain relief, connector mating stroke, bending stiffness, cable exit and ties. Confirm all of them by hand.

Only power the Pi through its own micro-USB with the [appropriate Pi supply](https://www.raspberrypi.com/documentation/computers/sbcs.html). Leave HAT J1 unused. Keep the Pi shut down and unplugged while working. The standard rear port is 16 × 18.2. The modeled boot envelope is 13.3 wide by 10.9 high. The socket sits recessed so check cable reach and allow movement without pulling the connector.

## First call and acceptance

1. With a known working Ahoy installation and headphones on the open setup, verify the microphones, both directions of audio and button presses. Configure a consenting test peer in the Helm. Shut down and disconnect before fitting the speaker.
2. Set `volume = 1` in `hat.txt` for the first powered test. This is a starting control setting. It does not specify sound pressure. Use the speaker on a desk away from ears. Test J2 on the open bench before committing filament. A successful headphone call cannot prove the speaker path. If J2 is silent, shut down, check compatibility and inspect the V2 driver, mixer and wiring. Do not improvise a connection to the headphone output.
3. After closure, check the idle switch, light visibility, ring, answer, end, messages, Wi-Fi reconnection and power cable. Test quick taps, pauses and holds on an isolated test crew. Repeatedly release the leaf from the end and center. A missed, doubled or stuck action needs correction. Watch for cracks, whitening and drift.
4. Test at quiet desk levels with the remote device in another room. Listen for echo in both directions, silence, clipping, rattle, speech cutouts and simultaneous speech. Compare the bare board to the closed case at the same setting. Stop for feedback or uncomfortable output. Validate measured sound level before independent use. No claim of acoustic certification.
5. With the cover and feet installed, observe temperature and power status at idle and during a sustained test call. Check for warnings, throttling, undervoltage, hot surfaces or loose parts. Stop for abnormal heat or power behavior. The closed case still needs thermal, mechanical, cable, impact, age-grading and product safety review before a sellable kit. This phone is unsuitable as the only means of making an emergency call.

The existing [HAT state machine](https://github.com/Fox-Hill-AI/ahoy/blob/9c56c277f9d4246d90c241d589b695f40ba60c9a/internal/hat/hat.go) counts up to nine taps. It waits 800 ms after the last release. Hold for 1,200 ms while idle for messages once paired. A tap while ringing answers. During a call it hangs up. There is a 1,500 ms safeguard after a missed ring. In initial setup, holding starts a sound check. The [lights](https://github.com/Fox-Hill-AI/ahoy/blob/9c56c277f9d4246d90c241d589b695f40ba60c9a/internal/hat/lights.go) show one to three white, then orange, then pink dots for counts. The demo shortens call setup and uses static indications for ringing and speech. It is an interaction sample.

## Optional Grid keypad

Only Grid needs a [bare Pico RP2040](https://www.adafruit.com/product/4864) and USB data cable. Insert switches or the membrane first. Install the speaker, Pico, then the Pi stack. Use the shared Grid back. The Pico components face the back panel. Its USB and the Pi's exposed USB face left. Fit a short, secured external USB-A to Micro-B loop only after testing the Pico on a computer. Keep it unplugged from the computer when connected to the Pi. No direct power or GPIO connection between boards.

- **Mechanical.** Use `grid_mx`. Check `mx_test` with the notch at left. The squares are 14.00, 14.15 and 14.30 left to right. Try the 14.15 default first. Aim for firm latch engagement through the 1.50 plate and no rocking. Caps are 20.4 on 23 pitch. The underside notch points toward the power edge. Print `stem_test` as arranged and mark L, M and R before lifting. The asymmetric socket adds 0.02, 0.12 or 0.22 total to the 4.00 span and 1.10/1.30 cross arms. Select a snug fit without forcing the stem. The default `all_12` set is M. Paint the recessed digits. Check a complete press and return. The Ø5.52 boss enters the well 3.15. A boss rubbing the shroud needs a diameter change or purchased caps. Avoid glue. For [Adafruit 5039](https://www.adafruit.com/product/5039), check one real cap and a single paper insert first. The viewer shows the printed set.
- **Wire the mechanical keys.** Leave `MATRIX = False`. Connect one terminal of each normally open switch to Pico GND and the other to a separate GPIO. In front-view row order, `1 2 3` use GP2–4, `4 5 6` GP5–7, `7 8 9` GP8–10 and `* 0 #` GP11–13. The underside is reversed. Label and meter each line. Insulate joints and ensure clearance under the Pico.
- **Adhesive.** Use `grid_film` with [Adafruit 419](https://www.adafruit.com/product/419), 70 × 77. Verify its 85 mm tail and connector pass through the 24.8 × 6.9 slot. Smooth sharp edges. Leave the flex a gentle radius and secure its mate. Set `MATRIX = True`. Rows top to bottom are GP2–5. Columns left to right are GP6–8. Confirm each line by continuity. No matrix wire goes to power or ground. Press one key at a time. Short # sends hash on release, one-second hold sends Backspace.
- **Controller.** Use [CircuitPython for the original Pico](https://circuitpython.org/board/raspberry_pi_pico/) and the matching [library bundle](https://circuitpython.org/libraries). Add `adafruit_hid` to `CIRCUITPY/lib`. Copy [keypad/code.py](keypad/code.py) to `CIRCUITPY/code.py`. Test the twelve events, releases and boot guard in a harmless key event viewer. Ahoy translates numeric keypad multiply and divide to star and hash. A text editor may show different symbols. GP14–16 are unused. Both versions use the HAT paddle for calls.


## Adjust the fit or reproduce the files

The [CAD source](src/desk.py) uses CadQuery in millimeters. The mesh export flips the face down and moves the print to the bed. Use the STEP set for editing, the oriented 3MF set for slicing. Each custom `--out` must be a fresh directory. In a separate working copy with CPython 3.11 and the [pinned CAD dependencies](src/requirements.txt), run the following PowerShell commands from the Desk folder. Substitute your measurements. These example numbers assume a measured G of 11.2, H of 5.1 and D of 1.1.

```powershell
python -m pip install -r src/requirements.txt
python src/desk.py .fit-work tests band --gap 11.2 --nose 28.85 --pitch 63.0 --out my-band
python src/desk.py .grid-work grid_mx --stem 0.22 --mx 14.30 --out my-grid
```

Choose targets `tests`, `band`, `orbit`, `grid_mx` or `grid_film`. Both Grid targets generate the shared back. Omit targets to regenerate all. `--short-mic` omits the two internal mic shrouds for a controlled comparison. `--ports` exposes the USB bank, Ethernet and HDMI. Both options require `--out`. The STEP and print geometry update together. For different X/Y positions or a different Pi revision, change the datums and component envelopes, recheck the graphics and repeat the fit trials. Existing checks and art apply to the shipped geometry only.

### Build the nominal release

Use a scratch checkout. The following commands rewrite the generated files in this folder. [Additional packages](src/extras.txt) supply lettering, reports, the optional Grid tests and Blender rendering. Put the desired PrusaSlicer console executable on PATH. `src/slice.py` uses a generic 220 × 220 bed and discards temporary G-code. A Node installation with three 0.188.0 and esbuild 0.28.2 is for rebuilding the viewer only.

```powershell
python -m pip install -r src/extras.txt
python src/desk.py .work
python src/assemblies.py .work
python src/badges.py .work
python src/verify.py .work
python src/gauges.py .work
python src/diagrams.py .work
python src/slice.py prusa-slicer-console.exe
python src/parts.py
python src/test_keys.py
python src/test_hid.py
npm install --no-save --package-lock=false three@0.188.0 esbuild@0.28.2
python src/pack.py .work
python src/render.py .work
python src/book.py .work
```

The renderer uses bpy 4.5 and falls back to CPU where supported. The book can reuse the included PNGs. The 3D viewer bundles Three.js and Figtree with their licenses. It makes no service calls. The color graphics come from [badges.py](src/badges.py). Use transfer vinyl or apply the individual labels. Print white details on opaque stock or paint them. Do not bridge a moving gap with a continuous label.

### What the checks establish

- [CAD exports](checks/geometry.json) and [assembly checks](checks/assembly.json) cover single-body cases and backs, valid reimported STEP solids, 3MF readback, matching STLs, fit envelopes, sampled vertical loading, screw and bit paths, terminal access, wire room and up to 3.9 mm of nominal key travel. Intentionally covered ports and obstructed plug probes are recorded. The interference threshold is 0.001 cubic mm. Comparisons include bounding-box rejections. These simplified models do not represent every solder joint, full cable loom or real insertion force.
- [Mesh measurements](checks/gauges.json) check Z heights, gaps and pilot depths. [Graphic and foam checks](checks/patterns.json) measure the actual mesh sections. [Slicer report](checks/slices.json) covers 14 3MFs. The masses in [budgets.json](checks/budgets.json) reflect the selected routes. Actual times, volumes, surface, strength and heat depend on your machine.
- [28 Ahoy host tests](checks/host.txt) include simulated echo, ringing, lights and button behavior. [Seven optional Grid tests](checks/keypad.txt) use software pins and a memory sink with Adafruit HID and compare the Linux key map when run in the repo. None is physical USB or acoustic evidence.
- The two examples for adjusting the fit were exercised with additional targets and both ends of the socket range. Custom files need their own validation. The interactive preview was exercised locally in Chrome, including model and finish changes, tap timing, hold, incoming call, label print, exploded view and narrow screens.


For a smaller Band handoff, run `python src/start.py .work band-start` after the fonts and Band render exist. This creates a new directory with two print plates, a Band-only shopping column, a four-page guide with templates and the license notices. The [preview checks](checks/preview.json) record the local viewer test.
