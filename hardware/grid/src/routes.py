"""Connector gauges and indicative cable routes in millimetres.
Use a real lead on the paper template. Moldings, bend radii and lengths vary.
"""
from grid import *
# name: axis-aligned low and high corners, scene color, assembly group
BOOTS={
 'Power_boot':((20.45,48,6),(33.75,75.9,16.9),'charcoal','pi'),
 'Data_A':((104.1,98.5,9.55),(130.1,114.5,18.15),'charcoal','pi'),
 'Data_B':((89.3,54.2,9),(114.3,65.2,16),'charcoal','pico'),
 'Audio_J2':((50.1,87.5,22.8),(59.1,102.9,30.6),'ivory','hat')}
def lead_arcs():
    def curve(cx,cy,r,start,stop,z,steps=14):
        return [(cx+r*math.cos(t),cy+r*math.sin(t),z) for t in np.linspace(start,stop,steps+1)]
    pi=math.pi
    a=math.acos(10/13)
    b=13*math.sin(a)
    cord=curve(40.1,48,13,pi,pi+a,11.45)
    cord+=curve(20.1,48-2*b,13,a,0,11.45)[1:]
    cord+=curve(20.05,48-2*b,13.05,0,-pi,11.45,28)[1:]
    cord.extend([(7,65,9),(7,90,5.1),(7,118,5.1),(7,156,5.1)])
    data=[(130.1,106.5,13.85)]
    data+=curve(132,92.5,14,pi/2,0,13.85)+curve(129,76.7,17,0,-pi/2,12.5)
    data.append((114.3,59.7,12.5))
    speaker=[(54.6,87.5,26.7),(54.6,82,26.7),(58.5,77.8,26.7),(66,74.5,26.7),
             (78,73,26.7),(88,72,26.7),(92,72,23),(97,73,13),(103,73,8),(121.25,77,7)]
    return {'Power':(cord,4.,'black','pi'),'Data':(data,4.,'wire','pico'),
            'Audio':(speaker,4.,'coral','speaker')}
def length(path):return sum(math.dist(a,b) for a,b in zip(path,path[1:]))
def tube(path,diameter,count=16):
    # Parallel transport of a cross section. The collision check uses a separate sweep.
    p=np.asarray(path,float)
    def unit(d):return d/np.linalg.norm(d)
    prev=unit(p[1]-p[0])
    ax=np.eye(3)[np.argmin(np.abs(prev))]
    vs=[]
    fs=[]
    for i,center in enumerate(p):
        next_t=unit(p[i+1]-center) if i<len(p)-1 else prev
        tangent=unit(prev+next_t)
        normal=unit(np.cross(tangent,ax))
        ax=unit(np.cross(normal,tangent))
        prev=next_t
        for j,t in enumerate(np.linspace(0,2*math.pi,count,endpoint=False)):
            vs.append(center+(ax*math.cos(t)+normal*math.sin(t))*diameter/2)
            if i:
                v,w=i*count+j,i*count+(j+1)%count
                fs.extend([(v-count,w-count,v),(v,w-count,w)])
    for i in range(1,count-1):
        j=(len(p)-1)*count
        fs.extend([(0,i+1,i),(j,j+i,j+i+1)])
    t=trimesh.Trimesh(vs,fs)
    assert t.is_volume and t.is_winding_consistent
    return t

def cables():
    for k,(lo,hi,c,l) in BOOTS.items():
        a,b=np.array(lo),np.array(hi)
        yield k,trimesh.creation.box(extents=b-a).apply_translation((a+b)*.5),c,l
    for k,(path,d,c,l) in lead_arcs().items():
        yield k+'_route',tube(path,d*.91),c,l
