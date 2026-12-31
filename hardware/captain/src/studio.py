"""Off-line studio for the exact print solids. Requires Blender Python (bpy 4.5).
Example: python studio.py .work hero sunrise 1800 48
"""
import bpy as b, json, sys, math
from pathlib import Path
from mathutils import Vector
a=sys.argv
work=Path(a[1]).resolve()
mode,palette=a[2:4]
width,samples=map(int,a[4:6])
base=Path(__file__).resolve().parents[1]
b.ops.wm.read_factory_settings(use_empty=True)
sc=b.context.scene
sc.render.engine='CYCLES'
try:
    c=b.context.preferences.addons['cycles'].preferences
    c.compute_device_type='OPTIX'
    c.refresh_devices()
    for d in c.devices: d.use=d.type=='OPTIX'
    if any(d.use for d in c.devices): sc.cycles.device='GPU'
except Exception: pass
sc.cycles.samples=samples
sc.cycles.use_denoising=True
sc.cycles.max_bounces=5
sc.render.resolution_percentage=100
sc.render.resolution_x=width
sc.render.resolution_y=int(width*({'exploded':1.38,'top':1.10,'rear':.69,'under':.65,'parts':.72,'keys':.68}.get(mode,.92)))
sc.view_settings.view_transform='Khronos PBR Neutral'
sc.view_settings.look='None'
sc.view_settings.exposure=-.52
sc.render.image_settings.file_format='PNG'
sc.render.filepath=str(work/(mode+'-'+palette+'.png'))
sc.world=b.data.worlds.new('Studio')
sc.world.use_nodes=True
sc.world.node_tree.nodes['Background'].inputs['Strength'].default_value=.46
sc.world.node_tree.nodes['Background'].inputs['Color'].default_value=(.85,.91,1,1)

ink='29172E'
pal=dict(plastic='f1edde',ink=ink,cream='fff4d9',deck='37253e',base='422643',shell='ffb32a',
    red='fb3828',seat='b62430',lip='ffbd58',green='008a73',mint='56dfc2',
    gold='ffb11d',lilac='caadff',pink='ff6855',metal='adabaf',black='242029',
    brass='dbae47',pcb='207456',turq='08665c',light='5cff96',wall='ffc7b5',cord='b72c2e')
if palette=='reef':
    pal.update(deck='123e57',base='153453',shell='35caba',red='ff5538',seat='9d3438',
               lip='ffcd41',pink='ff8566',wall='bde7f0',ink='142b46',green='0d665d')
if palette=='moon':
    pal.update(deck='2a2260',base='302348',shell='b49afe',red='4358ed',seat='38338a',cord='31286c',
               lip='fd9679',pink='ff808c',wall='dfd6ff',ink='241756',green='008673')
if mode in ('exploded','rear','parts','under'): pal['wall']='f6eadb'
if mode=='keys': pal['wall']='aedef4'
def rgb(x):
    c=bytes.fromhex(x)
    return tuple(((n/255+.055)/1.055)**2.4 if n>10 else n/3294.6 for n in c)+(1,)
def material(name):
    m=b.data.materials.new(name)
    m.use_nodes=True
    tree=m.node_tree
    node=tree.nodes['Principled BSDF']
    node.inputs['Base Color'].default_value=rgb(pal[name])
    node.inputs['Roughness'].default_value=.34 if name in ('red','seat','green','cream','ink') else .44
    if name in ('metal','brass'): node.inputs['Metallic'].default_value=.65
    if name=='light':
        node.inputs['Emission Color'].default_value=rgb(pal[name])
        node.inputs['Emission Strength'].default_value=4
    if name!='wall':
        node.inputs['Coat Weight'].default_value=.12
        node.inputs['Coat Roughness'].default_value=.29
        noise=tree.nodes.new('ShaderNodeTexNoise')
        noise.inputs['Scale'].default_value=6.8
        noise.inputs['Detail'].default_value=2.0
        tex=tree.nodes.new('ShaderNodeTexCoord')
        tree.links.new(tex.outputs['Object'],noise.inputs['Vector'])
        bump=tree.nodes.new('ShaderNodeBump')
        bump.inputs['Strength'].default_value=.12
        bump.inputs['Distance'].default_value=.036
        tree.links.new(noise.outputs['Fac'],bump.inputs['Height'])
        tree.links.new(bump.outputs['Normal'],node.inputs['Normal'])
    return m
mats={k:material(k) for k in pal}
layers={'base':0,'pi':45,'pico':45,'hat':81,'face':163,'pad':197,'switch':221,'side':183,
        'keys':256,'seat':206,'covers':264,'driver':298,'receiver':325}
extra=mode if mode in ('paper','film') else None
assets=json.loads((work/'scene.json').read_text())
if extra: assets.extend(json.loads((work/'options.json').read_text()))
if mode=='motion':
    assets.extend(r for r in json.loads((work/'options.json').read_text()) if r['variant']=='paper')
for r in assets:
    n,c,l=r['name'],r['color'],r['layer']
    if extra:
        if r.get('variant') and r['variant']!=extra:continue
        if extra=='paper' and not r.get('variant') and l=='keys' and n not in ('key_call','key_end','legend_call','legend_end'):continue
        if extra=='film' and not r.get('variant') and (n in ('02_face','03_switchboard','hook_button') or l in ('switch','side','keys')):continue
        if l in ('receiver','driver','covers'):continue
    if mode=='under' and l not in ('covers','receiver','driver'): continue
    if mode=='parts' and l not in ('base','pi','pico','hat'): continue
    if mode=='keys' and l in ('covers','receiver','driver'): continue
    if mode=='bench' and l in ('covers','receiver','driver'): continue
    if n=='key_end': c='red' if palette!='moon' else 'pink'
    b.ops.wm.stl_import(filepath=str(work/(n+'.stl')))
    obj=b.context.object
    obj.name=n
    obj.data.materials.append(mats[c])
    if mode=='exploded':
        obj.location.z+=layers[l]
        if n=='hook_button': obj.location.z+=21
    if mode in ('keys','bench','lift') and n=='hook_button': obj.location.z+=2.8
    if mode=='lift' and l in ('covers','receiver','driver'): obj.location.z+=50
    if (r['kind']=='part' or r['kind']=='envelope') and l!='covers':
        mod=obj.modifiers.new('Edge break','BEVEL')
        mod.width=.20 if n.startswith('key') else .26
        mod.segments=3
        mod.limit_method='ANGLE'
        mod.angle_limit=math.radians(32)
        mod.harden_normals=True
        mod.use_clamp_overlap=True
    for p in obj.data.polygons: p.use_smooth=True
    obj.data.set_sharp_from_angle(angle=math.radians(29))
    wn=obj.modifiers.new('Surface','WEIGHTED_NORMAL')
    wn.keep_sharp=True
    wn.weight=36

def lead(name,points,radius,color):
    curve=b.data.curves.new(name,'CURVE')
    curve.dimensions='3D'
    curve.resolution_u=32
    curve.bevel_depth=radius
    curve.bevel_resolution=6
    sp=curve.splines.new('BEZIER')
    sp.bezier_points.add(len(points)-1)
    for p,co in zip(sp.bezier_points,points):
        p.co=co
        p.handle_left_type=p.handle_right_type='AUTO'
    curve.materials.append(mats[color])
    ob=b.data.objects.new(name,curve)
    sc.collection.objects.link(ob)
if mode in ('hero','lift'):
    z=61.1+(50 if mode=='lift' else 0)
    lead('listen lead',[(-94,164,z),(-111,164,z-3),(-126,155,z*.49),(-135,147,4),
         (-150,139,0),(-166,169,0),(-136,212,0),(-53,227,0),
         (-26,212,17),(-23.5,195,28),(-23.5,148,28)],1.7,'cord')
if mode!='under':
    b.ops.mesh.primitive_plane_add(size=4900,location=(0,0,-4.02))
    b.context.object.data.materials.append(mats['wall'])
def aim(ob,p):
    ob.rotation_euler=(Vector(p)-ob.location).to_track_quat('-Z','Y').to_euler()
def area(p,w,size,col=(1.,.97,.91),target=(0,90,32)):
    b.ops.object.light_add(type='AREA',location=p)
    ob=b.context.object
    ob.data.energy=w
    ob.data.shape='DISK'
    ob.data.size=size
    ob.data.color=col
    aim(ob,target)
area((-215,-155,390),2380000,238)
area((260,-35,280),980000,200,(.87,.93,1))
area((25,343,340),1950000,190)
if mode=='exploded': area((-180,-120,695),2150000,285)
if mode=='under': area((-120,170,-240),1660000,160)
b.ops.object.camera_add()
camera=b.context.object
sc.camera=camera
camera.data.type='ORTHO'
target=(-7,108,38)
direction=(.424,-.90,1.66)
size=323
if mode=='top': target=(-5,101,30);direction=(0,-.001,1);size=255
if mode=='rear': target=(0,118,40);direction=(-.61,1,.53);size=290
if mode=='exploded': target=(0,98,210);direction=(.52,-1,.405);size=556
if mode=='lift': target=(-7,113,60);direction=(.55,-1,.96);size=362
if mode=='under': target=(0,164,73);direction=(.10,-.54,-1);size=236
if mode=='parts': target=(0,97,13);direction=(.34,-1,1.80);size=357
if extra: target=(0,59,52);direction=(.145,-.44,1.2);size=176
if mode=='keys': target=(0,56,55);direction=(.39,-1,.84);size=207
if mode=='bench': target=(0,99,26);direction=(.4,-1,1.55);size=294
camera.location=Vector(target)+Vector(direction).normalized()*620
aim(camera,target)
camera.data.ortho_scale=size
camera.data.clip_end=5000
if __name__=='__main__': b.ops.render.render(write_still=True)
