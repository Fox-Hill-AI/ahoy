# What we checked

[Grid R4](../README.md) · [How to reproduce](../src/README.md) · [Bench procedure](../Engineering.md#j2-and-first-call)

**Status on 27 December 2026** · This is a digital prototype. No printed sample, connected Pico, physical Raspberry Pi, speaker, microphone measurement or user test is represented here. Measurements in these files refer to the model unless explicitly labeled otherwise.

## Parts and assembly

| Record | What passed |
| --- | --- |
| [Geometry](geometry.json) | All 22 STL files contain a single closed volume with consistent winding. Each mesh volume is within 0.4% of its solid. |
| [Readback and assembly](assembly.json) | The 11 millimeter 3MFs contain 42 bodies across the different combinations. Each sits on the build plane. The 16 single-part STEP files reloaded as valid solids. |
| [Layout](layout.json) | The reference assembly reloaded with 158 valid solids. It includes simplified parts and plug gauges. Only the print folder is bed-oriented. |
| [Artwork](patterns.json) | The four face graphics clear the modeled openings. The projected gasket clears all eleven grille slots. |

The nominal interference check made 72,672 comparisons, including bounding-box rejects. No unexpected intersection over 0.001 mm³ was detected. Checks include four key travel distances through 3.9 mm, seven sample positions during vertical loading, terminal solder envelopes, sixteen fasteners, plug gauges, selected cable routes and space for audio cable slack. Intersections at intended interfaces, such as screw threads, use reduced test volumes or exclusions. The bought caps use only an 18 × 18 × 8 envelope at an assumed seated height.

This checks a set of static positions. Material flex, manufacturing tolerances, wire dressing, the hand-wired harness, insertion force, actual component profiles, plug bends and access for tools still matter. Try the gauges before committing to a shell.

## Slice and fit

[PrusaSlicer 2.9.8 report](slices.json) · [Which files to print](../Print-map.csv)

The 28 jobs cover every 3MF and every STL without a same-name 3MF. Each produced layers and extrusion with no flagged diagnostic. Generic test settings use a 220 mm square bed, a 0.4 mm nozzle, four perimeters, five top and bottom layers, 22% gyroid, no supports and PETG at 1.27 g/cm³. The supplied plates carry no printer profile. Use your printer and filament settings. No machine G-code is distributed.

At 0.15 mm including the first layer, sampled toolpaths at all fourteen switch lips reach 1.50 mm. Samples inside the fourteen engraved marks first close at Z0.75. The trial strip, 5 and answer cap together are estimated at 6.68 g. The case, back and all fourteen caps total 210.04 g. With all three recommended trials this reaches 232.86 g. The clear-cap route with trials uses 214.19 g. Time and mass estimates depend on the slicer profile.

## Keypad and software

- [Software record](software.json) lists the reference commit and the 28 passing top-level tests from `go test -mod=readonly -count=1 -v ./internal/hat` on Windows amd64. The Linux armv7 and arm64 builds of the test binary compiled with CGO disabled. Those targets were not run.
- The [pin map](../keypad/Pins.csv) matches all 14 key codes in `internal/hat/keys_linux.go` at that commit. Six isolated host tests exercise the included Pico program and Adafruit HID library with simulated events and a USB report sink. They cover all keys, startup suppression, repeat after release, a held number, an unknown input and separate call controls.
- [Browser checks](browser.json) exercised the local file with Chrome at widths from 320 to 1536 px. They cover key picking, ring and end behavior, edited labels, print dimensions on Letter and A4, finishes, inside views, key and pin lookup, an intentionally mismatched code for 5, a successful retry, duplicate suppression, the flat fallback, and no outbound network requests during those actions. Any keyboard emitting the expected codes can trigger the tester. Verify each position in order on the real device.
- A source-only regeneration produced identical print meshes and 3MF model XML. ZIP timestamps, STEP assembly identifiers, PDF metadata and rendered pixels can differ on regeneration.

## First physical checks

1. Verify the board revisions, connector orientation and quiet J2 playback on an open bench.
2. Fit one real switch in the [sample](../print/00_fit/try_a_key.3mf). Try 5 and answer. Check retention, travel and return. Confirm `GP6` appears as `Numpad5` with an actual Pico.
3. Check the two mounting gauges, real cable ends and speaker ears. Check press clearance over the boards, verify all 14 physical keys and close the cover without compression.
4. Test calls at low volume, then check for heat, echo, clipping, loss of speech and cord movement. Use the acceptance steps on [page 10](../Build.pdf#page=10) and record failures before changing parameters.
