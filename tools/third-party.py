#!/usr/bin/env python3
"""Writes THIRD_PARTY.md: what is in Ahoy that others made, with their licenses.

Run it after a change of go.mod: python3 tools/third-party.py
"""
import pathlib, re, subprocess

root = pathlib.Path(__file__).parent.parent
run = lambda *a: subprocess.run(a, cwd=root, check=True, capture_output=True, text=True).stdout
mods = sorted(set(run("go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}", "./cmd/ahoy", "./deploy/bridge/linetest").split("\n")) - {""})
goroot = run("go", "env", "GOROOT").strip()

def kind(t):
    t = re.sub(r"\s+", " ", t)
    for name, sign in [("AGPL", "GNU AFFERO GENERAL"), ("LGPL", "GNU LESSER GENERAL"), ("GPL", "GNU GENERAL PUBLIC"), ("MPL-2.0", "Mozilla Public License"),
                       ("Apache-2.0", "Apache License"), ("OFL-1.1", "SIL OPEN FONT LICENSE"), ("public domain", "author disclaims copyright"), ("public domain", "public domain"),
                       ("BSD-3-Clause", "Neither the name"), ("BSD-2-Clause", "Redistributions in binary form"), ("ISC", "Permission to use, copy, modify, and/or distribute"),
                       ("ISC", "Permission to use, copy, modify, and distribute"), ("MIT", "Permission is hereby granted, free of charge")]:
        if sign.lower() in t.lower():
            return name
    return "see below"

texts, rows = {}, []
def add(name, version, files):
    kinds = []
    for f in files:
        t = pathlib.Path(f).read_text(errors="replace").strip("\n")
        if not re.search("PATENTS|COPYRIGHT|3RD-PARTY", str(f)):  # the last lists licenses of parts that aren't in our program, too
            kinds.append(kind(t))
        texts.setdefault(t, []).append(name)
    rows.append((name, version, ", ".join(dict.fromkeys(kinds)) or "none found"))

add("The Go programming language", run("go", "env", "GOVERSION").strip(), [goroot + "/LICENSE", goroot + "/PATENTS"])
for m in mods:
    path, version, d = m.split(" ")
    add(path, version, sorted(str(f) for f in pathlib.Path(d).iterdir() if f.is_file() and re.match(r"(licen[sc]e|copying|notice|patents|copyright)", f.name, re.I) and not f.name.endswith("LOGO")))
add("Figtree, a typeface", "", [root / "web/app/fonts/Figtree-OFL.txt"])
add("Grenze Gotisch, a typeface", "", [root / "web/app/fonts/GrenzeGotisch-OFL.txt"])
add("Phosphor Icons", "", [root / "web/app/img/icons-LICENSE.txt"])
add("TweetNaCl.js", "1.0.3", [root / "internal/gangway/page/nacl-LICENSE.txt"])

add("The description of the ReSpeaker 2-Mics Pi HAT V2.0, by Seeed Studio", "", [root / "deploy/hat/files/respeaker-LICENSE.txt"])

out = ["# What others made", "", "Ahoy contains the work of many people. Thank you. This list is made by `tools/third-party.py`.", "",
       "The voice of the old telephones was made with [Kokoro](https://huggingface.co/hexgrad/Kokoro-82M) 0.19 (Apache-2.0). The model itself is not in Ahoy, only the sentences it spoke.", "",
       "| | Version | License |", "|---|---|---|"]
out += [f"| {n} | {v} | {k} |" for n, v, k in rows]
for t, names in texts.items():
    out += ["", "## " + ", ".join(dict.fromkeys(names)), "", "```", t.replace("```", "'''"), "```"]
(root / "THIRD_PARTY.md").write_text("\n".join(out) + "\n")
print(*(f"{n} {v}: {k}" for n, v, k in rows), sep="\n")
