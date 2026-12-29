"""Build the offline product configurator. python src/pack.py .work [node_modules]"""
from pathlib import Path
import sys, subprocess, json, gzip, base64, os, hashlib
import trimesh
from badges import BASE,colors

def b64(b):return base64.b64encode(b).decode('ascii')
work=Path(sys.argv[1]).resolve()
src=BASE/'src'
modules=Path(sys.argv[2]).resolve() if len(sys.argv)>2 else BASE/'node_modules'
binary=modules/'@esbuild'/('win32-x64/esbuild.exe' if os.name=='nt' else 'linux-x64/bin/esbuild')
if not binary.is_file():binary=modules/'.bin'/'esbuild'
app=subprocess.check_output([str(binary),str(src/'preview.js'),'--minify','--bundle','--format=iife','--legal-comments=inline'],
    env=dict(os.environ,NODE_PATH=str(modules))).decode('utf-8')
slices=json.loads((BASE/'checks/slices.json').read_text())['parts']
models={}
geos={}
for name in ('band','orbit','grid_mx','grid_film'):
    records=[]
    for group in ('scene','graphics'):
        for r in json.loads((work/name/(group+'.json')).read_text()):
            if r['name'] in ('graphic_paper1','graphic_mark1','graphic_stripe0'):continue
            f=work/r.pop('file')
            key=hashlib.sha256(f.read_bytes()).hexdigest()[:12]
            if key not in geos:
                t=trimesh.load(f)
                geos[key]=[t.vertices.reshape(-1).round(4).tolist(),t.faces.reshape(-1).tolist()]
            r['geom']=key
            records.append(r)
    models[name]=dict(items=records,styles={p:colors(name,p) for p in ('studio','carbon','tide','haze')},grams=slices[name]['grams'])
data=b64(gzip.compress(json.dumps(dict(models=models,geometry=geos),separators=(',',':')).encode(),mtime=0))
template=(src/'preview.html').read_text(encoding='utf-8-sig')
notice=(modules/'three/LICENSE').read_text(encoding='utf-8')+'\n'+(BASE/'Figtree-OFL.txt').read_text(encoding='utf-8')
assert '___PAYLOAD___' in app
app=app.replace('___PAYLOAD___',data).replace('</script','<\\/script')
out=template.replace('___FONT___',b64((BASE/'figtree-latin-wght-normal.woff2').read_bytes())).replace('___JS___',app).replace('___LICENSE___',notice)
(BASE/'Desk.html').write_text(out,encoding='utf-8')
print(len(out),'bytes',len(geos),'meshes')
