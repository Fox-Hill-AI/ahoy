"""Independent solid gauges for the nominal fasteners and oriented BOX sockets.
Read assembled meshes from captain.py --work. Thread cutting is not modeled.
"""
import argparse, json
from pathlib import Path
import manifold3d as mf, trimesh as tm
from fit import BASE, manifold, overlap, rect

def rod(x,y,d,z1,z2):
    a,b=sorted([z1,z2])
    return mf.Manifold.cylinder(b-a,d/2,d/2,80).translate((x,y,a))

def gauge(work):
    objs={r['name']:manifold(tm.load(work/(r['name']+'.stl'))) for r in json.loads((work/'scene.json').read_text()) if r['kind'] in ('part','envelope')}
    meta={r['name']:r['layer'] for r in json.loads((work/'scene.json').read_text())}
    volumes={}
    screws=[]
    def inspect(label,g):
        for name,item in objs.items():
            v=overlap(g,item)
            if v>.001: volumes[label+' vs '+name]=round(v,5)
    def screw(label,xy,z0,sign,head,ht,d,travel,length):
        # Under-head length includes the plate and its thread engagement.
        # Across the receiving part use a core smaller than the minimum pilot.
        core={2:1.48,2.5:1.93,3:2.33}[d]
        for i,(x,y) in enumerate(xy):
            z=z0+sign*travel
            key=label+str(i+1)
            for k,g in [
              ('head',rod(x,y,head,z0,z0-sign*ht)),
              ('clearance',rod(x,y,d,z0,z)),
              ('pilot',rod(x,y,core,z,z0+sign*length))]:
                inspect(key+' '+k,g)
                objs[key+' '+k]=g
            # Install before closing. Driver access depends on what is assembled.
            assembly={
                'case':['base','pi','pico','face','hat','seat','keys','side','switch','pad'],
                'plate':['face','side','seat','pad','switch','keys'],
                'perch':['face','side','seat','pad','switch','keys'],
                'Pi':['base','pi','pico'],
                'Pico':['base','pi','pico'],
                'cup':['receiver','driver','covers']
            }[label]
            bit={"Pico":2.8,"Pi":4,"plate":4,"case":5.8,"perch":5.8,"cup":4.8}[label]
            probe=rod(x,y,bit,z0-sign*ht,z0-sign*(ht+60))
            for k,g in objs.items():
                if meta.get(k) in assembly:
                    v=overlap(probe,g)
                    if v>.001:volumes[key+' bit access vs '+k]=round(v,5)
            screws.append(dict(group=key,tool_d=bit,axis=[x,y],thread=d,under_head=length,head_diameter=head,head_height=ht,
               thread_engagement=round(length-travel,2),core_probe=core))
    screw('case',[(x*i,y) for i in (-1,1) for x,y in [(47,17),(74,99),(46,184)]],0,1,5.8,2.9,3,4.4,10)
    screw('perch',[(x*i,y) for i in (-1,1) for x,y in [(45,164),(63,145),(59,181)]],40.6,1,5.8,2.5,3,3.4,10)
    screw('plate',[(x,y) for x in (-38.1,38.1) for y in (35,81)],47.4,-1,5,1.9,2.5,3.4,6)
    screw('Pi',[(x,y) for x in (-29,29) for y in (118.5,167.5)],11,-1,4.6,1.6,2.5,1.6,6)
    screw('Pico',[(x,y) for x in (-61.5,-14.5) for y in (44.3,55.7)],11,-1,3.2,1.3,2,1,5)
    screw('cup',[(i*67+x,164+y) for i in (-1,1) for x,y in [(-15.3,-15.3),(15.3,-15.3),(0,21.65)]],56,1,5.5,2,2.5,2.6,10)
    for x in (-34,34):
        for y in (13,183):inspect(f'foot {x} {y}',rod(x,y,12,-4,0))
    inspect('Pico plug',rect((-105,43,7),(-64.5,57,17.5)))
    # Negative control. A common 3.8 mm head touches the 8 mm USB envelope.
    fat=overlap(rod(-61.5,44.3,3.8,11,12.3),objs['microUSB'])
    assert fat>.001
    def cross(x,y,z,wrong=False,tol=False):
        w=(4.05 if tol else 4)/2
        a=(1.12 if tol else 1.10)/2
        b=(1.32 if tol else 1.30)/2
        if wrong:a,b=b,a
        return rect((x-w,y-b,z-3.15),(x+w,y+b,z))+rect((x-a,y-w,z-3.15),(x+a,y+w,z))
    keys=[('key_'+n,(i%3-1)*23,92.5-23*(i//3),57.4) for i,n in enumerate(['1','2','3','4','5','6','7','8','9','star','0','hash'])]
    keys.extend([('key_call',-60,68,54),('key_end',60,68,54),('hook_button',62,164,51.2)])
    fits=[]
    for name,x,y,z in keys:
        s=objs[name]
        pos=overlap(s,cross(x,y,z,tol=True))
        neg=overlap(s,cross(x,y,z,wrong=True))
        fits.append(dict(part=name,max_material_cross_mm3=round(pos,5),rotated_cross_mm3=round(neg,5)))
        assert pos<.001 and neg>.001,(name,pos,neg)
    print('Fasteners',len(screws),'Sockets',len(fits),'Reversed cross blocked',len(fits),'Large head interference',round(fat,4))
    print('Unexpected contacts',volumes)
    assert len(screws)==30 and not volumes
    result=dict(units='mm',screws=screws,sockets=fits,oversized_head_3_8mm_interference_mm3=round(fat,5),
        nominal_pico_head_side_gap_mm=.10,feet=4,interferences_over_0_001_mm3=volumes)
    (BASE/'checks'/'fixtures.json').write_text(json.dumps(result,indent=2))
if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('work',type=Path)
    gauge(p.parse_args().work)
