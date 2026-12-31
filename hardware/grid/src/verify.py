"""Independent mesh readback and solid-interference tests in the assembled frame.
Proxies cannot predict real connector shapes, electronics clearances, fatigue or sound.
"""
from hardware import *
from routes import BOOTS,lead_arcs,length as cable_length
import sys, manifold3d as mf, xml.etree.ElementTree as ET

def shape(m):
    assert m.is_volume and m.is_winding_consistent
    s=mf.Manifold(mf.Mesh(np.asarray(m.vertices,np.float32),np.asarray(m.faces,np.uint32)))
    assert s.status()==mf.Error.NoError
    return s
def overlap(a,b):
    x,y=a.bounding_box(),b.bounding_box()
    if any(x[i+3]<=y[i]+.0001 or y[i+3]<=x[i]+.0001 for i in range(3)):return 0
    return (a^b).volume()
def rod(x,y,d,z1,z2):
    return mf.Manifold.cylinder(z2-z1,d/2,d/2,72).translate((x,y,z1))
def block(lo,hi):
    return mf.Manifold.cube(tuple(y-x for x,y in zip(lo,hi))).translate(lo)

def verify(work):
    count=0
    issues=[]
    objects={}
    layer={}
    def compare(name,a,others):
        nonlocal count
        for k,b in others.items():
            v=overlap(a,b)
            count+=1
            if v>.001:issues.append((name,k,round(v,5)))
    for r in json.loads((work/'grid'/'scene.json').read_text()):
        if r['kind'] in ('detail','route'):continue
        n=r['name']
        s=shape(trimesh.load(work/r['file']))
        compare(n,s,objects)
        objects[n]=s
        layer[n]=r['layer']
    # The order is speaker, Pico, then the Pi stack. Insertion is vertical.
    for part,prior in [(['speaker'],['shell']),(['pico'],['shell','speaker','switch']),(['pi','hat'],['shell','speaker','pico','switch'])]:
        for k,s in objects.items():
            if layer[k] not in part:continue
            for dz in (.5,3,7,12,20,29,36):
                compare(k+' load '+str(dz),s.translate((0,0,-dz)),{n:q for n,q in objects.items() if layer[n] in prior})
    # Dial travel, excluding the separately moving switch slider.
    for k,s in objects.items():
        if k.startswith('key_'):
            for offset in (1,2,3,3.9):
                compare(k+' press '+str(offset),s.translate((0,0,-offset)),{n:q for n,q in objects.items() if k!=n})

    # These slider and guard dimensions are assumptions, not factory tolerances.
    for item in json.loads((work/'grid'/'scene.json').read_text()):
        n=item['name']
        if n.startswith(('guard_key_', 'slider_key_')):
            m=shape(trimesh.load(work/item['file']))
            target=n[n.index('key_'):]
            compare(n+' cap seating',m,{target:objects[target]})
    # A nominal purchased 18 x 18 x 8 cap, including a trial 4.6 mm skirt height.
    # Check only the external footprint. This deliberately omits its own stem and switch.
    alternative={n:b for n,b in objects.items() if n not in [keyname(k) for k,x,y in PAD]}
    for k,x,y in PAD:
        short=keyname(k)
        other={n:t for n,t in alternative.items() if not n.endswith(short)}
        envelope=block((x-9,y-9,Z+4.6),(x+9,y+9,Z+12.6))
        for z in (0,1,2,3,3.9):
            compare('clear cap '+k+' '+str(z),envelope.translate((0,0,-z)),other)
        alternative[short]=envelope
    checks=[]
    for group,xy,z,d,length,free,hd,ht in screw_locations():
        for i,(x,y) in enumerate(xy):
            name=group+str(i+1)
            for label,g in [('head',rod(x,y,hd,z-ht,z)),('through',rod(x,y,d,z,z+free)),('pilot',rod(x,y,1.96 if d==2.5 else 1.5,z+free,z+length))]:
                key=name+' '+label
                compare(key,g,objects)
                objects[key]=g
                layer[key]='fixing'
            omit=['base'] if group!='back' else []
            if group in ('pico','speaker'):omit.extend(['pi','hat'])
            if group=='speaker':omit+=['pico']
            bit=rod(x,y,2.8 if group=='pico' else 4.5,z-ht-60,z-ht)
            compare(name+' bit',bit,{k:a for k,a in objects.items() if layer[k] not in omit})
            checks.append(dict(where=name,xy=[round(x,2),round(y,2)],d=d,length=length,head_d=hd,engagement=round(length-free,2)))
    # Physical clearances around modeled plug bodies. Only the supply cord exits.
    probes={}
    for n,(lo,hi,c,l) in BOOTS.items():
        g=block(lo,hi)
        compare(n,g,objects|probes)
        probes[n]=g
        for dz in (.5,3,7,12,20,29,36):
            keep=('shell','speaker','switch') if l=='pico' else ('shell','speaker','switch','pico')
            compare(n+' loaded '+str(dz),g.translate((0,0,-dz)),{a:b for a,b in objects.items() if layer[a] in keep})
    # Allow an extra 1.4 mm below the tips of 28 leads, with 2.4 mm solder joints.
    terminals={}
    for k,x,y in KEYS:
        for j,(dx,dy) in enumerate(CONTACTS):
            s=rod(x+dx,y+dy,2.4,Z-9.7,Z-6)
            compare('solder '+k+str(j),s,{a:b for a,b in objects.items() if not a.startswith('lead_')}|probes)
            terminals[k+str(j)]=s
    # Verify free space for the slack, not a required or accurate speaker-wire coil.
    room=block((108,66,1),(135,97,10.5))
    compare('audio slack',room,objects|probes)
    traces={}
    routes={}
    for n,(path,d,c,l) in lead_arcs().items():
        parts=[]
        other={k:b for k,b in probes.items() if not k.startswith(n)}
        for j,(a,b) in enumerate(zip(path,path[1:])):
            lead=mf.Manifold.batch_hull([mf.Manifold.sphere(d/2,32).translate(q) for q in (a,b)])
            compare(n+' '+str(j),lead,objects|other|terminals|traces|({'slack':room} if n!='Audio' else {}))
            parts.append(lead)
        traces.update({n+str(j):v for j,v in enumerate(parts)})
        routes[n]=dict(centerline_length=round(cable_length(path),2),gauge=d,points=[[round(c,3) for c in v] for v in path])
    for i,(x,y) in enumerate(MICS):compare('sound ray '+str(i),rod(x,y,2,24.2,45),objects)
    for x in LEDS:compare('light '+str(x),rod(x,LIGHT[1],1.9,25.1,45),{'shell':objects['shell']})
    for x,y,w,h in SLOTS:
        for i in (0,-1,1):
            compare('grille path',rod(x+i*(w/2-1.5),y,1.1,35.5,45),objects)
    print('Grid checks',count,'fasteners',len(checks),'issues',len(issues),issues[:25],flush=True)
    for x,y in FEET:
        assert abs(overlap(rod(x,y,10,-2,0),objects['base'])-50*math.pi)<.5
    assert len([a for a in objects if a.startswith('key_')])==14
    return dict(clear_caps_outer_envelope_mm=[18,18,8],assumed_free_skirt_height_mm=4.6,press_travel_mm=[1,2,3,3.9],routes_mm=routes,spare_wire_region_mm=list(room.bounding_box()),foot_to_screw_delta_mm=1.50,
        comparisons_including_broad_phase=count,unexpected_interferences_mm3=issues,fasteners=checks,
        plug_gauges_mm={k:list(v.bounding_box()) for k,v in probes.items()})

def readback():
    files={}
    for f in (BASE/'print').glob('*/*.3mf'):
        with zipfile.ZipFile(f) as z:
            assert not z.testzip()
            doc=ET.fromstring(z.read('3D/3dmodel.model'))
        assert doc.get('unit')=='millimeter'
        items={}
        for obj in doc.findall('.//{*}object'):
            v=[[float(a.get(k)) for k in ('x','y','z')] for a in obj.findall('.//{*}vertex')]
            t=[[int(a.get(k)) for k in ('v1','v2','v3')] for a in obj.findall('.//{*}triangle')]
            m=trimesh.Trimesh(v,t,process=False)
            assert m.body_count==1 and min(m.area_faces)>1e-9
            assert abs(m.bounds[0,2])<.001 and m.bounds.max()<180
            s=shape(m)
            assert all(overlap(s,i)<.001 for i in items.values()),f.name
            items[obj.get('name')]=s
            stl=next((BASE/'print').glob('*/'+obj.get('name')+'.stl'))
            if stl.exists():
                st=trimesh.load(stl)
                assert st.is_volume and st.body_count==1 and abs(st.volume-m.volume)<.12
                assert np.allclose(m.extents,st.extents,atol=1e-4)
        assert len(items)==len(doc.findall('.//{*}item'))
        files[f.stem]=len(items)
    steps={}
    for f in (BASE/'cad').glob('*.step'):
        solids=cq.importers.importStep(str(f)).solids().vals()
        assert len(solids)==1 and solids[0].isValid()
        steps[f.stem]=round(solids[0].Volume()/1000,3)
    print('3MFs',len(files),'solids in 3MF',sum(files.values()),'STEP',len(steps),flush=True)
    return dict(print_file_bodies=files,valid_step_cm3=steps)


if __name__=='__main__':
    work=Path(sys.argv[1])
    r=verify(work)
    if '--quick' not in sys.argv:
        d=readback()
        (BASE/'checks/assembly.json').write_text(json.dumps(dict(grid=r,**d),indent=2))
    assert not r['unexpected_interferences_mm3']
