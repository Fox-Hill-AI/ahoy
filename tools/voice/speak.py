#!/usr/bin/env python3
"""Makes the sentences an old telephone speaks (internal/bridge/voice).

The voice is Kokoro 0.19 (Apache-2.0), run on this computer:

    python3 -m venv v && v/bin/pip install 'sherpa-onnx==1.12.40' numpy
    curl -LO https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/kokoro-en-v0_19.tar.bz2
    tar xjf kokoro-en-v0_19.tar.bz2
    v/bin/python tools/voice/speak.py kokoro-en-v0_19

Needs sox. The files are raw G.711 mu-law, 8000 samples a second.
"""
import json, pathlib, subprocess, sys
import numpy as np, sherpa_onnx

model, here = pathlib.Path(sys.argv[1]), pathlib.Path(__file__).parent
out = here.parent.parent / "internal/bridge/voice"
only = set(sys.argv[2:])
tts = sherpa_onnx.OfflineTts(sherpa_onnx.OfflineTtsConfig(model=sherpa_onnx.OfflineTtsModelConfig(
    kokoro=sherpa_onnx.OfflineTtsKokoroModelConfig(model=str(model / "model.onnx"), voices=str(model / "voices.bin"),
                                                   tokens=str(model / "tokens.txt"), data_dir=str(model / "espeak-ng-data")),
    num_threads=4)))
BELLA = 1
for name, text in json.loads((here / "lines.json").read_text()).items():
    if only and name not in only:
        continue
    a = tts.generate(text, sid=BELLA, speed=0.95)
    x = np.array(a.samples, dtype=np.float32)
    loud = np.flatnonzero(np.abs(x) > 0.01)
    x = x[max(0, loud[0] - a.sample_rate // 50): loud[-1] + a.sample_rate // 12]
    # A telephone passes 300 to 3400 Hz. A little lift at the top keeps it clear, and the level is that of a voice.
    subprocess.run(["sox", "-t", "f32", "-r", str(a.sample_rate), "-c", "1", "-", "-t", "ul", "-r", "8000", str(out / f"{name}.ul"),
                    "gain", "-9", "highpass", "200", "treble", "4", "2500", "lowpass", "3600", "compand", "0.02,0.1", "6:-40,-30,-10", "-4", "-90", "0.02", "norm", "-3"],
                   input=x.tobytes(), check=True)
    print(f"{name:18} {len(x) / a.sample_rate:5.2f} s")
