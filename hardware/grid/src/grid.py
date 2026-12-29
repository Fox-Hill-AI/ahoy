"""Ahoy Grid R4. Millimetres from the front left corner of the enclosure.
XY is the desk, Y increases toward the power exit, +Z points toward the keys.
The inside of the service cover is at Z0. Only build files change orientation.
"""
from common import *

WIDTH, DEPTH, RADIUS = 153,144,20
Z,ROOF=41.60,38.40
PI_LOW,PI_HIGH=8,9.6
HAT_GAP=11.70
HAT_TOP=PI_HIGH+HAT_GAP+1.6
PILOT,M2PILOT=2.10,1.65
PITCH=63.30
SHORT_MIC=False
MX=SWITCH
DELT=STEM
PINS=[(x,y) for x in (20.,78.) for y in (81.,130.)]
PICO=[(x,y) for x in (38.75,85.75) for y in (54.,65.4)]
MICS=[(19.85,124.4),(78.1,124.4)]
LEDS=[45.8,49.,52.2]
LIGHT=(49.,121.3)
MOUNTS=[(13.,12.),(143.,32.5),(141.,128.5),(34.,137.6)]
FEET=[(28.,12.),(124.,12.),(21.,124.),(119.,124.)]
SP=(121.25,67.)
# A reference pair for each pole from the recommended Kailh PCB top view.
CONTACTS=((-3.81,2.54),(2.54,5.08))
PAD=[(k,27+23.5*(i%3),93.75-25.5*(i//3)) for i,k in enumerate('123456789*0#')]
ACTIONS=[('call',108.,17.25),('end',134.5,17.25)]
KEYS=PAD+ACTIONS
NAMES=['LIV','MAX','JAY','NANA','KAI','BEA','LEO','ZOE','SAM','MAIL','HOME','DIAL']
TIES=[(7.,90.),(121.25,77.)]
SLOTS=[(SP[0],SP[1]+4.02*(j-5),w,2.40) for j,w in enumerate([9,16,22,25,26,26,26,25,22,16,9])]
def holes():
    return [(SP[0]+12*i,SP[1]+PITCH*j/2) for i in (-1,1) for j in (-1,1)]
def keyname(k):
    return 'key_'+{'*':'star','#':'hash'}.get(k,k)
def outline(offset,a,b):
    return box(WIDTH/2,DEPTH/2,WIDTH-2*offset,DEPTH-2*offset,a,b,RADIUS-offset)

def blank():
    t=edge(outline(0,0,Z),'>Z',4)
    roll=W('XY').newObject([t]).edges(cq.selectors.BoxSelector((-1,-1,Z-4.01),(154,145,Z-3.99)))
    t=edge(roll.fillet(6).val(),'<Z',.95)
    t=t.cut(edge(outline(2.85,-1,ROOF),'>Z',3.15))
    # The Pi supply enters from the open underside. It exits through a corner.
    t=t.cut(box(7,138,6.8,36,-1,10.8))
    return cut(t,[box(44+4.6*i,143,2.50,9,13.6,30.6) for i in range(12)])

def upper(t):
    # HAT microphones, light window and supports. Mics are acoustic trials.
    supports=[]
    for x,y in PINS:
        z=HAT_TOP if y>100 else PI_HIGH
        d=4.8 if x<40 and y<100 else 5.4
        p=post(x,y,d,PILOT,z,ROOF+.3,7.6,False)
        if y<100:p=join(p,[cyl(x,y,6,17.7,ROOF+.25)])
        supports.append(p)
    if not SHORT_MIC:
        supports.extend(cyl(x,y,7.9,27.4,ROOF+.3) for x,y in MICS)
    t=join(t,supports)
    return cut(t,[cyl(x,y,4.85,26.6,Z+1) for x,y in MICS]+[slot(*LIGHT,14.8,5.0,37,Z+1)])

def speaker(t):
    t=join(t,[cyl(x,y,5.65,35.8,38.65) for x,y in holes()])
    return cut(t,[cyl(x,y,PILOT,35.4,40.8) for x,y in holes()])

def body():
    t=speaker(upper(blank()))
    t=cut(t,[slot(*s,37,Z+1) for s in SLOTS])
    t=cut(t,[c for _,x,y in KEYS for c in switch_cut(x,y,Z,3.2,MX)])
    t=join(t,[post(x,y,4.,M2PILOT,15,ROOF+.4,6.4,False) for x,y in PICO])
    t=join(t,[post(x,y,6.6 if y>136 else 7.5,PILOT,0,ROOF+.35,7.6,False) for x,y in MOUNTS])
    return t.clean()

def back():
    holeset=[cyl(x,y,3.10,-3,1) for x,y in MOUNTS]
    holeset.extend(slot(x,105,26,2.85,-3,1,90) for x in range(30,88,6))
    holeset.extend(slot(x,42,18,2.85,-3,1,90) for x in range(43,85,6))
    holeset.extend(slot(x+3*i,y,4.0,1.8,-3,1,90) for x,y in TIES for i in (-1,1))
    return cut(outline(1.25,-2,0),holeset)

def trial():
    # Verify the actual Pi and HAT stack before committing a whole housing.
    b=box(49,123,69,23,ROOF,Z,4)
    b=join(b,[box(x,99,10,48,ROOF,Z,4) for x in (20,78)])
    return upper(b).clean()

def sound_trial():
    t=box(*SP,35,74,ROOF,Z,3).cut(slot(*SP,47,28.3,37,Z+1,90))
    return speaker(t)

def switch_sample():
    t=box(0,0,68,24,ROOF,Z,3.8)
    t=cut(t,[c for i in (-1,0,1) for c in switch_cut(i*22,0,Z,3.2,14.15+.15*i)])
    return t.cut(cyl(-34,0,3.4,35,43))

def solid(name,s,flip=True,step=True,single=True):
    assert s.isValid() and len(s.Solids())==1,name
    path=BASE/'print'/name
    path.parent.mkdir(exist_ok=True,parents=True)
    if step:
        (BASE/'cad').mkdir(exist_ok=True)
        cq.exporters.export(s,str(BASE/'cad'/(path.name+'.step')))
    a=s.rotate((0,0,0),(1,0,0),180) if flip else s
    b=a.BoundingBox()
    a=a.translate((-b.xmin,-b.ymin,-b.zmin))
    a.exportStl(str(path.with_suffix('.stl')),.024,.113,relative=False)
    t=trimesh.load(path.with_suffix('.stl'))
    assert t.is_volume and t.body_count==1 and t.is_winding_consistent,name
    assert abs(t.volume-s.Volume())/s.Volume()<.004
    t.apply_translation(-t.bounds[0])
    if single:write3mf(path.with_suffix('.3mf'),[(path.name,t)])
    dims=[round(float(v),3) for v in t.extents]
    assert max(dims)<180 and min(dims)>1
    print(name,dims,round(s.Volume()/1000,2),flush=True)
    return dict(brep_valid=True,solids=1,volume_cm3=round(s.Volume()/1000,4),dimensions_mm=dims,
                watertight=bool(t.is_volume),triangles=len(t.faces),face_down=flip)

def plate(name,items):
    models=[]
    for file,x,y in items:
        s=trimesh.load(BASE/'print'/(file+'.stl'))
        s.apply_translation([x,y,0]-s.bounds[0])
        models.append((Path(file).stem,s))
    write3mf(BASE/'print'/(name+'.3mf'),models)

def make(work,targets):
    stats={}
    work.mkdir(parents=True,exist_ok=True)
    (BASE/'checks').mkdir(exist_ok=True)
    if 'test' in targets or not targets:
        for key,f in [('pi_stack',trial),('speaker_pitch',sound_trial),('switch_plate',switch_sample)]:
            stats[key]=solid('00_fit/'+key,f(),True,False)
        for i,d in enumerate((.02,.12,.22)):
            k='socket_'+'LMR'[i]
            stats[k]=solid('00_fit/'+k,cap('plain',d),True,False,False)
        plate('00_fit/sockets',[('00_fit/socket_'+k,i*23,0) for i,k in enumerate('LMR')])
        plate('00_fit/first_checks',[('00_fit/switch_plate',0,0),('00_fit/pi_stack',0,28),('00_fit/speaker_pitch',74,4)])
    for key,f,flip in [('shell',body,True),('back',back,False)]:
        if key in targets or not targets:
            s=f()
            stats[key]=solid('01_body/'+key,s,flip)
            s.exportStl(str(work/(key+'.stl')),.024,.113,relative=False)
    if 'keys' in targets or not targets:
        for k,x,y in KEYS:
            n=keyname(k)
            stats[n]=solid('02_keys/'+n,cap(k,DELT),True,True,False)
        for file,items in [('numbers',PAD),('actions',ACTIONS),('all_14',KEYS)]:
            plate('02_keys/'+file,[('02_keys/'+keyname(k),x,120-y) for k,x,y in items])
        if (BASE/'print/00_fit/switch_plate.stl').exists():plate('00_fit/try_a_key',[('00_fit/switch_plate',0,0),('02_keys/key_5',0,27),('02_keys/key_call',24,27)])
    if not targets:(BASE/'checks/geometry.json').write_text(json.dumps(stats,indent=2))

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('work',type=Path)
    parser.add_argument('targets',nargs='*',help='test, shell, back or keys. Default builds the entire set.')
    parser.add_argument('--gap',type=float,default=11.70,help='clear mm between Pi and HAT')
    parser.add_argument('--pitch',type=float,default=63.3,help='actual long speaker hole pitch')
    parser.add_argument('--mx',type=float,default=14.15,help='switch plate square')
    parser.add_argument('--short-mic',action='store_true',help='omit both microphone tubes for A/B testing')
    parser.add_argument('--stem',type=float,choices=(.02,.12,.22),default=.12,help='total socket allowance')
    parser.add_argument('--out',type=Path,help='fresh folder for custom printable files')
    args=parser.parse_args()
    if set(args.targets)-{'test','shell','back','keys'}:parser.error('unknown target')
    if not (10<=args.gap<=13 and 62.8<=args.pitch<=63.8 and 14<=args.mx<=14.3):parser.error('outside design range')
    if not args.out and (args.short_mic or (args.gap,args.pitch,args.mx,args.stem)!=(11.7,63.3,14.15,.12)):
        parser.error('Use a fresh --out folder for custom geometry')
    if args.out:
        BASE=args.out.resolve()
        BASE.mkdir(parents=True,exist_ok=False)
    SHORT_MIC=args.short_mic
    HAT_GAP=args.gap
    HAT_TOP=PI_HIGH+HAT_GAP+1.6
    PITCH=args.pitch
    MX=args.mx
    DELT=args.stem
    make(args.work,args.targets)
