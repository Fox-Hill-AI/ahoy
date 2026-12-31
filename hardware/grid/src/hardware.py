"""Simplified installed hardware, reference connectors and key travel geometry.
Dimensions are trial allowances for fit checks. None of these are vendor STEP models.
"""
from grid import *

def stack(add):
    # Original Pi mechanical drawing frame from the R3 CAD, now rotated 180 degrees.
    def place(s):return spin(s,0,0,180).translate((101.5,133.5,0))
    pin0=[(101.5-x,133.5-y) for x,y in PINS]
    mic0=[(101.5-x,133.5-y) for x,y in MICS]
    led0=[101.5-x for x in LEDS]
    def show(n,s,c='pcb',l='pi',kind='envelope'):add(n,place(s),c,l,kind)
    def decor(n,s,c,l='pi'):show(n,s,c,l,'detail')
    pi=box(42.5,28,85,56,8,9.6,3)
    show('Pi',cut(pi,[cyl(x,y,2.75,7,11) for x,y in pin0]))
    for j,y in enumerate([9,27,45.75]):
        show('port'+str(j),box(6.5,y,18,15.5,9.6,25.6 if j<2 else 23.1,.55),'metal')
        if j<2:
            for k in (-1,1):decor('USB%d_%d'%(j,k),box(-2.58,y,.18,12.8,14.85+k*3.75,20.35+k*3.75),'black')
        else:decor('ethernet',box(-2.58,y,.18,12,10.7,20.4),'black')
    for tag,x,w,d,h in [('power',74.4,9,6,4),('HDMI',53,15,12,6.5),('AV',31.5,7,13,6)]:
        show(tag,box(x,57.5-d/2,w,d,9.6,9.6+h,.4),'metal' if tag!='AV' else 'black')
        if tag!='AV':decor(tag+'socket',box(x,57.5,w-1,.2,10.35,9.6+h-.75),'black')
    show('SD',box(74.5,28,23,12,5.4,8,.4),'black')
    show('cooler',box(65.,24.,16,16,9.6,20.1,.55),'black')
    show('header',box(52.5,3.5,51,5.1,9.6,21.3),'black','hat')
    hat=box(52.5,15,65,30,21.3,22.9,2)
    show('HAT',cut(hat,[cyl(x,y,2.75,21,24) for x in (23.5,81.5) for y in (3.5,26.5)]),'turq','hat')
    show('J5',box(30,23.5,7.8,16,22.9,29.6,.5),'black','hat')
    show('J2',box(46.9,26,8.9,9,22.9,28.6,.38),'ivory','hat')
    for j,x in enumerate((58.6,72.6)):
        show('Grove'+str(j),box(x,26,12,9.5,22.9,29.7,.4),'ivory','hat')
    show('J1',box(82,16.8,9.3,8.1,22.9,26.8,.45),'metal','hat')
    show('K1',box(69.3,12.5,6,6,22.9,28,.35),'black','hat')
    for j,(x,y) in enumerate(mic0):show('mic'+str(j),box(x,y,3.85,3.05,22.9,24.15,.32),'metal','hat')
    for j,x in enumerate(led0):
        show('LED'+str(j),box(x,12.2,3.0,3.0,22.9,25,.3),'light','hat')
    # Nonconductive film behind the slot. An optical experiment only.
    show('lens',box(52.5,12.2,18.1,7.5,38.1,38.4,.9),'lens','shell')
    for x,y in pin0:
        if y<20:show('spacer'+str(x),cyl(x,y,4.9,9.6,21.3).cut(cyl(x,y,2.85,9,22)),'ivory','pi')
    # A concept visualization of three diffused LEDs, no extra printed parts.
    for j,x in enumerate(led0):
        decor('glow'+str(j),slot(x,12.2,2.76,2.68,38.39,38.47),'light','shell')

def hardware(add):
    def show(n,s,c,l,kind='envelope'):add(n,s,c,l,kind)
    def detail(n,s,c,l):add(n,s,c,l,'detail')
    stack(add)
    for i,(x,y) in enumerate(FEET):
        show('foot'+str(i),edge(cyl(x,y,10,-6,-2),'<Z',1.2,True),'black','base')
    sx,sy=SP
    sp=box(sx,sy,31.2,70.2,19.4,35.4,1.1)
    for x,y in holes():
        sp=sp.cut(cyl(x,y,12,18,31.7)).cut(cyl(x,y,3.,31.,36.))
        show('isolator'+str(x)+'_'+str(y),cyl(x,y,5.65,35.4,35.8).cut(cyl(x,y,3.3,35,36)),'black','speaker')
    show('FIT0502',sp,'black','speaker')
    pad=box(sx,sy,30.1,69.1,35.4,38.4,2.5).cut(slot(sx,sy,47,28.3,35,39,90))
    for x,y in holes():pad=pad.cut(cyl(x,y,8,35,39))
    show('speaker_foam',pad,'charcoal','speaker')
    detail('driver',slot(sx,sy-3.3,38.5,27,35.4,35.46,90),'black','speaker')
    pc=box(62.25,59.7,51,21,14,15,1)
    show('Pico',cut(pc,[cyl(x,y,2.1,13.9,15.1) for x,y in PICO]),'turq','pico')
    show('Pico_USB',box(85.475,59.7,7.45,8,11,14,.32),'metal','pico')
    show('RP2040',box(62.25,59.7,7,7,12.5,14,.4),'black','pico')
    for i,y in enumerate((50.81,68.59)):
        detail('pad'+str(i),group(cyl(86.38-2.54*j,y,1.62,13.85,14) for j in range(20)),'gold','pico')
    for j,(k,x,y) in enumerate(KEYS):
        name=keyname(k)
        # Bottom shell, plate lip, upper housing around the moving plunger.
        s=join(box(x,y,13.95,13.95,Z-5,Z+.05,.45),
                [box(x,y,15.6,15.6,Z,Z+1,.7),box(x,y,12,12,Z+.9,Z+6.2,1)])
        s=s.cut(box(x,y,6.9,6.9,Z+2.6,Z+7,.7))
        show('switch_'+name,s,'black','switch')
        for idx,(dx,dy) in enumerate(CONTACTS):
            show('lead_'+str(idx)+name,cyl(x+dx,y+dy,.86,Z-8.3,Z-5),'gold','switch')
        show('pin_'+name,cyl(x,y,4.1,Z-8.2,Z-5),'black','switch')
        color={'call':'call','end':'end','#':'aux','*':'aux','0':'zero'}.get(k,'key')
        show(name,cap(k).translate((x,y,Z+10)),color,'keys','keycap')
        ink={'call':'dark','end':'ivory','#':'auxink','*':'auxink'}.get(k,'keyink')
        detail('ink_'+name,geom(labelmark(k),Z+11.81,Z+12.28).translate((x,y,0)),ink,'keys')
        if k=='5':
            for sign in (-1,1):
                detail('mark5_'+str(sign),cyl(x+sign*6.3,y+2.65,2.36,Z+11.51,Z+11.65),'keyink','keys')
        if j<12:
            detail('strip_'+name,box(x,y-5,14,3.6,Z+11.965,Z+12.13,1.1),'paper','keys')
        # Depiction only. The stem that slides with the cap is excluded from fit tests.
        stem=join(cyl(x,y,5.44,Z+3.5,Z+6.85),[box(x,y,4,1.30,Z+6.7,Z+10),box(x,y,1.1,4,Z+6.7,Z+10)])
        detail('slider_'+name,stem,'red','switch')
        detail('guard_'+name,box(x,y,6.6,6.6,Z+5.1,Z+9.86,.95).cut(box(x,y,5.85,5.85,Z+5,Z+10,1.25)),'red','switch')
    for key,positions,z,diam,length,free,hd,ht in screw_locations():
        for j,(x,y) in enumerate(positions):
            head=cyl(x,y,hd,z-ht,z)
            if key=='pico':
                head=cut(head,[box(x,y,hd*.7,.52,z-ht-.1,z-ht+.6),box(x,y,.52,hd*.7,z-ht-.1,z-ht+.6)])
            else:head=head.cut(W('XY',origin=(x,y,z-ht-.1)).polygon(6,2.31).extrude(1.32).val())
            detail(key+'_head'+str(j),head,'metal','base' if key=='back' else 'pi' if key.startswith('pi_') else key)

def screw_locations():
    # Type, positions, underside of head, major diameter, length, reach to pilot, head OD and height
    return [('pi_front',[(x,y) for x,y in PINS if y<100],8,2.5,6,1.6,4.6,2.5),
            ('pi_rear',[(x,y) for x,y in PINS if y>100],8,2.5,20,14.9,4.6,2.5),
            ('speaker',holes(),31.7,2.5,8,4.1,4.6,2.5),
            ('back',MOUNTS,-2,2.5,6,2,4.6,2.5),
            ('pico',PICO,14,2,5,1,3.2,1.3)]

def save_scene(work):
    d=work/'grid'
    d.mkdir(exist_ok=True)
    records=[dict(name='shell',file='shell.stl',color='shell',layer='shell',kind='printed'),
             dict(name='base',file='back.stl',color='base',layer='base',kind='printed')]
    def save(n,s,c,l,k):
        s.exportStl(str(d/(n+'.stl')),.026,.120,relative=False)
        records.append(dict(name=n,file='grid/'+n+'.stl',color=c,layer=l,kind=k))
    hardware(save)
    from routes import cables
    for n,t,c,l in cables():
        t.export(d/(n+'.stl'))
        records.append(dict(name=n,file='grid/'+n+'.stl',color=c,layer=l,kind='route'))
    (d/'scene.json').write_text(json.dumps(records,indent=1))
    print(len(records),'components',flush=True)

if __name__=='__main__':
    import sys
    save_scene(Path(sys.argv[1]))
