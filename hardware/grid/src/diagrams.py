"""Extract true cross sections from the assembly meshes. Write 1:1 vectors in mm."""
from grid import BASE, PINS, PICO, MICS, LEDS, LIGHT, KEYS, PAD, ACTIONS, DELT, FEET, MOUNTS, SP, SLOTS, Z, keyname, labelmark, NAMES, CONTACTS, TIES, holes
from badges import colors, decals, roundrect, disc, nameart, FINISHES, typeart
from shapely.geometry import LineString, box, Polygon
from shapely.ops import polygonize, unary_union
from shapely import affinity
from pathlib import Path
import json,sys,math,trimesh,numpy as np
from functools import lru_cache

@lru_cache(None)
def section(file,z):
    m=trimesh.load(file)
    seg=trimesh.intersections.mesh_plane(m,[0,0,1],[0,0,z])[:,:,:2]
    polys=list(polygonize([LineString(x.round(5)) for x in seg]))
    g=max(polys,key=lambda p:p.area).simplify(.004)
    assert g.is_valid and g.area>1000
    return g
def bottom(w):return section(w/'back.stl',-.91)
def face(w):return section(w/'shell.stl',Z-.017)
def polys(g):
    for shape in (g.geoms if hasattr(g,'geoms') else [g]):
        if isinstance(shape,Polygon) and not shape.is_empty:yield shape
def points(g):
    for part in polys(g):
        for loop in [part.exterior,*part.interiors]:yield list(loop.coords)
def svgpath(g,x,y,s):
    return ''.join('M'+' '.join(f'{x+a:.4f},{y+s*b:.4f}' for a,b in path)+'Z' for path in points(g))
def svg(filename,width,height,items,tx,ty,s):
    out=[f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}mm" height="{height}mm" viewBox="0 0 {width} {height}">',
         '<title>Ahoy Grid R4 in millimeters</title>']
    for g,fill,border in items:
        fill=('#'+fill) if fill else 'none'
        edge=('#'+border) if border else 'none'
        out.append(f'<path fill-rule="evenodd" fill="{fill}" stroke="{edge}" stroke-width=".08" d="{svgpath(g,tx,ty,s)}"/>')
    out.append('</svg>')
    (BASE/'art'/(filename+'.svg')).write_text('\n'.join(out),encoding='utf-8')

def surround():
    outer=roundrect(0,0,30.1,69.1,2.5)
    inner=LineString([(0,-9.35),(0,9.35)]).buffer(14.15,quad_segs=24)
    part=outer.difference(inner)
    for dx in [-12,12]:
        for dy in [-31.65,31.65]:part=part.difference(disc(dx,dy,4))
    return part


def art(finish='wave'):
    pal=colors(finish)
    return [(g,pal[c],None) for g,c,z in sorted(decals(),key=lambda a:a[2])]
def keyart(names=NAMES,finish='wave'):
    pal=colors(finish)
    for i,(k,x,y) in enumerate(KEYS):
        action=i>=12
        c={'call':'call','end':'end','*':'aux','#':'aux'}.get(k,'key')
        ink={'call':'dark','end':'ivory','*':'auxink','#':'auxink'}.get(k,'keyink')
        yield (disc(x,y,11.85) if action else roundrect(x,y,20.4,20.4,4.95),pal[c],None)
        yield (affinity.translate(labelmark(k),x,y),pal[ink],None)
        if action:continue
        if k=='5':
            for s in (-1,1):yield (disc(x+s*6.3,y+2.65,1.18),pal[ink],None)
        yield (roundrect(x,y-5,14,3.6,1.1),pal['paper'],None)
        if names[i]:yield (nameart(k,x,y,names[i]),pal['text'],None)

def cutlines(work):
    top=face(work)
    base=bottom(work)
    figures={}
    for f in FINISHES:
        names={'wave':'Cobalt','carbon':'Carbon','orchid':'Orchid','chalk':'Chalk'}
        outside=sum(g.difference(top).area for g,c,_ in art(f))
        assert outside<.01,(f,outside)
        svg('face_'+names[f],153,144,art(f),0,144,-1)
        figures[f]=round(outside,6)
    assert len(base.interiors)==25, len(base.interiors)
    for x,y in MOUNTS:assert not base.contains(disc(x,y,1.30))
    for x,y in FEET:assert base.contains(disc(x,y,5))
    assert np.allclose([base.bounds[2]-base.bounds[0],base.bounds[3]-base.bounds[1]],[150.5,141.5],atol=.03)
    svg('back_cut',154.5,145.5,[(base,None,'131c26')],.75,.75,1)
    svg('foam_cut',35,74,[(surround(),None,'131c26')],17.5,37,-1)
    # Check each cap legend, dimple and the adhesive insert with the nominal recess.
    letters=[]
    labels=[]
    for i,(k,x,y) in enumerate(KEYS):
        glyph=affinity.translate(labelmark(k),x,y)
        letters.append((glyph,'182441',None))
        if i>=12:continue
        frame=roundrect(x,y-5,15,4.4,1.4)
        paper=roundrect(x,y-5,14,3.6,1.1)
        text=nameart(k,x,y,NAMES[i])
        assert frame.contains(paper) and paper.contains(text) and glyph.disjoint(frame)
        labels.extend([(paper,'fff9e9','7283a5'),(text,'182441',None)])
    svg('legends',153,144,letters,0,144,-1)
    svg('names',153,144,labels,0,144,-1)
    pad=affinity.translate(surround(),*SP)
    clipped=pad.difference(top).area
    assert clipped<.01,clipped
    openings=[Polygon(a) for a in top.interiors if abs(Polygon(a).centroid.x-SP[0])<14 and abs(Polygon(a).centroid.y-SP[1])<23]
    assert len(openings)==len(SLOTS)
    assert len(top.interiors)==28,len(top.interiors)
    report=dict(outside_ink_mm2=figures,back_openings=len(base.interiors),face_openings=len(top.interiors),
      sticker_wells=12,grille_slots=len(openings),grille_area_mm2=round(sum(h.area for h in openings),2),foam_occlusion_mm2=round(clipped,5))
    print(report)
    (BASE/'checks/patterns.json').write_text(json.dumps(report,indent=2))

if __name__=='__main__':cutlines(Path(sys.argv[1]))
