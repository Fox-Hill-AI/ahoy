"""Independent mesh readback and solid-interference tests in the assembled frame.
Proxies cannot predict real connector shapes, electronics clearances, fatigue or sound.
"""
from assemblies import *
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

def verify(p,work):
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
    for r in json.loads((work/p.name/'scene.json').read_text()):
        if r['kind']=='detail':continue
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

    checks=[]
    for group,xy,z,d,length,free,hd,ht in screw_locations(p):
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
    # Independent connector envelopes. Boot outlines are not known.
    probes={'USB_near':block((-64,1,7),(-2.7,17,20)),
            'USB_far':block((-64,19,13),(-2.7,35,26)),
            'LAN':block((-64,37.8,7),(-2.7,53.7,24)),
            '5V':block((67.9,57.6,6),(81.2,106,16.9)),
            'HDMI':block((43,57.6,6),(63,106,17)),
            'J2':block((42.4,30.6,22.8),(51.4,46,30.6))}
    blocked={}
    for n in (['HDMI','USB_far','LAN']+([] if p.grid else ['USB_near'])):
        blocked[n]=round(overlap(probes.pop(n),objects['shell']),3)
        assert blocked[n]>0
    # Keep negative results explicit. A straight TRS boot hits a Pi post.
    j5=overlap(block((23.5,31.6,21.5),(36.5,56,32.35)),objects['shell'])
    assert j5>1
    wide=overlap(block((40.4,30.6,22.8),(53.4,46,30.6)),objects['Grove0'])
    assert wide>.001
    if p.grid:probes['Pico_data']=block((-35,-55.4,8),(4.35,-42.6,17.4))
    if p.grid=='film':probes['tail']=block((32,-87.5,19),(54,-84.3,41))
    for n,g in probes.items():compare('plug '+n,g,objects)
    # Possible 4 mm wide flexible lead path from the J2 plug to the space behind the
    # speaker. This checks occupied space, not a bend radius or the actual exit angle.
    path=[(46.9,45,26.7),(46.9,48,26.7),(55,54,26.7),(73,58,26),(79,60,25)]
    if p.circle:
        path+=[(85,60,25),(87.25,54,25),(86.8,47,25),(87.3,42,24),(93,36,23),(94,16,10),(87,0,9),(82,-12,9),(68,-27,9)]
    else:
        path+=[(88,60,24),(97,52,24),(97,39,21),(97,p.sp[1]+11,10),(103,p.sp[1],9)]
    sx,sy=p.sp
    dx,dy=(26,14) if p.circle else (14,26)
    room=block((sx-dx,sy-dy,5),(sx+dx,sy+dy,13))
    compare('spare wire zone',room,objects|probes)
    for j,(a,b) in enumerate(zip(path,path[1:])):
        lead=mf.Manifold.batch_hull([mf.Manifold.sphere(2.04,20).translate(q) for q in (a,b)])
        compare('lead '+str(j),lead,objects|{k:v for k,v in probes.items() if k!='J2'})
    for dz in (.5,3,7,12,20,29,36):
        compare('J2 preconnected '+str(dz),probes['J2'].translate((0,0,-dz)),{n:q for n,q in objects.items() if layer[n] in ('shell','switch','pico','speaker')})
    for i,(x,y) in enumerate(MICS):compare('sound ray '+str(i),rod(x,y,2,24.2,45),objects)
    for x in LEDS:compare('light '+str(x),rod(x,12.2,1.9,25.1,45),{'shell':objects['shell']})
    print(p.name,'checks',count,'fasteners',len(checks),'issues',len(issues),issues[:20],flush=True)
    for x,y in p.feet:
        assert abs(overlap(rod(x,y,10,-2,0),objects['base'])-50*math.pi)<.5
    return dict(lead_gauge_path_mm=path,lead_centerline_mm=round(sum(math.dist(a,b) for a,b in zip(path,path[1:])),1),
        spare_wire_region_mm=list(room.bounding_box()),foot_to_back_screw_height_difference_mm=1.5,intentionally_covered_plugs_mm3=blocked,j5_boot_blocked_mm3=round(j5,4),wide_13mm_J2_plug_blocked_mm3=round(wide,4),comparisons_including_broad_phase=count,unexpected_interferences_mm3=issues,fasteners=checks,plug_gauges_mm={k:list(v.bounding_box()) for k,v in probes.items()})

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
            assert abs(m.bounds[0,2])<.001 and m.bounds.max()<205
            s=shape(m)
            assert all(overlap(s,i)<.001 for i in items.values()),f.name
            items[obj.get('name')]=s
            if f.with_suffix('.stl').exists():
                st=trimesh.load(f.with_suffix('.stl'))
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
    r={p.name:verify(p,work) for p in MODELS}
    if '--quick' not in sys.argv:
        d=readback()
        (BASE/'checks/assembly.json').write_text(json.dumps(dict(products=r,**d),indent=2))
    assert not any(q['unexpected_interferences_mm3'] for q in r.values())
