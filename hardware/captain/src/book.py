"""Printable US Letter assembly book and full-scale art. Pass work directory with render PNGs."""
from captain import *
from options import mark,tint
from reportlab.lib.colors import HexColor
from reportlab.lib.pagesizes import letter
from reportlab.lib.units import mm
from reportlab.pdfgen.canvas import Canvas
from reportlab.pdfbase import pdfmetrics as fm
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.lib.utils import ImageReader, simpleSplit
from fontTools.ttLib import TTFont as Font
from fontTools.varLib.instancer import instantiateVariableFont
import sys
work=Path(sys.argv[1])
fonts=Path(sys.argv[2]) if len(sys.argv)>2 else BASE
for alias,weight in [('heavy',900),('bold',740),('text',480)]:
    ft=Font(fonts/'figtree-latin-wght-normal.woff2')
    ft.flavor=None
    instantiateVariableFont(ft,{'wght':weight},inplace=True)
    dest=work/(alias+'.ttf')
    for entry in ft['name'].names:
        if entry.nameID in [1,4,6]:entry.string=('CaptainGuide-'+alias).encode(entry.getEncoding())
    ft.save(dest)
    fm.registerFont(TTFont(alias,str(dest)))
wide,H=letter
navy='#112d44'; paper='#fff9eb'; sea='#a0eadc'; teal='#006a66'; ink='#132c43'
orange='#f64a32'; sun='#ffbd34'; coral='#ff795e'; blush='#ffd2bd'; violet='#cfbafa'; white='#ffffff'
light='#e5e9e0'
def c(a):return HexColor(a)
def box2(x,y,w,h,color,r=0,border=None,lw=1):
    pdf.setFillColor(c(color))
    if border:pdf.setStrokeColor(c(border));pdf.setLineWidth(lw)
    pdf.roundRect(x,H-y-h,w,h,r,stroke=bool(border),fill=1)
def line(x,y,x1,y1,color=navy,lw=1):
    pdf.setStrokeColor(c(color));pdf.setLineWidth(lw);pdf.line(x,H-y,x1,H-y1)
def dot(x,y,r,color):
    pdf.setFillColor(c(color));pdf.circle(x,H-y,r,stroke=0,fill=1)
def text(x,y,s,size=11,font='text',color=navy,align='left',limit=None):
    w=fm.stringWidth(s,font,size)
    if limit is not None and w>limit:print('width',round(w-limit),s)
    pdf.setFont(font,size);pdf.setFillColor(c(color))
    getattr(pdf,{'left':'drawString','right':'drawRightString','center':'drawCentredString'}[align])(x,H-y,s)
def tag(x,y,t,color=teal):text(x,y,t.upper(),10,'heavy',color)
def para(x,y,s,w=530,size=11.6,lead=15.4,font='text',color=navy,maximum=None):
    ls=simpleSplit(s,font,size,w)
    if maximum and len(ls)>maximum:print('too many lines',len(ls),s)
    for u in ls:text(x,y,u,size,font,color);y+=lead
    return y
def fig(name,x,y,w,h,cover=True):
    img=ImageReader(str(work/(name+'.png')))
    iw,ih=img.getSize()
    sc=(max if cover else min)(w/iw,h/ih)
    pdf.saveState()
    clip=pdf.beginPath();clip.rect(x,H-y-h,w,h);pdf.clipPath(clip,stroke=0)
    pdf.drawImage(img,x+(w-iw*sc)/2,H-y-(h+ih*sc)/2,iw*sc,ih*sc)
    pdf.restoreState()
def path(g,x,y,scale,color):
    pdf.setFillColor(c(color))
    for poly in (g.geoms if hasattr(g,'geoms') else [g]):
        p=pdf.beginPath()
        for line_ in [poly.exterior]+list(poly.interiors):
            coords=list(line_.coords)
            p.moveTo(x+coords[0][0]*scale,H-y+coords[0][1]*scale)
            for px,py in coords[1:]:p.lineTo(x+px*scale,H-y+py*scale)
            p.close()
        pdf.drawPath(p,fillMode=0,stroke=0,fill=1)
def stamp(x,y,scale=.95):
    path(logo(),x,y,scale,navy)
def begin(file,title):
    global pdf
    pdf=Canvas(str(BASE/file),pagesize=letter,pageCompression=1)
    pdf.setTitle(title)
    pdf.setAuthor('Ahoy / Hardware lab')
def page(n,section,title,sub='',ground=paper):
    box2(0,0,wide,H,ground)
    stamp(67,35)
    tag(114,39,'Captain   /   R2     +     '+section)
    text(570,39,'%02d'%n,14,'heavy',navy,'right')
    line(40,54,572,54)
    text(39,101,title,38,'heavy',navy,limit=538)
    if sub:para(41,126,sub,525,12.7,16,maximum=2)
    line(40,742,572,742)
    text(40,762,'AHOY   /   PI 3B + RESPEAKER V2',9,'heavy')
    text(572,762,'Adult bench prototype     •     No emergency calling built in',9,'bold',teal,'right')
def item(x,y,n,title,body,w=510,size=11.7):
    dot(x+12,y-4,12,navy)
    text(x+12,y,str(n),11,'heavy',paper,'center')
    text(x+35,y,title,14,'heavy')
    return para(x+35,y+18,body,w-35,size,15,maximum=4)
def card(y,heading,body,col=sea,height=76):
    box2(39,y,534,height,col,12);text(55,y+23,heading,14,'heavy')
    para(55,y+42,body,494,11.6,14.6,maximum=3)
def end():pdf.showPage()

begin('Build-book.pdf','Ahoy! Captain / Raspberry Pi build book')
box2(0,0,612,792,paper)
stamp(76,39,1.3)
tag(137,42,'R2   /   The Raspberry Pi build')
text(571,42,'BUILD BOOK     01',10,'heavy',navy,'right')
line(39,57,573,57)
text(33,135,'Captain',86,'heavy')
dot(367,126,10,orange)
para(390,90,'A phone you can build, take apart and call your friends on.',178,16,20,'bold',maximum=4)
fig('hero-reef',0,157,612,545)
text(38,732,'Start with one key.',19,'heavy')
para(39,754,'The first test uses about 14 g of plastic. The computer, card and headphones can stay as they are.',533,11.6,14)
text(570,731,'CAD RENDER   /   FIT UNPROVEN',9,'heavy',teal,'right')
end()

page(2,'Choose a build','One phone, three moods.',
     'The handset is the captain’s hat. The microphones peek through the eyes. Under the grin, the sound board’s three lights show what the phone is doing.')
fig('hero-sunrise',40,164,275,253)
fig('top-moon',325,164,247,253)
tag(41,436,'Mango   /   Marigold + poppy');tag(326,436,'Moon   /   Lilac + indigo')
text(41,478,'Which keys should we build?',22,'heavy')
for y,t,h,body in [
 (501,'01','Print the caps','Start here. Fourteen sculpted caps fit real switches. Paint the deep legends. Two big call buttons make hanging up easy.'),
 (568,'02','Draw your crew','Buy clear snap-top MX caps for the number pad. Draw a face, flag or inside joke. Keep both printed call keys and the short cradle button.'),
 (635,'03','Try the $3.95 pad','A seven-wire membrane sticks to its own plate. Use the simple face, the same Pico and a long press on # to hang up.')]:
    text(42,y+10,t,15,'heavy',teal);text(80,y+10,h,14,'heavy')
    para(219,y+9,body,347,11.35,14.6,maximum=4)
line(40,690,572,690)
para(40,709,'Only one person needs the kit. A friend can pick up on an old tablet or laptop running Ahoy in a browser.',526,11.5,14.4,'bold')
end()

page(3,'Shopping list','What goes on the bench',
     'Reuse your Pi 3B, microSD, cooler, supply, ReSpeaker 2-Mics Pi HAT V2, USB keyboard and headphones. Set the clear cradle aside. US price estimates.')
rows=[
('Controller','1 × Raspberry Pi Pico, bare RP2040 board','4.00','https://www.adafruit.com/product/4864'),
('Switches','15 × Kailh BOX Red, one 35-pack','15.00','https://www.kailh.net/products/kailh-box-switch-set?variant=43810892284146'),
('Data','1 × USB-A to Micro-B data cable','2.95','https://www.adafruit.com/product/592'),
('Wire','3 × 2 m of 26 AWG stranded wire','2.85','https://www.adafruit.com/product/1884'),
('Listen','1 × PUI AS02832MR-2-R, 32 ohms','1.75','https://www.mouser.com/en/ProductDetail/PUI-Audio/AS02832MR-2-R?qs=2QQPt9Tj8X%2FH2uWcSUxVwA%3D%3D'),
('Cord','1 × Adafruit 1700 TRS pigtail, test plug fit','1.95','https://www.adafruit.com/product/1700'),
('Printing','499 g including tests, at $20 per kg','9.98',''),
('Allowance','Fasteners, feet, resistor, foam, insulation, finish','18.00','')]
tag(41,176,'Full build');tag(176,176,'Tap a component for the listing');tag(531,176,'USD')
for i,(t,d,cost,url) in enumerate(rows):
    y=201+i*27
    if i%2==0:box2(39,y-18,534,27,'#efece0')
    text(48,y,t,11.5,'heavy')
    text(176,y,d,11.25,'bold' if url else 'text',teal if url else navy,limit=331)
    if url:pdf.linkURL(url,(168,H-y-5,508,H-y+14),relative=0)
    text(563,y,cost,11.7,'bold',navy,'right')
line(40,406,572,406,navy,1.6)
text(42,429,'Estimated extra materials',16,'heavy')
text(567,429,'$56.48',19,'heavy',navy,'right')
para(42,451,'Before tax, shipping, tools, failed prints or whole spools. Two packs of Adafruit 5039 clear caps add $9.90 before any plastic savings. Check current stock and your plug sizes in Parts.csv.',526,11.35,14.3,maximum=3)
text(42,506,'Count out 30 screws',20,'heavy')
for j,(name,spec) in enumerate([('Pi','4 × M2.5 × 6, low head'),('Pico','4 × M2 × 5, head Ø3.2 max'),('Case','6 × M3 × 10, button head'),('Seats','6 × M3 × 10, low head'),('Plate','4 × M2.5 × 6, low head'),('Cups','6 × M2.5 × 10, recessed')]):
    x=43+(j//3)*274;y=533+(j%3)*24
    text(x,y,name,11.7,'heavy');text(x+54,y,spec,11.7)
card(610,'Also set out', 'Four 12 × 4 mm rubber feet, ties, heat-shrink, a 330-ohm ¼ W resistor, foam and a cord stop. An adult needs taps, drivers, plastic calipers, a meter, soldering gear and extraction. Keep small parts and cords away from young children.',sea,97)
end()

page(4,'Print map','One small test first.',
     'Use millimetres at 100%. Every part has a bed orientation. Choose 3MF or STL once. The two multi-part 3MF plates are shortcuts. Use your printer’s PETG profile.')
# Actual calibration strip at 1:1
cx=164
box2(cx-40*mm,173,80*mm,42*mm,navy,4*mm)
for col in range(3):
    x=cx+(col-1)*25*mm
    dot(cx-40*mm,173+21*mm,2.5*mm,paper)
    box2(x-9.3*mm,173+5.7*mm,18.6*mm,18.6*mm,'#536673',2)
    side=(14+.15*col)*mm
    box2(x-side/2,173+15*mm-side/2,side,side,paper)
    text(x,219,'%.2f'%(side/mm),10,'bold',navy,'center')
    for j,dia in enumerate([1.55,2,2.4]):dot(x+(j-1)*7*mm,173+32*mm,(dia+.1*col)*mm/2,paper)
    text(x,285,'LMR'[col],9,'heavy',paper,'center')
tag(304,186,'00_start   /   first_plate.3mf')
para(304,207,'Underside shown. Keep the notch left and pilots near you. Push a switch in from the opposite flat side. Keep caps in order. Point the rim notch toward the terminals. Try the middle cap first. Stop if it binds, splits or wobbles.',260,11.6,15,maximum=7)
para(42,318,'In every column, the holes are for M2, M2.5 and M3 from left to right. The middle column is 1.65, 2.10 and 2.50 mm. The other columns vary by 0.10 mm. Switch and cap fit can differ. Adjust the source separately if needed.',527,11.45,14.6,maximum=4)
line(41,374,571,374)
for j,(name,desc,mass) in enumerate([
    ('00_start','First plate, then pi_grid on the bare Pi','29 g'),
    ('01_body','01_hull, 02_face and 03_switchboard','290 g'),
    ('02_keys','14 caps, individually by color or one plate','23 g'),
    ('03_receiver','Both seats, hook button, handset and both covers','158 g')]):
    y=402+28*j
    text(42,y,name,12,'heavy');text(159,y,desc,11.5);text(568,y,mass,11.7,'bold',navy,'right')
para(42,526,'Start with a 0.4 mm nozzle, 4 walls, 5 top and bottom layers and 22% gyroid. Use 0.15 mm layers for the face, plate, keys, hook button and fit strip. Use 0.20 mm elsewhere. A flat, clean bed matters for the face and keys. See Print-map.csv for color and quantity.',527,11.6,15,maximum=4)
card(594,'Will it fit?', 'The largest bed footprint is 166 × 196 mm. Check usable space and brim in your own slicer. All 34 layouts sliced without support warnings on a generic 220 mm bed. This checks the toolpaths only. Confirm each fit before printing the next group.',blush,100)
end()


page(5,'The base','Meet the two computers.',
     'Keep the Pi unplugged. Have an adult prepare every screw hole and clean away all chips with the boards out. Test the existing phone before taking it apart.')
fig('parts-reef',40,157,532,284,False)
tag(42,455,'USB ports left    /    Power at the back    /    Front edge nearest you')
item(41,488,1,'The big board runs Ahoy.',
     'Test the 58 × 49 mm hole spacing before the hull. Remove the clear cradle. Lift the HAT evenly if necessary, secure the Pi to all four posts, then reseat all 40 pins together. Keep the microSD and working image.',526)
item(41,570,2,'The small board makes a keyboard.',
     'Micro-USB faces left. A 3.2 mm screw head leaves just 0.10 mm beside the socket. Check all four heads and the plug. Wire the Pico on the bench before mounting it. Leave slack so the cover can open.',526)
item(41,651,3,'Check the stack before closing.',
     'Allow 2 mm over the highest feature. The central ceiling is 31.2 mm above the Pi underside. Check the headphone boot under the lower rear edge separately. Confirm the eye and smile positions with Artwork.pdf.',526)
end()

page(6,'Wiring','One key, one input.',
     'Use the Pico only. Wire one terminal of each normally open switch to its labelled input. Join the other terminals to Pico ground, such as physical pin 3.')
box2(40,166,532,273,navy,14)
text(59,191,'LOOKING DOWN AT THE KEYS',10,'heavy',sea)
for k,x,y in DIGITS+ACTIONS:
    i=(DIGITS+ACTIONS).index((k,x,y))
    dx=200+x*2.01;dy=322-(y-58)*2.29
    color=sea if k in ('call','*') else blush if k=='end' else sun if k=='0' else violet if k=='#' else paper
    if i<12:
        box2(dx-20,dy-21,40,42,color,9)
        path(icon(k),dx,dy-6,1.33,navy)
    else:
        dot(dx,dy,25,color);path(icon(k),dx,dy-6,1.43,navy)
    text(dx,dy+14,'GP'+str(i+2),9.2,'heavy',navy,'center')
text(354,192,'GPIO     /    PHYSICAL PIN',10,'heavy',sea)
box2(361,211,181,208,'#156963',9)
box2(430,201,43,27,light,3)
for i,(gp,number) in enumerate(zip(range(2,16),[4,5,6,7,9,10,11,12,14,15,16,17,19,20])):
    x=376;y=238+13.1*i
    dot(x,y-3,2.8,sun);text(x+9,y,'GP'+str(gp),9.8,'bold',paper)
    text(x+69,y,str(number),9.8,'bold',sea,'right')
text(528,256,'Hook',10,'bold',paper,'right');text(528,271,'GP16 / 21',11,'heavy',sun,'right')
text(528,302,'Return',10,'bold',paper,'right');text(528,317,'GND / 3',11,'heavy',sun,'right')
text(528,386,'Right side',9.1,'bold',paper,'right');text(528,398,'lists pins.',9.1,'bold',paper,'right')
item(41,473,1,'Tap the holes, then snap in the switches.',
     'Insert from the show side until the clips engage the thin edges. The plate mounts from above. Seat the hook switch in the right rear hole before installing its perch. The perch must clear the switch flange.',525)
item(41,553,2,'Use the underside map on page 4 of Artwork.pdf.',
     'Both metal contacts go in the rear half of each switch. Label each wire. Use flexible insulation. Check continuity with power off. Keep all switches away from supply pins and the Pi header.',525)
card(622,'Why not use a matrix?', 'The Pico has enough inputs. One wire per key plus a shared return makes it easy to find mistakes. For the seven-wire membrane route, use the next page instead.',sea,83)
end()

page(7,'Controls','Give every key a job.',
     'Use a separate Raspberry Pi Pico. Leave the Pi’s operating system, sound drivers and memory card alone. The new keypad behaves like an external USB number pad.')
item(41,184,1,'Load the Pico.',
     'Hold BOOTSEL while connecting the bare Pico to your computer. Copy the stable CircuitPython UF2 for Raspberry Pi Pico to RPI-RP2. The board restarts as CIRCUITPY. Choose the library bundle matching that version.',526)
item(41,269,2,'Copy two things.',
     'Copy the adafruit_hid folder into CIRCUITPY/lib, then keypad/code.py to CIRCUITPY/code.py. Leave MATRIX and HOOK false for the first wired test. Eject the volume cleanly before unplugging.',526)
item(41,354,3,'Test without calling anyone.',
     'On a test computer in an empty editor, turn Num Lock on. Try all digits, multiply, slash, Enter and Backspace. Check each press once. Then loop the data cable from the Pico’s left opening to the Pi USB bank. Tie off the excess.',526)
line(40,423,572,423)
text(40,458,'The membrane shortcut',21,'heavy')
para(42,482,'Print 01_hull, face_simple and membrane_419. Check the flat tail bend before peeling the backing. Center the pad just behind the slot with 1 at top left. Feed the tail down through the slot. Leave slack and support the connector.',523,11.7,15.1,maximum=4)
for i,(name,gp) in enumerate(zip(['R1','R2','R3','R4','C1','C2','C3'],range(2,9))):
    x=43+i*75
    box2(x,538,68,58,sea if i<4 else violet,9)
    text(x+34,558,str(i+1)+' / '+name,10.7,'bold',navy,'center')
    text(x+34,583,'GP'+str(gp),16,'heavy',navy,'center')
para(42,621,'Adafruit 419 only. Face up with the tail down, count from left to right. Check continuity first. Set MATRIX = True. Keep HOOK = False. A tap on # sends slash. A one-second hold sends Backspace. Use one key at a time.',523,11.55,15.1,maximum=4)
for x,t,url in [(41,'Pico download','https://circuitpython.org/board/raspberry_pi_pico/'),(218,'Library bundle','https://circuitpython.org/libraries'),(397,'Membrane diagram','https://cdn-learn.adafruit.com/assets/assets/000/089/977/medium800/raspberry_pi_PID419_Pinout.jpg?1585342767')]:
    text(x,707,t,12.5,'heavy',teal);line(x,711,x+fm.stringWidth(t,'heavy',12.5),711,teal)
    pdf.linkURL(url,(x,H-713,x+146,H-687),relative=0)
end()

page(8,'Handset','Lift the captain’s hat.',
     'The five slots mark the listening end. The opposite cup operates the switch. Both microphones stay in the base. The cord carries sound in one direction.')
fig('under-reef',40,151,532,212)
tag(41,388,'LEFT    /    DRIVER + CORD');tag(356,388,'RIGHT    /    HOOK AT REST')
text(41,422,'J5 HEADSET',12,'heavy')
line(135,417,182,417,orange,2);box2(182,403,90,27,sun,4)
text(227,421,'330 ohms',11,'heavy',navy,'center')
line(272,417,327,417,orange,2);text(337,422,'driver +',12,'heavy')
text(136,410,'TIP',8,'heavy',navy)
line(135,440,327,440,navy,2);text(337,445,'driver –',12,'heavy')
text(42,445,'SLEEVE',11,'heavy')
box2(435,404,136,45,blush,8)
text(503,422,'RING',10,'heavy',navy,'center')
text(503,436,'Insulate separately',10,'bold',navy,'center')
item(41,478,1,'Meter the unplugged TRS cable first.',
     'Verify contacts, heat-shrink every joint and secure the resistor away from flex. Leave ring isolated. Never join left and right. Keep J2 SPEAKER unused. Check the right-angle boot before closing the base.',526,11.3)
item(41,554,2,'Capture the rigid rim.',
     'Face the cone toward the slots. Use a thin annular gasket, rear rim foam and a jacket stop inside the 4.8 mm exit. Clear the solder pads, diaphragm and six screw heads. Tug gently on the jacket. Nothing should reach the driver.',526,11.3)
card(622,'Bench audio only', 'Set volume = 1 before power-up. Check the ring and voice off-ear. A resistor alone cannot guarantee a safe sound level. Keep the experimental receiver off ears until output is verified with suitable equipment. Use the working headphones for calls.',blush,100)
end()

page(9,'Assembly','Close it up slowly.',
     'Use the exploded model in Captain.html to identify parts. The simplified boards show their location. The wiring, adhesive, resistor and most hardware are omitted.')
fig('exploded-reef',39,165,264,521)
for i,(t,b) in enumerate([
('01    Fit both cups','Three recessed M2.5 × 10 screws per cover. Keep the cord on the left and the star on the right. All heads must be below the surface.'),
('02    Check the hook','Screw each seat up from inside the face with three M3 × 10s. Check continuity to GND on GP16 with no power. It closes when docked.'),
('03    Press the caps','Point each rim notch toward the receiver. Support each switch and press straight down. Check for rubbing. The short yellow cap goes on the hook.'),
('04    Dress the cables','Check all leads with the cover raised, especially at the HAT and Pico. Use the floor slots for ties. Keep mics and vents clear.'),
('05    Secure the shell','Lower the cover vertically. Use six M3 × 10s from below. Attach feet near the four corners away from screw heads and cutouts.')]):
    y=188+i*104;text(318,y,t,13.7,'heavy')
    para(318,y+19,b,249,11.3,14.2,maximum=5)
end()

page(10,'First call','Who’s on the other end?',
     'Do a supervised bench check before inviting a second person to call. Use a known contact on the same Ahoy. Keep an independent emergency phone available.')
for j,(title,body) in enumerate([
    ('Unplugged inspection','Confirm the board version, cable slack and screw lengths. Nothing rattles. The base sits level. The cap on 5 has a tactile dimple. An adult checks all edges and loose parts.'),
    ('Test the working setup','Use your normal headphones. Confirm the sound card and Pico appear with sudo ahoy sound when the device is available for diagnostics. A headset may only ring in the earphones.'),
    ('Set one crew member','Use the Helm to put a trusted person first. Draw their flag on the card. Call with 1, answer a return call, and hang up with the red key. Star plays messages. Zero calls home adults.'),
    ('Check the hook separately','Try 20 lifts and returns with a meter. Look for one stable change each way and no hard bottoming. Only then enable HOOK = True and retest in an editor. Keep it off if unreliable.'),
    ('Compare covered and open','Run a supervised call and check pickup, echo, heat and power status. Shut down before opening. Stop on unexpected calls, a hot spot, undervoltage, audio distortion or cable load.')]):
    y=186+j*85
    box2(43,y-11,13,13,paper,2,navy,1.5)
    text(72,y,title,14,'heavy');para(72,y+18,body,490,11.5,14.6,maximum=4)
card(611,'A two-minute experiment', 'Unplug the Pico. Pick a key, predict which input will connect to ground, then use a continuity meter to find out. Film the drawing, the click and the smile lighting up. Leave names, voices, screens and addresses out of the shot.',sea,99)
end()
page(11,'Make it yours','Who gets the moon?',
     'My pick for the first family version is the illustrated keypad. Pick a symbol for a friend, make the matching crew card, then call to tell them why you chose it.')
fig('paper-reef',40,162,532,307)
tag(41,490,'12 × CLEAR 1U CAPS   /   2 × PRINTED CALL KEYS   /   1 × PRINTED HOOK BUTTON')
text(39,527,'Leave room for the kid’s idea.',22,'heavy')
para(41,553,'Open Captain.html and choose Design your keys. Draw a symbol, preview it on the phone, then print or save your card. Try one 13 mm paper insert before cutting the rest. A grown-up should test the fit and check each clear lid.',529,11.9,15.5)
card(620,'One quick test', 'Cover this page. Can a first-time user find their friend, answer and end a pretend call without hints? Try it with the plain numbers too. Keep the version they recognize fastest. Save the funny story behind the symbol.',sea,91)
end()

page(12,'Other routes','Use what you have.',
     'Two ways to get a first call without printing fourteen keycaps. Both keep the Pi image intact. The bare controller still needs wiring for the membrane build.')
fig('film-reef',40,160,258,225)
fig('rear-reef',310,160,262,225,False)
tag(40,408,'ADHESIVE PAD   /   SIZE REFERENCE')
tag(310,408,'PORTS   /   FULL BUILD')
text(41,445,'Simple face',17,'heavy')
para(41,468,'The simple face has no side or hook switches. Fit the 419 plate and membrane, or use the blank plate and your USB keyboard. Use the two seats as passive rests. Skip the printed switch caps and leave the automatic hook off.',242,11.7,15.4)
text(311,445,'Existing keyboard',17,'heavy')
para(311,468,'Use the left USB bank. Enter answers or gives dial tone. Backspace hangs up. A keypad multiply key plays messages. Ahoy reads slash as #. If you type a letter and dialing stops, unplug the keyboard and plug it back in.',244,11.7,15.4)
card(605,'Before anyone sells one', 'The renders show the intended finish. Wire color, fit, audio and heat need physical tests. Open ports, small parts, cord strain, speaker level, sharp edges and durability need review. This prototype is for adult bench use. See README.md for the evidence and open questions.',blush,108)
end()
pdf.save()

begin('Artwork.pdf','Captain / stickers, crew cards and alignment gauges')
def ruler():
    x,y=427,727
    line(x,y,x+mm*50,y)
    for i in range(11): line(x+mm*5*i,y,x+mm*5*i,y-(7 if i%2==0 else 4))
    text(x-8,y,'50 mm',9,'bold',teal,'right')
def form(i,t,s):
    page(i,'100%   /   US Letter',t,s,white)
    ruler()
def cross(x,y,w=6):
    line(x-w,y,x+w,y,navy,.5);line(x,y-w,x,y+w,navy,.5)
def shape_star(x,y,r):
    return Polygon([(x+v*math.cos(a),y+v*math.sin(a)) for a,v in zip(np.arange(8)*math.pi/4,[r,r/3]*4)])
form(1,'Pick a face.',
     'Print at actual size. Check the 50 mm rule. Use a paint mask or cut individual stickers. An adult should clear the microphone circles before applying anything.')
for i,(name,theme) in enumerate([('Captain','patch'),('Deep diver','goggles'),('Star scout','star')]):
    y=217+115*i
    tag(41,y-44,'%02d    /    '%(i+1)+name)
    if not i:
        for col,art in face_art():path(art,306,y+123.4*mm,mm,dict(ink=navy,cream=white,pink=coral,gold=sun)[col])
    else:
        x1=306-29.9*mm;x2=306+30*mm
        if i==1:
            line(x1-24*mm,y-3,x1+15.5*mm,y-3,navy,9)
            line(x2-15.5*mm,y-3,x2+24*mm,y-3,navy,9)
            for x in (x1,x2):
                dot(x,y,13.1*mm,navy);dot(x,y,11.3*mm,sea);dot(x,y,8*mm,navy)
                dot(x-8,y-11,5,white)
            line(x1+11,y+7,x1+18,y,white,2);line(x2+11,y+7,x2+18,y,white,2)
        else:
            for j,x in enumerate((x1,x2)):
                path(shape_star(0,0,14),x,y,mm,orange if j else teal)
                dot(x,y,8.5*mm,navy);dot(x-9,y-10,5,white)
                for q in (0,1,2):dot(x+(-1 if j==0 else 1)*(43+q*7),y+15-q*4,2.6,navy)
    for x,ey in EYES:
        dot(306+x*mm,y,3.25*mm,white)
        pdf.setStrokeColor(c('#829DA5'));pdf.setLineWidth(.55);pdf.circle(306+x*mm,H-y,3.25*mm,stroke=1,fill=0)
    # Show the smile as a dashed keep-clear outline, never as an opaque sticker.
    pdf.setDash([2,2])
    pts=list(smile().exterior.coords)
    for a,b in zip(pts,pts[1:]):line(306+a[0]*mm,y+(123.4-a[1])*mm,306+b[0]*mm,y+(123.4-b[1])*mm,'#93a5a7',.42)
    pdf.setDash([])
tag(41,523,'Handset    /    cut the shapes separately')
for i,col in enumerate([navy,orange]):
    y=563+78*i
    path(logo(),306,y,mm,col)
    for side in (-1,1):
        for u,h in ((62,11),(68,19),(74,11)):
            box2(306+(u*side-1.4)*mm,y-h*mm/2,2.8*mm,h*mm,sun if not i else coral,1.4*mm)
para(41,694,'For cream lettering, trace the dark set onto cream adhesive stock. The center smile is a guide only. Keep it open along with all vents.',523,11.2,14.1)
end()
form(2,'Who’s on your crew?',
     'Draw one symbol per person. Match each number to the order in the Helm. Try these as paper inserts under clear caps or as labels on plain printed caps.')
# Full-size key inserts in two useful trim sizes. Keep all cut parts under adult control.
for col,(x,sz,title) in enumerate([(85,11,'11 mm'),(253,13,'13 mm  /  crew'),(449,13,'Draw here')]):
    tag(x-18,178,title)
    for j,(k,_,_) in enumerate(DIGITS):
        dx=x+j%3*(sz+3)*mm;dy=211+(j//3)*(sz+3)*mm
        d=sz*mm
        color=white if col==2 else (sea if k=='*' else sun if k=='0' else violet if k=='#' else '#fff3d0')
        if col==1 and j<9:color=dict(gold=sun,mint=sea,lilac=violet,pink=coral,cream=paper)[tint(j+1)]
        box2(dx-d/2,dy-d/2,d,d,color,0,'#a9b5b5',.48)
        if col==1 and j<9:
            path(mark(j+1),dx+.68*mm,dy+.66*mm,mm,navy)
            path(icon(k),dx-4.19*mm,dy-4.07*mm,.27*mm,navy)
        elif col!=2:path(icon(k),dx,dy,sz*.178,navy)
        else:text(dx-d/2+2,dy-d/2+8,k,8.6,'heavy',teal)
para(42,402,'Dry-fit one paper square and trim to the actual clear lid. The published 18 mm size is the outside of the cap. Keep the number visible. Never wedge a lid open.',529,11.6,14.8)
line(40,441,572,441);tag(42,466,'Cut out both cards. Give one to a friend.')
for i in range(2):
    x=43+271*i
    box2(x,478,249,225,paper,12,navy,1)
    text(x+14,501,'MY CREW',16,'heavy');stamp(x+208,495,.92)
    for j in range(9):
        xx=x+15+(j%3)*76;yy=513+(j//3)*51
        box2(xx,yy,68,45,white,5,'#c6c3bc',.52)
        dot(xx+10,yy+10,7.4,[sea,sun,blush][(j//3+j)%3])
        text(xx+10,yy+13,str(j+1),9.2,'heavy',navy,'center')
    text(x+15,687,'*   Messages       0   Grown-ups',10.7,'heavy',navy)
end()

form(3,'Check the fit on paper.',
     'Cut out the guides and compare them with the disconnected boards. All views look down from above. Never push a gauge onto the headers. Do not scale to the page.')
def outline(x,y,w,h,r=0,col=navy):
    pdf.setLineWidth(.75);pdf.setStrokeColor(c(col))
    pdf.roundRect(x,H-y-h,w,h,r,fill=0,stroke=1)
def circle(x,y,d):
    pdf.setLineWidth(.65);pdf.setStrokeColor(c(navy));pdf.circle(x,H-y,d*mm/2,stroke=1,fill=0)
x=58;y=202
tag(42,179,'01     /     Pi 3 Model B   +   upper HAT')
outline(x,y,85*mm,56*mm,3*mm)
outline(x+20*mm,y+26*mm,65*mm,30*mm,2*mm,teal)
for a,b in PI_PINS:
    xx=x+(a-PI[0])*mm;yy=y+(171-b)*mm
    circle(xx,yy,2.75);cross(xx,yy)
for a,b in EYES:
    xx=x+(a-PI[0])*mm;yy=y+(171-b)*mm
    circle(xx,yy,5.6);cross(xx,yy,3)
path(smile(),x+52.5*mm,y+171*mm,mm,sea)
for dx in (-8,0,8):cross(x+(dx+52.5)*mm,y+(171-127.1)*mm,3)
for dx,label in [(-23.5,'J5'),(.5,'HDMI'),(21.9,'5V')]:
    xx=x+(dx+52.5)*mm;line(xx,y-6,xx,y+11,orange);text(xx,y+22,label,8.7,'bold',navy,'center')
for dy,label in [(9,'USB'),(27,'USB'),(45.75,'LAN')]:
    text(x+15,y+(56-dy)*mm+3,label,9.4,'heavy')
text(336,211,'85 × 56 mm',15,'heavy')
para(336,232,'Use the Pi corners and all four holes. Rear connectors at the top. The teal outline marks the estimated upper board. Compare the two eye circles and the green smile with the actual microphone dots and lights.',219,11.5,15.2)
tag(42,403,'02     /     Original Pico    +    membrane alternative')
x=58;y=440
outline(x,y,51*mm,21*mm,mm)
for dx in (2,49):
    for dy in (4.8,16.2):
        circle(x+dx*mm,y+dy*mm,2.1);cross(x+dx*mm,y+dy*mm,4)
text(x+15,y+33,'USB',8,'heavy')
text(x+81,y+33,'PICO',11,'heavy')
para(44,528,'51 × 21 mm. USB faces left in the case. Check the 47 × 11.4 mm screw grid and lead clearance before soldering.',245,11.6,15)
x=323;y=423
outline(x,y,84.8*mm,102*mm,16*mm)
outline(x+7.4*mm,y+9.5*mm,70*mm,77*mm,0,teal)
for xx,yy in PAD_PINS:circle(x+(xx+42.4)*mm,y+(109-yy)*mm,3.05)
outline(x+(42.4-14)*mm,y+(109-18.2-3.75)*mm,28*mm,7.5*mm,1.65*mm)
text(x+42.4*mm,y+46*mm,'Adafruit 419',14,'heavy',teal,'center')
text(x+42.4*mm,y+54*mm,'70 × 77 mm',11,'bold',navy,'center')
text(x+42.4*mm,y+(109-18.2)*mm+3,'TAIL',9,'heavy',navy,'center')
box2(41,603,251,91,sea,12)
text(55,628,'Check the cord too.',13,'heavy')
para(55,647,'Test the boot with the cover off. Give the HAT jack support and leave the cable a relaxed bend.',221,11.3,14.5)
end()

# Solder-side template. Flip the face around its front-to-back axis.
form(4,'Flip the phone over.',
     'Keep the receiver edge at the top and turn the face over like a book. Check the terminals on all 15 switches against this map. Direct switches only. Disconnect both computers.')
top=152
def under(x,y):return 306-x*mm,top+(196-y)*mm
def boardline(x1,y1,x2,y2):
    line(*under(x1,y1),*under(x2,y2),navy,1.6)
u=pdf.beginPath()
for side,xc,yc,r in ((0,53,166,30),(1,39,44,44),(2,-39,44,44),(3,-53,166,30)):
    for j,(x,y) in enumerate(arc(-xc,yc,r,r,90*(side+1),90*(side+2),16)):
        a,b=under(-x,y)
        if not side and j==0:u.moveTo(a,H-b)
        else:u.lineTo(a,H-b)
u.close()
pdf.setStrokeColor(c('#71838d'));pdf.setLineWidth(.85);pdf.drawPath(u,stroke=1,fill=0)
for a,b in SEAM:circle(*under(a,b),3.55)
for a,b in PERCH_PINS:circle(*under(a,b),3.5)
for a,b in EYES:circle(*under(a,b),5.6)
path(smile(),*under(0,0),mm,sea)
outline(*under(42.4,109),84.8*mm,102*mm,16*mm,teal)
for a,b in PAD_PINS:circle(*under(a,b),3.05)
text(306,173,'REAR    /    RECEIVER EDGE',10,'heavy',teal,'center')
box2(201,191,215,90,paper,8)
text(214,210,'Each key has two contacts.',12.8,'heavy')
dot(218,225,4,navy)
text(230,229,'Shared ground to Pico pin 3',10.3,'bold')
dot(218,243,4.35,navy);dot(218,243,2.9,sun)
text(230,247,'Separate wire to the GP shown',10.3,'bold')
text(214,268,'No power pin. No Pi header.',10.6,'heavy',teal)
text(306,298,'See build book, page 6, for the physical pin numbers.',10,'bold',navy,'center')
text(306,312,'The dark line shows which contacts are joined.',9.9,'text',navy,'center')
text(306,389,'SOLDER SIDE    /    SWITCH CENTERS AT ACTUAL SIZE',9,'heavy',teal,'center')
devices=DIGITS+ACTIONS+[('hook',*HOOK)]
for i,(k,a,b) in enumerate(devices):
    x,y=under(a,b)
    bg=sea if k in ('call','*') else blush if k=='end' else sun if k=='0' else violet if k=='#' else paper
    box2(x-22,y-22,44,44,bg,6,'#899995',.6)
    text(x,y+5,dict(call='CALL',end='END',hook='HOOK').get(k,k),10.3 if i>=12 else 14,'heavy',navy,'center')
    text(x,y+17,'GP'+str(i+2),9.4,'bold',teal,'center')
sx,sy=SWITCH_CONTACTS[0]
gx,gy=SWITCH_CONTACTS[1]
for row in range(4):
    y=DIGITS[3*row][2]+gy
    boardline(51,y,-23+gx,y)
    dot(*under(51,y),2.6,navy)
boardline(51,DIGITS[-1][2]+gy,51,152)
boardline(51,152,73,152)
boardline(73,152,73,HOOK[1]+gy)
boardline(73,HOOK[1]+gy,HOOK[0]+gx,HOOK[1]+gy)
boardline(60+gx,68+gy,51,68+gy)
dot(*under(51,68+gy),2.6,navy)
boardline(-60+gx,68+gy,-23+gx,DIGITS[3][2]+gy)
boardline(51,48,61,48)
dot(*under(51,48),2.6,navy)
dot(*under(61,48),3.2,navy)
text(133,590,'GND',11,'heavy',navy,'center')
text(133,603,'PIN 3',9.7,'bold',teal,'center')
for k,a,b in devices:
    dot(*under(a+gx,b+gy),4,navy)
    dot(*under(a+sx,b+sy),4.35,navy)
    dot(*under(a+sx,b+sy),2.9,sun)
text(306,699,'FRONT',9.4,'heavy',teal,'center')
text(42,727,'Route wires clear of screws, vents and moving parts.',10.2,'bold')
end()
pdf.save()
