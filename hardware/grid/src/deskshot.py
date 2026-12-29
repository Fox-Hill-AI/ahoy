"""An editorial view of the same CAD, with procedural desk props.
python src/deskshot.py .work grid carbon 1900 64
"""
from studio import *
from badges import roundrect, typeart
import random
from math import pi, sin, cos
from mathutils import Matrix
rng=random.Random(80)
for ob in list(sc.objects):
    if ob.type=='LIGHT' or ob.name.startswith('Plane'):
        b.data.objects.remove(ob,do_unlink=True)
def make(name,geo,mat=None,parent=None):
    o=b.data.objects.new(name,geo)
    sc.collection.objects.link(o)
    if parent:o.parent=parent
    if mat:o.data.materials.append(mat)
    return o
def surface(name,hex,rough=.56,metal=0):
    m=b.data.materials.new(name)
    m.use_nodes=True
    t=m.node_tree.nodes['Principled BSDF']
    t.inputs['Base Color'].default_value=rgb(hex)
    t.inputs['Roughness'].default_value=rough
    t.inputs['Metallic'].default_value=metal
    return m
def slabmat():
    m=surface('Ash','d1b48a',.565)
    n=m.node_tree.nodes
    link=m.node_tree.links.new
    bs=n['Principled BSDF']
    tex=n.new('ShaderNodeTexCoord')
    v=n.new('ShaderNodeVectorMath')
    v.operation='MULTIPLY'
    v.inputs[1].default_value=(.0053,.142,.05)
    link(tex.outputs['Object'],v.inputs[0])
    grain=n.new('ShaderNodeTexNoise')
    link(v.outputs[0],grain.inputs['Vector'])
    grain.inputs['Scale'].default_value=1.06
    grain.inputs['Detail'].default_value=5.5
    grain.inputs['Roughness'].default_value=.66
    grain.inputs['Distortion'].default_value=.52
    ramp=n.new('ShaderNodeValToRGB')
    link(grain.outputs['Fac'],ramp.inputs['Fac'])
    ramp.color_ramp.elements[0].color=rgb('b39571')
    ramp.color_ramp.elements[0].position=.06
    ramp.color_ramp.elements[1].color=rgb('ead3b1')
    ramp.color_ramp.elements[1].position=.71
    e=ramp.color_ramp.elements.new(.43);e.color=rgb('dbc19c')
    bump=n.new('ShaderNodeBump')
    bump.inputs['Distance'].default_value=.05
    bump.inputs['Strength'].default_value=.27
    link(grain.outputs['Fac'],bump.inputs['Height'])
    link(bump.outputs['Normal'],bs.inputs['Normal'])
    link(ramp.outputs[0],bs.inputs['Base Color'])
    return m
def mesh(tri,mat,name='part',bevel=0,group=None):
    g=b.data.meshes.new(name)
    g.from_pydata(tri.vertices.tolist(),[],tri.faces.tolist());g.update()
    o=make(name,g,mat,group)
    if bevel>0:
        mod=o.modifiers.new('Edge','BEVEL')
        mod.width=bevel;mod.segments=4;mod.harden_normals=True
        mod.limit_method='ANGLE';mod.angle_limit=.63
    for p in g.polygons:p.use_smooth=True
    g.set_sharp_from_angle(angle=.68)
    wn=o.modifiers.new('Normals','WEIGHTED_NORMAL');wn.keep_sharp=True
    return o
def slab(mat,center,size,bevel=0,group=None):
    return mesh(trimesh.creation.box(extents=size).apply_translation(center),mat,'Block',bevel,group)
def stock(mat,group,x,y,w,h,z,thickness,r=5,bevel=.15):
    t=trimesh.creation.extrude_polygon(roundrect(x,y,w,h,r),height=thickness,engine='earcut')
    return mesh(t.apply_translation((0,0,z)),mat,'Paper',bevel,group)
def penline(mat,group,cs,width,smooth=False):
    c=b.data.curves.new('curve','CURVE');c.dimensions='3D';c.resolution_u=24
    c.bevel_resolution=4;c.bevel_depth=width/2;c.use_fill_caps=True
    spl=c.splines.new('BEZIER' if smooth else 'POLY')
    points=spl.bezier_points if smooth else spl.points
    points.add(len(cs)-1)
    for v,p in zip(points,cs):
        if smooth:v.co=p;v.handle_left_type=v.handle_right_type='AUTO'
        else:v.co=(*p,1)
    return make('line',c,mat,group)
def rotated(name,xyz,deg):
    q=make(name,None)
    q.location=xyz;q.rotation_euler.z=math.radians(deg)
    return q
def shaft(mat,g,x,y,z,length,r,bevel=.1,segments=56):
    t=trimesh.creation.cylinder(r,length,sections=segments)
    t.apply_transform(trimesh.transformations.rotation_matrix(-pi/2,(1,0,0)))
    return mesh(t.apply_translation((x,y,z)),mat,'shaft',bevel,g)
def cone(mat,g,x,y,z,length,r):
    t=trimesh.creation.cone(r,length,sections=48)
    t.apply_transform(trimesh.transformations.rotation_matrix(-pi/2,(1,0,0)))
    return mesh(t.apply_translation((x,y,z)),mat,'taper',0,g)
def text(mat,g,t,x,y,z,h):
    shape=typeart(t,x,y,h,870,.04)
    parts=[trimesh.creation.extrude_polygon(p,height=.018,engine='earcut') for p in (shape.geoms if hasattr(shape,'geoms') else [shape])]
    mesh(trimesh.util.concatenate(parts).apply_translation((0,0,z)),mat,'Stamp',0,g)
ash=slabmat()
slab(ash,(0,0,-20.02),(2400,2250,28))
cable=material('cord','20232b')
penline(cable,None,[(-69.50,51.5,5.1),(-69.5,73.8,5.1),(-69.1,87,3.6),(-64,108,-1),(-43,132,-4),(-15,168,-4),(-11,230,-4)],3.8,True)
page=material('page','fff8e9')
board=material('board','82512c')
binding=surface('metal','bbbec6',.24,.86)
blue=material('book','4160dc')
yellow=material('enamel','ffb537')
yellow_dark=material('tip','fc6a20')
ferrule=surface('metal','c0c8c8',.20,.96)
carbon=material('carbon','1c2230')
kraft=material('pencil wood','e9bf91')
matte=surface('print','4979ad',.91)
ink=surface('pen','24355a',.93)
# Blue stitched journal, upper left.
j=rotated('Journal',(-174,30,-6),-11)
stock(blue,j,0,0,125,177,0,2,6,.55)
stock(page,j,0,0,121,173,2,10,5,.6)
stock(blue,j,0,0,125,177,12,2,6,.55)
for k in range(12):
    penline(matte,j,[(60.54,-78,2.65+k*.8),(60.54,81,2.65+k*.8)],.043)
for i in range(9):
    pts=[(31+21*cos(t),27+(21-i*1.75)*sin(t),14.08) for t in [k*pi/42 for k in range(85)]]
    penline(page,j,pts,.45)
text(page,j,'AUDIO',31,-5,14.055,3.4)
# Soft orange elastic strap.
rubber=material('band','fc6230')
slab(rubber,(50,0,14.65),(6.3,178,1.25),.48,j)
for side in [-1,1]:
    slab(rubber,(50,side*88.83,7.72),(6.3,1.1,13.5),.48,j)
# A real-sized pencil rests on the table. Its tip points up the page.
q=rotated('HB',(-101,-27,-5.693),-3)
q.rotation_euler.x=math.radians(-.20)
shaft(yellow,q,0,0,3.58,139,4.06,.21,6)
shaft(ferrule,q,0,-72,3.58,10.5,4.09,.21)
for i in (0,1,3,7,8):
    shaft(carbon,q,0,-76+i,3.58,.44,4.12,.07)
shaft(rubber,q,0,-80.2,3.58,7,3.97,.45)
cone(kraft,q,0,69.5,3.58,19,3.63)
cone(carbon,q,0,84.3,3.58,4.8,.856)
# Squared notebook to the right, with hand-lettered example contacts.
n=rotated('Crew pad',(154,-26,-6),10)
stock(board,n,0,0,95,144,0,1.55,3,.32)
stock(page,n,0,.32,94.6,142.5,1.55,5.7,2.5,.18)
for i in range(3):stock(page,n,.08*i,.2*i,94,142,7.25+.22*i,.22,2.5,.073)
pz=7.91
for i in range(-8,9):
    penline(matte,n,[(5*i,-69,pz),(5*i,62,pz)],.071)
for i in range(-13,13):penline(matte,n,[(-46.5,5*i,pz),(46.5,5*i,pz)],.071)
for j0 in range(-5,6):
    x=j0*7.2
    for offset in [0,1.45]:
        path=[(x+offset,70+6*cos(t),4.55+6*sin(t)) for t in [k*2*pi/40 for k in range(41)]]
        penline(carbon,n,path,.86)
text(ink,n,'CREW',-25,52,pz+.04,5.3)
strokes={
'1':[[(.1,.73),(.52,1),(.46,0)]],
'2':[[(0,.8),(.27,1),(.59,.93),(.68,.7),(.03,.02),(.8,0)]],
'3':[[(.05,.92),(.59,1),(.39,.61),(.7,.48),(.6,.13),(.33,0),(0,.1)]],
'4':[[(.7,.36),(.05,.31),(.46,1)],[(.56,.68),(.54,0)]],
'5':[[(.68,1),(.05,.98),(.04,.54),(.4,.58),(.68,.34),(.56,.08),(.28,0),(0,.17)]],
'6':[[(.55,1),(.1,.55),(.03,.21),(.23,.02),(.59,.07),(.64,.46),(.33,.58),(.05,.4)]],
'L':[[(.07,1),(0,.03),(.69,0)]],
'I':[[(.33,1),(.35,0)]],
'V':[[(0,1),(.4,.0),(.82,1)]],
'M':[[(0,0),(.05,1),(.45,.38),(.91,.98),(.88,0)]],
'A':[[(0,0),(.41,1),(.87,0)],[(.14,.34),(.69,.36)]],
'X':[[(.04,1),(.83,.03)],[(.8,1),(.02,.03)]],
'J':[[(.15,1),(.65,1),(.66,.16),(.42,0),(.17,.03),(.01,.29)]],
'Y':[[(0,1),(.44,.49),(.86,1)],[(.46,.52),(.4,0)]],
'N':[[(0,.04),(.01,.96),(.8,.04),(.77,1)]],
'K':[[(.1,1),(.04,.02)],[(.78,1),(.07,.39)],[(.33,.6),(.8,.0)]],
'B':[[(0,0),(0,1),(.51,.98),(.66,.73),(.48,.54),(0,.52),(.6,.49),(.68,.21),(.44,.02),(0,0)]],
'E':[[(.66,.97),(.01,1),(.02,.04),(.73,.01)],[(.02,.55),(.55,.57)]]}
lime=surface('highlighter','dcf87a')
for i,word in enumerate(['LIV','MAX','JAY','NANA','KAI','BEA']):
    sy=37-i*14
    if i==4:slab(lime,(-24,sy+2,pz+.045),(36,7.5,.075),0,n)
    for j0,ch in enumerate(str(i+1)+word):
        x=-38+j0*6+(3 if j0 else 0)
        y=sy+rng.uniform(-.32,.32)
        for stroke1 in strokes[ch]:
            penline(ink,n,[(x+a*5+b0*.67,y+b0*5.5,pz+.15) for a,b0 in stroke1],.43)
sc.world.node_tree.nodes['Background'].inputs['Strength'].default_value=.43
sc.world.node_tree.nodes['Background'].inputs['Color'].default_value=(.74,.82,1,1)
area((-248,-170,365),1400000,255,(1,.94,.80))
area((264,-135,292),645000,296,(.78,.87,1))
area((0,415,422),1390000,245,(1,.98,.96))
sun=make('sun',b.data.lights.new('window','SUN'))
sun.location=(-385,225,520)
sun.data.energy=4.1;sun.data.angle=.077;sun.data.color=(1,.93,.76);aim(sun,(0,0,0))
# The sun hits the center of the work area through a window.
for x,y in [(-141,216),(-141,-70)]:
    bar=slab(carbon,(0,0,0),(870,37,6))
    bar.visible_camera=False
    bar.location=(x,y,191);bar.rotation_euler.z=math.radians(27)
sc.view_settings.exposure=-.84
camera.data.type='PERSP';camera.data.lens=64
target=Vector((-1,1,18))
direction=Vector((.175,-.72,1.47)).normalized()
camera.location=target+direction*555
aim(camera,target)
camera.data.dof.use_dof=True
camera.data.dof.focus_distance=(camera.location-Vector((0,0,44))).length
camera.data.dof.aperture_fstop=.012
camera.data.dof.aperture_blades=8
sc.render.resolution_y=round(width*.705)
sc.render.filepath=str(work/'grid-desk.png')
if __name__=='__main__':b.ops.render.render(write_still=True)
