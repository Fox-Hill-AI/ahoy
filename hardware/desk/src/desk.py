"""Ahoy Desk R3. One inverted shell, millimetres. Run from the desk folder.
Origin is Pi board front left (USB on the left). Z0 is the open skirt rim.
Each shell includes its own hanging posts, key spring, overtravel bar and grille.
"""
from common import *
from dataclasses import dataclass

Z=39.2
ROOF=36
PI_LOW,PI_HIGH=8,9.6
HAT_GAP=11.70
HAT_TOP=PI_HIGH+HAT_GAP+1.6
K1=(69.3,12.5)
LEDS=(49.3,52.5,55.7)
BUTTON_HEIGHT=5.1
NOSE=29.35
SHIM=1.10
PILOT=2.1
M2PILOT=1.65
MX=14.15
OPEN_IO=False
SHORT_MIC=False
PITCH=63.3
MICS=[(23.4,9.1),(81.65,9.1)]
PINS=[(x,y) for x in (23.5,81.5) for y in (3.5,52.5)]
PICO=[(x,y) for x in (7.5,54.5) for y in (-54.7,-43.3)]
KEYS=[(c,43+(j%3-1)*23,-14.5-23*(j//3)) for j,c in enumerate('123456789*0#')]
@dataclass(frozen=True)
class Product:
    name:str
    x:float
    y:float
    w:float
    h:float
    rad:float
    sp:tuple
    mounts:tuple
    grid:str=''
    @property
    def circle(self):return self.name=='orbit'
    @property
    def feet(self):
        xx,yy=(([0,86],[-29,53]) if self.circle else
               ([18,118],[-92,55]) if self.grid else ([17,120],[-12,56]))
        return [(x,y) for x in xx for y in yy]
    def pins(self,span=None):
        if span is None:span=PITCH
        return [(self.sp[0]+dx,self.sp[1]+dy) for i in (-1,1) for j in (-1,1)
                for dx,dy in ([(i*span/2,j*12)] if self.circle else [(i*12,j*span/2)])]
BAND=Product('band',68.5,22,157,92,19,(117,20),((4,-13),(95,-15),(138,54),(6,60)))
ORBIT=Product('orbit',43,8,156,156,78,(43,-29),((0,-39),(100,-23),(7,65),(93,48)))
def grid(kind):
    return Product('grid_'+kind,68,-18.5,156,173,20,(114,-43),((7,-92),(131,-92),(130,53),(5,60)),kind)
MODELS=[BAND,ORBIT,grid('mx'),grid('film')]

def outline(p,offset,a,b):
    if p.circle:return cyl(p.x,p.y,p.w-2*offset,a,b)
    return box(p.x,p.y,p.w-2*offset,p.h-2*offset,a,b,p.rad-offset)

def caseblank(p):
    # No overhanging bottom flange. The face goes directly on the build plate.
    t=edge(outline(p,0,0,Z),'>Z',4)
    roll=W('XY').newObject([t]).edges(cq.selectors.BoxSelector((-78,-140,Z-4.01),(170,110,Z-3.99)))
    t=roll.fillet(6).val()
    t=edge(t,'<Z',.95)
    t=t.cut(edge(outline(p,2.85,-1,ROOF),'>Z',3.15))
    # Set up Wi-Fi before loading the board. One power cable for the two small shells.
    openings=[box(74.5,79,16.0,41,-1,18.2)]
    if OPEN_IO:
        openings=[box(-28,29,56,61,-1,28.5),box(62,79,44.2,41,-1,19.2)]
    if p.grid:
        if not OPEN_IO:openings.append(box(-28,9,56,18,-1,26.9))
        openings.append(box(-20,-49,41,17,-1,19.3))
    return cut(t,openings)

def relief(t):
    for x,y in MICS:
        # Open-ended microphone shrouds terminate above the solder joints.
        # A physical echo test determines whether to retain or omit these.
        if not SHORT_MIC:
            t=join(t,[cyl(x,y,7.9,27.4,36.25)])
        t=t.cut(cyl(x,y,4.85,26.6,41))
    # Continuous pill over the three APA102s.
    t=t.cut(slot(52.5,12.2,14.8,5.0,34,41))
    return t

def flex(t):
    # The paddle and body are one solid, with a U slot and two round reliefs.
    # Width 12.0. A separate depth cut sets the leaf thickness to 2.10.
    island=box(70.5,28.0,12,46,33,41,5.3)
    outer=box(70.5,28.0,13.90,47.90,33,41,6.25)
    kerf=outer.cut(island).intersect(box(70.5,24,22,45,32,42))
    t=cut(t,[kerf]+[cyl(a,46.2,2.4,32,42) for a in (64.025,76.975)])
    t=t.cut(box(70.5,24.8,13.0,42.8,33,37.10,5.9))
    # A tongue rooted at the rear. Its short peg is extended with a measured soft dot.
    peg=cyl(*K1,5.3,NOSE,37.4)
    t=join(t,[peg])
    # A 15.5 mm bridge limits downward displacement at the tip. Check for droop.
    stops=[box(x,5.4,2.4,3.0,33.25,36.45,.46) for x in (61.55,79.25)]
    t=join(t,stops)
    return join(t,[box(70.4,5.4,17.85,2.8,33.25,35.80,.42)])

def pi_supports(t):
    supports=[]
    for x,y in PINS:
        z=HAT_TOP if y<20 else PI_HIGH
        # The right rear tip needs clearance beside the Pi power socket.
        d=4.8 if x>60 and y>40 else 5.4
        p=post(x,y,d,PILOT,z,36.6,7.6,False)
        if y>40:
            p=join(p,[cyl(x,y,6.6,17.7,36.5)])
        supports.append(p)
    return join(t,supports)

def speaker_supports(t,p):
    # Printed 2.6 bosses, leaving a 3.0 gap to the speaker with a 0.4 isolator.
    # Pilot holes continue 2.5 into the roof.
    t=join(t,[cyl(x,y,5.65,33.4,36.35) for x,y in p.pins()])
    return cut(t,[cyl(x,y,PILOT,32,38.4) for x,y in p.pins()])

def grille(p):
    cx,cy=p.sp
    holes=[]
    if p.circle:
        # Four nested stadiums inside the gasket. Match the high-contrast dial ring.
        for i in range(-3,4):holes.append(cyl(cx+3*i,cy,1.94,35,41))
        for ring in range(1,5):
            r=3.07*ring
            for sign in (-1,1):
                for j in range(-2,3):
                    holes.append(cyl(cx+3*j,cy+sign*r,1.94,35,41))
                for i in range(ring*3+1):
                    a=math.pi*(i/(ring*3)-.5)
                    holes.append(cyl(cx+sign*(9+math.cos(a)*r),cy+math.sin(a)*r,1.94,35,41))
    elif p.grid:
        # Dot-matrix motif. The hole pitch leaves at least 1.9 of material.
        for j in range(-5,6):
            for i in range(-3,4):
                if math.hypot(max(0,abs(j*4.33)-9.35),i*4.33)>12.35:continue
                holes.append(cyl(cx+i*4.33,cy+j*4.33,2.42,35,41))
    else:
        # Graduated grille slots, the silhouette of an audio waveform.
        for j,w in enumerate([10,17,22,25,26,26,26,25,22,17,10]):
            holes.append(slot(cx,cy+(j-5)*4.02,w,2.35,35,41))
    return holes

def air(t,p):
    openings=[]
    # Move the exhaust to the rear wall. The short roofs bridge 2.5 mm.
    if p.circle:
        for i in range(-7,8):
            a=math.radians(3.40*i)
            x=p.x+77*math.sin(a)
            y=p.y+77*math.cos(a)
            v=box(x,y,2.5,12,21.8,31.7)
            openings.append(spin(v,x,y,-a*180/math.pi))
    else:
        for start in (10.8,91.6):
            for i in range(6):
                openings.append(box(start+4.65*i,67,2.5,9,10.6,29.0))
    return cut(t,openings)

def body(p):
    t=caseblank(p)
    t=air(t,p)
    t=flex(relief(t))
    t=pi_supports(t)
    t=speaker_supports(t,p)
    t=cut(t,grille(p))
    if p.grid:
        if p.grid=='mx':
            t=cut(t,[c for _,x,y in KEYS for c in switch_cut(x,y,Z,3.2,MX)])
        else:
            t=t.cut(box(43,-85.9,24.8,6.9,34,41,1.8))
        t=join(t,[post(x,y,4.0,M2PILOT,15,36.4,6.4,False) for x,y in PICO])
    # A thin cut sheet or one optional print closes the underside.
    t=join(t,[post(x,y,7.5,PILOT,0,36.5,7.6,False) for x,y in p.mounts])
    return t.clean()

def back(p):
    t=outline(p,1.25,-2,0)
    holes=[cyl(x,y,3.1,-3,1) for x,y in p.mounts]
    holes.extend(slot(x,27,26,2.9,-3,1,90) for x in range(20,75,6))
    if p.grid:holes.extend(slot(x,-40,21,2.9,-3,1,90) for x in range(36,83,6))
    return cut(t,holes)

def trial():
    # One saddle for K1 and both mics plus the real upper and lower mounting planes.
    t=join(box(52.5,11.8,69,24,ROOF,Z,4),[box(69,34,36,46,ROOF,Z,5),box(23.5,36,10,42,ROOF,Z,4)])
    return pi_supports(flex(relief(t))).clean()
def audio_test():
    return speaker_supports(box(117,20,35,74,ROOF,Z,3).cut(box(117,20,25,50,35,41,5)),BAND)
def switch_sample():
    t=box(0,0,68,24,ROOF,Z,3.8)
    t=cut(t,[c for i in (-1,0,1) for c in switch_cut(i*22,0,Z,3.2,14.15+.15*i)])
    return t.cut(cyl(-34,0,3.4,35,41))

def solid(name,s,flip=True,step=True):
    assert s.isValid() and len(s.Solids())==1,name
    path=BASE/'print'/name
    path.parent.mkdir(exist_ok=True,parents=True)
    if step:
        (BASE/'cad').mkdir(exist_ok=True)
        cq.exporters.export(s,str(BASE/'cad'/(path.name+'.step')))
    a=s.rotate((0,0,0),(1,0,0),180) if flip else s
    b=a.BoundingBox()
    a=a.translate((-b.xmin,-b.ymin,-b.zmin))
    a.exportStl(str(path.with_suffix('.stl')),.031,.115,relative=False)
    t=trimesh.load(path.with_suffix('.stl'))
    assert t.is_volume and t.body_count==1 and t.is_winding_consistent,name
    assert abs(t.volume-s.Volume())/s.Volume()<.004
    t.apply_translation(-t.bounds[0])
    write3mf(path.with_suffix('.3mf'),[(path.name,t)])
    dims=[round(float(v),3) for v in t.extents]
    assert max(dims)<205 and min(dims)>1
    print(name,dims,round(s.Volume()/1000,2),flush=True)
    return dict(brep_valid=s.isValid(),solids=len(s.Solids()),volume_cm3=round(s.Volume()/1000,4),dimensions_mm=dims,watertight=t.is_volume,triangles=len(t.faces),face_down=flip)

def model(work,p,stats):
    t=body(p)
    stats[p.name]=solid('01_shell/'+p.name,t)
    t.exportStl(str(work/(p.name+'.stl')),.031,.115,relative=False)
    if p.grid!='film' or 'grid_base' not in stats:
        b=back(p)
        key='grid' if p.grid else p.name
        stats[key+'_base']=solid('02_optional_base/'+key+'_base',b,False)
        b.exportStl(str(work/(key+'_base.stl')),.031,.115,relative=False)
def make(work,names):
    stats={}
    work.mkdir(parents=True,exist_ok=True)
    (BASE/'checks').mkdir(exist_ok=True)
    if 'tests' in names or not names:
        for key,make_part in [('button_test',trial),('speaker_test',audio_test),('mx_test',switch_sample)]:
            stats[key]=solid('00_test/'+key,make_part(),True,False)
    for p in MODELS:
        if p.name in names or not names:model(work,p,stats)
    if not names:(BASE/'checks/geometry.json').write_text(json.dumps(stats,indent=2))
if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('work',type=Path)
    parser.add_argument('targets',nargs='*')
    parser.add_argument('--gap',type=float,default=11.7,help='actual clear mm between the Pi and HAT')
    parser.add_argument('--nose',type=float,default=29.35,help='lower Z of molded tip, before adding the soft dot')
    parser.add_argument('--pitch',type=float,default=63.3,help='actual long speaker hole pitch')
    parser.add_argument('--mx',type=float,default=14.15,help='plate square')
    parser.add_argument('--short-mic',action='store_true',help='omit both microphone shrouds for A/B testing')
    parser.add_argument('--ports',action='store_true',help='open the full USB, Ethernet and HDMI access bays for a lab shell')
    parser.add_argument('--stem',type=float,choices=(.02,.12,.22),default=.12,help='total extra span on the key socket, L M R')
    parser.add_argument('--out',type=Path,help='fresh folder for custom files')
    args=parser.parse_args()
    if not (10<=args.gap<=13 and 27<=args.nose<=32 and 62.8<=args.pitch<=63.8 and 14<=args.mx<=14.3):parser.error('outside design range')
    if not args.out and (args.short_mic or args.ports or args.stem!=.12):parser.error('Use a fresh --out folder')
    if not args.out and (args.gap,args.nose,args.pitch,args.mx)!=(11.7,29.35,63.3,14.15):parser.error('Use a fresh --out folder')
    if args.out:
        BASE=args.out.resolve()
        BASE.mkdir(parents=True,exist_ok=False)
    SHORT_MIC=args.short_mic
    OPEN_IO=args.ports
    HAT_GAP=args.gap
    HAT_TOP=PI_HIGH+HAT_GAP+1.6
    NOSE=args.nose
    PITCH=args.pitch
    MX=args.mx
    make(args.work,args.targets)
    if not args.targets or 'grid_mx' in args.targets:
        from plates import keys
        keys(BASE,args.work,args.stem)
    if not args.targets or 'band' in args.targets:
        from plates import band_plate
        band_plate(BASE)
    if not args.targets or 'tests' in args.targets:
        from plates import sample_plate
        sample_plate(BASE)
