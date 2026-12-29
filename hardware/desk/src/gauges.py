"""Measure critical Z dimensions directly on the exported nominal meshes."""
import sys
from desk import *
from assemblies import screw_locations

def zcuts(mesh,x,y):
    t=mesh.triangles[:,:,:]
    u=t[:,1,:2]-t[:,0,:2];v=t[:,2,:2]-t[:,0,:2];p=[x,y]-t[:,0,:2]
    det=u[:,0]*v[:,1]-u[:,1]*v[:,0]
    ok=abs(det)>1e-8
    det[~ok]=1
    a=(p[:,0]*v[:,1]-p[:,1]*v[:,0])/det
    b=(u[:,0]*p[:,1]-u[:,1]*p[:,0])/det
    z=t[:,0,2]*(1-a-b)+a*t[:,1,2]+b*t[:,2,2]
    mask=ok & (a>=-1e-7) & (b>=-1e-7) & (a+b<=1+1e-7)
    return sorted(set(np.round(z[mask],3).tolist()))

def check(m,p,full_shell=False):
    out={}
    def at(tag,x,y,expect):
        z=zcuts(m,x,y)
        assert len(z)==len(expect) and np.allclose(z,expect,atol=.02),(tag,x,y,z,expect)
        out[tag]=z
    at('paddle',70.53,26.42,[37.1,39.2])
    at('lever stop and leaf',70.59,5.85,[33.25,35.8,37.1,39.2])
    at('peg',69.21,12.49,[NOSE,39.2])
    at('free left',64.08,27.41,[])
    at('free right',76.91,27.41,[])
    at('free end',70.56,4.58,[33.25,35.80])
    at('root',70.56,47.2,[36,39.2])
    for i,(x,y) in enumerate(MICS):
        at('mic '+str(i),x,y,[])
        at('mic wall '+str(i),x+3.17,y,[27.4,39.2])
    for i,x in enumerate(LEDS):at('led '+str(i),x,12.2,[])
    for key,xy,z,d,length,free,head,ht in screw_locations(p):
        if key in ('pico','back','speaker') and not full_shell:continue
        for j,(x,y) in enumerate(xy):
            entry=z+free
            cap=entry+(5 if key=='speaker' else 6.4 if key=='pico' else 7.6)
            hits=zcuts(m,x+.17,y+.29)
            assert hits and abs(hits[0]-cap)<.02 and hits[0]-(z+length)>.65,(key,x,y,cap,hits)
            out[key+str(j+1)+' tap length']=round(hits[0]-entry,3)
    return out

def run(work):
    result={}
    for p in MODELS:
        m=trimesh.load(work/(p.name+'.stl'))
        result[p.name]=check(m,p,True)
    t=trimesh.load(BASE/'print/00_test/button_test.stl')
    t.apply_transform(trimesh.transformations.rotation_matrix(math.pi,[1,0,0]))
    t.apply_translation([18,57,39.2])
    result['button_test']=check(t,BAND)
    assert all(result[p.name][k]==v for p in MODELS for k,v in result['button_test'].items())
    (BASE/'checks'/'gauges.json').write_text(json.dumps(result,indent=2))
    print('measured checks',sum(map(len,result.values())))
if __name__=='__main__':run(Path(sys.argv[1]))
