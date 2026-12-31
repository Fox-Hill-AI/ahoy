"""Bundle local review meshes and JS. Requires node_modules/{three,esbuild} in WORK's parent."""
import sys, subprocess as sp, json, gzip, base64, os
from pathlib import Path
import trimesh
from options import mark, icon

def path(g,k,sx,sy):
    out=[]
    for poly in (g.geoms if hasattr(g,'geoms') else [g]):
        for ring in [poly.exterior,*poly.interiors]:
            out.append('M'+' '.join(f'{sx+x*k:.2f},{sy-y*k:.2f}' for x,y in ring.coords)+'Z')
    return ''.join(out)
symbols=[path(mark(i).simplify(.02),10,71.8,71.6) for i in range(1,10)]
symbols.extend(path(icon(k),7.6,65,65) for k in '*0#')
glyphs=dict(sign=symbols,num=[path(icon(str(i)),2.7,19.5,21.2) for i in range(1,10)])
work=Path(sys.argv[1]).resolve()
src=Path(__file__).resolve().parent
fonts=Path(sys.argv[2]).resolve() if len(sys.argv)>2 else src.parent
modules=work.parent/'node_modules'
binary=modules/'@esbuild'/('win32-x64/esbuild.exe' if os.name=='nt' else 'linux-x64/bin/esbuild')
if not binary.exists(): binary=modules/'.bin'/'esbuild'
parts=json.loads((work/'scene.json').read_text())+json.loads((work/'options.json').read_text())
for r in parts:
    m=trimesh.load(work/(r['name']+'.stl'))
    r['v']=m.vertices.reshape(-1).round(4).tolist()
    r['t']=m.faces.reshape(-1).tolist()
def b64(b):return base64.b64encode(b).decode('ascii')
data=b64(gzip.compress(json.dumps(parts,separators=(',',':')).encode('utf-8'),mtime=0))
template=(src/'viewer.html').read_text(encoding='utf-8-sig')
js=sp.check_output([str(binary),str(src/'viewer.js'),'--minify','--bundle','--format=iife','--legal-comments=inline'],
    env=dict(os.environ,NODE_PATH=str(modules))).decode('utf-8')
assert '___DATA___' in js and '___GLYPHS___' in js
js=js.replace('___GLYPHS___',json.dumps(json.dumps(glyphs,separators=(',',':')))[1:-1])
template=template.replace('___CREW_CSS___',(src/'crew.css').read_text(encoding='utf-8-sig'))
notice=(modules/'three/LICENSE').read_text(encoding='utf-8')+'\n'+(fonts/'Figtree-OFL.txt').read_text(encoding='utf-8')
html=template.replace('___FONT___',b64((fonts/'figtree-latin-wght-normal.woff2').read_bytes())).replace('___SCRIPT___',js.replace('___DATA___',data).replace('</script','<\\/script')).replace('___LICENSE___',notice)
(src.parent/'Captain.html').write_text(html,encoding='utf-8')
