"""Read back STLs, 3MFs and assembled meshes. Nominal fit only, see README."""
from pathlib import Path
import argparse, itertools, json, zipfile, xml.etree.ElementTree as ET
import numpy as np, trimesh as tm, manifold3d as mf
BASE=Path(__file__).resolve().parents[1]
def manifold(m):
    mm=mf.Manifold(mf.Mesh(np.asarray(m.vertices,dtype=np.float32),np.asarray(m.faces,dtype=np.uint32)))
    assert mm.status()==mf.Error.NoError
    return mm
def overlap(a,b):
    x,y=a.bounding_box(),b.bounding_box()
    if any(x[i+3]<=y[i]+1e-4 or y[i+3]<=x[i]+1e-4 for i in range(3)):return 0
    return (a^b).volume()
def rect(lo,hi):
    return mf.Manifold.cube(tuple(y-x for x,y in zip(lo,hi))).translate(lo)
def checks(work):
    data={}
    tests=0
    collisions=[]
    def compare(name,a,others):
        nonlocal tests
        for k,b in others.items():
            tests+=1
            vol=overlap(a,b)
            if vol>.001: collisions.append(dict(one=name,other=k,mm3=round(vol,4)))
    for f in sorted((BASE/'print').glob('*/*.3mf')):
        with zipfile.ZipFile(f) as z:
            doc=ET.fromstring(z.read('3D/3dmodel.model'))
            assert doc.get('unit')=='millimeter'
            items={}
            for obj in doc.findall('.//{*}object'):
                v=[[float(p.get(k)) for k in 'xyz'] for p in obj.findall('.//{*}vertex')]
                t=[[int(p.get(k)) for k in ('v1','v2','v3')] for p in obj.findall('.//{*}triangle')]
                m=tm.Trimesh(v,t,process=False)
                assert m.is_volume and np.min(m.area_faces)>1e-9 and m.body_count==1,(f,np.min(m.area_faces))
                assert abs(m.bounds[0,2])<.001 and m.bounds.max()<210.01
                s=manifold(m)
                compare(obj.get('name'),s,items)
                items[obj.get('name')]=s
                if f.with_suffix('.stl').exists():
                    st=tm.load(f.with_suffix('.stl'))
                    assert st.is_volume and st.is_winding_consistent and st.body_count==1 and abs(st.volume-m.volume)<.1
                    assert np.allclose(m.extents,st.extents,atol=1e-4)
            assert len(items)==len(doc.findall('.//{*}item'))
    data['format_pairs']=len(list((BASE/'print').glob('*/*.stl')))
    data['slicer_files']=len(list((BASE/'print').glob('*/*.3mf')))
    objs={}
    parts={}
    for r in json.loads((work/'scene.json').read_text()):
        if r['kind'] not in ['part','envelope']:continue
        k=r['name']
        s=manifold(tm.load(work/(k+'.stl')))
        compare(k,s,objs)
        objs[k]=s
        if r['kind']=='part': parts[k]=s
    data['nominal_prints']=len(parts)
    data['envelopes']=len(objs)-len(parts)
    for k,s in parts.items():
        if k.startswith('key_'):
            for dz in (-1,-2,-3,-3.9):
                compare(k+' @ '+str(dz),s.translate((0,0,dz)),{i:m for i,m in objs.items() if i!=k})
    # This motion assumes a level handset. Check free hook and straight lift.
    hand=('cover_listen','cover_star','driver','receiver')
    rest={i:m for i,m in objs.items() if i not in hand}
    for lift in (1,2,2.8,5,12,33):
        rest['hook_button']=objs['hook_button'].translate((0,0,min(lift,2.8)))
        for n in hand:
            compare(n+' lift '+str(lift),objs[n].translate((0,0,lift)),rest)
    probes={'headphone':rect((-30,145,22),(-17,220,34.5)),
        'power':rect((15,171,7),(29,222,17.8)),
        'HDMI':rect((-9,171,7),(10,220,18.5)),
        'USB_A_lower':rect((-110,116,8),(-54,132,20)),
        'USB_A_upper':rect((-110,134,16),(-54,150,29)),
        'LAN':rect((-110,152,7),(-54,170,26)),
        'Pico_microB':rect((-105,43,7),(-64.5,57,17.5))}
    for x in (-29.9,30):
        probes['mic '+str(x)]=mf.Manifold.cylinder(30,.86).translate((x,123.4,26))
    for x in (-8,0,8):
        probes['LED '+str(x)]=mf.Manifold.cylinder(30,.35).translate((x,127.1,26.5))
    for n,q in probes.items(): compare('gauge '+n,q,parts)
    data['gauge_bounds_mm']={k:[round(v,2) for v in s.bounding_box()] for k,s in probes.items()}
    data['comparisons_including_broad_phase']=tests
    data['interferences_over_0.001_mm3']=collisions
    print(data)
    assert not collisions
    (BASE/'checks'/'fit.json').write_text(json.dumps(data,indent=2))
if __name__=='__main__':
    p=argparse.ArgumentParser()
    p.add_argument('work',type=Path)
    p.add_argument('--package',type=Path,default=BASE)
    args=p.parse_args()
    BASE=args.package
    checks(args.work)
