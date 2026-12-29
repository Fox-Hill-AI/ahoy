# Ahoy Desk · R3

**Build Band first.** Press the orange paddle once for your best friend, twice for the next person, or hold it to hear messages. There is no handset to lose. A single printed part includes the paddle, grille, microphone channels, posts and outside walls. Everything loads through the underside. Close it with a flat 2 mm back.

[Try the offline 3D model](Desk.html) · [Illustrated build guide](Build.pdf) · [Shopping list](Parts.csv) · [Print checklist](Print-map.csv) · [1:1 templates](Templates.pdf) · [Fit and wiring notes](Engineering.md)

![Band, Orbit and Grid, rendered directly from the CAD. Graphics are applied after printing.](views/Desk.png)

## The two files to slice for Band

1. **[First_fit.3mf](print/04_one_job/First_fit.3mf)** checks the Pi, HAT, button and speaker mounts with about 19 g of PETG. Lay [the scale drawing](Templates.pdf) over the unpowered board first. Confirm a quiet call on the open bench before committing to the shell. The two test parts stay off the finished phone.
2. **[Band_full.3mf](print/04_one_job/Band_full.3mf)** puts the shell and thin cover together on one bed, 157 × 189.5 mm before margins. Allow about 141 g and use a printer with at least 200 × 200 mm usable space for this plate. Slice both objects together, layer by layer. Print at 100%. For exactly one printed part use [band.3mf](print/01_shell/band.3mf) alone and cut the back from insulating sheet using page 2 of the templates.

The case closes with four screws so the Pi can come out again. Leave an open underside only on a supervised bench. The call button is a thin printed spring over the HAT’s own switch. The colored face, artwork and names are paint or decals. Use one spool if you like. [Look at the bare print](views/Bare.png) or [see how it goes together](views/Assembly.png).

## Choose a shape

| Build | Footprint | Printed parts in use with printed back | PETG including tests | Added cost, USD |
|---|---|---:|---:|---:|
| [Band](views/Band.png) · cream and signal orange | 157 × 92 mm | 2 | 159 g | $18.69 |
| [Orbit](views/Orbit.png) · charcoal and lime | Ø156 mm | 2 | 192 g | $19.34 |
| [Grid with adhesive keypad](views/Film.png) | 156 × 173 mm | 2 | 246 g | $34.28 |
| [Grid with printed keys](views/Grid.png) | 156 × 173 mm | 14 | 267 g | $47.64 |
| Grid with [clear insert caps](https://www.adafruit.com/product/5039) | 156 × 173 mm | 2 | 244 g | $57.08 |

The shells are 39.2 mm high. The panel and feet bring Band and Orbit to about 45 mm. Grid’s mechanical keys add about 12 mm. All three are desk speakerphones. **Band and Orbit use one power cable, Wi-Fi, and no keypad controller.** Set up Wi-Fi before closing them. The USB, HDMI and Ethernet sockets are covered. Grid exposes just enough for a short external USB loop to the Pico. The generator has a `--ports` option for an open lab version.

US planning estimates, 27 December 2026. Reuse the Raspberry Pi **3 Model B V1.2**, **Seeed ReSpeaker 2-Mics Pi HAT V2.0**, cooler, working microSD and power supply identified in the original build. The only new audio component is a [$3.50 DFRobot FIT0502](https://www.dfrobot.com/product-1506.html). Each build allows $12 for small parts and finishing supplies, plus PETG at $20/kg. Grid adds its keypad hardware and $2 of supplies. Select a single column in [Parts.csv](Parts.csv). Blank cells are unused. The budget counts material consumed and listed electronics packs. Buying complete spools, bulk fasteners, tools, failed prints, tax and shipping can raise the cost.

## Make it yours

Open **Desk.html** locally in a current browser with WebGL 2. Extract the folder first so the file links work. Pick a phone, change the finish or rotate it. Try the paddle or **Test a ring**. In **Explode**, select parts to learn what they do. The demo simulates the first few gestures without audio or network access. It never dials anyone.

Give the first three people short names and choose **Print labels**. Cut out the matching strip or use the Orbit desk card. Print at actual size and verify the 50 mm rule. Entries disappear on reload. Only the Helm changes who gets called. When sharing a build video, use made-up names and keep voices, phone numbers and pairing details private.

![Alternate finishes in Carbon, Tide and Haze](views/Finishes.png)

## Why a single paddle

The [Tin Can phone](https://tincan.kids/products/tin-can) makes picking up a real phone a small ritual. Here a teen can recognize a friend by a rhythm. The little lights count along. The industrial design borrows the legible single accent of [Punkt’s MP02](https://www.punkt.ch/products/mp02-4g-minimalist-phone), the strong speaker silhouette of [Teenage Engineering’s OB–4](https://teenage.engineering/products/ob-4) and the tactile grid of the [EP–133](https://teenage.engineering/products/ep-133). Each shape has its own grille. The palette, plain wordmark and replaceable labels let the owner decide how playful to make it. The markings are a proposed hardware finish.

The desk build retains Fox’s Pi orientation and the small-fit-first approach. Compared with Captain R2, it drops the receiver, cradle and lift switch. It uses the existing Ahoy tap controls. Other computers and the browser client can join without the kit. No changes to the application, pairing process or server are required by this design.

**First experiment.** Put the other caller in another room. Have them say a short sentence while you talk. Try it with the case open and then closed at the same quiet setting. Does either person hear their own voice come back? If so, stop and check the speaker seal, loose wires and volume. Let the builder explain why a microphone next to a loudspeaker can hear the far end twice.

## Prototype limits

These are CAD renders of the supplied geometry, with representative electronics and finishes. No physical print, board fit, sustained temperature test or live speakerphone call has been performed. Verify the actual HAT stack, K1 height, connector key and polarity, speaker screw spacing, spring return, voice quality, sound level and thermal behavior before regular use. Adult assembly and supervised trials only. This is an engineering prototype with accessible openings and small parts. Keep an independent emergency phone available.

The [engineering notes](Engineering.md) give the exact assumptions, print settings, refit commands, test evidence, source links and remaining checks. The kit does not replace the [Ahoy software](https://github.com/Fox-Hill-AI/ahoy). See [LICENSE](LICENSE), [TRADEMARKS.md](TRADEMARKS.md) and the [Figtree license](Figtree-OFL.txt).
