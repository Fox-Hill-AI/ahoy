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
def font(w,output=None):
    f=TTFont(BASE/'figtree-latin-wght-normal.woff2')
    f.flavor=None
    instantiateVariableFont(f,{'wght':w},inplace=True)
    if output:
        for row in f['name'].names:
            if row.nameID in [1,4,6]:row.string=('GridGuide'+str(w)).encode(row.getEncoding())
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
FINISHES={
 'wave':('3656dc','202c67','fbf7e9','162455','c2d1fa','172557','fdf4d8','fdf4d8','bfcffa','ffdc49','14204a','d6dcef','76f0a3','ff5034'),
 'chalk':('ece7d8','2b324c','2446bd','fff4db','adbdee','102a7c','ebe8d6','152957','3b5087','eb512d','182343','cad2d9','9fef95','ff5634'),
 'carbon':('30343d','191c24','dee1d6','252936','818999','111724','f0eddc','f7f5db','bfbfbc','c6fb55','131720','b6c0c5','c3fa4b','ff5232'),
 'orchid':('b7a0f2','44386b','fff3ed','30205b','7157be','fff4e7','fff5e8','321d6d','423777','ff4b22','372763','ece0ed','a3fbc5','fd503b')}
def colors(finish='wave'):
    m=dict(zip('shell base key keyink aux auxink paper ink sub mark stripe wall call end'.split(),FINISHES.get(finish,FINISHES['wave'])))
    return dict(m,zero=m['key'],text='1b2342',signal='d6dedf',dark='172039',metal='b4b6c3',ivory='fff7dd',black='151722',
                turq='085f62',pcb='1b7559',charcoal='252c36',wire='5684dd',coral='ff6448',light='76ffae',
                lens='183331',red='fb6246',gold='c49226')
def faceplate():
    band=roundrect(49,122.85,76,18.2,9.05)
    band=band.difference(roundrect(49,121.3,15.7,5.9,2.94))
    for x in (19.85,78.1):band=band.difference(disc(x,124.4,2.95))
    return band
def decals():
    """Scalable graphics. Nothing crosses an acoustic or optical opening."""
    art=[]
    def add(g,c,z=0):art.append((g,c,z))
    add(faceplate(),'stripe')
    for x in (19.85,78.1):add(halo(x,124.4,3.51,.45),'signal',1)
    for i in range(5):
        for s in (-1,1):
            add(roundrect(49+s*(11.6+i*2.03),121.3,.73,(1.6,2.55,3.65,4.75,5.85)[i],.36),'signal',1)
    add(typeart('ahoy',119.6,123.2,14.0,900,-.058,9),'ink')
    add(disc(138.4,121.54,1.44),'mark')
    add(typeart('GRID',121.25,110.,2.56,840,.19),'sub')
    return art
def nameart(k,x,y,t):
    s=typeart(t,x,y-5,2.16,845,.055)
    a,b,c,d=s.bounds
    return xf.scale(s,min(1,12.5/(c-a)),1,origin=(x,y-5))
def artwork(work):
    from shapely.geometry import MultiPolygon
    from grid import NAMES,PAD,keyname,Z
    for w in (500,650,740,850,900):font(w,work/(str(w)+'.ttf'))
    out=[]
    def emit(n,g,c,z,h,layer,kind):
        parts=[]
        for poly in (g.geoms if isinstance(g,MultiPolygon) else [g]):
            if poly.is_empty or poly.area<.0001:continue
            m=trimesh.creation.extrude_polygon(poly,height=h,engine='earcut')
            m.apply_translation([0,0,z])
            parts.append(m)
        f='grid/'+n+'.stl'
        trimesh.util.concatenate(parts).export(work/f)
        out.append(dict(name=n,file=f,color=c,layer=layer,kind=kind))
    for i,(g,c,z) in enumerate(decals()):emit('graphic_'+str(i),g,c,Z+.054*z,.052,'shell','paint')
    for (k,x,y),t in zip(PAD,NAMES):
        emit('label_'+keyname(k),nameart(k,x,y,t),'text',Z+12.133,.032,'keys','paint')
    (work/'grid/graphics.json').write_text(json.dumps(out,indent=1))
if __name__=='__main__':artwork(Path(sys.argv[1]))
