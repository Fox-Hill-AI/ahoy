"""Nominal purchased-part envelopes and printable key option. Cable corridors are checked separately."""
from desk import *

def camera_hardware(p,add):
    def show(n,s,c='pcb',l='pi',kind='envelope'):add(n,s,c,l,kind)
    def decor(n,s,c,l='pi'):add(n,s,c,l,'detail')
    pi=box(42.5,28,85,56,8,9.6,3)
    show('Pi',cut(pi,[cyl(x,y,2.75,7,11) for x,y in PINS]))
    for j,y in enumerate([9,27,45.75]):
        show('port'+str(j),box(6.5,y,18,15.5,9.6,25.6 if j<2 else 23.1,.55),'metal')
        if j<2:
            for k in (-1,1):decor('USB%d_%d'%(j,k),box(-2.58,y,.18,12.8,14.85+k*3.75,20.35+k*3.75),'black')
        else:decor('ethernet',box(-2.58,y,.18,12,10.7,20.4),'black')
    for tag,x,w,d,h in [('power',74.4,9,6,4),('HDMI',53,15,12,6.5),('AV',31.5,7,13,6)]:
        show(tag,box(x,57.5-d/2,w,d,9.6,9.6+h,.4),'metal' if tag!='AV' else 'black')
        if tag!='AV':decor(tag+'socket',box(x,57.5,w-1,.2,10.35,9.6+h-.75),'black')
    show('SD',box(74.5,28,23,12,5.4,8,.4),'black')
    show('cooler',box(46.5,34,16,16,9.6,20.6,.55),'black')
    show('header',box(52.5,3.5,51,5.1,9.6,21.3),'black','hat')
    hat=box(52.5,15,65,30,21.3,22.9,2)
    show('HAT',cut(hat,[cyl(x,y,2.75,21,24) for x in (23.5,81.5) for y in (3.5,26.5)]),'turq','hat')
    show('J5',box(30,23.5,7.8,16,22.9,29.6,.5),'black','hat')
    show('J2',box(46.9,26,8.9,9,22.9,28.6,.38),'ivory','hat')
    for j,x in enumerate((58.6,72.6)):
        show('Grove'+str(j),box(x,26,12,9.5,22.9,29.7,.4),'ivory','hat')
    show('J1',box(82,16.8,9.3,8.1,22.9,26.8,.45),'metal','hat')
    show('K1',box(*K1,6,6,22.9,28,.35),'black','hat')
    show('dot',cyl(*K1,5.0,NOSE-SHIM,NOSE),'charcoal','shell')
    for j,(x,y) in enumerate(MICS):show('mic'+str(j),box(x,y,3.85,3.05,22.9,24.15,.32),'metal','hat')
    for j,x in enumerate(LEDS):
        show('LED'+str(j),box(x,12.2,3.0,3.0,22.9,25,.3),'light','hat')
    # Nonconductive film behind the slot. An optical experiment only.
    show('lens',box(52.5,12.2,18.1,7.5,35.7,36,.9),'lens','shell')
    for x,y in PINS:
        if y<20:show('spacer'+str(x),cyl(x,y,4.9,9.6,21.3).cut(cyl(x,y,2.85,9,22)),'ivory','pi')
    # A concept visualization of three diffused LEDs, no extra printed parts.
    for j,x in enumerate(LEDS):
        decor('glow'+str(j),slot(x,12.2,2.76,2.68,35.9,36.08),'light','shell')
    # Enclosed transducer. Include all of the box except the four screw shoulders.
    sx,sy=p.sp
    w,h=(70.2,31.2) if p.circle else (31.2,70.2)
    sp=box(sx,sy,w,h,17,33,1.1)
    for x,y in p.pins():
        sp=sp.cut(cyl(x,y,12,15,29.30))
        sp=sp.cut(cyl(x,y,3.0,28,34))
        show('isolator'+str(x)+'_'+str(y),cyl(x,y,5.65,33,33.4).cut(cyl(x,y,3.3,32,34)),'black','speaker')
    show('FIT0502',sp,'black','speaker')
    pad=box(sx,sy,w-1.1,h-1.1,33,36,2.5)
    hole=slot(sx,sy,47,28.3,32,37,0 if p.circle else 90)
    pad=pad.cut(hole)
    for x,y in p.pins():pad=pad.cut(cyl(x,y,8,32,38))
    show('speaker_foam',pad,'charcoal','speaker')
    decor('driver',slot(sx-3.3 if p.circle else sx,sy if p.circle else sy-3.3,38.5,27,33,33.06,0 if p.circle else 90),'black','speaker')
    if not p.grid:return
    pc=box(31,-49,51,21,14,15,1)
    show('Pico',cut(pc,[cyl(x,y,2.1,13.9,15.1) for x,y in PICO]),'turq','pico')
    show('Pico_USB',box(8,-49,7,8,11,14,.32),'metal','pico')
    show('RP2040',box(31,-49,7,7,12.5,14,.4),'black','pico')
    for i,y in enumerate((-57.89,-40.11)):
        decor('pad'+str(i),group(cyl(6.87+2.54*j,y,1.62,13.85,14) for j in range(20)),'gold','pico')
    if p.grid=='mx':
        for j,(k,x,y) in enumerate(KEYS):
            name='key_'+{'*':'star','#':'hash'}.get(k,k)
            a=Z
            s=join(box(x,y,13.95,13.95,a-5,a+.05,.45),
                [box(x,y,15.6,15.6,a,a+1,.7),box(x,y,12,12,a+.9,a+6.2,1)])
            s=s.cut(box(x,y,6.9,6.9,a+2.6,a+7,.7))
            show('switch_'+name,s,'black','switch')
            for idx,(dx,dy) in enumerate(((-3.81,2.54),(2.54,5.08))):
                show('lead_'+str(idx)+name,cyl(x+dx,y+dy,.86,a-8.3,a-5),'gold','switch')
            color='zero' if k=='0' else 'red' if k=='#' else 'mint' if k=='*' else 'key'
            show(name,cap(k).translate((x,y,Z+10)),color,'keys','keycap')
            decor('ink_'+name,geom(icon(k),Z+11.82,Z+12.33).translate((x,y,0)),'keyink' if k!='#' else 'ivory','keys')
            if k=='5':decor('mark5',cyl(x,y-7.45,2.32,Z+11.67,Z+12.22),'keyink','keys')
    if p.grid=='film':
        show('membrane',box(43,-44,70,77,Z,Z+1.15,4),'black','keys')
        # Display-only artwork approximates the Adafruit 419. Use the supplied pad unchanged.
        decor('taillead',box(43,-83.6,19.2,2.4,Z+.06,Z+.4),'charcoal','keys')
        decor('tailfold',box(43,-84.75,19.2,.38,22,Z+.36),'charcoal','keys')
        for j,(k,x,y) in enumerate(KEYS):
            x=43+(j%3-1)*15.65
            y=-44+(1.5-j//3)*15.35
            decor('film_rim'+str(j),box(x,y,12.7,12.7,Z+1.15,Z+1.25,1.4),'ivory','keys')
            decor('film_cap'+str(j),box(x,y,11,11,Z+1.25,Z+1.35,1.15),'red' if k in ('*','#') else 'sky','keys')
            decor('film_'+str(j),geom(affinity.scale(icon(k),.55,.55,origin=(0,0)),Z+1.35,Z+1.42).translate((x,y,0)),'ivory','keys')

def screw_locations(p):
    # group, pattern, underside of head, shank diameter, length, clear length, head diameter and height
    return [('pi_rear',[(x,y) for x,y in PINS if y>20],8,2.5,6,1.6,4.6,2.5),
            ('pi_front',[(x,y) for x,y in PINS if y<20],8,2.5,20,14.9,4.6,2.5),
            ('speaker',p.pins(),29.3,2.5,8,4.1,4.6,2.5),
            ('back',p.mounts,-2,2.5,6,2,4.6,2.5)]+([('pico',PICO,14,2,5,1,3.2,1.3)] if p.grid else [])

def hardware(work,p):
    d=work/p.name
    d.mkdir(exist_ok=True)
    bg='grid' if p.grid else p.name
    records=[dict(name='shell',file=p.name+'.stl',color='shell',layer='shell',kind='printed'),
        dict(name='base',file=bg+'_base.stl',color='base',layer='base',kind='printed')]
    def save(n,s,c,l,k):
        s.exportStl(str(d/(n+'.stl')),.026,.125,relative=False)
        records.append(dict(name=n,file=p.name+'/'+n+'.stl',color=c,layer=l,kind=k))
    for i,(x,y) in enumerate(p.feet):
        save('foot'+str(i),edge(cyl(x,y,10,-6,-2),'<Z',1.2,True),'black','base','envelope')
    camera_hardware(p,save)
    for key,positions,z,diam,length,free,hd,ht in screw_locations(p):
        for j,(x,y) in enumerate(positions):
            head=cyl(x,y,hd,z-ht,z)
            if group=='pico':
                head=cut(head,[box(x,y,hd*.7,.52,z-ht-.1,z-ht+.6),box(x,y,.52,hd*.7,z-ht-.1,z-ht+.6)])
            else:
                head=head.cut(W('XY',origin=(x,y,z-ht-.1)).polygon(6,2.31).extrude(1.32).val())
            save(key+'_head'+str(j),head,'metal','base' if key=='back' else 'pi' if key.startswith('pi_') else key,'detail')
    (d/'scene.json').write_text(json.dumps(records,indent=1))

if __name__=='__main__':
    import sys
    work=Path(sys.argv[1])
    for p in MODELS:
        hardware(work,p)
        print(p.name,flush=True)
