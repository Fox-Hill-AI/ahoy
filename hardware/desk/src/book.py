"""Two US Letter PDFs. The template paths share the CAD world coordinate system."""
from diagrams import *
from badges import halo, stroke
from common import icon
from reportlab.pdfgen.canvas import Canvas
from reportlab.lib.pagesizes import letter
from reportlab.lib.units import mm
from reportlab.lib.colors import HexColor
from reportlab.lib.utils import ImageReader,simpleSplit
from reportlab.pdfbase import pdfmetrics as fm
from reportlab.pdfbase.ttfonts import TTFont
work=Path(sys.argv[1])
for alias,w in [('med',500),('bold',740),('black',850),('heavy',900)]:
    fm.registerFont(TTFont(alias,str(work/(str(w)+'.ttf'))))
W,H=[a/mm for a in letter]
C=W/2;R=W-15;U=W-30
ink='21272b';sub='49545a';orange='f45326';line='ccd0cc';cream='f6f5ed'
green='d1fb5a';dark='183835';blue='dfe5f3';white='ffffff';red='b83c1b';teal='16605d'
def col(s):return HexColor('#'+s)
def stroke_line(x,y,x2,y2,c=ink,d=.25):
    pdf.setStrokeColor(col(c));pdf.setLineWidth(d*mm);pdf.line(x*mm,(H-y)*mm,x2*mm,(H-y2)*mm)
def rect(x,y,w,h,c,r=0,edge=None,lw=.23):
    if c:pdf.setFillColor(col(c))
    if edge:pdf.setStrokeColor(col(edge));pdf.setLineWidth(lw*mm)
    pdf.roundRect(x*mm,(H-y-h)*mm,w*mm,h*mm,r*mm,fill=int(bool(c)),stroke=int(bool(edge)))
def dot(x,y,r,c=ink,edge=None,lw=.2):
    if c:pdf.setFillColor(col(c))
    if edge:pdf.setStrokeColor(col(edge));pdf.setLineWidth(mm*lw)
    pdf.circle(x*mm,(H-y)*mm,r*mm,fill=bool(c),stroke=bool(edge))
def tx(x,y,t,n=11,font='med',c=ink,align='left',maxw=None):
    w=fm.stringWidth(t,font,n)/mm
    if maxw and w>maxw+.05:print('overset',pdf.getPageNumber(),t,w,maxw,flush=True)
    lo=x-({'left':0,'right':w,'center':w/2}[align])
    assert 0<=lo and lo+w<W+.1 and y>0 and y<H,(x,y,t)
    pdf.setFont(font,n);pdf.setFillColor(col(c))
    getattr(pdf,dict(left='drawString',center='drawCentredString',right='drawRightString')[align])(x*mm,(H-y)*mm,t)
    return w
def para(x,y,t,w=U,n=11,sp=5.2,c=sub,font='med',end=None):
    lines=simpleSplit(t,font,n,w*mm)
    for row in lines:
        tx(x,y,row,n,font,c,maxw=w)
        y+=sp
    if end and y-sp>end:print('spill',pdf.getPageNumber(),y-sp,end,t[:48],flush=True)
    return y
def image(name,x,y,w,h,r=3,crop=False):
    img=ImageReader(str(BASE/'views'/(name+'.png')))
    iw,ih=img.getSize()
    scale=(max if crop else min)(w/iw,h/ih)
    a,b=iw*scale,ih*scale
    pdf.saveState();path=pdf.beginPath()
    path.roundRect(x*mm,(H-y-h)*mm,w*mm,h*mm,r*mm)
    pdf.clipPath(path,stroke=False,fill=False)
    pdf.drawImage(img,mm*(x+(w-a)/2),mm*(H-y-(h+b)/2),width=mm*a,height=mm*b)
    pdf.restoreState()
def vec(g,x,y,fill=None,border=None,sgn=-1,lw=.15):
    path=pdf.beginPath()
    for pts in points(g):
        for i,(a,b) in enumerate(pts):
            (path.moveTo if not i else path.lineTo)((x+a)*mm,(H-y-sgn*b)*mm)
        path.close()
    if fill:pdf.setFillColor(col(fill))
    if border:pdf.setStrokeColor(col(border));pdf.setLineWidth(mm*lw)
    pdf.drawPath(path,stroke=bool(border),fill=bool(fill),fillMode=0)
def begin(file,title):
    global pdf
    pdf=Canvas(str(BASE/file),pagesize=letter,pageCompression=1,invariant=True)
    pdf.setTitle(title);pdf.setAuthor('Ahoy  /  Desk R3')
def head(label,title,lead='',paper=None):
    if paper:rect(0,0,W,H,paper)
    no=pdf.getPageNumber()
    pdf.bookmarkPage('p'+str(no))
    pdf.addOutlineEntry(title,'p'+str(no))
    from badges import typeart
    vec(typeart('ahoy',24,0,6.8,900,-.058,9),0,15,ink)
    dot(33,15.75,.68,orange)
    tx(R,16.25,label.upper()+'   /   '+str(no).zfill(2),9.3,'black',ink,'right')
    stroke_line(15,22,R,22,line,.35)
    tx(15,36,title,29,'black',ink,maxw=U)
    if lead:para(15,44,lead,n=11.2,end=54)
def end(label,actual=False):
    stroke_line(15,260,R,260,line,.25)
    tx(15,267,label,9,'bold',sub,maxw=119 if actual else U)
    if actual:
        x=R-50
        stroke_line(x,266,R,266,ink,.22)
        for i in range(11):stroke_line(x+i*5,266,x+i*5,266-(2 if i%2==0 else 1),ink,.25)
        tx(x-3,267,'50 mm',8,'black',ink,'right')
    pdf.showPage()
def heading(x,y,t,w=U,n=14):tx(x,y,t,n,'black',ink,maxw=w)
def bullet(i,x,y,title,body,w=U,h=29):
    dot(x+4.1,y-1.6,4.1,ink)
    tx(x+4.1,y-.4,str(i),10,'black',white,'center')
    heading(x+12,y,title,w-12,13)
    para(x+12,y+6.2,body,w-12,10.8,4.9,end=y+h)
def sign(t,x,y):
    tx(x,y,t,9.4,'black',teal)
def plate(p,cy):
    x=C-p.x;y=cy-p.y
    vec(back(p,work),x,y,None,ink,1,.19)
    for u,v in p.mounts:
        stroke_line(x+u-2.1,y+v,x+u+2.1,y+v,sub,.09)
        stroke_line(x+u,y+v-2.1,x+u,y+v+2.1,sub,.09)
    pdf.setDash(2,2)
    for u,v in p.feet:dot(x+u,y+v,5,None,teal,.22)
    pdf.setDash()
    cx=C;dy=cy+p.h/2-5
    tx(cx,dy,'POWER EDGE',7.3,'black',teal,'center')
def placement(p,cy,darkbg=False):
    dx,dy=C-p.x,cy+p.y
    top=face(p,work)
    vec(top,dx,dy,colors(p.name)['shell'] if darkbg else None,'adb4b1',-1,.13)
    for shape,fc,bc in art(p):vec(shape,dx,dy,fc,bc)
def cross(x,y,r):
    dot(x,y,r,None,ink,.16)
    stroke_line(x-r-.55,y,x+r+.55,y,sub,.1)
    stroke_line(x,y-r-.55,x,y+r+.55,sub,.1)
def patterns(append_pair=False):
    if not append_pair:begin('Templates.pdf','Ahoy Desk • Full-size patterns')
    band,orbit,grid,film=MODELS
    head('FIT   /   1 TO 1','Check your board first.',
        'US Letter at 100%. Disable scaling. Measure the 50 mm bar. Put the unpowered Pi under a paper tracing with USB at left. Align the mounting holes before checking the smaller features.')
    sign('PI 3B   /   LOOKING DOWN',16,63)
    ox=17;oy=127
    vec(roundrect(42.5,28,85,56,3),ox,oy,None,ink)
    vec(roundrect(52.5,15,65,30,2),ox,oy,'e5eee9',teal)
    for x,y in PINS:cross(x+ox,oy-y,1.375)
    for x,y in [(23.5,26.5),(81.5,26.5)]:dot(ox+x,oy-y,1.375,None,sub)
    for x,y in MICS:dot(ox+x,oy-y,2.425,None,ink,.25)
    for x in LEDS:dot(ox+x,oy-12.2,.9,teal)
    vec(LineString([(47.6,12.2),(57.4,12.2)]).buffer(2.5),ox,oy,None,teal)
    cross(ox+K1[0],oy-K1[1],2.65)
    tx(ox+K1[0],oy-16.9,'K1',7,'black',red,'center')
    rect(ox+42.45,oy-30,8.9,7,None,.5,teal)
    tx(ox+46.9,oy-25.5,'J2',7,'black',teal,'center')
    for x in (58.6,72.6):rect(ox+x-6,oy-30,12,8,None,.6,teal)
    for x in [30,52.5,75]:dot(ox+x,oy-3.5,.75,teal)
    for y in (9,27,45.75):rect(ox-2.5,oy-y-7.75,16.7,15.5,'eff2ee',.8,sub)
    tx(ox+6,oy-26,'USB',7,'black',sub,'center')
    tx(ox+6,oy-45,'LAN',7,'black',sub,'center')
    rect(ox+69.9,oy-57.5,9,6,'eff2ee',.5,sub)
    tx(ox+46,oy-40,'58 × 49 mm mounts',9,'bold',ink,'center')
    tx(ox+53,oy+5,'FRONT   /   GPIO EDGE',7.6,'black',teal,'center')
    sign('HAT V2   /   ESTIMATED CENTERS',112,63)
    para(112,73,'Check the two mic ports, LED window and K1 against the real board. Small positions here are estimates. Use First_fit.3mf to prove the stack.',87,10.5,4.9,end=94)
    heading(112,104,'Record in millimeters',86,12)
    for i,t in enumerate(['Pi to HAT clear gap','HAT switch height','Speaker screw pitch']):
        y=112+8.5*i
        tx(112,y,t,10);stroke_line(156,y+.4,198,y+.4,sub)
    stroke_line(15,140,R,140,line)
    sign('SPEAKER   /   TOP VIEW',16,150);sign('FOAM   /   OPEN CENTER',65,150)
    xx=35;yy=192
    vec(roundrect(0,0,31.2,70.2,1.1),xx,yy,None,ink)
    for a in (-12,12):
        for b in (-31.65,31.65):cross(xx+a,yy+b,1.5)
    vec(LineString([(0,-3.3-5.75),(0,-3.3+5.75)]).buffer(13.5),xx,yy,None,teal)
    vec(surround(),84,yy,'dae9e2',ink)
    tx(35,232,'24 × 63.3 mm',9,'bold',ink,'center')
    tx(84,232,'3 mm compressed',9,'bold',ink,'center')
    heading(112,162,'Trace the real rim',86,12)
    para(112,170,'The long pitch differs between the listing (63.0) and drawing (63.6). Rotate the frame a quarter turn for Orbit. All four screws must start by hand without pulling the speaker sideways.',87,10.5,4.9,end=197)
    para(112,205,'The green outline is a starting pattern. Verify the cone location. Widen the opening if needed. Support only the fixed rim and keep the grille clear.',87,10.5,4.9,end=226)
    rect(15,239,U,14,'e9f0eb',2)
    tx(19,247.4,'Stop if parts need force, the boards bow or the button stays down.',11.7,'black',teal)
    end('AHOY  /  R3      •      Verify on physical parts.',True)
    head('BAND   /   1 TO 1','Band.',
        'Top diagram shows the underside from outside the phone. Trace the perimeter, slots and four small screw holes onto a flat 2 mm insulating sheet. Dashed circles locate the feet.')
    plate(band,101)
    sign('FACE   /   POWER EDGE AT TOP   /   ARTWORK ONLY',15,157)
    placement(band,204)
    tx(15,255,'Cut labels individually. Keep the slots, microphone openings and flex gap free.',9.5,'bold',sub)
    end('AHOY  /  R3      •      Ø3.1 screw holes. Ø10 foot guides.',True)
    if append_pair:
        pdf.save()
        return
    for p,name in [(orbit,'Orbit'),(grid,'Grid')]:
        head('UNDERSIDE   /   1 TO 1',name+' back.',
            'Outside view. Trace onto flat 2 mm insulating sheet. Cut the perimeter and vents. Drill the four small holes. Dashed circles locate the feet and stay solid.')
        plate(p,144)
        para(15,240,'Remove sharp edges and debris. Try the panel against the empty shell first. The power cutout faces the lower edge of this page. Use the matching back SVG for a clean cut path.',n=10.5,end=254)
        end('AHOY  /  R3      •      Ø3.1 screw holes. Ø10 foot guides.',True)
    head('ORBIT   /   1 TO 1','Orbit face.',
        'The light marks need opaque stock or paint on the dark shell. Cut out the dial center. Keep the mic holes, the LED slot and the paddle gap open. Use the SVG for transfer vinyl.')
    placement(orbit,135,True)
    sign('DESK CARD   /   ADD NAMES IN PENCIL',15,224)
    for j in range(3):
        x=15+j*62.5
        rect(x,230,59,20,None,2,sub)
        for n in range(j+1):dot(x+6+3.5*n,240,1.1,teal)
        stroke_line(x+17,244,x+54,244,line)
    end('AHOY  /  R3      •      The dial ring is a graphic.',True)
    head('GRID   /   1 TO 1','Grid face.',
        'Both versions share these graphics. For the film version, first trace your own tail against the slot guide on the next page. Do a dry run before peeling the backing.')
    placement(grid,144)
    sign('CLEAR CAPS   /   TRY ONE INSERT BEFORE CUTTING A SET',15,237)
    for j,k in enumerate('123456789*0#'):
        xx=21.4+14.4*j
        rect(xx-5.5,240,11,11,None,1,sub,.14)
        vec(affinity.scale(icon(k),.63,.63,origin=(0,0)),xx,245.5,ink)
    end('AHOY  /  R3      •      11 mm square insert samples.',True)
    head('GRID   /   KEYPAD','Count twelve keys.',
        'Check the film footprint at actual size. The tail turns into the slot just below the pad. Do not crease the flex or cover the left microphone.')
    vec(roundrect(0,0,70,77,4),53,107,None,ink)
    # The drawing is localized at the membrane center. The next two features are bores.
    for x,y in MICS:dot(53+x-43,107-44-y,2.425,None,teal)
    vec(roundrect(0,0,24.8,6.9,1.8),53,148.9,None,ink)
    for j,k in enumerate('123456789*0#'):
        x=53+(j%3-1)*15.65;y=107+(j//3-1.5)*15.35
        rect(x-6.3,y-6.3,12.6,12.6,'eef1f0',1.5)
        vec(affinity.scale(icon(k),.6,.6,origin=(0,0)),x,y,ink)
    tx(53,157,'24.8 × 6.9 mm passage',9,'bold',ink,'center')
    heading(99,67,'Adafruit 419',100,14)
    para(99,75,'70 × 77 mm. Match by continuity if the marking or tail differs. Connect seven signal lines to a bare Pico. Use MATRIX = True.',100,10.8,5,end=94)
    for j,(a,b) in enumerate([('Rows 1 to 4','GP2  GP3  GP4  GP5'),('Columns 1 to 3','GP6  GP7  GP8')]):
        ty=105+j*17
        tx(99,ty,a,10.6,'bold',teal)
        tx(99,ty+6,b,12,'black',ink)
    para(99,139,'The key art is illustrative. Never solder directly onto the plastic tail. Check the header and insulate it.',100,10.2,4.6,end=155)
    stroke_line(15,161,R,161,line)
    heading(15,174,'Direct switches',85,14)
    para(15,182,'Use MATRIX = False. Each switch joins one input to a shared Pico GND. Read the chart from the front. Tag both ends before turning the case over.',77,10.65,5,end=207)
    para(15,218,'For the film pad use the row and column connections above. For both builds use the HAT paddle to answer and hang up. No hook switch.',77,10.65,5,end=243)
    for j,k in enumerate('123456789*0#'):
        x=99+(j%3)*34;y=171+(j//3)*18
        rect(x,y,31,15,'e3eee8' if j<9 else 'e8e9fc',2)
        vec(affinity.scale(icon(k),.67,.67,origin=(0,0)),x+7.5,y+7.5,ink)
        tx(x+15,y+8.9,'GP'+str(j+2),10.7,'black',ink)
    tx(99,250,'Front view. Label the lines before flipping.',9.8,'bold',teal)
    end('AHOY  /  R3      •      Verify pins with power disconnected.',True)
    pdf.save()



def routing():
    head('REFERENCE   /   POWER DISCONNECTED','Where the wire goes.',
         'Turn the shell face down with the power opening toward you. Orange marks a possible path for the two-wire lead. Dashes pass under the Pi. Drawings are reduced to fit.')
    records=json.loads((BASE/'checks/assembly.json').read_text())['products']
    for i,p in enumerate([MODELS[0],MODELS[1],MODELS[2]]):
        q=records[p.name]
        cy=[84,146,219][i]
        k=[.5,.415,.4][i]
        x=57-p.x*k;y=cy-p.y*k
        def X(a):return x+a*k
        def Y(a):return y+a*k
        def body(g,c):vec(affinity.scale(g,k,k,origin=(0,0)),x,y,c,None,1)
        frame=disc(p.x,p.y,p.rad) if p.circle else roundrect(p.x,p.y,p.w,p.h,p.rad)
        body(frame,'e8e8e1');body(frame.buffer(-3),cream)
        body(roundrect(42.5,28,85,56,3),'c3d9d2')
        body(roundrect(52.5,15,65,30,2),'a2c4ba')
        if p.grid:body(roundrect(31,-49,51,21,1),'a2c4ba')
        a,b=p.sp
        body(roundrect(a,b,70 if p.circle else 31,31 if p.circle else 70,2),ink)
        x0,y0,_,x1,y1,_=q['spare_wire_region_mm']
        rect(X(x0),Y(y0),k*(x1-x0),k*(y1-y0),'455650',1)
        for u,v in [*PINS,*p.mounts,*p.pins()]:
            dot(X(u),Y(v),k*3.1,white,sub,.2)
            dot(X(u),Y(v),k*1.22,sub)
        path=[(46.9,26,24)]+q['lead_gauge_path_mm']
        for f,t in zip(path,path[1:]):
            if f[0]<85:pdf.setDash(3,1.7)
            stroke_line(X(f[0]),Y(f[1]),X(t[0]),Y(t[1]),orange,1.05)
            pdf.setDash()
        dot(X(46.9),Y(26),1.4,orange)
        dot(X(path[-1][0]),Y(path[-1][1]),1.45,orange)
        tx(X(46.9)-1.8,Y(26)+.6,'J2',7.6,'black',ink,'right')
        tx(X(74.5),Y(p.y+p.h/2)+3.5,'5V',7,'black',teal,'center')
        tx(105,cy-15,['Band','Orbit','Both Grid shells'][i],15,'black')
        para(105,cy-7,[
            'Plug into J2 before lowering the Pi. Pass behind the board, around the right rear support, then alongside the speaker to the recess behind it.',
            'Pass between the two rear posts on the right. Run down the outer wall, then turn toward the speaker. Keep the bundle clear of the card and screw lands.',
            'Pass the rear support like Band. Continue down the right side, away from the keys and Pico. Keep the left-side USB loop short and secure.'][i],94,10.4,4.85,end=cy+19)
        if i<2:stroke_line(15,[111,182][i],R,[111,182][i],line)
    end('4 mm virtual wire gauge. Confirm the real exit, bend, tie points and slack by hand.')

def guide():
    begin('Build.pdf','Ahoy Desk • Build a speakerphone')
    head('DESK SERIES   /   R3','Build a phone you can tap.',
         'One printed body holds the computer, speaker and call button. Add a thin back to close it. Give the first three people in your crew one, two and three taps.',cream)
    image('Duo',15,58,U,111,5,True)
    sign('01    BAND    /    START HERE',15,182)
    sign('02    ORBIT    /    NIGHTSTAND',112,182)
    heading(15,193,'The smallest build',86,16)
    heading(112,193,'Charcoal and lime',87,16)
    para(15,201,'157 × 92 mm. Print the shell and cover in one job. Add your own three names in Desk.html. About $19 with your Pi and HAT.',86,11,5.3,end=221)
    para(112,201,'Ø156 mm. Same button and electronics. A ring of ticks surrounds the grille. Leave the names on a desk card. About $19.',87,11,5.3,end=221)
    rect(15,228,U,23,ink,3)
    tx(20,237,'Want numbers?',13,'black',green)
    para(63,237,'Grid keeps the same call paddle. Choose twelve mechanical keys or one adhesive pad on page 6.',130,10.7,5,white,end=247)
    end('Pi 3 Model B   /   ReSpeaker 2-Mics V2.0   /   Supervised prototype   /   CAD renders')
    head('SOURCING   /   ALL MODELS','One new audio part.',
        'Reuse the working Pi 3B, its cooler, microSD, power supply and ReSpeaker V2.0. Keep the USB keyboard and wired headphones for the first bench call.')
    image('Assembly',15,59,91,92,4,True)
    sign('AT THE BENCH',113,65)
    heading(113,75,'DFRobot FIT0502',87,15)
    para(113,82,'One passive 8 ohm enclosed speaker with a two-wire lead. The HAT already has an amplifier. Check the actual plug and drawing first.',87,10.7,5,end=104)
    heading(113,115,'A single power cable',86,14)
    para(113,122,'Band and Orbit use Wi-Fi. Set it up first. USB, Ethernet and HDMI are inside the case. The power plug needs a slim boot. Use only the Pi power port.',86,10.7,5,end=147)
    sign('SMALL PARTS    /    ONE CLOSED BAND OR ORBIT',15,162)
    lines=[('6','M2.5 × 6 mm','Two rear Pi holes and four back screws.'),
      ('2','M2.5 × 20 mm','Through the Pi, insulating sleeves and HAT.'),
      ('4','M2.5 × 8 mm','Speaker. Check the flange thickness before fitting.'),
      ('2','Insulating sleeves','OD 4.9 mm, bore 2.85 mm. Trim to the real gap.'),
      ('1','Foam and soft dot','3 mm rim seal, four 0.4 mm pads and a Ø5 mm button dot.'),
      ('4','Ø10 × 4 mm feet','Leave the vents free. Add cable ties and label stock.')]
    for j,(a,b,c) in enumerate(lines):
        y=172+j*9
        stroke_line(15,y-5.7,R,y-5.7,line)
        tx(16,y,a,10,'black',teal)
        tx(26,y,b,10.4,'bold',ink,maxw=46)
        tx(74,y,c,10,'med',sub,maxw=126)
    para(15,229,'Use DIN 912 M2.5 socket caps with a 2 mm hex key. The estimates include a $3.50 speaker, PETG at $20/kg and $12 for fittings and finish. See Parts.csv for sources. Allow more for packs, shipping, tax and tools. No purchases are required to try Desk.html.',n=10.7,end=251)
    end('Assembly view from below. Simplified electronics and fastener heads. Cables omitted.')
    head('FIRST FIT   /   ALL MODELS','Print the small tests first.',
        'Check Templates.pdf at actual size. Then slice print/04_one_job/First_fit.3mf. Two trial pieces use about 19 g together. Keep both out of the finished phone.')
    image('Fit',15,58,94,73,3,True)
    sign('READY TO SLICE',116,65)
    heading(116,75,'Face down, at 100%',84)
    para(116,83,'Start with PETG, 0.4 mm nozzle, 0.2 mm layers, four walls, five top and bottom layers and 22% gyroid. Use your printer profile. Inspect the short bridge in the preview.',84,10.65,4.85,end=109)
    para(116,118,'Keep support and brim out of the paddle gap. Test the return spring before fitting electronics.',84,10.3,4.8,end=133)
    bullet(1,15,145,'Make a quiet baseline call on the open board.',
        'Use a second device in another room. Prove the existing headphones and HAT button first. Shut down and unplug before changing connections. Remove the headphones. A straight J5 plug conflicts with a post.',h=23)
    bullet(2,15,176,'Check the click with the larger test piece.',
        'With power off, test the four posts against the Pi and fully seated V2 board. The two near posts touch the HAT, the far pair touch the Pi. Match the board gap before tightening anything. The paddle must return freely.',h=24)
    bullet(3,15,208,'Match the speaker to the small frame.',
        'Check all four hole centers before threading. Measure the plug, lead exit and cone. A forced screw, blocked mic or sticky paddle means stop. Use the refit instructions before printing a full-size part.',h=23)
    rect(15,235,U,17,'e5eee7',2)
    tx(19,245,'Nothing in these files has been physically printed, fitted or sound-tested.',11.3,'black',teal)
    end('Adult bench work. Disconnect all power before handling the electronics.')
    head('ASSEMBLY   /   BAND + ORBIT','Load it from below.',
        'After the fit tests, print Band_full.3mf once. For Orbit use orbit.3mf and orbit_base.3mf. A flat 2 mm insulating panel from Templates.pdf can replace either printed back.')
    image('BandInside',15,58,91,68,3,True)
    image('OrbitInside',112,58,88,68,3,False)
    tx(15,132,'BAND    /    Vertical speaker',9.4,'black',teal)
    tx(112,132,'ORBIT    /    Horizontal speaker',9.4,'black',teal)
    bullet(1,15,144,'Prepare the empty shell.',
        'Rest the face on a clean surface. Check the moving gap and the 1.3 mm clearance under the printed stop. Hand-tap the 2.10 mm pilots M2.5 with a bottoming tap. Limit depth, especially at the speaker. Clean out every chip.',h=23)
    bullet(2,15,174,'Seat the speaker cone toward the grille.',
        'Place the foam on the fixed rim and the thin pads under the four ears. Start all four 8 mm screws by hand. Fit the silicone dot to the paddle peg and a thin frosted film behind the LED slot. Keep the mics open.',h=23)
    bullet(3,15,204,'Connect J2 and lower the stack.',
        'Follow the polarity check on page 5 first. With power off, tuck the wire away from heat and motion. Load the seated Pi and HAT as a pair with the microSD installed. Use 20 mm screws through the sleeves and 6 mm at the rear.',h=23)
    bullet(4,15,233,'Close the phone.',
        'Check for pinched leads or a held button. Fit the panel with four 6 mm screws. Add the feet, then the decals. Leave the rear vents and power opening clear.',h=20)
    end('Internal views are nominal envelopes. See Engineering.md for tap depths and fit limits.')

    head('AUDIO   /   CHECK BEFORE CLOSING','Make the first call.',
         'An adult should run both an open-bench test and a closed-case test. Put another Ahoy client in a different room. Start quiet and keep the speaker well away from ears.')
    rect(15,59,U,53,ink,4)
    tx(21,69,'HAT V2.0',11,'black',green)
    tx(21,83,'J2',21,'heavy',white)
    tx(21,90,'SPEAKER',8.6,'black',white)
    for j,(label,clr) in enumerate([('PIN 1   /   SPK+',green),('PIN 2   /   SPK−','f7b79b')]):
        y=75+13*j
        dot(49,y,1.7,clr);stroke_line(49,y,143,y,clr,.55);dot(143,y,1.7,clr)
        tx(79,y-2.1,label,8.6,'black',clr)
    tx(153,81,'8 ohm',13,'black',white)
    tx(153,88,'FIT0502',9,'black',white)
    tx(21,104,'Both leads are driven. Keep both isolated from ground, J5 and the GPIO header.',10,'bold',white)
    heading(15,126,'Verify the connector',87,13)
    heading(112,126,'Listen in both directions',87,13)
    para(15,134,'The HAT uses a two-contact speaker header. The speaker is sold with PH2.0. Check pitch, housing, key and polarity on both parts. Use the electrical labels above and verify the plug orientation separately. Never force the housing.',86,10.9,5.12,end=171)
    para(112,134,'Use the Pi supply alone. Start at volume = 1 in hat.txt. With the enclosure open, test speech, silence and talking at once. Repeat with the back fitted. Stop if it howls, clips, rattles or gets hot.',87,10.9,5.12,end=171)
    stroke_line(15,177,R,177,line)
    sign('WHEN PAIRED    /    TAP THE RECEIVER END OF THE PADDLE',15,188)
    for j,(count,t,tag) in enumerate([(1,'First person','1 tap'),(2,'Second person','2 taps'),(3,'Third person','3 taps')]):
        x=15+63*j
        rect(x,194,59,22,'edf0eb',3)
        for k in range(count):dot(x+5+3.8*k,201,1.15,orange)
        tx(x+54,202,tag,9,'bold',sub,'right')
        tx(x+4,211,t,11.8,'black')
    para(15,225,'Tap again within 0.8 seconds to add another count, up to nine. Pause to call. Tap once while ringing to answer or during a call to hang up. Hold for 1.2 seconds while idle to hear messages.',n=11,sp=5.1,end=239)
    tx(15,251,'Ahoy alone cannot call 911. Keep a separate emergency phone available.',11,'black',red)
    end('Power down before connecting or disconnecting the speaker. See the V2 schematic in Engineering.md.')
    head('GRID   /   OPTIONAL','Make the keys yours.',
         'Grid adds a bare Pico RP2040 and a short external USB data loop. Follow pages 3 to 5 for the shared hardware. Fit the keypad before the Pi. Use the pin chart in Templates.pdf.')
    image('Grid',15,59,90,85,4,True)
    image('Film',111,59,90,85,4,True)
    sign('MECHANICAL    /    FROM $47.64',15,154)
    sign('MEMBRANE    /    $34.28',111,154)
    heading(15,164,'Print twelve caps',87,15)
    heading(111,164,'Stick on one pad',89,15)
    para(15,172,'Use grid_mx and twelve BOX Reds. Try mx_test and stem_test first. Print all_12 or buy two ten-packs of Adafruit 5039 clear caps. Wire each switch to one GP pin and common GND. Leave MATRIX = False.',87,10.7,5,end=205)
    para(111,172,'Use grid_film with Adafruit 419. Pass the tail through the slot and check its bend before sticking. Wire the four rows and three columns to the Pico. Set MATRIX = True. Hold # for one second to hang up.',88,10.7,5,end=205)
    stroke_line(15,209,R,209,line)
    heading(15,220,'One Pico for either version',U,14)
    para(15,228,'Load CircuitPython on the Pico, add adafruit_hid in lib and copy keypad/code.py. Check every key before connecting the Pi. Mount the Pico with four M2 × 5 screws, components toward the back plate. Secure the outside USB loop and use grid_base for either build. An adult handles soldering.',n=10.8,sp=5.05,end=252)
    end('The optional bought parts are fit targets. Verify them before ordering multiples.')
    routing()
    pdf.save()
if __name__=='__main__':
    if '--guide' not in sys.argv:patterns()
    if '--patterns' not in sys.argv:guide()
