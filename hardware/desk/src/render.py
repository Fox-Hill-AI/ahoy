"""Produce CAD scenes for the guide and the gallery, one process per view."""
from pathlib import Path
import shutil, subprocess, sys
base=Path(__file__).resolve().parents[1]
work=Path(sys.argv[1]).resolve()
(base/'views').mkdir(exist_ok=True)
scenes={
    "plate test 1300 40": "Fit",
    "plate full 1200 32": "Bed",
    "family pair 2100 60": "Duo",
    "family moods 2160 48": "Finishes",
    "family trio 2520 58": "Desk",
    "band hero 1720 52": "Band",
    "band explode 1480 40": "Assembly",
    "band raw 1360 36": "Bare",
    "band open 1300 40": "BandInside",
    "band rear 1300 36": "Power",
    "orbit hero 1640 48": "Orbit",
    "orbit open 1230 36": "OrbitInside",
    "grid_mx open 1290 36": "GridInside",
    "grid_mx hero 1680 48": "Grid",
    "grid_film hero 1400 44": "Film",
    "grid_film open 1260 36": "FilmInside",
    "band carbon 1520 42": "Carbon"
}
for options,name in scenes.items():
    product,mode,width,samples=options.split()
    subprocess.run([sys.executable,str(base/'src/studio.py'),str(work),product,mode,width,samples],check=True)
    shutil.copyfile(work/(product+'-'+mode+'.png'),base/'views'/(name+'.png'))
