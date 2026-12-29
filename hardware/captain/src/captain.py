"""Captain R2, an Ahoy phone for Pi 3 B + ReSpeaker V2. All lengths in mm.
Run with --work PATH to keep the assembled render and gauge meshes there.
+X right, +Y rear, +Z up. CAD is in assembly space. Only print exports flip.
"""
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
# Edit after the coupons. MX values use the *same* offset as sample M.
PILOT2, PILOT25, PILOT3 = 1.65, 2.10, 2.50
SWITCH, STEM, PLATE = 14.15, 0.12, 1.50
Z, FLOOR, BACK = 44, 4.4, 196
PI = (-52.5,115)
EYES = [(-29.9,123.4),(30,123.4)]
PICO = (-38,50)
CRADLE_Y, CUP = 164, 67
SEAM = [(i*x,y) for i in (-1,1) for x,y in ((47,17),(74,99),(46,184))]
PI_PINS = [(PI[0]+x,PI[1]+y) for x in (23.5,81.5) for y in (3.5,52.5)]
PICO_PINS = [(PICO[0]+x,PICO[1]+y) for x in (-23.5,23.5) for y in (-5.7,5.7)]
PAD_PINS = [(x,y) for x in (-38.1,38.1) for y in (35,81)]
PERCH_PINS = [(i*x,CRADLE_Y+y) for i in (-1,1) for x,y in ((45,0),(63,-19),(59,17))]
HOOK = (62,164)
# Recommended PCB top view in the Kailh drawing. The loose-switch top view
# on the same sheet is rotated a quarter-turn from this board orientation.
SWITCH_CONTACTS = ((-3.81,2.54),(2.54,5.08))  # signal, shared ground
DIGITS = [(k,(i%3-1)*23,92.5-i//3*23) for i,k in enumerate('123456789*0#')]
ACTIONS = [('call',-60,68),('end',60,68)]
RECEIVER_BOTTOM = Z+9.6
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

def logo():
    def s(*p): return stroke(p,2.95)
    a=s((-24,-5),(-20,5),(-19.5,5),(-15.5,-5)).union(s((-22,-1.8),(-17.2,-1.8)))
    h=s((-11,-5),(-11,5)).union(s((-4,-5),(-4,5))).union(s((-11,0),(-4,0)))
    o=ring(4.5,0,4.05,5.05,2.96)
    y=s((12,5),(16,-.75),(20,5)).union(s((16,-.75),(16,-5)))
    bang=s((25.2,5.4),(24.8,-.65)).union(Point(24.5,-4.95).buffer(1.62,quad_segs=8))
    return unary_union([a,h,o,y,bang])

def shell_outline(delta,a,b):
    # Different front/rear radii preserve table area under the cradle.
    x=83-delta
    return (W('XY',origin=(0,0,a)).moveTo(-39,delta).lineTo(39,delta)
            .radiusArc((x,44),-(44-delta)).lineTo(x,BACK-30)
            .radiusArc((53,BACK-delta),-(30-delta)).lineTo(-53,BACK-delta)
            .radiusArc((-x,BACK-30),-(30-delta)).lineTo(-x,44)
            .radiusArc((-39,delta),-(44-delta)).close().extrude(b-a).val())

def pan():
    s=edge(shell_outline(.25,0,FLOOR),'<Z',2.0)
    s=join(s,[cyl(x,y,5.9,4,9.4) for x,y in PI_PINS]+[cyl(x,y,4.05,4,10) for x,y in PICO_PINS])
    holes=[cyl(x,y,3.55,-1,5) for x,y in SEAM]
    holes+=[cyl(x,y,PILOT25,3.38,10) for x,y in PI_PINS]
    holes+=[cyl(x,y,PILOT2,4.5,11) for x,y in PICO_PINS]
    # Air below the SoC and on both sides of the controller. Tie slots take 2.5 mm ties.
    holes+=[slot(x,147,25,3.2,-1,6,90) for x in range(-20,21,7)]
    holes+=[slot(x,90,24,3.2,-1,6,90) for x in range(-22,23,8)]
    holes+=[slot(x,y+dy,6,3.4,-1,6) for x,y in ((-72,50),(15,53),(-24,181),(22,181)) for dy in (-8,8)]
    return cut(s,holes)

def switch_cut(x,y,top,thickness,span=None):
    if span is None: span=SWITCH
    return [box(x,y,span,span,top-thickness-1,top+1),
            box(x,y,18.6,18.6,top-thickness-1,top-PLATE,.85)]

def face_art():
    # The two pupils are the actual sound openings. The hat band conceals K1.
    eye=affinity.scale(Point(-30,125).buffer(9,quad_segs=14),1.05,1.25)
    sparkle=Point(-33.45,130.4).buffer(3,quad_segs=9).union(Point(-25.85,119.45).buffer(1.45,quad_segs=6))
    patch=Polygon([(17.25,134),(42.75,131.5),(42.75,125),*arc(30,125,12.75,11.65,0,-180,22),(17.25,134)]).buffer(.75,quad_segs=6)
    band=stroke([(-30,141),(-7,138.35),(23,134),(41,132),(53,129.3),(67,126)],3.15)
    patch=patch.union(band)
    # Gold four-point star in the ink, not a loose piece.
    star=Polygon([(36.05+v*math.cos(a),126.85+v*math.sin(a)) for a,v in zip(np.arange(8)*math.pi/4,[4.45,1.55,5.2,1.55]*2)])
    cheeks=unary_union([stroke([(i*44,114.65),(i*51,116.4)],4.65) for i in (-1,1)])
    return [('ink',eye.union(patch)),('gold',star),('cream',sparkle),('pink',cheeks)]

def smile():
    return Polygon(arc(0,128.6,11.85,8.9,180,360,24)).buffer(.84,quad_segs=7)


def hood(with_hook=True,buttons=True):
    t=shell_outline(0,FLOOR,Z)
    # 45-degree start at the print bed, rolled shoulder after it.
    t=edge(t,'>Z',5.8)
    rim=W('XY').newObject([t]).edges(cq.selectors.BoxSelector((-90,-1,Z-5.81),(90,202,Z-5.79)))
    t=rim.fillet(10).val()
    t=t.cut(edge(shell_outline(3,3,Z-3.4),'>Z',5.3))
    t=join(t,[post(x,y,10,PILOT3,FLOOR,Z-2.7,10.5,False) for x,y in SEAM])
    # Cable windows open to seam for face-down printing. Keep SD inside with cover off.
    openings=[box(-79,143.1,28,62.2,3,32),
              box(-79,50,28,18,3,19.5),
              box(-23.5,190,21.6,28,3,36.8),
              box(11,190,44,28,3,20.5)]
    t=cut(t,openings)
    cuts=[box(0,58,66.5,89,38,46,7.8)]
    cuts += [cyl(x,y,PILOT25,38,46) for x,y in PAD_PINS]
    cuts += [cyl(x,y,3.5,37,46) for x,y in PERCH_PINS]
    if buttons:
        for _,x,y in ACTIONS: cuts.extend(switch_cut(x,y,Z,3.4))
    if with_hook: cuts.extend(switch_cut(*HOOK,Z,3.4))
    # Acoustic ports inside the eye and the patch.
    for x,y in EYES:
        cuts.append(cyl(x,y,5.6,38,46))
    cuts.append(geom(smile(),38,46))
    for i in [-1,1]:
        cuts.extend(slot(59*i,y,l,3.0,38,46,13*i) for y,l in ((27,11),(34,17),(41,21)))
    cuts.extend(slot(x,167,19,2.9,37,46,90) for x in range(-24,25,6))
    t=cut(t,cuts)
    return t.clean()

def pad(mode='mx'):
    s=box(0,58,84.8,102,Z,Z+3.4,16)
    s=edge(s,'>Z',1.15)
    holes=[cyl(x,y,3.05,43,48) for x,y in PAD_PINS]
    if mode=='mx':
        for k,x,y in DIGITS: holes.extend(switch_cut(x,y,Z+3.4,3.4))
    if mode=='matrix':
        holes.append(box(0,18.2,28,7.5,43,48,1.65))
    return cut(s,holes)

def cap(k,delta=None,extra=0):
    if delta is None: delta=STEM
    # The stem bottom enters the shroud but does not reach the bottom of the well.
    # Z=0 corresponds to the TOP of the switch slider, free or pressed.
    ishook=k=='hook'
    top=2.4+extra
    if ishook:
        s=edge(cyl(0,0,16,0,top),'>Z',.55)
    elif k in ('call','end'):
        s=edge(cyl(0,0,27,-5,top),'>Z',1.8)
        s=s.cut(cyl(0,0,23.6,-6,.6))
    else:
        s=edge(box(0,0,20.4,20.4,-5,top,4.95),'>Z',1.5)
        s=s.cut(box(0,0,17.6,17.6,-6,.6,3.15))
    # A notch faces the receiver. The underside of each visible key has
    # 0.6 mm of relief around the stem boss for the top of the housing.
    if ishook:
        s=s.cut(cyl(0,8,2.4,-1,3))
    else:
        s=s.cut(cq.Solid.makeCylinder(1.2,8,cq.Vector(0,7,-5),cq.Vector(0,1,0)))
    s=join(s,[cyl(0,0,5.52,-3.15,.8)])
    s=cut(s,[box(0,0,4+delta,1.30+delta,-4,0),
             box(0,0,1.10+delta,4+delta,-4,0)])
    if k not in ('plain','hook'): s=s.cut(geom(icon(k),top-.6,top+1))
    if k=='5': s=s.cut(cyl(0,-7.45,2.32,top-.8,top+1))
    return s.clean()

def perch(i,hook=True):
    x,y=i*CUP,CRADLE_Y
    # Outboard face is open. Seat height, not switch bottom-out, carries the phone.
    seat=cyl(x,y,65.8,Z,Z+9.6)
    guard=cyl(x,y,65.8,Z+9.5,Z+14.6).cut(cyl(x,y,59.5,Z+9,Z+16))
    s=join(seat,[guard]).intersect(box(4*i,y,148,90,Z-1,Z+16))
    # Trim far rear to fit the rolled corner. Feet sit flat on the roof.
    s=s.intersect(shell_outline(6,Z-1,Z+20))
    s=s.cut(box(0,y+39.5,198,24,Z-1,Z+20))
    holes=[cyl(a,b,PILOT3,Z-1,Z+7.7) for a,b in PERCH_PINS if a*i>0]
    if i==1 and hook: holes.append(cyl(*HOOK,22,Z-1,Z+12))
    return cut(s,holes)

def shell_grip():
    # Smooth waisted join. Print the dorsal (logo) plane on the bed.
    p=(W('XY',origin=(0,0,22)).moveTo(-56,-21)
       .spline([(-37,-17),(0,-14),(37,-17),(56,-21)],tangents=[(1,0),(1,0)],includeCurrent=True)
       .lineTo(56,21)
       .spline([(37,17),(0,14),(-37,17),(-56,21)],tangents=[(-1,0),(-1,0)],includeCurrent=True)
       .close().extrude(21.8))
    return p.edges('<Z').fillet(7.6).edges('>Z').chamfer(4.2).val()

def cup_pins(i):
    return [(i*CUP+dx,dy) for dx,dy in ((-15.3,-15.3),(15.3,-15.3),(0,21.65))]

def receiver():
    # Two prints close the cavities. A left-hand exit opens to the seam.
    core=shell_grip()
    for i in (-1,1):
        x=i*CUP
        s=cyl(x,0,56,5,43)
        s=edge(s,'>Z',6)
        s=W('XY').newObject([s]).edges(cq.selectors.BoxSelector((x-30,-30,36.99),(x+30,30,37.01))).fillet(10).val()
        core=core.fuse(spin(s,x,0,90),tol=1e-5)
    core=core.clean().cut(box(0,0,210,80,43,46)).clean()
    holes=[]
    for i in (-1,1):
        x=i*CUP
        # Back cavities stop below the logo. Retain a resilient dome wall.
        holes.append(edge(cyl(x,0,49,4,38),'>Z',6))
    core=cut(core,holes)
    core=join(core,[post(x,y,9.45,PILOT25,5,39.5,10,False) for i in (-1,1) for x,y in cup_pins(i)])
    # Keep driver in place with an insulating foam annulus on the back rim.
    back=cyl(-CUP,0,28,11.2,38.8).cut(cyl(-CUP,0,21,10,40))
    back=back.cut(box(-CUP-13,0,15,12,10,40))
    core=join(core,[back])
    # Exit: add jacket stop behind this wall.
    core=core.cut(box(-93,0,10,4.8,4,10.2))
    return core.clean()

def disc(i):
    # Both covers have recessed screw heads. Only one contains a driver.
    x=i*CUP
    s=edge(cyl(x,0,57.8,0,5),'<Z',1.6)
    holes=[]
    for a,b in cup_pins(i):
        holes.extend([cyl(a,b,3.05,-1,8),cyl(a,b,6.15,-1,2.4)])
    if i==-1:
        # ID 29, nominal 28 mm driver. Leave space for an annular gasket.
        lip=cyl(x,0,32.8,4.9,11).cut(cyl(x,0,29,4.5,12))
        lip=lip.cut(box(x-16,0,8,7,4,13))
        s=join(s,[lip])
        holes.extend(slot(x,y,l,2.5,-1,7) for y,l in ((-8,11),(-4,18),(0,21),(4,18),(8,11)))
    else:
        # A tactile compass star distinguishes the passive end.
        art=Polygon([(x+v*math.cos(a),v*math.sin(a)) for a,v in zip(np.arange(8)*math.pi/4,[12,4.5]*4)])
        holes.append(geom(art.difference(art.buffer(-1.05)).simplify(.025),-1,.5))
    return cut(s,holes)

def gauges():
    # Three independent variables on one switch strip, three labelled fit columns.
    s=box(0,0,80,42,0,3.4,4)
    for i in (-1,0,1):
        x=25*i
        s=cut(s,[box(x,6,14.15+.15*i,14.15+.15*i,-1,5),
                 box(x,6,18.6,18.6,PLATE,5,.85)])
        for j,d in enumerate((1.65,2.10,2.50)):
            s=s.cut(cyl(x+7*(j-1),-11,d+.1*i,-1,5))
    # A through notch at left identifies the tight column.
    s=s.cut(cyl(-40,0,5,-1,6))
    return s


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

def make(work,step=True):
    out=BASE/'print'
    work.mkdir(exist_ok=True,parents=True)
    scene,assy,stats,meshes=[],[],{},{}
    def graphic(name,shape,color,layer='base',kind='detail'):
        path=work/(name+'.stl')
        shape.exportStl(str(path),.028,.115,relative=False)
        scene.append(dict(name=name,color=color,layer=layer,kind=kind))
    def part(name,s,color,layer,flip=False,alternate=False):
        assert s.isValid() and len(s.Solids())==1, (name,s.isValid(),len(s.Solids()))
        p=out/name
        p.parent.mkdir(exist_ok=True,parents=True)
        if not alternate:
            assy.append(s)
            graphic(p.name,s,color,layer,'part')
        f=s.rotate((0,0,0),(1,0,0),180) if flip else s
        bb=f.BoundingBox()
        f=f.translate((-bb.xmin,-bb.ymin,-bb.zmin))
        f.exportStl(str(p.with_suffix('.stl')),.028,.115,relative=False)
        m=trimesh.load(p.with_suffix('.stl'),process=True)
        assert m.is_volume and m.body_count==1 and m.is_winding_consistent, name
        assert abs(m.volume-s.Volume())/s.Volume()<.007, name
        m.apply_translation(-m.bounds[0])
        meshes[p.name]=m
        write3mf(p.with_suffix('.3mf'),[(p.name,m)])
        dims=[round(float(i),3) for i in m.extents]
        assert max(dims)<210 and min(dims)>1
        stats[name]=dict(mm=dims,volume_cm3=round(float(m.volume)*.001,3),faces=len(m.faces),
                        brep_valid=True,watertight=True,bodies=1,positive=True,face_down=flip)
        print(name,dims,flush=True)

    def gang(name,placements):
        plates=[]
        for k,x,y in placements:
            m=meshes[k].copy()
            m.apply_translation((x,y,0))
            plates.append((k,m))
        write3mf(out/(name+'.3mf'),plates)

    base=pan()
    part('01_body/01_hull',base,'base','base')
    head=hood()
    part('01_body/02_face',head,'shell','face',True)
    # Color references only. Apply the full-scale art sheet or use paint.
    for name,g in face_art():
        s=geom(g,44,44.08 if name in ('ink','pink') else 44.15)
        for x,y in EYES:
            s=cut(s,[cyl(x,y,5.6,42,46)])
        graphic('face_'+name,s,name,'face')
    part('01_body/03_switchboard',pad(),'deck','pad',True)
    placements=[]
    for k,x,y in DIGITS+ACTIONS:
        tag={'*':'star','#':'hash'}.get(k,k)
        color={'*':'mint','0':'gold','#':'lilac','call':'green','end':'red'}.get(k,'cream')
        pos=(x,y,Z+(3.4 if len(k)==1 else 0)+10)
        name='key_'+tag
        part('02_keys/'+name,cap(k).translate(pos),color,'keys',True)
        graphic('legend_'+tag,geom(icon(k),1.8,2.28).translate(pos),'cream' if len(k)>1 else 'ink','keys')
        if k=='5': graphic('dot',cyl(x,y,2.32,1.6,2.18).translate((0,-7.45,pos[2])),'ink','keys')
        placements.append((name,x+65-(3.5 if len(k)>1 else 0),100-y))
    gang('02_keys/all_14_as_one_plate',placements)
    for i,tag in [(-1,'left'),(1,'right')]:
        part('03_receiver/seat_'+tag,perch(i),'seat','seat')
    part('03_receiver/hook_button',cap('hook').translate((*HOOK,RECEIVER_BOTTOM-2.4)),'gold','seat',True)
    move=(0,CRADLE_Y,RECEIVER_BOTTOM)
    part('03_receiver/receiver',receiver().translate(move),'red','receiver',True)
    graphic('wordmark',geom(logo(),43,43.08).translate(move),'cream','receiver')
    graphic('voice',group([slot(i*x,0,w,2.8,43,43.08,90).translate(move) for i in (-1,1) for x,w in [(62,11),(68,19),(74,11)]]),'lip','receiver')
    for i,tag in [(-1,'listen'),(1,'star')]:
        part('03_receiver/cover_'+tag,disc(i).translate(move),'lip','covers',i==1)
    part('04_options/blank',pad('blank'),'deck','pad',True,True)
    part('04_options/membrane_419',pad('matrix'),'deck','pad',True,True)
    part('04_options/face_simple',hood(False,False),'shell','face',True,True)
    part('04_options/key_plain',cap('plain'),'cream','keys',True,True)
    part('00_start/fit_strip',gauges(),'shell','test',False,True)
    for tag,j in [('L',-1),('M',0),('R',1)]:
        part('00_start/stem_'+tag,cap('plain',delta=.12+.1*j),'cream','test',True,True)
    gang('00_start/first_plate',[('fit_strip',0,28),('stem_L',5,0),('stem_M',30,0),('stem_R',55,0)])
    # The exact board landing as a minimal bridge for an early physical check.
    trial=base.intersect(box(0,143,68,59,-1,12))
    part('00_start/pi_grid',trial,'base','test',False,True)
    if step:
        (BASE/'cad').mkdir(exist_ok=True)
        cq.exporters.export(group(assy),str(BASE/'cad'/'captain.step'))
    electronics(graphic)
    (work/'scene.json').write_text(json.dumps(scene,indent=1))
    (BASE/'checks').mkdir(exist_ok=True)
    (BASE/'checks'/'solids.json').write_text(json.dumps(stats,indent=2))

def electronics(g):
    """Reference envelopes for review only. These are not fabrication drawings."""
    def el(n,s,c='pcb',l='pi'): g(n,s,c,l,'envelope')
    def deco(n,s,c,l='pi'): g(n,s,c,l)
    pi=box(-10,143,85,56,9.4,11,3)
    el('pi3',cut(pi,[cyl(x,y,2.75,9,12) for x,y in PI_PINS]))
    for j,y in enumerate([124,142,160.75]):
        el('port_'+str(j),box(-46,y,18,15.5,11,27 if j<2 else 24.5,.55),'metal')
        if j<2:
            for k in (-1,1): deco('usb_%s_%s'%(j,k),box(-55.02,y,.18,12.8,16.25+k*3.75,21.75+k*3.75),'ink')
    for tag,x,w,d,h in [('power',21.9,9,6,4),('hdmi',.5,15,12,6.5),('av',-21,7,13,6)]:
        el(tag,box(x,172.5-d/2,w,d,11,11+h,.4),'metal' if tag!='av' else 'black')
    el('sd',box(22,143,23,12,6.8,9.4,.5),'black')
    el('heat',box(-6,149,16,16,11,18,.55),'black')
    deco('fins',group([box(i,149,1,16,18,22) for i in range(-13,2,2)]),'black')
    el('pins',box(0,118.5,51,5.1,11,22.7),'black','hat')
    hat=box(0,130,65,30,22.7,24.3,2)
    el('hat',cut(hat,[cyl(x,y,2.75,22,25) for x in (-29,29) for y in (118.5,141.5)]),'turq','hat')
    el('J5',box(-23.5,138.5,7.5,15,24.3,31,.6),'black','hat')
    el('J2',box(-6.5,141,7,9,24.3,30,.35),'cream','hat')
    for j,x in enumerate((3.5,17.5)): el('grove'+str(j),box(x,141,12,9.5,24.3,31.1,.4),'cream','hat')
    el('K1',box(16.5,127.1,6,6,24.3,29.4,.4),'black','hat')
    for j,(x,y) in enumerate(EYES): el('mic'+str(j),box(x,y,3.6,2.7,24.3,25.55,.35),'metal','hat')
    for j,x in enumerate((-8,0,8)): el('led'+str(j),box(x,127.1,4.8,4.8,24.3,26.4,.3),'light','hat')
    pico=box(*PICO,51,21,10,11,1)
    el('pico',cut(pico,[cyl(x,y,2.1,9,12) for x,y in PICO_PINS]),'turq','pico')
    el('microUSB',box(-61,50,7,8,11,14,.3),'metal','pico')
    deco('rp2040',box(-38,50,7,7,11,12,.25),'black','pico')
    for j,y in enumerate((41.11,58.89)):
        deco('contacts'+str(j),group([cyl(-62.13+2.54*i,y,1.62,11,11.2) for i in range(20)]),'brass','pico')
    for j,(k,x,y) in enumerate(DIGITS+ACTIONS+[('hook',*HOOK)]):
        a=Z+(3.4 if j<12 else 0)
        s=join(box(x,y,13.95,13.95,a-5,a+.05,.45),[box(x,y,15.6,15.6,a,a+1,.7),box(x,y,12,12,a+.9,a+6.2,1)])
        # The moving slider and contacts are omitted. Provide its axial travel well.
        s=s.cut(box(x,y,6.9,6.9,a+2.6,a+7,.7))
        el('switch_%02d'%j,s,'black','switch' if j<12 else 'side')
        deco('pins_%02d'%j,group([cyl(x+dx,y+dy,.9,a-8.3,a-5) for dx,dy in SWITCH_CONTACTS]),'brass','switch' if j<12 else 'side')
    el('driver',cyl(-CUP,CRADLE_Y,28,RECEIVER_BOTTOM+5.6,RECEIVER_BOTTOM+10),'metal','driver')
    for j,(pins,d,z,l) in enumerate([(PAD_PINS,4.8,47.4,'pad'),(PI_PINS,4.55,11,'pi'),(PICO_PINS,3.2,11,'pico')]):
        heads=[cut(cyl(x,y,d,z,z+1.42),[box(x,y,2.55,.69,z+.7,z+2),box(x,y,.69,2.55,z+.7,z+2)]) for x,y in pins]
        deco('heads'+str(j),group(heads),'metal' if j else 'black',l)
    deco('feet',group([cyl(x,y,12,-4,0) for x in (-34,34) for y in (13,183)]),'black','base')

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work',type=Path,default=None)
    parser.add_argument('--fit',default='MMMMM',help='L/M/R from strip for switch, socket, M2, M2.5, M3 respectively')
    parser.add_argument('--out',type=Path,help='New directory for a custom fit. Leave out only for the nominal rebuild.')
    parser.add_argument('--no-step',action='store_true')
    args=parser.parse_args()
    code=args.fit.upper()
    if len(code)!=5 or not set(code)<=set('LMR'):
        parser.error('Use five L, M or R choices, e.g. MRMMM.')
    if not args.out and code!='MMMMM':parser.error('Provide a new --out directory for a refit.')
    if args.out:
        BASE=args.out.resolve()
        BASE.mkdir(parents=True,exist_ok=False)
    sw,st,d2,d25,d3=('LMR'.index(v)-1 for v in code)
    SWITCH+=sw*.15
    STEM+=st*.10
    PILOT2+=d2*.10
    PILOT25+=d25*.10
    PILOT3+=d3*.10
    make(args.work or BASE/'.work',not args.no_step)
    if args.out:(BASE/'fit-choice.txt').write_text(code+'\n')
