"""Optional grouped build plates. The shell and backing remain independently selectable."""
from common import *

def part(root,file,x,y):
    m=trimesh.load(root/'print'/file)
    m.apply_translation([x,y,0]-m.bounds[0])
    return Path(file).stem,m

def pair(root,name,parts):
    d=root/'print'/'04_one_job'
    d.mkdir(exist_ok=True)
    write3mf(d/(name+'.3mf'),parts)

def band_plate(root):
    pair(root,'Band_full',[part(root,'01_shell/band.stl',0,0),
                           part(root,'02_optional_base/band_base.stl',1.25,100)])

def sample_plate(root):
    pair(root,'First_fit',[part(root,'00_test/button_test.stl',0,8.4),
                           part(root,'00_test/speaker_test.stl',77,0)])

def keys(root,work,delta):
    d=root/'print'/'03_grid_mx_keys'
    d.mkdir(exist_ok=True)
    def one(k,extra,x,y):
        s=cap(k,extra).rotate((0,0,0),(1,0,0),180)
        assert s.isValid() and len(s.Solids())==1
        m=work/'temp.stl'
        s.exportStl(str(m),.026,.125,relative=False)
        a=trimesh.load(m)
        assert a.is_volume and a.body_count==1
        a.apply_translation([x,y,0]-a.bounds[0])
        return a
    plate=[('key_'+{'*':'star','#':'hash'}.get(k,k),one(k,delta,i%3*23,i//3*23))
           for i,k in enumerate('123456789*0#')]
    write3mf(d/'all_12.3mf',plate)
    write3mf(d/'stem_test.3mf',[('stem_'+n,one('plain',extra,i*23,0))
                                for i,(n,extra) in enumerate(zip('LMR',(.02,.12,.22)))])
