"""CAD product photos. Usage with bpy 4.5, python studio.py work grid hero 1600 48.
The three LED spots, paint, fastener heads and purchased components are illustrations.
"""
import bpy as b, json, sys, math
from pathlib import Path
import trimesh
from mathutils import Vector
from badges import colors,FINISHES

ROOT=Path(__file__).resolve().parents[1]
work=Path(sys.argv[1]).resolve()
product,mode=sys.argv[2:4]
width,samples=map(int,sys.argv[4:6])
centers={'grid':(76.50,72.0)}
b.ops.wm.read_factory_settings(use_empty=True)
sc=b.context.scene
sc.render.engine='CYCLES'
try:
    c=b.context.preferences.addons['cycles'].preferences
    c.compute_device_type='OPTIX'
    c.refresh_devices()
    for d in c.devices: d.use=d.type=='OPTIX'
    if any(d.use for d in c.devices):
        sc.cycles.device='GPU'
        sc.cycles.denoiser='OPTIX'
        sc.cycles.denoising_use_gpu=True
except Exception: pass
sc.cycles.samples=samples
sc.cycles.use_denoising=True
sc.cycles.max_bounces=5
sc.render.resolution_percentage=100
sc.view_settings.view_transform='Khronos PBR Neutral'
sc.view_settings.look='None'
sc.view_settings.exposure=-.65
sc.render.image_settings.file_format='PNG'
sc.render.filepath=str(work/(product+'-'+mode+'.png'))
sc.world=b.data.worlds.new('Studio')
sc.world.use_nodes=True
sc.world.node_tree.nodes['Background'].inputs['Strength'].default_value=.44
sc.world.node_tree.nodes['Background'].inputs['Color'].default_value=(.84,.89,1,1)

def rgb(x):
    c=bytes.fromhex(x)
    return tuple(((n/255+.055)/1.055)**2.4 if n>10 else n/3294.6 for n in c)+(1,)
def material(name,value):
    m=b.data.materials.new(name)
    m.use_nodes=True
    tree=m.node_tree
    node=tree.nodes['Principled BSDF']
    node.inputs['Base Color'].default_value=rgb(value)
    node.inputs['Roughness'].default_value=.34 if name in ('call','end','mark','key','aux','ink','metal') else .48
    if name in ('metal','gold'): node.inputs['Metallic'].default_value=.72
    if name=='light':
        node.inputs['Emission Color'].default_value=rgb(value)
        node.inputs['Emission Strength'].default_value=3
    if name!='wall':
        node.inputs['Coat Weight'].default_value=.085
        node.inputs['Coat Roughness'].default_value=.27
        noise=tree.nodes.new('ShaderNodeTexNoise')
        noise.inputs['Scale'].default_value=5.7
        noise.inputs['Detail'].default_value=2.0
        tex=tree.nodes.new('ShaderNodeTexCoord')
        tree.links.new(tex.outputs['Object'],noise.inputs['Vector'])
        bump=tree.nodes.new('ShaderNodeBump')
        bump.inputs['Strength'].default_value=.19
        bump.inputs['Distance'].default_value=.064
        tree.links.new(noise.outputs['Fac'],bump.inputs['Height'])
        tree.links.new(bump.outputs['Normal'],node.inputs['Normal'])
    return m

def build(name,loc=(0,0,0),angle=0,finish='wave'):
    assets=json.loads((work/name/'scene.json').read_text())
    if mode not in ('raw','open','bottom','rear'):
        assets.extend(json.loads((work/name/'graphics.json').read_text()))
    if mode in FINISHES:finish=mode
    pal=colors(finish)
    mats={k:material(k,v) for k,v in pal.items()}
    x,y=centers[name]
    parent=b.data.objects.new(name,None)
    sc.collection.objects.link(parent)
    parent.location=loc
    parent.rotation_euler.z=math.radians(angle)
    if mode in ('open','bottom'):
        parent.rotation_euler.x=math.pi
        parent.location.z=48.0
    lift={'base':0,'pi':34,'hat':54,'pico':38,'speaker':44,'switch':185,'keys':212,'shell':144}
    for r in assets:
        n,c,l=r['name'],r['color'],r['layer']
        if mode=='open' and l=='base':continue
        if mode=='explode' and r['kind']=='route':continue
        if mode not in ('rear','open','bottom','explode','raw') and n=='Power_route':continue
        if mode=='raw' and n!='shell':continue
        tri=trimesh.load(work/r['file'])
        geo=b.data.meshes.new(n)
        geo.from_pydata(tri.vertices.tolist(),[],tri.faces.tolist())
        geo.update()
        o=b.data.objects.new(n,geo)
        sc.collection.objects.link(o)
        o.parent=parent
        o.location.x-=x
        o.location.y-=y
        if mode=='explode':o.location.z+=lift[l]
        if mode=='raw':o.location.z-=6
        if mode=='press' and (n.endswith('key_5') or n.startswith('mark5_')) and (l=='keys' or n.startswith(('slider_','guard_'))):o.location.z-=3.6
        o.data.materials.append(mats[c])
        if r['kind']!='paint' and n!='base':
            if r['kind'] in ('printed','envelope','keycap'):
                mod=o.modifiers.new('Edge','BEVEL')
                mod.width=.14 if l!='pi' else .24
                mod.segments=3
                mod.limit_method='ANGLE'
                mod.angle_limit=math.radians(32)
                mod.harden_normals=True
                mod.use_clamp_overlap=True
            for p in o.data.polygons:p.use_smooth=True
            o.data.set_sharp_from_angle(angle=math.radians(29))
            wn=o.modifiers.new('Normals','WEIGHTED_NORMAL')
            wn.keep_sharp=True
            wn.weight=36

def aim(o,p):
    o.rotation_euler=(Vector(p)-o.location).to_track_quat('-Z','Y').to_euler()
def area(p,w,size,col=(1.,.97,.91),target=(0,0,24)):
    b.ops.object.light_add(type='AREA',location=p)
    ob=b.context.object
    ob.data.energy=w
    ob.data.shape='DISK'
    ob.data.size=size
    ob.data.color=col
    aim(ob,target)

if mode=='palette':
    area((-345,-221,646),6800000,267)
    area((440,-260,500),2800000,399,(.8,.89,1))
    area((145,420,536),5080000,355)
else:
    area((-238,-135,378),2220000,173)
    area((294,20,263),850000,205,(.84,.91,1))
    area((50,315,335),2010000,198)
target=(0,0,22)
direction=(.31,-1,1.87)
scale,ratio=215,.928
wall=colors(mode)['wall']
if mode=='sample':
    # A loose cap, an inverted round cap and the actual notched test strip.
    direction=(.266,-1,1.47)
    scale,ratio=95,.686
    target=(-2,8,2)
    pal=colors('wave')
    wall='dce5eb'
    def sample(name,m,color):
        geo=b.data.meshes.new(name)
        geo.from_pydata(m.vertices.tolist(),[],m.faces.tolist())
        geo.update()
        o=b.data.objects.new(name,geo)
        o.data.materials.append(material(color,pal[color]))
        sc.collection.objects.link(o)
    p=trimesh.load(ROOT/'print/00_fit/switch_plate.stl')
    p.apply_transform(trimesh.transformations.rotation_matrix(math.pi,(1,0,0)))
    p.apply_translation((-34,44,-2.8))
    sample('Gauge',p,'shell')
    v=trimesh.load(ROOT/'print/02_keys/key_call.stl')
    v.apply_translation((-1.85,-10.85,-6))
    sample('Call',v,'call')
    for info in json.loads((work/'grid/scene.json').read_text())+json.loads((work/'grid/graphics.json').read_text()):
        key=info['name']
        if info['layer']=='keys' and (key.endswith('key_5') or key.startswith('mark5_')):
            v=trimesh.load(work/info['file'])
            v.apply_translation((-67.5,-67.25,-52.6))
            sample(key,v,info['color'])
elif mode=='palette':
    for i,(key,x,y,a) in enumerate([('wave',-91,85,-12),('carbon',98,85,8),('chalk',-91,-98,8),('orchid',98,-98,-10)]):
        build('grid',(x,y,0),a,key)
    direction=(.07,-1,3.15)
    scale,ratio=418,.966
    wall='c8c8c9'
else:
    if mode=='open':direction=(0,-.0001,1)
    if mode=='bottom':direction=(0,-.02,1)
    if mode=='explode':
        direction=(.32,-1,.425)
        scale,ratio=350,1.396
        target=(0,0,134)
    if mode=='rear':direction=(-.74,1,.55)
    if mode=='top':
        direction=(0,-.0001,1)
        scale,ratio=178,.952
    if mode in ('open','bottom','explode','raw','rear'):
        wall='d8dbdb'
    if mode in ('open','bottom'):scale,ratio=184,.982
    if mode=='raw':direction=(.48,-1,1.37)
    if mode in ('press','macro'):
        direction=(.38,-1,.96)
        scale,ratio=127,.69
        target=(-14,-11,41)
    if mode=='front':
        direction=(0,-1,1.05)
        scale,ratio=175,.87
    build(product)
b.ops.mesh.primitive_plane_add(size=4900,location=(0,0,-6.02))
b.context.object.data.materials.append(material('wall',wall))
b.ops.object.camera_add()
camera=b.context.object
sc.camera=camera
camera.data.type='ORTHO'
camera.location=Vector(target)+Vector(direction).normalized()*830
aim(camera,target)
camera.data.ortho_scale=scale
camera.data.clip_end=5000
sc.render.resolution_x=width
sc.render.resolution_y=round(width*ratio)
if __name__=='__main__':b.ops.render.render(write_still=True)
