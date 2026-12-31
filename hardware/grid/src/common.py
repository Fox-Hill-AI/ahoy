"""Adapted from Captain R2. Geometry, lettering, key sockets and 3MF writer."""
from pathlib import Path
import argparse, json, math, zipfile
from xml.sax.saxutils import escape
import cadquery as cq
import numpy as np
from shapely.geometry import LineString, Polygon, Point
from shapely import affinity
from shapely.ops import unary_union
import trimesh

BASE = Path(__file__).resolve().parents[1]
SWITCH, STEM, PLATE = 14.15, .12, 1.50
W = cq.Workplane
def box(x,y,w,h,a,b,r=0):
    p=W('XY',origin=(x,y,a)).box(w,h,b-a,centered=(True,True,False))
    return p.edges('|Z').fillet(r).val() if r else p.val()

def cyl(x,y,d,a,b):
    return cq.Solid.makeCylinder(d/2,b-a,cq.Vector(x,y,a))

def spin(s,x,y,deg): return s.rotate((x,y,0),(x,y,1),deg)
def slot(x,y,w,h,a,b,deg=0):
    return spin(W('XY',origin=(x,y,a)).slot2D(w,h).extrude(b-a).val(),x,y,deg)

def group(items): return cq.Compound.makeCompound(list(items))
def join(s,items):
    items=list(items)
    return s.fuse(*items).clean() if items else s

def cut(s,items):
    items=list(items)
    return s.cut(*items).clean() if items else s

def edge(s,side,size,rounding=False):
    t=W('XY').newObject([s]).faces(side).edges()
    return (t.fillet(size) if rounding else t.chamfer(size)).val()

def post(x,y,d,pilot,a,b,depth,up=True):
    hole=cyl(x,y,pilot,b-depth,b+1) if up else cyl(x,y,pilot,a-1,a+depth)
    return cyl(x,y,d,a,b).cut(hole)

def geom(g,a,b):
    """Extrude vector art. Keep small corners out of the screw and switch fits."""
    def wire(line):
        return cq.Wire.makePolygon([cq.Vector(x,y,a) for x,y in list(line.coords)[:-1]],close=True)
    def poly(p):
        return cq.Solid.extrudeLinear(wire(p.exterior),[wire(q) for q in p.interiors],(0,0,b-a))
    return group(poly(p) for p in (g.geoms if hasattr(g,'geoms') else [g]) if p.area>.001)

def stroke(coords,width):
    return LineString(coords).buffer(width/2,quad_segs=6)

def arc(x,y,rx,ry,lo,hi,n=14):
    return [(x+rx*math.cos(t),y+ry*math.sin(t)) for t in np.linspace(math.radians(lo),math.radians(hi),n)]

def ring(x,y,rx,ry,w):
    return stroke(arc(x,y,rx,ry,0,360,28)[:-1]+[(x+rx,y)],w)

def icon(k):
    """Original monoline legends. Nominal 11 mm figures, round ends."""
    def line(*points): return stroke(points,1.94)
    if k=='1': return line((-2.5,2.8),(.45,4.6),(.45,-4.6)).union(line((-2,-4.6),(2.8,-4.6)))
    if k=='2': return line((-3,2.45),*arc(0,2.04,3.06,2.62,167,-40),(-3.17,-4.55),(3.28,-4.55))
    if k=='3': return line((-2.75,4.45),(2.55,4.45),(-.9,.46),*arc(-.12,-2,3.24,2.65,98,-154))
    if k=='4': return line((1.55,-4.65),(1.55,4.52),(.6,4.52),(-3.68,-1.48),(3.55,-1.48))
    if k=='5': return line((2.62,4.51),(-2.37,4.51),(-2.73,.05),*arc(-.05,-1.68,3.18,2.98,137,-144))
    if k in '69':
        g=ring(0,-1.76,3.11,2.90,1.92).union(line((-2.78,-.42),(-2.06,1.08),(1.15,4.69)))
        return affinity.rotate(g,180,origin=(0,0)) if k=='9' else g
    if k=='7': return line((-3.24,4.46),(3.12,4.46),(-1.16,-4.66))
    if k=='8': return ring(0,2.37,2.88,2.26,1.88).union(ring(0,-2.25,3.26,2.45,1.88))
    if k=='0': return ring(0,0,3.25,4.6,2)
    if k=='*': return unary_union([affinity.rotate(stroke([(-4.9,0),(4.9,0)],2.15),d,origin=(0,0)) for d in (30,90,150)])
    if k=='#': return unary_union([stroke([(-4.65,i),(4.65,i)],1.76).union(stroke([(i-1,-4.6),(i+1,4.6)],1.76)) for i in (-1.94,1.94)])
    if k in ['call','end']:
        t=stroke(arc(0,-6,7.25,8,24,156),2.74)
        for i in (-1,1):
            t=t.union(affinity.translate(affinity.rotate(Polygon([(-1.86,-1.45),(1.86,-1.45),(1.86,1.45),(-1.86,1.45)]).buffer(.96,quad_segs=4),-18*i),6*i,-1.08))
        return affinity.rotate(t,137,origin=(0,0)) if k=='call' else t
    raise KeyError(k)

def switch_cut(x,y,top,thickness,span=None):
    if span is None: span=SWITCH
    return [box(x,y,span,span,top-thickness-1,top+1),
            box(x,y,18.6,18.6,top-thickness-1,top-PLATE,.85)]

def labelmark(k):
    if k in ('end','call'):return affinity.scale(icon(k),.88,.88,origin=(0,0))
    return affinity.translate(affinity.scale(icon(k),.80,.80,origin=(0,0)),0,2.66)

def cap(k,delta=None):
    if delta is None:delta=STEM
    # Z0 is the top of the slider. Nominal 0.6 mm of internal headroom.
    action=k in ('end','call')
    s=edge(cyl(0,0,23.7,-5,2.4) if action else box(0,0,20.4,20.4,-5,2.4,4.95),'>Z',1.5 if action else 1.15)
    s=s.cut(box(0,0,17.6,17.6,-6,.6,3.75 if action else 3.15))
    # Rear mark helps orient blank caps. Chamfered skirt prints face down.
    s=s.cut(cq.Solid.makeCylinder(1.2,8,cq.Vector(0,7,-5),cq.Vector(0,1,0)))
    s=join(s,[cyl(0,0,5.52,-3.15,.8)])
    s=cut(s,[box(0,0,4+delta,1.30+delta,-4,0),
             box(0,0,1.10+delta,4+delta,-4,0)])
    if k!='plain':
        s=s.cut(geom(labelmark(k),1.80,3))
        if not action:
            s=s.cut(box(0,-5,15,4.4,1.95,3,1.4))
        if k=='5':
            s=cut(s,[cyl(i*6.3,2.65,2.36,1.50,3) for i in (-1,1)])
    return s.clean()

def write3mf(path, items):
    """Minimal 3MF Core. Each item is independently selectable. No machine setup."""
    model=['<?xml version="1.0" encoding="UTF-8"?>',
           '<model unit="millimeter" xml:lang="en-US" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"><resources>']
    for idx,(name,m) in enumerate(items,1):
        model.append(f'<object id="{idx}" name="{escape(name)}" type="model"><mesh><vertices>')
        model.extend('<vertex x="%.8f" y="%.8f" z="%.8f"/>'%tuple(v) for v in m.vertices)
        model.append('</vertices><triangles>')
        model.extend('<triangle v1="%d" v2="%d" v3="%d"/>'%tuple(v) for v in m.faces)
        model.append('</triangles></mesh></object>')
    model.append('</resources><build>')
    model.extend('<item objectid="%d"/>'%i for i in range(1,len(items)+1))
    model.append('</build></model>')
    with zipfile.ZipFile(path,'w',compression=zipfile.ZIP_DEFLATED) as pack:
        pack.writestr('[Content_Types].xml','<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/></Types>')
        pack.writestr('_rels/.rels','<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Target="/3D/3dmodel.model" Id="rel0" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/></Relationships>')
        pack.writestr('3D/3dmodel.model',''.join(model))
