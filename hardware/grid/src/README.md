# Make your own Grid

[Start with the supplied models](../README.md) · [Which dimension to change](../Engineering.md) · [How to test it](../checks/README.md)

For an ordinary build, use the supplied 3MF plates. For a paper label change, open [Grid.html](../Grid.html) locally and choose **Name keys**. Neither workflow needs these tools. The scripts are for builders changing the design or checking a release.

## A measured fit change

Start at the Grid folder containing `Grid.html`. Use 64-bit Python 3.11 in a separate desktop environment. The examples below use Windows PowerShell. Keep the source folder intact. The companion scripts resolve data files from their own location.

```powershell
py -3.11 -m venv .venv
$python = ".\.venv\Scripts\python.exe"
& $python -m pip install -r src/requirements.txt
& $python src/grid.py .work/trial-01 --out trial-01 --gap 11.70 --pitch 63.60 --mx 14.15 --stem 0.12
```

This example changes the speaker pitch to 63.60 mm. Replace that value with a measurement. `--out` must name a new directory. It receives bed-oriented `print` files, individual `cad` solids and a geometry report when generating the full set. `.work/trial-01` holds intermediate, desk-oriented meshes. Keep those off the print bed. To try just the switch strip and caps, run `& $python src/grid.py .work/key-fit test keys --out key-fit --stem 0.22`. Use the switch sample and all three socket trials to pick values before reprinting caps.

| Option | Supplied value | Allowed input in mm |
| --- | --- | --- |
| `--gap` | 11.70 | 10–13, from top of Pi PCB to underside of HAT |
| `--pitch` | 63.30 | 62.8–63.8, long speaker mounting pitch |
| `--mx` | 14.15 | 14.00–14.30, side of a square switch opening |
| `--stem` | 0.12 | 0.02, 0.12 or 0.22 total allowance across each socket bar |
| `--short-mic` | off | Omit both tubes and retain the holes for an acoustic comparison |

These limits are inputs to the generator. The [reports](../checks/README.md), diagrams, colored STEP assembly and 3D preview apply to the supplied geometry only. Recheck switches, stem cross, clearances, thread engagement, fit and slices on any modified design. The gauge plate always has the three reference widths. It does not shift with `--mx`.

## Rebuild the supplied design

Make a working copy first. `grid.py` without `--out` and `rebuild.py` overwrite generated files beside this source. Full regeneration uses the included Figtree font, bundled Adafruit HID modules, Node.js, esbuild, Three.js, the Blender Python module and a PrusaSlicer executable. Keep the Go application independent of these desktop dependencies. Tested with Python 3.11.9, Node 24.15.0, PrusaSlicer 2.9.8 and the listed Python packages on Windows x64.

```powershell
& $python -m pip install -r src/qa.txt
npm install --prefix .work/js --no-save --no-package-lock three@0.188.0 esbuild@0.28.2
$slicer = "C:\path\to\prusa-slicer-console.exe"
& $python src/rebuild.py .work/release --slicer $slicer --modules .work/js/node_modules --render
& $python src/test_preview.py .work/browser
& $python -I -S -B src/test_hid.py
```

Use your installed slicer path in the command above. `src/extras.txt` is sufficient if you are skipping the browser and document checks. `--render` makes the product views from scratch. Omitting that flag reuses the supplied `views` for the guide. Blender uses Cycles with OptiX when available. Rendering on CPU can take longer. The browser check runs a local installation of Chrome with Playwright. Keep Python assertions enabled.

In a checkout of Ahoy, run `& $python src/pinmap.py ../../internal/hat/keys_linux.go` to regenerate the CSV and verify the Linux codes. In the standalone download, the included [pin list](../keypad/Pins.csv) is sufficient. Run `& $python src/check_package.py` last to check the files, links, labels, guides and print totals.

## Where to change things

| Work | Sources |
| --- | --- |
| Switch clips, custom numeral strokes, stem holes, 3MF writer | [common.py](common.py) |
| Shell, rear cover, gauges, coordinates, cap sets | [grid.py](grid.py) |
| Reference components, lead paths, STEP assembly | [hardware.py](hardware.py), [routes.py](routes.py), [layout.py](layout.py) |
| Mesh checks, slicer settings and sampled print layers | [verify.py](verify.py), [slice.py](slice.py), [layers.py](layers.py) |
| Artwork and studio images | [badges.py](badges.py), [studio.py](studio.py), [deskshot.py](deskshot.py) |
| Prices, print selection, drawn instructions and paper templates | [parts.py](parts.py), [diagrams.py](diagrams.py), [book.py](book.py) |
| Offline model, key labels, tester and bundler | [preview.html](preview.html), [preview.js](preview.js), [scene.js](scene.js), [labels.js](labels.js), [pack.py](pack.py) |
| Pico and key mapping | [code.py](../keypad/code.py), [pinmap.py](pinmap.py), [test_hid.py](test_hid.py) |

The project [license](../LICENSE) applies to the original work and the [brand policy](../TRADEMARKS.md) covers names and marks. Figtree uses the [OFL](../Figtree-OFL.txt). The preview embeds Three.js with its license. The three shipped Adafruit HID source files include their [MIT notice](../keypad/lib/adafruit_hid/LICENSE).
