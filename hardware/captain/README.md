# Ahoy! Captain · R2

**Print one key before you print a phone.** [Try the offline 3D viewer](Captain.html) in a recent WebGL 2 browser. Open **Design your keys**. Give someone the moon, draw a new flag, or make the fish the most important number in the house.

[Watch the 10-second CAD animation](Captain.mp4) · [Illustrated build book](Build-book.pdf) · [Parts and supplier links](Parts.csv) · [Print checklist by build and color](Print-map.csv) · [Stickers, fit guides and solder map](Artwork.pdf) · [First test plate](print/00_start/first_plate.3mf) · [Editable STEP assembly](cad/captain.step) · [Technical notes](Engineering.md)

![Reef finish on the printed-key prototype, rendered from the CAD with paint, graphics and an illustrative lead](views/Reef.png)

## Who gets the moon?

Choose the first person in the Helm. Ask the kid to draw a symbol for them on key 1 in the [offline key designer](Captain.html#crew). Choose **Try it in 3D**. The drawing appears on the phone. Choose **Print keys & cards** in the designer to make 11 and 13 mm inserts, 15 mm stickers and two matching address cards. Print at 100% on US Letter and check the 50 mm line before cutting a sample. Save the sheet as a PDF before closing or reloading. Nothing is uploaded. This changes the label only. The Helm still sets who answers.

## What to build first

1. **Keep the working phone.** Fox’s archive describes a Raspberry Pi 3 Model B, cooler, microSD, supply, wired headphones, USB keyboard and a likely Seeed ReSpeaker 2-Mics Pi HAT V2. Confirm the silkscreen and compare the printout on page 3 of Artwork.pdf with the disconnected stack. The original photographs and physical boards were unavailable for this review. Set the clear cradle aside. Keep the current card image.
2. **Test the fit.** Print the [14 g coupon plate](print/00_start/first_plate.3mf) and try a real BOX Red switch. Print [pi_grid](print/00_start/pi_grid.3mf) to check the mounting pattern. Use no force. Check the Pico screw heads in particular. They need to be 3.2 mm across or smaller. Test the switches and tap the holes with electronics removed. [Calibration instructions](Engineering.md#fit-the-printer) cover a different-sized socket, plate or pilot if needed.
3. **Build the Reef version with headphones.** Use the three files in [01_body](print/01_body), 15 switches, one Pico and either the [14-key print plate](print/02_keys/all_14_as_one_plate.3mf) or the clear-cap route. Fit both seats and the short hook button. Test the keypad on a separate computer, then use the Pi’s left USB bank. Leave automatic pickup off. The existing headphones let you compare a real call against the open Pi.
4. **Add the listening receiver last.** Print the remaining [03_receiver parts](print/03_receiver). Record pickup, level, cable pull and hook behavior before treating it as a working handset. The earpiece uses one headphone channel. The microphones stay in the base. There is no separate loud ringer. A docked receiver may ring quietly.

In [Print-map.csv](Print-map.csv) pick a single build column. Print each 1 once and skip the 0s. The colors are finish targets. One spool and paint are enough. For a quick headphone trial, skip the grip and both cup covers.

The recommended assembly uses **23 printed pieces**. A 166 × 196 mm body holds a 191.8 mm wide receiver. Height is 96.6 mm without the 4 mm feet. Use a flat bed with at least 210 × 210 mm usable area and check your brim. The single-part STL and 3MF files are alternatives. The two grouped plates duplicate the individual parts. Use your own printer profile.

## Pick a keypad

| Choice | What to print or buy | Why |
|---|---|---|
| **Make every key** | Print the 14 visible caps, plus the shorter hook button. Buy 15 [Kailh BOX Red CPG1511F01S04](https://www.kailh.net/products/kailh-box-switch-set?variant=43810892284146) switches. | Full-size 20.4 mm caps at 23 mm pitch, 27 mm call buttons and a dimple under 5. Paint the recessed symbols. The plastic cap pushes a real electrical switch. |
| **Draw your crew** | Same plate and switches. Two [Adafruit 5039 packs](https://www.adafruit.com/product/5039) replace the twelve center caps. Print key_call, key_end and hook_button. | **My pick for a family trial.** Leave the number on each paper insert so you can still dial. Try the symbol sheet, then let the child draw a mark only that friend would recognize. Trim one sample before cutting all twelve. |
| **Membrane** | Use 01_hull, [face_simple](print/04_options/face_simple.3mf), [membrane_419](print/04_options/membrane_419.3mf), a [70 × 77 mm Adafruit 419](https://www.adafruit.com/product/419), Pico and data lead. No mechanical switches required. | Seven wires teach matrix scanning. Use MATRIX = True, HOOK = False in [code.py](keypad/code.py). Hold # one second to hang up. Both seats work as passive rests. |
| **Use the keyboard** | 01_hull, face_simple and [blank](print/04_options/blank.3mf), both seats if desired. No Pico required. | Quick case and audio trial. Enter answers, Backspace ends. The simple face omits the three switch openings. Choose 02_face from the start if building the full version. |

For clear caps and the membrane, the viewer shows size references. Those purchased components need physical verification. The membrane’s artwork is illustrative. The plate under it is printable. Use [key_plain](print/04_options/key_plain.3mf) for an unmarked 20.4 mm cap or a sticker experiment.

**Budget on 26 Dec 2026.** The controller, switch pack and data cable total $21.95. Driver and cord add $3.70. Wire adds $2.85. The full version is **about $56.50** with a $9.98 plastic estimate and $18 hardware and supplies allowance. The clear-cap option adds $9.90 before small filament savings. The simple membrane controller, cable and keypad total $10.90 before wire, tail adapter, case and hardware. Prices are USD list estimates. Check stock, especially the BOX Red variant. Adafruit 4952 is discontinued there. No tax, delivery, tooling, acoustic verification, extra spools or failed prints are included. In [Parts.csv](Parts.csv) sum only the rows marked Full. The card, keyboard, Pi stack and headphones are assumed on hand.

## Why this shape

I reviewed the geometry, source, fit checks, views and instructions in Fox’s Ahoy-R1.zip and checked the Ahoy host at revision 9c56c27. **Skiff** made the quickest start, **Exchange** put the keys where they belong, and **Beacon** supplied a grip. I kept the Pi datums, cable orientation and staged bench tests. Exchange and Beacon had a keypad envelope with illustrated buttons. Captain replaces that with an actual switch plate, fitted caps, a wired controller and a grip that becomes the phone. The top stays flat for a reliable face-down print. The separate dark plate offers a single replaceable surface for three very different dialing experiences.

- [Tin Can](https://tincan.kids/products/tin-can) makes the dial tone and the receiver part of the ritual. The Ahoy logo already wears a receiver for a hat. Here you lift it off the character to answer. A child can recognize the whole thing from across the room.
- [Yoto’s Make Your Own cards](https://us.yotoplay.com/make-your-own) give kids a physical way to personalize digital content. Here they label the people behind the numbers. Two crew cards let friends agree on a symbol without publishing a name or number.
- [ITU-T E.161](https://www.itu.int/rec/T-REC-E.161-200102-I/en) informed phone order and tactile orientation at 5. The recessed dimple is an FDM compromise to test against a raised dot. The call controls use different handset orientations as well as color. The big caps, spacing and three color choices are design hypotheses to try with families.
- [UNICEF and the LEGO Foundation on learning through play](https://www.unicef.org/sites/default/files/2018-12/UNICEF-Lego-Foundation-Learning-through-Play.pdf) informed the build sequence. Predict the switch, measure it with power disconnected, then make someone’s other device ring. The social payoff is the call. The test for repeat use is whether the child initiates a second call another day.

**Keep the software independent.** Ahoy can serve a browser on a compatible old phone, tablet or laptop. Its Linux phone accepts USB key events. This kit uses those interfaces and requires no change to the Ahoy server or app. The Pico stays replaceable. A future no-solder kit could ship a prewired switch plate and a separately verified receiver, while preserving the same USB behavior. Make the next prototype decision from real tests with the inexpensive version first.

## What is proven

The STEP file re-imported as 23 valid solids. The 32 individual STL/3MF pairs were read back. The assembled nominal meshes and 39 hardware envelopes passed the [fit comparisons](checks/fit.json), including sample key positions, vertical lift and plug gauges. Separate [fastener and socket tests](checks/fixtures.json) checked 30 screw and driver paths and 15 oriented key sockets. [All 34 3MF files](checks/slices.json) sliced without recorded warnings in PrusaSlicer 2.9.8. The assembled plastic estimate is 470.27 g, plus 28.78 g for both initial tests. [Host-side tests](src/test_keys.py) check the controller logic against the repo’s Linux key map.

**Everything shown is a CAD rendering or model.** No print, fit on your actual stack, firmware flash, endurance, temperature, ear-level measurement, live call or child usability trial was performed. Use the assembly as an adult bench prototype. Keep loose lids, keys, fasteners, wiring, the SD card and cords away from young children. Protect all cabling, check component retention and keep the experimental earpiece off ears until measured. Ahoy alone cannot call emergency services. Maintain a separate emergency phone. Before a US kit launch, assess the intended age, use and applicable tests with a qualified lab. See [CPSC toy guidance](https://www.cpsc.gov/FAQ/Toy-Safety), [small parts](https://www.cpsc.gov/Business--Manufacturing/Business-Education/Business-Guidance/Small-Parts-for-Toys-and-Childrens-Products) and [WHO listening guidance](https://iris.who.int/bitstream/handle/10665/280085/9789241515276-eng.pdf).

[Rebuild the CAD and viewer](Engineering.md#rebuild). The repo [license](LICENSE) and [name and logo terms](TRADEMARKS.md) are included for context. The viewer embeds Three.js with its MIT notice and Figtree under the [OFL](Figtree-OFL.txt).
