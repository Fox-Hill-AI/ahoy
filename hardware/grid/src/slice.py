"""Generic PrusaSlicer geometry smoke test, no printer or upload. Never run this G-code."""
from pathlib import Path
from layers import inspect
import subprocess as sub, sys, re, json, tempfile, concurrent.futures
BASE=Path(__file__).resolve().parents[1]
exe=sys.argv[1]
version=sub.check_output([exe,'--help'],text=True).splitlines()[0]
opts='--export-gcode --bed-shape 0x0,220x0,220x220,0x220 --nozzle-diameter 0.4 --perimeters 4 --fill-density 22% --fill-pattern gyroid --top-solid-layers 5 --bottom-solid-layers 5 --filament-type PETG --filament-density 1.27 --skirts 0 --threads 4'.split()
def slice_one(f):
    layer=0.2 if not f.stem.startswith(('key_', 'socket','actions','numbers','try_a_key','all_','shell','first_checks','switch_plate')) else .15
    with tempfile.TemporaryDirectory() as work:
        dst=Path(work)/'smoke.gcode'
        cmd=[exe,*opts,'--layer-height',str(layer),'--first-layer-height',str(layer),'--output',str(dst),str(f)]
        r=sub.run(cmd,stderr=sub.STDOUT,stdout=sub.PIPE,text=True,errors='replace')
        if r.returncode or not dst.exists(): raise ValueError(f.name+r.stdout)
        raw=dst.read_text(errors='replace')
        warnings=[s.strip() for s in r.stdout.splitlines() if re.search(r'warning|repair|error|floating|detected|conflict|failed|extrusions|supports\.',s,re.I)]
        layers=[float(z) for z in re.findall(r'^;Z:([0-9.]+)',raw,re.M)]
        mass=float(re.search(r'filament used \[g\] = ([\d.]+)',raw)[1])
        eta=next((line.split(" = ")[-1] for line in raw.splitlines() if line.startswith("; estimated printing time (normal mode)")),None)
        assert layers and mass>0 and 'G1 X' in raw
        print(f.name,len(layers),mass,warnings,flush=True)
        return f.stem,dict(layer_mm=layer,layers=len(layers),top_mm=max(layers),grams=mass,profile_time=eta,diagnostics=warnings,**inspect(f.stem,raw))
if __name__=='__main__':
    with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
        parts=dict(pool.map(slice_one,sorted(f for f in (BASE/'print').glob('*/*.*') if f.suffix=='.3mf' or f.suffix=='.stl' and not f.with_suffix('.3mf').exists())))
    (BASE/'checks'/'slices.json').write_text(json.dumps(dict(slicer=version,settings=' '.join(opts),parts=parts),indent=2))
