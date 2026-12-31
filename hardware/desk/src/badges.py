"""Vector paint masks and label art for printing on clear or opaque adhesive film."""
import math,sys,json,trimesh
from pathlib import Path
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont
from fontTools.pens.basePen import BasePen
from shapely.geometry import Polygon,box,Point,LineString
from shapely import affinity as xf
from shapely.ops import unary_union
from functools import lru_cache
BASE=Path(__file__).resolve().parents[1]
STYLE={
 'band':dict(shell='eee9db',base='303b42',button='ff5229',icon='fff6de',ink='20262c',sub='556060',mark='ff5529',
             stripe='232e33',paper='fff6dd',wall='c7cbce',key='f6f0d7',zero='ff9b30'),
 'orbit':dict(shell='232932',base='13151e',button='d0ff45',icon='1c2530',ink='f1f3dc',sub='ccd5cb',mark='ccfb50',
             stripe='13171a',paper='e5eadc',wall='b3bdd0',key='f6f0d7',zero='ff9b30'),
 'grid':dict(shell='738af0',base='253064',button='ff6644',icon='fff5d9',ink='172054',sub='222e66',mark='ffe563',
             stripe='192651',paper='fff5df',wall='e4def3',key='fff5df',zero='ffcc54')}
def colors(name,finish='studio'):
    row=STYLE['grid' if name.startswith('grid') else name]
    if finish=='carbon':
        row=dict(shell='27292e',base='15151a',button='ff5d27',icon='fff8e9',ink='fff9e8',sub='c1c6c6',mark='ff6333',
                 stripe='45474a',paper='fff7e9',wall='aeb3ba',key='dadfd9',zero='ff7640')
    if finish=='tide':
        row=dict(shell='156465',base='153635',button='adf5c5',icon='122a2d',ink='f8f2d3',sub='cbdbd8',mark='fdd448',
                 stripe='123f40',paper='edf2de',wall='abccca',key='f5ebcd',zero='f5cc4f')
    if finish=='haze':
        row=dict(shell='c6b8fa',base='423963',button='5020bd',icon='fff2eb',ink='311979',sub='392265',mark='ff5038',
                 stripe='423080',paper='fff2eb',wall='e6dfef',key='f6f1ee',zero='fac97a')
    return dict(metal='a5adb2',ivory='fff7dd',black='161923',turq='085e61',pcb='1b7559',charcoal='242832',
                light='76ffae',lens='214544',red='fb6246',sky='4f8ab5',mint='6cf3cc',gold='c49226',keyink='1b2850',**row)

def font(w,output=None):
    f=TTFont(BASE/'figtree-latin-wght-normal.woff2')
    f.flavor=None
    instantiateVariableFont(f,{'wght':w},inplace=True)
    if output:
        for row in f['name'].names:
            if row.nameID in [1,4,6]:row.string=('DeskGuide'+str(w)).encode(row.getEncoding())
        f.save(str(output))
    return f

class Outlines(BasePen):
    def __init__(self,glyphs):
        super().__init__(glyphs)
        self.loops=[]
    def _moveTo(self,p):self.line=[p]
    def _lineTo(self,p):self.line.append(p)
    def _curveToOne(self,u,v,w):
        a=self.line[-1]
        for i in range(1,11):
            t=i/10
            self.line.append(tuple((1-t)**3*a[j]+3*t*(1-t)**2*u[j]+3*t*t*(1-t)*v[j]+t**3*w[j] for j in range(2)))
    def _qCurveToOne(self,u,v):
        a=self.line[-1]
        for i in range(1,9):
            t=i/8
            self.line.append(tuple((1-t)**2*a[j]+2*t*(1-t)*u[j]+t*t*v[j] for j in range(2)))
    def _closePath(self):
        if len(self.line)>2:self.loops.append(Polygon(self.line).buffer(0))
    def _endPath(self):self._closePath()

@lru_cache(None)
def face(w):
    f=font(w)
    return f.getGlyphSet(),f.getBestCmap(),f['head'].unitsPerEm
@lru_cache(None)
def letter(c,w):
    glyphs,cmap,em=face(w)
    g=glyphs[cmap[ord(c)]]
    p=Outlines(glyphs)
    g.draw(p)
    geo=Polygon()
    for part in p.loops:geo=geo.symmetric_difference(part)
    return geo,g.width,em
def typeart(s,x,y,height,w=850,tracking=0,skew=0):
    u=0
    chars=[]
    for c in s:
        g,d,em=letter(c,w)
        if not g.is_empty:chars.append(xf.translate(g,u,0))
        u+=d+em*tracking
    shape=unary_union(chars)
    if skew:shape=xf.skew(shape,xs=skew)
    a,b,c,d=shape.bounds
    scale=height/(d-b)
    return xf.translate(xf.scale(xf.translate(shape,-(a+c)/2,-(b+d)/2),scale,scale,origin=(0,0)),x,y).simplify(.009)
def roundrect(x,y,w,h,r):
    return box(x-w/2+r,y-h/2+r,x+w/2-r,y+h/2-r).buffer(r,quad_segs=12)
def disc(x,y,r):return Point(x,y).buffer(r,quad_segs=12)
def stroke(xys,d):return LineString(xys).buffer(d/2,quad_segs=8)
def halo(x,y,r,d):return disc(x,y,r).difference(disc(x,y,r-d))
def decals(name,names=('JUDE','LIV','KIT')):
    art=[]
    def add(g,c,z=0):art.append((g,c,z))
    def logo(x,y,h):
        add(typeart('ahoy',x,y,h,900,-.058,9),'ink')
        add(disc(x+1.31*h,y-h*.111,h*.093),'mark')
    # The whole orange or lime tongue is a sticker cut within the free edges.
    padd=roundrect(70.5,24.25,11.0,36.7,5.40)
    add(padd,'button')
    # An angled receiver and three transverse grip lines.
    arc=LineString([(-2.8,.65),(-2.1,-.22),(-1,-.82),(0,-.95),(1,-.82),(2.1,-.22),(2.8,.65)]).buffer(.63)
    shape=arc.union(roundrect(-2.65,.75,1.63,2.22,.49)).union(roundrect(2.65,.75,1.63,2.22,.49))
    add(xf.translate(xf.rotate(shape,-40,origin=(0,0)),70.5,12.75),'icon',1)
    for i in range(3):add(roundrect(70.5,34.2+i*1.77,5.4,.5,.245),'icon',1)
    # Printed open rings never cover the actual sound bores.
    for x in (23.4,81.65):add(halo(x,9.1,3.25,.47),'sub')
    if name=='band':
        logo(23.0,38,11.25)
        add(typeart('BAND    /    01',20,25.6,1.95,800,.11),'sub')
        for i,t in enumerate(names):
            x=13+i*26
            add(roundrect(x,-7,23.6,8.6,1.5),'stripe')
            for j in range(i+1):add(disc(x-8.6+j*2.12,-7,.70),'mark',1)
            add(typeart(t[:5],x+2.4,-7,2.74,825,.015),'paper',1)
        add(typeart('HOLD    /    MSG',51.6,20.5,1.48,825,.06),'sub')
    elif name=='orbit':
        logo(41.8,43.8,12.6)
        add(typeart('ORBIT    /    02',42,30.0,2.1,790,.12),'sub')
        cx,cy=43,-29
        for j in range(54):
            a=math.tau*j/54
            r=30 if j%9==0 else 28.8
            add(stroke([(cx+t*math.cos(a),cy+t*math.sin(a)) for t in (27,r)],.6 if j%9==0 else .38),'mark' if j%9==0 else 'sub')
    else:
        logo(23,39,12.6)
        add(typeart('GRID    /    03',18.3,23.3,2.25,850,.09),'sub')
        for i,t in enumerate(names):
            y=26.6-i*9.8
            add(roundrect(114,y,37.0,8,1.2),'stripe')
            for j in range(i+1):add(disc(100.4+j*2.35,y,.79),'mark',1)
            add(typeart(t[:5],118.5,y,3.05,800,.04),'paper',1)
        add(typeart('HOLD    /    MSG',52.3,20.2,1.55,820,.042),'sub')
    return art

def artwork(work):
    from shapely.geometry import MultiPolygon
    for w in (500,740,850,900):font(w,work/(str(w)+'.ttf'))
    for name in ['band','orbit','grid_mx','grid_film']:
        groups={}
        for g,c,z in decals(name):
            for poly in (g.geoms if isinstance(g,MultiPolygon) else [g]):
                if not poly.is_empty and poly.area>.0001:
                    m=trimesh.creation.extrude_polygon(poly,height=.05,engine='earcut')
                    m.apply_translation([0,0,39.2+.053*z])
                    groups.setdefault((c,z),[]).append(m)
        m=[]
        for (c,z),geos in groups.items():
            n='graphic_'+c+str(z)
            f=name+'/'+n+'.stl'
            trimesh.util.concatenate(geos).export(work/f)
            m.append(dict(name=n,file=f,color=c,layer='shell',kind='paint'))
        (work/name/'graphics.json').write_text(json.dumps(m))
if __name__=='__main__':artwork(Path(sys.argv[1]))
