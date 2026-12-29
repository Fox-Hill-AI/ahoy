"""CAD product photos. Usage with bpy 4.5, python studio.py work band hero 1600 48.
The three LED spots, paint, fastener heads and purchased components are illustrations.
"""
import bpy as b, json, sys, math
from pathlib import Path
from mathutils import Vector
from badges import colors

ROOT=Path(__file__).resolve().parents[1]
work=Path(sys.argv[1]).resolve()
product,mode=sys.argv[2:4]
width,samples=map(int,sys.argv[4:6])
centers={'band':(68.5,22),'orbit':(43,8),'grid_mx':(68,-18.5),'grid_film':(68,-18.5)}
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
    node.inputs['Roughness'].default_value=.34 if name in ('red','button','mark','key','ink','metal') else .48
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

def build(name,loc=(0,0,0),angle=0):
    assets=json.loads((work/name/'scene.json').read_text())
    if mode not in ('raw','open','explode','bottom','rear'):
        assets.extend(json.loads((work/name/'graphics.json').read_text()))
    finish=mode if mode in ('carbon','tide','haze') else 'studio'
    if mode=='moods':
        finish='carbon' if name=='band' else ('tide' if name=='orbit' else 'haze')
    pal=colors(name,finish)
    mats={k:material(k,v) for k,v in pal.items()}
    x,y=centers[name]
    parent=b.data.objects.new(name,None)
    sc.collection.objects.link(parent)
    parent.location=loc
    parent.rotation_euler.z=math.radians(angle)
    if mode in ('open','bottom','explode'):
        parent.rotation_euler.x=math.pi
        parent.location.z=33.2
    lift={'base':116,'pi':62,'hat':62,'pico':35,'speaker':44,'switch':0,'keys':0,'shell':0}
    for r in assets:
        n,c,l=r['name'],r['color'],r['layer']
        if mode=='open' and l=='base':continue
        if mode=='raw' and n!='shell':continue
        b.ops.wm.stl_import(filepath=str(work/r['file']))
        o=b.context.object
        o.name=n
        o.parent=parent
        o.location.x-=x
        o.location.y-=y
        if mode=='explode':o.location.z-=lift[l]
        if mode=='raw':o.location.z-=6
        o.data.materials.append(mats[c])
        if r['kind']!='paint':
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
if product=='family':
    area((-368,-218,578),5560000,272)
    area((540,-23,524),3600000,453,(.84,.92,1))
    area((50,530,552),5930000,256)
else:
    area((-238,-135,378),2220000,163)
    area((294,20,263),850000,240,(.84,.91,1))
    area((50,315,335),2010000,198)

target=(0,0,18)
direction=(.445,-1,1.65)
scale,ratio={'band':(211,.745),'orbit':(185,.94),'grid_mx':(250,.94),'grid_film':(250,.94)}.get(product,(181,.94))
wall='bec2be'
if product=='plate':
    x,y,sz=(56,37,147) if mode=='test' else (78.5,94.75,260)
    items=[('00_test/button_test',0,8.4),('00_test/speaker_test',77,0)] if mode=='test' else [('01_shell/band',0,0),('02_optional_base/band_base',1.25,100)]
    for file,dx,dy in items:
        b.ops.wm.stl_import(filepath=str(ROOT/'print'/(file+'.stl')))
        o=b.context.object
        o.location=(dx-x,dy-y,-6)
        o.data.materials.append(material('shell','ff7243' if mode=='test' else 'eae3d5'))
        for p in o.data.polygons:p.use_smooth=True
        o.data.set_sharp_from_angle(angle=math.radians(27))
        wn=o.modifiers.new('Normals','WEIGHTED_NORMAL')
        wn.keep_sharp=True
    direction=(.33,-1,1.65) if mode=='test' else (.4,-1,2.25)
    target=(0,0,7)
    scale,ratio=sz,.77 if mode=='test' else 1
    wall='d6d9dc'
elif product=='family':
    if mode=='pair':
        build('band',(-84,-33,0),-11)
        build('orbit',(87,32,0),-11)
        direction=(.095,-1,1.65)
        scale,ratio=398,.6
        target=(1,13,17)
        wall='cfcfc7'
    if mode in ('trio','moods'):
        build('band',(-183,-12,0),-10)
        build('orbit',(-2,4,0),8)
        build('grid_mx',(193,1,0),-9)
        direction=(0,-1,1.85)
        scale,ratio=622,.422
        target=(8,0,19)
    if mode=='stack':
        build('band',(-81,-73,0),-9)
        build('orbit',(-84,86,0),12)
        build('grid_mx',(110,3,0),-8)
        direction=(0,-1,1.95)
        scale,ratio=442,.746
        target=(16,17,18)
else:
    wall=colors(product,mode)['wall']
    if mode=='open':direction=(0,-.07,1)
    if mode=='bottom':direction=(0,-.012,1)
    if mode=='explode':
        direction=(.32,-1,.49)
        scale,ratio=245,1.01
        target=(0,0,76)
    if mode=='rear':direction=(-.74,1,.55)
    if mode=='top':
        direction=(0,-.0001,1)
        ratio=.67 if product=='band' else (1.12 if product.startswith('grid') else 1)
        scale=176*max(1,ratio)
    if mode in ('open','bottom','explode','raw','rear'):
        wall='dcdedc'
    if mode=='raw':direction=(.48,-1,1.37)
    if mode=='macro':
        direction=(.35,-1,.78)
        scale,ratio=135,.61
        target=(-2,-6,33)
    if mode in ('hero','carbon','tide','haze') and product.startswith('grid'):direction=(.31,-1,1.93)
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
