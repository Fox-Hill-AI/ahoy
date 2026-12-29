"""A silent 10-second CAD study. Supply the same folder as studio.py.
Example: python motion.py .work motion reef 900 12
Add frame numbers after the sample count to make preview PNGs only.
"""
import math, subprocess, sys
from studio import b, sc, camera, aim, work, base, mats, rgb, assets, layers, width, Vector

out=work/'movie'
out.mkdir(exist_ok=True)
height=width*16//9
ratio=width/height
sc.render.resolution_y=height
sc.render.use_persistent_data=True
sc.render.image_settings.color_mode='RGB'
sc.render.image_settings.compression=12
if sc.cycles.device=='GPU':
    sc.cycles.denoiser='OPTIX'
    sc.cycles.denoising_use_gpu=True
sc.cycles.max_bounces=4
sc.cycles.samples=int(sys.argv[5])
sc.cycles.use_animated_seed=False
objs={r['name']:b.data.objects[r['name']] for r in assets}
font={k:b.data.fonts.load(str(work/(k+'.ttf'))) for k in ('bold','heavy')}
def flat(name,color,strength=1):
    m=b.data.materials.new(name);m.use_nodes=True
    tree=m.node_tree
    emit=tree.nodes.new('ShaderNodeEmission')
    emit.inputs[0].default_value=rgb(color)
    emit.inputs[1].default_value=strength
    tree.links.new(emit.outputs[0],tree.nodes['Material Output'].inputs[0])
    return m
inks=[flat('caption','102f48',1.46),flat('accent','f04226',1.5)]
def title(k):
    curve=b.data.curves.new(k,'FONT')
    t=b.data.objects.new(k,curve)
    t.parent=camera
    t.visible_shadow=t.visible_diffuse=t.visible_glossy=t.visible_transmission=t.visible_volume_scatter=False
    sc.collection.objects.link(t)
    curve.align_x='CENTER';curve.align_y='CENTER'
    curve.space_character=1
    curve.resolution_u=12
    curve.materials.append(inks[0])
    return t
words=[title('caption_'+str(i)) for i in range(5)]
def label(i,txt,y,scale,maxw=.88,weight='heavy',col=0,angle=0):
    t=words[i];t.data.body=txt;t.data.font=font[weight]
    t.data.materials[0]=inks[col]
    t.scale=(1,1,1);t.rotation_euler.z=0
    b.context.view_layer.update()
    extent=max(.01,t.dimensions.x)
    u=camera.data.ortho_scale;w=u*ratio
    t.scale=(min(scale*w,maxw*w/extent),)*3
    t.location=(0,(.5-y)*u,-5-i*.1)
    t.rotation_euler.z=angle
def matte():
    b.ops.mesh.primitive_plane_add(size=1)
    o=b.context.object
    o.parent=camera
    o.visible_shadow=o.visible_diffuse=o.visible_glossy=o.visible_transmission=o.visible_volume_scatter=False
    o.data.materials.append(flat('paper','fff8e7',1.42))
    return o
def place(o,top,btm,show):
    h=camera.data.ortho_scale
    o.hide_render=not show
    o.location=(0,(.5-(top+btm)*.5)*h,-9)
    o.scale=(h*ratio*1.1,h*(btm-top),1)
band1=matte()
band2=matte()
def near(t):return max(0,min(1,t))
def smooth(t):
    a=near(t);return a*a*a*(a*(a*6-15)+10)
def ramp(t,start,end):return smooth((t-start)/(end-start))
def camera_pose(x,y,z,az,el,w):
    p=Vector((x,y,z))
    d=Vector((math.cos(el)*math.sin(az),-math.cos(el)*math.cos(az),math.sin(el)))
    camera.location=p+d*810;aim(camera,p)
    camera.data.ortho_scale=w/ratio

colorlist=[
 dict(shell='35caba',red='ff5538',seat='9d3438',lip='ffcd41',wall='bde7f0',deck='123e57',base='153453',ink='142b46',pink='ff8566'),
 dict(shell='ffb32a',red='fb3828',seat='b62430',lip='ffbd58',wall='ffd6bb',deck='37253e',base='422643',ink='29172e',pink='ff6855'),
 dict(shell='b49afe',red='4358ed',seat='38338a',lip='fd9679',wall='dfd6ff',deck='2a2260',base='302348',ink='241756',pink='ff808c')]
def palette(idx):
    for s,h in colorlist[idx].items():
        mats[s].node_tree.nodes['Principled BSDF'].inputs['Base Color'].default_value=rgb(h)
    for k in ('key_end','key_call'):
        if k=='key_end':objs[k].data.materials[0]=mats['red' if idx!=2 else 'pink']
def pose(n):
    t=n/24
    expand=lift=press=0
    paper=False;shade=0
    if t<2:
        # A small hand would lift vertically to clear both seats.
        lift=47*ramp(t,.55,1.46)
        camera_pose(0,100,39+lift*.47,.46-.30*smooth(t/2),1.16-.33*smooth(t/2),260-17*smooth(t/2))
        heading='Meet Captain.'
        deck='The hat lifts off.'
        idx='01     /     PICK UP'
    elif t<5:
        shade=1
        a=smooth((t-2)/3)
        expand=1-ramp(t,2.93,4.69)
        camera_pose(0,98,38+168*expand,-.56+a*.99,.93-.6*expand,271+202*expand)
        heading='Build a phone.'
        deck='A Pi for calls. A Pico for keys.'
        idx='02     /     LOOK INSIDE'
    elif t<7.6:
        # The paper pieces are modeled independently from the removable caps.
        paper=True
        u=t-5
        camera_pose(0,58,57,.12-.21*smooth(u/2.8),1.12+.38*smooth(u/2.8),127-17*smooth(u/2.8))
        heading='Draw your crew.'
        deck='One picture for each friend.'
        idx='03     /     MAKE IT YOURS'
        press=3.55*(ramp(u,1.81,1.94)-ramp(u,2.06,2.22))
    else:
        paper=True;shade=2
        u=t-7.6
        lift=44*ramp(u,.17,.91)
        camera_pose(0,99,39+lift*.44,-.36+.66*smooth(u/2.4),.97+.21*smooth(u/2.4),244+13*smooth(u/2.4))
        heading='Who gets the moon?'
        deck='Your friend can answer in a browser.'
        idx='04     /     CALL A FRIEND'
    palette(shade)
    place(band1,-.01,.214,5<=t<7.6)
    place(band2,.774,1.01,5<=t<7.6)
    node=mats['wall'].node_tree.nodes['Principled BSDF']
    node.inputs['Emission Color'].default_value=rgb('ffdbb7')
    node.inputs['Emission Strength'].default_value=.69*expand
    for r in assets:
        k,l=r['name'],r['layer'];o=objs[k]
        option=r.get('variant')=='paper'
        o.hide_render=bool((option and not paper) or (paper and l=='keys' and not option and k not in ('key_call','key_end','legend_call','legend_end')))
        z=expand*layers[l]
        if l in ('receiver','driver','covers'):z+=lift
        if k=='hook_button':z+=min(lift,2.8)+21*expand
        if option:
            number=r['key']
            if number=='2':z-=press
            if k.startswith(('insert_','art_')) and t<7.6:
                i=['1','2','3','4','5','6','7','8','9','star','0','hash'].index(number)
                start=5.04+.136*(i%3)+.249*(i//3)
                z+=64*(1-ramp(t,start,start+.46))
                o.hide_render=t<start
        o.location.z=z
    label(0,'AHOY!',.073,.076,.46,'heavy',1,.073)
    label(1,heading,.159,.132,.89)
    label(2,idx,.814,.031,.74,'heavy')
    label(3,deck,.872,.054,.86,'bold')
    label(4,'RASPBERRY PI 3B     /     CAD STUDY     /     WIRING OMITTED',.949,.024,.84,'heavy')
def render(n):
    pose(n)
    sc.render.filepath=str(out/f'{n:04}.png')
    b.ops.render.render(write_still=True)
if __name__=='__main__':
    if len(sys.argv)>6:
        for n in sys.argv[6:]:render(int(n))
    else:
        import imageio_ffmpeg
        for i in range(240):render(i)
        subprocess.run([imageio_ffmpeg.get_ffmpeg_exe(),'-y','-v','warning','-framerate','24','-i',str(out/'%04d.png'),
             '-an','-c:v','libx264','-movflags','+faststart','-crf','16','-preset','medium','-pix_fmt','yuv420p',
             str(base/'Captain.mp4')],check=True)
