"""Read the smoke-test toolpaths at the snap lip and cap legends.
Assumes PrusaSlicer 2.9.8 default extrusion syntax and the supplied plate positions.
Only inspect. Never send the generic output to a printer.
"""
from collections import defaultdict
import re, math
def trace(raw,maxheight):
    z=0
    x=y=None
    paths=defaultdict(list)
    for s in raw.splitlines():
        if s.startswith(';Z:'):
            z=float(s[3:])
            if z>maxheight:break
        if s.startswith('G1 X'):
            g=re.match(r'G1 X([.\d\-]+) Y([.\d\-]+)',s)
            if not g:continue
            xn,yn=map(float,g.groups())
            if x is not None and ' E' in s and z:paths[z].append(((x,y),(xn,yn)))
            x,y=xn,yn
    return paths

def lip(name,raw):
    points=[(34,12)]
    if name=='shell':
        from grid import KEYS,DEPTH
        points=[(x,DEPTH-y) for _,x,y in KEYS]
    heights=[]
    traces=trace(raw,2.12)
    for x,y in points:
        radii={}
        for z,paths in traces.items():
            xx=[abs(a-x) for (a,b),(c,d) in paths if abs(a-c)<.05 and min(b,d)<=y<=max(b,d)]
            if xx:radii[z]=min(xx)
        result=max(z for z,r in radii.items() if 6.85<r<7.9)
        assert any(9.15<r<10 for z,r in radii.items() if z>result),radii
        heights.append(result)
    return heights

def letters(raw):
    from grid import KEYS, labelmark,keyname
    from shapely.geometry import MultiLineString
    outlines={z:MultiLineString(v) for z,v in trace(raw,.92).items() if v}
    depths={}
    for k,x,y in KEYS:
        delta=11.85 if k in ('call','end') else 10.2
        mark=labelmark(k)
        # Sample well inside the broad strokes so the perimeter on the paper face cannot count.
        t=mark.buffer(-.42)
        assert not t.is_empty
        import shapely.affinity as xf
        g=xf.translate(xf.scale(t,1,-1,origin=(0,0)),x+delta,120-y+delta)
        at=[round(z,3) for z,lines in outlines.items() if lines.intersects(g)]
        depths[keyname(k)]=at[0] if at else None
    return depths

def inspect(name,raw):
    if name in ('shell','switch_plate','try_a_key','first_checks'):
        r=lip(name,raw)
        assert all(q==1.5 for q in r),(name,r)
        return dict(switch_lip_top_mm=r)
    if name=='all_14':
        r=letters(raw)
        assert set(r.values())=={.75},r
        return dict(first_legend_fill_layer_top_mm=r)
    return {}
