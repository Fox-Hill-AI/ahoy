"""Display-only envelopes for the clear and membrane options. The same symbols go to paper."""
from captain import *

def burst(n,outer,inner):
    return Polygon([(math.cos(a)*r,math.sin(a)*r) for a,r in zip(np.arange(n*2)*math.pi/n+math.pi/2,[outer,inner]*n)])
def mark(n):
    if n==1:
        return Point(0,0).buffer(2.32,quad_segs=9).union(unary_union([affinity.rotate(stroke([(0,3.1),(0,3.86)],.83),i*45,origin=(0,0)) for i in range(8)]))
    if n==2:
        return Point(-.2,0).buffer(3.57).difference(Point(1.25,1.34).buffer(3.05))
    if n==3:
        return Polygon([(3.74*math.sin(t)**3,.23*(13*math.cos(t)-5*math.cos(2*t)-2*math.cos(3*t)-math.cos(4*t))+0.4) for t in np.linspace(0,math.pi*2,49)[:-1]])
    if n==4:
        return affinity.scale(Point(-.72,0).buffer(2.35),1.34,.91).union(Polygon([(1.2,0),(3.74,2.4),(3.74,-2.4)])).difference(Point(-2,.54).buffer(.51))
    if n==5:
        return unary_union([ring(0,2.42,1.12,1.12,.91),stroke([(0,1.4),(0,-3.3)],1.12),stroke([(-2,.25),(2,.25)],1.02),stroke(arc(0,-.41,3,2.85,194,346),1.1)])
    if n==6:
        return Polygon([(.2,3.9),(-2.8,-.57),(-.53,-.57),(-1.38,-4.1),(3.14,1.24),(.63,1.24),(1.8,3.9)])
    if n==7:
        return unary_union([Point(2.25*math.cos(t),2.25*math.sin(t)).buffer(1.65,quad_segs=7) for t in np.arange(6)*math.pi/3]).difference(Point(0,0).buffer(1.21))
    if n==8:return burst(5,4.25,2.03)
    if n==9:
        return Polygon([(-4,-2.88),(-1.9,1.02),(-.84,.1),(1.12,3),(4,-2.88)]).union(Point(-2.86,2.53).buffer(.93))
def tint(n):return ('gold','lilac','pink','mint','cream','gold','pink','lilac','mint')[n-1]
def option_models(work):
    assets=[]
    def add(name,s,color,layer='keys',variant='paper',key=''):
        s.exportStl(str(work/(name+'.stl')),.025,.12,relative=False)
        assets.append(dict(name=name,color=color,layer=layer,kind='option',variant=variant,key=key))
    for j,(k,x,y) in enumerate(DIGITS):
        tag={'*':'star','#':'hash'}.get(k,k)
        add('clear_'+tag,edge(box(x,y,18,18,51.8,59.8,2.5),'>Z',.85),'plastic',key=tag)
        add('insert_'+tag,box(x,y,13,13,59.82,59.93,.65),tint(j+1) if j<9 else ('mint','gold','lilac')[j-9],key=tag)
        symbol=affinity.scale(icon(k),.76,.76,origin=(0,0))
        if j<9:
            symbol=affinity.translate(mark(j+1),.68,-.66).union(affinity.translate(affinity.scale(icon(k),.27,.27,origin=(0,0)),-4.19,4.07))
        add('art_'+tag,geom(symbol.simplify(.025),59.93,60.01).translate((x,y,0)),'ink',key=tag)
    add('simple',hood(False,False),'shell','face','film')
    add('membrane_plate',pad('matrix'),'deck','pad','film')
    add('membrane_pad',box(0,61,70,77,47.4,48.4,3.8),'black','pad','film')
    for j,(k,x,y) in enumerate(DIGITS):
        dx=(j%3-1)*21
        dy=61+(1.5-j//3)*18
        tag={'*':'star','#':'hash'}.get(k,k)
        add('film_'+tag,box(dx,dy,17,14,48.4,48.51,2),'red' if k in '*#' else 'deck','pad','film',tag)
        add('film_art_'+tag,geom(affinity.scale(icon(k),.77,.77,origin=(0,0)),48.51,48.6).translate((dx,dy,0)),'cream','pad','film',tag)
    (work/'options.json').write_text(json.dumps(assets))
if __name__=='__main__':
    import sys
    option_models(Path(sys.argv[1]))
