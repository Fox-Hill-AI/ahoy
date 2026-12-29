"""Extract true cross sections from the assembly meshes. Write 1:1 vectors in mm."""
from desk import MODELS, PINS, MICS, K1, LEDS, BASE, KEYS, BAND, HAT_TOP
from badges import colors, decals, roundrect, disc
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
def back(p,w):
    key='grid' if p.grid else p.name
    return section(w/(key+'_base.stl'),-.91)
def face(p,w):return section(w/(p.name+'.stl'),39.183)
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
         '<title>Ahoy Desk R3, millimeters</title>']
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

def art(p,finish='studio'):
    palette=colors(p.name,finish)
    return [(g,palette[c],None) for g,c,z in sorted(decals(p.name),key=lambda a:a[2])]
def cutlines(work):
    report={}
    (BASE/'art').mkdir(exist_ok=True)
    for p in MODELS:
        label='grid' if p.grid else p.name
        top=face(p,work);bottom=back(p,work)
        outside=sum(g.difference(top).area for g,c,k in art(p))
        assert outside<.01,(p.name,outside)
        assert len(bottom.interiors)==(22 if p.grid else 14)
        # Underside view. Y increases down the pattern, power at the near edge.
        for x,y in p.mounts:assert not bottom.contains(disc(x,y,1.3))
        for x,y in p.feet:assert bottom.contains(disc(x,y,5))
        w,h=p.w-2.5,p.h-2.5
        assert np.allclose([bottom.bounds[2]-bottom.bounds[0],bottom.bounds[3]-bottom.bounds[1]],[w,h],atol=.03)
        if p.grid!='film':
            svg(label+'_back',w+4,h+4,[(bottom,None,'131c26')],2+w/2-p.x,2+h/2-p.y,1)
            for finish in (['studio','carbon','tide','haze']):
                svg(label+'_'+finish,p.w,p.h,art(p,finish),p.w/2-p.x,p.h/2+p.y,-1)
        # Only the grille perforations are inside this window. Check the foam misses each one.
        cx,cy=p.sp
        pad=affinity.translate(affinity.rotate(surround(),90 if p.circle else 0,origin=(0,0)),cx,cy)
        open_area=pad.difference(top).area
        assert open_area<.01,(p.name,open_area)
        holes=[Polygon(a) for a in top.interiors if abs(Polygon(a).centroid.x-cx)<(22 if p.circle else 14) and abs(Polygon(a).centroid.y-cy)<(14 if p.circle else 23)]
        assert len(holes)>=11
        report[p.name]=dict(outside_paint_mm2=round(outside,5),back_cutouts=len(bottom.interiors),
          grille_holes=len(holes),grille_open_mm2=round(sum(s.area for s in holes),2),foam_over_grille_mm2=round(open_area,5))
    svg('speaker_foam',35,74,[(surround(),None,'131c26')],17.5,37,-1)
    print(report)
    (BASE/'checks/patterns.json').write_text(json.dumps(report,indent=2))

if __name__=='__main__':cutlines(Path(sys.argv[1]))
