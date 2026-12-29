# Ahoy Grid R4

**A desk speakerphone with a real telephone keypad.** Pick nine people, put each name on a number, and call a friend with one press. Feel for the dimples on 5. The two round keys are for answering and hanging up.

[Try the 3D phone](Grid.html) · [Build guide](Build.pdf) · [Parts](Parts.csv) · [Full-size patterns](Templates.pdf) · [Print checklist](Print-map.csv) · [Wiring](keypad/README.md) · [Engineering notes](Engineering.md)

![A cobalt Grid with ivory number keys, a vertical speaker grille and green and red call keys](views/Grid.png)

## The first hour

1. Open **[Grid.html](Grid.html)** in a current desktop browser after extracting the folder. Click a name, try a ring and answer it. The simulation stays local. **Name keys** changes the paper labels. Only the actual Ahoy Helm changes who receives a call.
2. Print [the first sheet](Templates.pdf) at 100%. Put it on your desk and check the 50 mm bar. Try the reach from 1 to 9. On sheet 2, compare your real plugs and cable bends with the plan.
3. Slice **[try_a_key.3mf](print/00_fit/try_a_key.3mf)**. Use 0.15 mm from layer one. Try a full-height Kailh BOX Red in the center hole, then try 5 and the round answer cap. The slicer estimates 6.68 g and about 58 minutes with the generic profile. Your printer will differ.
4. With a grown-up, wire 5 to a bare Pico. In **Test Pico**, look for `Numpad5`. Follow [the hookup guide](keypad/README.md) before connecting the other switches. With the whole pad wired, choose **Check in order** to look for swapped wires.

![The three fit openings, the 5 key and the underside of the round call cap](views/Fit.png)

## What to make

The target is the **Raspberry Pi 3 Model B V1.2 and Seeed ReSpeaker 2-Mics Pi HAT V2.0** from the earlier prototype notes. Check the revisions, card, cooler and cable ends on your unit. The Ahoy application stays independent of this hardware. A Pico presents the controls to the Pi as USB keys.

The body measures **153 × 144 × 41.6 mm**. Desk to key top is about 60 mm including the back and feet. The R3 Grid occupied 156 × 173 mm. Turning the Pi puts the data cable inside and reduces desk area by 18.4%. Only the power lead leaves the case. A single solid integrates the grille, switch mounts, light slot, microphone channels and posts. Four screws release the flat back.

Before the long print, check the [Pi stack](print/00_fit/pi_stack.3mf), [speaker](print/00_fit/speaker_pitch.3mf) and actual J2 audio output. The [build guide](Build.pdf) explains how to do this with the boards accessible.

| Part | File | Starting layers |
| --- | --- | --- |
| One housing | [shell.3mf](print/01_body/shell.3mf) | 0.15 mm, including first layer |
| Service cover | [back.3mf](print/01_body/back.3mf) or [cut sheet](art/back_cut.svg) | 0.20 mm or 2 mm insulating stock |
| Printed keycaps | [All fourteen](print/02_keys/all_14.3mf) | 0.15 mm |
| Clear-top route | [Two round controls](print/02_keys/actions.3mf) + 12 [Adafruit 5039](https://www.adafruit.com/product/5039) caps | 0.15 mm for the round pair |

Both builds use 14 identical full-height switches. Choose one cap row. The printed route comes to **$55.22** and clear tops **$64.74** on the [planning bill](Parts.csv). These are USD estimates assuming reuse of the Pi, HAT, supply, storage and tools. Hardware allowances and sample prints are included. Tax, delivery and buying full spools are extra.

[Hand wiring](keypad/Pins.csv) · [Complete reference STEP](cad/layout/Grid.step) · [Individual parts](cad/) · [Source and rebuild instructions](src/README.md) · [Validation record](checks/README.md)

![Cobalt, Carbon, Chalk and Orchid finishes for the same Grid design](views/Finishes.png)

[See Carbon on a desk](views/Carbon.png) · [Look inside](views/Inside.png) · [See the cap details](views/Keys.png) · [Exploded view](views/Exploded.png)

The desk scene shows the modeled case, cap shapes and spacing at scale. The colored marks are paint, label and LED illustrations. The shell has no printed-in electronics or lettering. The [Carbon face](art/face_Carbon.svg) and [Cobalt face](art/face_Cobalt.svg) artwork are optional.

## Before a real call

This is an adult-supervised prototype. The models were checked digitally. It still needs physical print, fit, connector, button, thermal and two-way speaker tests. Verify the real speaker pinout with power off. A working headphone jack does not prove J2 works. Keep the speaker away from ears and have another way to call for emergency help.

The CAD and companion files follow the repository [license](LICENSE) and [name and logo policy](TRADEMARKS.md). Figtree, the embedded Three.js library and the included Adafruit HID files retain their own notices. R4 does not change the Ahoy application or an existing installation.
