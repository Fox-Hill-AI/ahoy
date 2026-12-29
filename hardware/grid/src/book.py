"""Two US Letter PDFs. The template paths share the CAD world coordinate system."""
from diagrams import *
from badges import halo, stroke
from routes import BOOTS, lead_arcs, length
from parts import budget
from reportlab.pdfgen.canvas import Canvas
from reportlab.lib.pagesizes import letter
from reportlab.lib.units import mm
from reportlab.lib.colors import HexColor
from reportlab.lib.utils import ImageReader,simpleSplit
from reportlab.pdfbase import pdfmetrics as fm
from reportlab.pdfbase.ttfonts import TTFont
work=Path(sys.argv[1])
for alias,w in [('med',500),('sem',650),('bold',740),('black',850),('heavy',900)]:
    fm.registerFont(TTFont(alias,str(work/(str(w)+'.ttf'))))
W,H=[a/mm for a in letter]
C=W/2;R=W-15;U=W-30
ink='15203e';sub='45536a';orange='fe5739';line='ccd2df';cream='f7f7f3'
green='93f2b3';dark='172440';blue='e8edff';white='ffffff';red='b93414';teal='157856';cobalt='2e50d7';gray='eef0f5';peach='fff1e9'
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
    pdf.setTitle(title);pdf.setAuthor('Ahoy  /  Grid R4')

def logo(x,y,h=7.45,tint=ink):
    vec(typeart('ahoy',0,0,h,900,-.058,9),x,y,tint)
    dot(x+h*1.325,y+h*.117,h*.096,orange)
def head(what,title,lead=None,template=False):
    ix=pdf.getPageNumber()
    pdf.bookmarkPage('p'+str(ix))
    pdf.addOutlineEntry(title,'p'+str(ix))
    logo(24.4,15.4)
    tx(40,16.4,'GRID    /    R4',9.7,'black',cobalt)
    tx(R,16.4,what.upper()+'     /     '+str(ix).zfill(2),9.4,'black',ink,'right')
    stroke_line(15,22.5,R,22.5,line,.31)
    tx(15,36,title,28,'black',ink,maxw=U)
    if lead:para(15,44,lead,U,11.2,5.1,sub,'med',50)
    if template:scale()
def scale():
    stroke_line(15,260,65,260,ink,.38)
    for i in range(6):stroke_line(15+i*10,258.2,15+i*10,261.8,ink,.25)
    tx(40,266.6,'50 mm',9,'black',ink,'center')
    tx(R,261,'Print at actual size. Check the bar before cutting.',10,'bold',sub,'right')
    tx(R,266.6,'All dimensions in mm',8.3,'sem',sub,'right')
def foot(left,right='AHOY  /  GRID  R4'):
    stroke_line(15,259.65,R,259.65,line,.28)
    tx(15,266,left,9.2,'sem',sub,maxw=140)
    tx(R,266,right,8.55,'black',ink,'right')
    pdf.showPage()
def info(x,y,w,h,top,body,bg=blue,fg=ink):
    rect(x,y,w,h,bg,4)
    tx(x+5,y+8,top,12.2,'black',fg,maxw=w-10)
    para(x+5,y+15.6,body,w-10,10.45,4.74,fg,'med',y+h-3.2)
def step(n,x,y,w,h,title,body,size=10.85):
    dot(x+3.9,y+3.9,3.9,cobalt)
    tx(x+3.9,y+5.14,str(n),9.35,'black',white,'center')
    tx(x+11,y+5.6,title,13,'black',ink,maxw=w-11)
    para(x+11,y+12.8,body,w-11,size,4.97,sub,'med',y+h-1.2)
def stripe(x,y,w,text):
    rect(x,y,w,10,dark,2)
    tx(x+3.8,y+6.55,text,9.2,'black',white,maxw=w-7.6)
def tab(x,y,widths,title,rows,height=8.25,fs=9.85):
    xx=x
    rect(x,y,sum(widths),height,dark,1.9)
    for label,w in zip(title,widths):
        tx(xx+2.8,y+height/2+1.2,label,9.15,'black',white,maxw=w-4.8);xx+=w
    for i,row in enumerate(rows):
        yy=y+(i+1)*height
        if i%2==0:rect(x,yy,sum(widths),height,gray)
        xx=x
        for j,(label,w) in enumerate(zip(row,widths)):
            tx(xx+2.8,yy+height/2+1.2,str(label),fs,'bold' if j==0 else 'med',ink,maxw=w-4.8)
            xx+=w
def shortline(x,y,n,title,note):
    dot(x+3.1,y+1,3.1,cobalt)
    tx(x+3.1,y+2.15,str(n),9.1,'black',white,'center')
    tx(x+10,y+2.5,title,11.7,'black',ink,maxw=69)
    para(x+10,y+8.2,note,70,9.9,4.65,end=y+19.25)
def label(x,y,s,colour=ink):
    tx(x,y,s,9,'black',colour,'center')
def aim(x,y,l=2):
    stroke_line(x-l,y,x+l,y,ink,.12)
    stroke_line(x,y-l,x,y+l,ink,.12)

def cover():
    begin('Build.pdf','Ahoy Grid R4 • Raspberry Pi speakerphone')
    pdf.bookmarkPage('cover')
    pdf.addOutlineEntry('Grid R4 • On your desk','cover')
    rect(0,0,W,H,cream)
    logo(27.25,18.6,9.4)
    tx(R,20,'OPEN HARDWARE    /    PROTOTYPE 04',9,'black',cobalt,'right')
    tx(15,45,'Grid',52,'heavy')
    tx(R,34.6,'A speakerphone you can build.',16,'black',ink,'right')
    tx(R,43.0,'Fourteen real keys. Nine people you pick.',12.2,'sem',sub,'right')
    image('Grid',15,54,U,159,7,True)
    tx(15,226,'Start with two keys.',18.6,'black')
    para(15,234,'Open Grid.html to try the call controls, put a name on each number and check your wired keypad. Print try_a_key.3mf before the full housing.',120,11.6,5.39,end=248)
    rect(144,221,56,28,dark,4)
    tx(149.3,230.8,'153 × 144 mm',15.75,'black',white)
    tx(149.3,239.8,'Pi 3B  /  HAT V2.0',10.6,'bold',green)
    foot('CAD rendering. Physical fit, call audio and thermals still need a bench test.','BUILD GUIDE   /   01')

def anatomy():
    head('Anatomy','One body, fourteen switches','Use one full-height switch type in every opening. The two round caps make the call controls easy to find by touch. The back comes off with four screws.')
    image('Exploded',15,55,104,157,5,True)
    lines=[
     ('The caps','Print the square set or put paper inserts under clear MX tops. Keep the round pair.'),
     ('The switches','The clips catch a 1.50 mm lip inside each opening. No separate switch plate.'),
     ('The shell','One solid contains the grille, microphone tubes, light window and mounting posts.'),
     ('Sound board','The ReSpeaker V2 plugs into the Pi. Its two microphones face the nameplate.'),
     ('Pi and Pico','The Pi makes the call. The Pico sends USB keystrokes. The speaker sits on the right.'),
     ('Service cover','A thin vented back and four grip feet keep the solder joints off the desk.')]
    for i,(a,b) in enumerate(lines):shortline(122,58+26*i,i+1,a,b)
    info(15,218,U,35,'A desk phone for a shared room','Everyone nearby can hear a speakerphone. Agree where it belongs and what to do when someone calls. The lights are cues, and the red key hangs up an active call. It does not mute a live microphone or decline a ringing call.',blue)
    foot('Explore the part groups in Grid.html or open cad/layout/Grid.step. Small wiring omitted.')

def parts():
    bill=budget()
    head('Parts','What to put on the bench','Reuse your working Pi 3 Model B V1.2, ReSpeaker 2-Mics Pi HAT V2.0, microSD and 2.5 A micro-USB supply. Check those exact revisions before ordering.')
    prices=bill[-1][3:5]
    for i,(title,v,small) in enumerate([('Print the caps',prices[0],'Fourteen printed caps'),('Buy clear tops',prices[1],'Twelve clear + two printed')]):
        x=15+i*95.3
        rect(x,56,90.6,32,dark if not i else blue,4.5)
        tx(x+5,65,title,13.1,'black',white if not i else ink)
        tx(x+5,79,'$'+str(v),23.5,'heavy',green if not i else cobalt)
        tx(x+38,78.25,small,9.5,'bold',white if not i else ink,maxw=51)
    tab(15,95,[36,69,80.9],['Qty','Component','Why it is here'],[
        ['1','Bare Pico RP2040','Reads 14 keys, no pin headers'],
        ['1','15 cm A to micro-B data lead','Inside, Pico to Pi. Check plug molds.'],
        ['14 of 35','Kailh BOX Red CPG1511F01S04','Linear travel. Check both clips.'],
        ['1','DFRobot FIT0502, 8 ohm','Passive speaker. Verify J2 plug.'],
        ['2 m + 4 m','Black + gray 26 AWG stranded','Ground chain + 14 separate leads'],
        ['6 / 2 / 4','M2.5 × 6 / 20 / 8 socket heads','Back + Pi / shared stack / speaker'],
        ['4','M2 × 5, head max 3.2 × 1.3 mm','Pico, beside the USB housing'],
        ['2','Insulating tubes, ID 2.85, OD 4.9','Cut both to the true HAT gap.'],
        ['4 + 4','Ø10 × 4 feet + thin isolators','Desk clearance + speaker ears'],
        ['1 set','Foam, labels, film, ties, insulation','Templates.pdf gives the patterns.'],
        ['12 of 20','Optional Adafruit 5039 caps','Two 10-packs for the clear route.']],8.2,10.25)
    info(15,201,U,31,'Budget check','USD estimates use supplier packs and allowances from Parts.csv, plus PETG at $20/kg including fit samples. No tax, shipping, tool costs, spool minimums, misprints or extra adapters. Check price and stock at checkout.',gray)
    para(15,240,'Tools  /  FDM printer, calipers, a computer, insulated work surface, eye protection, soldering station with fume extraction, strippers, meter, M2 and M2.5 taps and matching drivers. An experienced adult handles tools and wiring.',U,10.65,4.98,sub,'sem',254)
    foot('Parts.csv has the supplier links and separate build totals. Buy for one column only.')


def sound():
    head('Bench test','Get a voice through the speaker','Keep the working microSD intact. Prove the audio path on an open bench before spending time on the shell. Use the assembly drawing to identify the parts, then read the actual board labels.')
    rect(15,56,U,63,dark,5)
    tx(21,65,'ReSpeaker 2-Mics Pi HAT    /    V2.0',11.2,'bold',white)
    tx(169,65,'FIT0502',11.2,'bold',white,'center')
    rect(21,73,76,34,'13796d',4)
    tx(27,84.2,'AUDIO',9.3,'black',white)
    tx(27,92,'J2  SPEAKER',12.3,'black',white)
    tx(27,100,'Pin numbers, not physical sides',8.45,'med',white)
    rect(78,77,19,22,white,1.8)
    for i,(s,c) in enumerate([('1   +','ff7854'),('2   −','83c7ff')]):
        yy=83.5+i*9.3
        tx(81,yy+1.15,s,10.35,'black',ink)
        dot(94,yy,1.15,ink)
        stroke_line(95.1,yy,149,yy,c,1.04)
        tx(121.75,yy-2.02,'SPK+' if not i else 'SPK−',9.3,'black',c,'center')
    rect(149,71,44.8,36,'434d63',3.5)
    for i in range(2):
        dot(151,83.5+9.3*i,1.28,white)
        tx(155,84.8+9.3*i,'+' if not i else '−',11,'black',white)
    dot(175,89,14,ink,white,.55)
    dot(175,89,9.1,'344059',white,.28)
    dot(175,89,4.5,ink)
    tx(107.7,114,'One passive 8 ohm speaker   /   both wires driven   /   colors in this diagram are illustrative',9.5,'bold',white,'center')
    step(1,15,125,U,30,'Confirm the known setup','Set up Wi-Fi, Ahoy and one consenting test contact. Check a call in both directions with the working headset or headphones on HAT J5. Use a USB keyboard for now. Shut down, disconnect power and unplug the headphones.')
    step(2,15,156,U,32,'Verify the connector with the board unpowered','Check the J2 legend, plug key, latch, polarity and contact spacing. The speaker listing says PH2.0. A shared pitch alone cannot establish a fit. Use a verified mating lead if needed. Never force, reverse or hot-plug a connector.')
    step(3,15,188,U,32,'Try the speaker at low volume','Start at volume = 1 in hat.txt. Use the Pi supply on the Pi only. Keep the speaker on the desk away from ears. Make a brief test call. Stop on squeal, silence, distortion or unexpected heat. A working J5 does not prove J2 playback.')
    info(15,222,U,31,'Keep the speaker isolated','Neither speaker lead goes to ground, a Grove port, another output or the 3.5 mm jack. Leave HAT power J1 unused. For silence, check the V2 audio route and driver with power off for any wiring change. See Engineering.md for the source schematic.',peach,red)
    foot('Seeed V2 schematic, sheet 4. Check connector orientation on your board.')

def samples():
    head('Printing','Spend 6.7 grams first','Open print/00_fit/try_a_key.3mf. It contains the notched test strip, a 5 and an answer cap. The print file is face down. The rendering shows sample paint and the name strip.')
    image('Fit',15,55,102,70,4,True)
    tx(122,64,'Start in the middle',13,'black')
    para(122,72,'With the side notch on your left and the broad face up, the three openings are 14.00, 14.15 and 14.30 mm. The shell uses the middle size.',77,10.95,4.88,end=97)
    para(122,101,'Try one real switch. Both clips should catch the 1.50 mm lip. Look for free return and a snug cap through full travel.',77,10.95,4.88,end=124)
    step(1,15,132,U,29,'Test a cap and release it repeatedly','The rear notch in each skirt faces the power edge. Stop if the cross binds. If needed, print sockets.3mf without auto-arrange. L, M and R add 0.02, 0.12 and 0.22 mm to the cross spans. The supplied files use M.')
    step(2,15,161,U,30,'Check both mounting gauges','Try pi_stack.3mf with the loose, unpowered stack. Check posts, port heights, mic alignment and LED sight lines. Try speaker_pitch.3mf at all four holes without bending the speaker ears. Use the cable patterns in Templates.pdf.')
    step(3,15,191,U,29,'Print the shell, back and one cap set','Slice shell.3mf face down and back.3mf flat. Then print all_14.3mf, or fit 12 clear 1u MX caps and print actions.3mf. The grouped files allow separate colors. For a single extruder, paint the recessed marks after printing.')
    info(15,222,U,31,'Starting profile   /   PETG, 0.4 mm nozzle','Use 0.15 mm from layer one on the shell, switch gauges and caps. This keeps the clip lip at 1.50 mm. Use 0.20 mm on the back and separate mounting gauges. Try four perimeters, five solid layers top and bottom, 22% gyroid and no supports. Inspect the bridges.',blue)
    foot('For a different fit, follow Engineering.md. Never scale the whole phone.')

def wiring():
    from pinmap import MAP
    head('Keypad','One wire per key, one shared return','Tap the empty shell first as shown on pages 8–9. Roll the phone toward you until the power exit is at bottom left. Seat every switch with both contacts toward the power edge.')
    # Underneath, +Y runs down the page. The switch legs are offset from center.
    x0,y0=18,62
    s=.743
    rect(15,56,119,93,gray,5)
    tx(19,63,'CONTACT SIDE     /     BEFORE INSTALLING THE BOARDS',8.45,'black',sub)
    for i,(k,x,y) in enumerate(KEYS):
        a=x0+x*s;b=y0+2+y*s
        rect(a-7,b-6.85,14,13.7,white,1.7,'cdd4e1')
        tag={'call':'CALL','end':'END'}.get(k,k)
        tx(a,b-2.15,tag,8.4 if len(tag)>1 else 11,'black',teal if k=='call' else red if k=='end' else ink,'center')
        for j,(dx,dy) in enumerate(CONTACTS):
            dot(a+dx*s,b+dy*s,1.35,cobalt if j==0 else ink)
    for i in range(4):
        y=y0+2+(17.25+25.5*i+5.08)*s
        a=x0+(27+2.54)*s;b=x0+((134.5 if i==0 else 74)+2.54)*s
        stroke_line(a,y,b,y,ink,.45)
        if i!=3:
            mid=a if i%2==0 else b
            side=mid-11 if i%2==0 else mid+7.2
            stroke_line(mid,y,side,y,ink,.45)
            stroke_line(side,y,side,y+25.5*s,ink,.45)
            stroke_line(side,y+25.5*s,mid,y+25.5*s,ink,.45)
    stroke_line(b,y,b,y+8.7,ink,.45)
    tx(b+3,y+9.6,'GND   /   to Pico pin 3',8.3,'bold')
    dot(88,101,1.33,cobalt);tx(92,102,'Signal to a GP pin',8.8,'bold',cobalt)
    dot(88,109,1.33,ink);tx(92,110,'Common ground',8.8,'bold',ink)
    para(87,120,'A normally open switch joins these two contacts only while pressed.',42,9.2,4.15,end=140)
    tab(137,56,[22,21,20.9],['Key','GPIO','Pin'],[('Star' if k=='*' else 'Hash' if k=='#' else k,'GP'+str(gp),pin) for k,gp,pin,_,_,_ in MAP],6.17,9.25)
    tx(15,160,'Pico seen from the removable cover',13.8,'black')
    tx(R,160,'USB points right',9.5,'bold',cobalt,'right')
    rect(16,169,173,38,'126354',3.5)
    rect(171,181.4,21.5,13.2,'b6c8d6',1.4)
    rect(182,184,10.6,7.8,ink,.75)
    tx(161.5,189.9,'USB',10.2,'black',white,'right')
    tx(26,189.9,'Signal row',10,'bold',white)
    stroke_line(50,188.4,137,188.4,'bde8c6',.3)
    for pos in range(1,21):
        x=24+(20-pos)*8.23
        isGnd=pos in [3,8,13,18]
        gp=next((a for _,a,p,*_ in MAP if p==pos),None)
        dot(x,173.4,1.62,'ffcc59' if pos==3 else '304349' if isGnd else 'a1caff' if gp else 'ccdccb')
        tx(x,167.25,str(pos),8.2,'black',ink,'center')
        tx(x,180.4,'G' if isGnd else str(gp) if gp else '–',8.6,'black','ffdc79' if isGnd else white,'center')
        dot(x,202.7,1.3,'639b8b')
    tx(15,214,'The top numbers are physical pins. The numbers on green are GP labels. G marks ground.',10.15,'bold',sub)
    info(15,221,U,32,'Wire only with power disconnected','Use flexible insulated wire. Join every black contact to the same GND chain, then take one tail to pin 3. Each blue contact gets its own GP wire. No 3V3, VBUS or Pi header connections. Insulate joints and keep all posts and connector paths clear.',blue)
    foot('Route wires around the posts and leave slack to lift the Pico.')


def program():
    head('Pico setup','Test the 5 key first','Build a small working circuit before wiring the rest. A switch has no polarity. The Pico reads its GP pin high at rest and low while the key connects it to GND.')
    rect(15,56,U,47,blue,5)
    rect(23,63,32,32,white,6)
    vec(affinity.scale(labelmark('5'),1.42,1.42,origin=(0,0)),39,79,ink)
    for sign in (-1,1):dot(39+sign*9.4,75.3,1.6,ink)
    tx(39,89.7,'KAI',9.55,'black',ink,'center')
    for y,c,s in [(72.5,cobalt,'signal'),(86.5,ink,'return')]:
        stroke_line(56,y,118,y,c,.78)
        tx(86.5,y-2.65,s.upper(),8.2,'black',c,'center')
        dot(56,y,1.45,c)
    rect(117,63,75,32,'126354',4)
    for yy,t in [(72.5,'GP6    /    pin 9'),(86.5,'GND    /    pin 3')]:
        dot(120,yy,1.4,'fbe398')
        tx(126,yy+1.3,t,12.25,'black',white)
    step(1,15,111,U,29,'Load a bare Pico','Hold BOOTSEL as you plug the original RP2040 Pico into a computer with a USB data cable. Release it, then copy the Raspberry Pi Pico CircuitPython UF2 to RPI-RP2. Use an empty board or save its files first.')
    step(2,15,140,U,29,'Give it a keyboard','When CIRCUITPY appears, copy the supplied keypad/lib folder to its root. Then copy keypad/code.py to that root as code.py. Keep any unrelated libraries. Eject and unplug before wiring.')
    step(3,15,169,U,28,'Close the circuit','With the switch seated, connect 5 to GP6 and GND as shown. Check continuity and shorts before power. In Grid.html choose Test Pico. Plug the board into the computer and tap 5. Expect Numpad5. Hold it to check for unwanted repeats.')
    step(4,15,198,U,29,'Add the other thirteen','Unplug before wiring. Follow page 6 and label each lead. Choose Check in order and press each highlighted key on the real pad. If you get a different code, retry the same key. Unplug before tracing any swapped wires.')
    info(15,229,U,25,'Keep the test page in front','USB key presses go to the focused app. Disconnect from your computer before connecting to the Pi. Hold no keys during startup. See keypad/README.md for download links.',gray)
    foot('The Pico acts as a USB keyboard. The Ahoy app stays unchanged.')

def assembly():
    head('Assembly','Pack the boards behind the keys','Work with power disconnected. Set the face on a padded perimeter support that leaves the switches free. The inside view below has the power exit toward you, at lower left.')
    image('Inside',15,55,107.5,106,4.7,True)
    tx(128,63,'Inside the case',13.5,'black')
    positions=[('282d3c','Power to Pi','Lower-left cable exit'),('436dd3','Pico to Pi','Short internal USB data lead'),('f86544','Speaker to J2','Stow extra wire behind speaker')]
    for i,(colr,title,subt) in enumerate(positions):
        yy=74+i*16.15
        dot(130,yy-1.2,1.75,colr)
        tx(135,yy,title,10.7,'black')
        tx(135,yy+5.65,subt,9.5,'med',sub)
    para(128,123,'Reference bodies only. The switch harness, ties, speaker lead exit and surplus wire are omitted. Do a dry close with all real parts.',72,10.15,4.86,sub,'med',149)
    step(1,15,164,U,30,'Prepare the empty housing','Tap blind pilot holes with a depth stop before installing parts. Keep chips away from electronics. Bond a frosted insulating film up to 0.3 mm thick under the light slot if desired. Keep both microphone bores open.')
    step(2,15,194,U,30,'Mount the speaker and Pico','After the switches and wiring pass the bench test, seat the gasket, speaker face toward the grille and four thin isolators at the ears. Fit four M2.5 × 8 screws. Lower the Pico with its components visible and USB pointing right. Fit four M2 × 5 screws.')
    step(3,15,224,U,30,'Lower the Pi and HAT together','Use two insulating tubes at the shared holes. Pre-connect the power lead with its supply unplugged, J2 and both ends of the USB cable. Keep slack as you lower the stack. Look for pinched leads, unseated plugs or pressure on the wires.')
    foot('Find the plug gauges, screw pattern and spacer lengths in Templates.pdf.')

def close():
    head('Final fit','Close it without squeezing a wire','Use your fingertips to check for rocking before tightening. The posts set the board planes. If a board will not seat under its own weight, lift it out and find the obstruction.')
    tab(15,56,[55,34,37,60],['Position','Screws','In plastic','Pilot depth from tip'],[
      ('Pi only, by power','2 × 2.5 × 6','4.4 mm','Ø2.10 × 7.6 mm'),
      ('Pi + tube + HAT','2 × 2.5 × 20','5.1 mm','Ø2.10 × 7.6 mm'),
      ('Speaker ears','4 × 2.5 × 8','3.9 mm','Ø2.10 × 5.0 mm'),
      ('Pico','4 × 2 × 5','4.0 mm','Ø1.65 × 6.4 mm'),
      ('Back','4 × 2.5 × 6','4.0 mm','Ø2.10 × 7.6 mm')],8.15,10.5)
    para(15,111,'Nominal screw sizes are quantity × metric diameter × length in mm. The speaker pilot has only 0.8 mm of face above it. Check usable thread depth on a sample. Never drive through the face.',U,10.6,5,sub,'med',120)
    step(4,15,125,U,28,'Fasten the Pi stack','Fit two M2.5 × 6 screws near the power socket and two M2.5 × 20 screws through the shared Pi and HAT holes. Start all four by hand. Confirm the sleeves support the gap without lifting the header. Stop if a board bends.')
    step(5,15,152,U,32,'Anchor the leads and fit the cover','Use the two slot pairs for soft lacing. Secure the supply jacket and the spare speaker lead separately. Keep the knots inside, clear of circuitry. Confirm free USB bends. Seat the cover without force, fit four M2.5 × 6 screws and add four feet.')
    step(6,15,184,U,31,'Finish the face','Apply the small face graphics without covering any openings. Fill the recessed symbols with contrasting paint and let it cure. Cut and fit one name strip. Check its corners and the key return before completing the set. Press caps straight onto supported switches.')
    info(15,219,U,34,'Use a clear top if you expect lots of changes','Put a trial insert under one Adafruit 5039 cover. Trim it to the actual window, then check the cap seats and springs back. With clear square caps, keep both round action caps. The colored numbers in the render are paint in the recesses.',blue)
    foot('A closed back with the feet attached is part of the operating prototype.')

def call():
    head('First call','Give each key a person','In your Ahoy Helm, set the crew order with a grown-up. Enter the same order in Grid.html under Name keys. Only the Helm changes who the phone calls.')
    image('Keys',15,55,U,67,4.5,True)
    tab(15,128,[35,151],['Key','What to try'],[
       ('1 to 9','Press one assigned number from idle to start a crew call.'),
       ('0   Home','Rings the grown-ups in the home. Check the actual setup with them.'),
       ('Star','Listen to messages.'),
       ('Hash','Open dial tone. Follow the options enabled on this phone.'),
       ('Green','Answer a ring, get a dial tone or finish entering a number.'),
       ('Red','Hang up. While it rings, every other key can answer. Red leaves it ringing.')],7.26,10.15)
    tx(15,191,'Can you both talk at once?',14.6,'black')
    para(15,199,'Use a consenting test peer in another room. Check ringing, answer, hang-up and two-way speech. At the same low volume, compare open and closed cases. Listen for your own voice coming back, buzz, squeal and missing syllables. Then both count aloud together.',U,10.9,5,sub,'med',215)
    info(15,219,U,35,'Before independent use','Check Wi-Fi recovery, Pi temperature, undervoltage, throttling, strain relief, retained parts and sound level during a sustained call. Stop on heat, noise, loose parts or unintended calls. This is an adult-supervised prototype. Keep another way to call for emergency help.',peach,red)
    foot('The offline demo makes no real calls and never uses a microphone.')
    pdf.save()

def guide():
    cover();anatomy();parts();sound();samples();wiring();program();assembly();close();call()


X=C-76.5
Y=58
def hand():
    begin('Templates.pdf','Ahoy Grid R4 • Full-size bench patterns')
    head('Desk test','Try the keypad on paper','Set this page flat on your desk. Try reaching 1, 5, 9 and both round keys with one hand. The outline is the full 153 × 144 mm footprint. Only a physical build will tell you how the keys feel.',True)
    pal=colors()
    vec(roundrect(76.5,72,153,144,20),X,Y+144,'2440aa')
    vec(face(work),X,Y+144,pal['shell'])
    for g,c,s in art():vec(g,X,Y+144,c)
    for g,c,s in keyart():vec(g,X,Y+144,c)
    for x,y,w,h in SLOTS:vec(roundrect(x,y,w,h,h/2-.001),X,Y+144,ink)
    for x,y in MICS:dot(X+x,Y+144-y,2.425,ink)
    for x in LEDS:dot(X+x,Y+144-LIGHT[1],1.29,green)
    info(15,211,U,33,'Does it work without instructions?','Ask a friend to call Kai, find the messages key, answer a ring and hang up. Watch which key they reach for first. Swap the names for your own in Grid.html. This sheet is for trying the layout. Do not cover the real phone with it.',gray)
    pdf.showPage()

def outline(inside=True):
    # On the underside patterns the near edge of the assembled phone is at the top.
    vec(roundrect(76.5,72,153,144,20),X,Y,None,ink,1,.3)
    if inside:
        vec(roundrect(76.5,72,147.3,138.3,17.15),X,Y,None,'a3abbb',1,.18)
        for x,y in MOUNTS:
            dot(X+x,Y+y,3.3 if y>136 else 3.75,'dde3ef',ink,.2)
            dot(X+x,Y+y,1.05,white,ink,.15)
        rect(X+3.6,Y+132,6.8,12.5,white)
    tx(C,Y-2,'FRONT    /    LOOKING INTO THE OPEN BACK',8.55,'black',sub,'center')
def pathline(path,col,width):
    pdf.setStrokeColor(HexColor('#'+col));pdf.setLineWidth(width*mm);pdf.setLineCap(1);pdf.setLineJoin(1)
    p=pdf.beginPath()
    for i,(x,y,*z) in enumerate(path):
        (p.moveTo if not i else p.lineTo)((X+x)*mm,(H-Y-y)*mm)
    pdf.drawPath(p,fill=False,stroke=True)
    pdf.setLineCap(0)
def connector():
    head('Cable fit','Will the plugs clear?','Lay your unplugged leads on the colored paths. Use the ends of the rectangles at the USB sockets as the mating faces. Check height and the lead manufacturer’s bend limit as well as this plan.',True)
    outline()
    rect(X+16.5,Y+77.5,85,56,'e8f4ee',3,'669888')
    rect(X+36.75,Y+49.2,51,21,'e1eeeb',1,'328675')
    rect(X+105.65,Y+31.9,31.2,70.2,'efeff3',1.1,'8e98a9')
    rect(X+16.5,Y+103.5,65,30,'d7e7e3',2,'619387')
    rect(X+88.5,Y+98.75,15.5,15.5,'c6d3da',.72,'65788d')
    rect(X+81.75,Y+55.7,7.45,8,'b1c0cc',.3)
    rect(X+22.6,Y+76,9,6,'b1c0cc',.3)
    rect(X+50.15,Y+103,8.9,9,'f8fbf9',.55,'8da595')
    for x,y in PINS+PICO+holes():
        dot(X+x,Y+y,1.15,None,sub,.2)
    cols={'Power':ink,'Data':cobalt,'Audio':'d94d28'}
    for k,(a,b,_,_) in BOOTS.items():
        c=cols[k.split('_')[0]]
        rect(X+a[0],Y+a[1],b[0]-a[0],b[1]-a[1],None,.2,c,.42)
    for k,(path,d,_,_) in lead_arcs().items():
        c=cols[k]
        pathline(path,c,d)
        pathline(path,white,.18)
    for x,y,text,c in [(27.1,64,'5V',ink),(59.7,61,'PICO',teal),(40,121,'HAT',teal),
        (81,92,'Pi 3B',teal),(101.8,60.7,'MICRO',cobalt),(117.1,107.5,'USB-A',cobalt),
        (54.6,96,'J2',red),(121.25,49,'SPEAKER',sub),(119.5,88,'SLACK',sub)]:
        label(X+x,Y+y,text,c)
    tx(47,208,'POWER EXIT',8.6,'black')
    line1='Blue USB  /  Ø4 corridor, about 132 mm between socket faces with both boots. Turns use 14 and 17 mm centerline radii. A nominal 15 cm data lead is only a starting point.'
    para(15,219,line1,U,10.35,4.68,cobalt,'sem',229)
    para(15,232,'Black power  /  boot up to 27.9 × 13.3 × 10.9. The loop assumes a flexible 4 mm cord and 13 mm bends. Orange audio  /  check J2 with a housing up to 9 mm wide. Stow slack behind the speaker without pressing on either USB plug.',U,10.35,4.75,sub,'med',248)
    pdf.showPage()

def switches():
    from pinmap import MAP
    head('Switch map','Check every contact','Leave the Pi and Pico out. Put the shell face down with the power notch nearest you, on your left. The pin dots show which way to orient the loose switches. The labels are read from the back.',True)
    outline()
    for j,(k,x,y) in enumerate(KEYS):
        cx=X+x;cy=Y+y
        rect(cx-9.3,cy-9.3,18.6,18.6,gray,.85,line)
        rect(cx-7.075,cy-7.075,14.15,14.15,None,0,ink,.16)
        dot(cx,cy,2.05,white,sub,.18)
        label(cx,cy-3.78,{'call':'CALL','end':'END'}.get(k,k))
        for n,(dx,dy) in enumerate(CONTACTS):
            dot(cx+dx,cy+dy,.95,cobalt if not n else ink)
        tx(cx,cy+9.02,'GP'+str(j+2),7.9,'black',cobalt,'center')
    for x,y in PINS+PICO:
        dot(X+x,Y+y,2 if (x,y) in PICO else 2.55,white,sub,.2)
        aim(X+x,Y+y,1.3)
    for x,y in holes():
        dot(X+x,Y+y,2.825,white,sub,.2);aim(X+x,Y+y,1.3)
    for x,y in MICS:dot(X+x,Y+y,2.425,gray,ink,.2)
    vec(roundrect(*LIGHT,14.8,5,2.49),X,Y,blue,sub,1)
    for x,y,w,h in SLOTS:vec(roundrect(x,y,w,h,h/2-.01),X,Y,gray,sub,1)
    tx(X+121.25,Y+117,'GROUND',9.1,'black',ink,'center')
    dot(X+107.5,Y+115.8,1.06,ink)
    tx(X+121.25,Y+125,'SIGNAL',9.1,'black',cobalt,'center')
    dot(X+107.5,Y+123.8,1.06,cobalt)
    info(15,213,U,32,'Signal on the left, ground to the right','In this view the blue leg sits 3.81 left and 2.54 down from center. The black leg is 2.54 right and 5.08 down. Chain the black contacts together. Follow Build.pdf page 6 for the Pico pins. The hollow crosses are post centers. Keep the harness away from them.',blue)
    pdf.showPage()

def mounts():
    head('Board and speaker fit','Match your real parts','Look through the top of the phone with power exiting at the far left of the rear edge. The Pi header faces away from you. Check hole centers on the unpowered boards and then use the printed gauges.',True)
    ox=21;oy=58
    rect(ox,oy,85,56,'f6fbf9',3,ink,.26)
    rect(ox,oy,65,30,'daede5',2,'4e867b')
    rect(ox+7.0,oy+.95,51,5.1,'b3d7c5',.85)
    for x,y in PINS:
        x+=ox-16.5;y=oy+133.5-y
        dot(x,y,1.375,white,ink)
        aim(x,y,2.5)
    for x,y in MICS:
        dot(ox+x-16.5,oy+133.5-y,2.425,white,teal,.23)
        aim(ox+x-16.5,oy+133.5-y,1.4)
    vec(roundrect(32.5,12.2,14.8,5,2.46),ox,oy,white,teal,1)
    for x in LEDS:dot(ox+x-16.5,oy+12.2,.75,teal)
    tx(ox+32.5,oy+23,'ReSpeaker V2',10.7,'black',teal,'center')
    tx(ox+42.5,oy+42,'Pi 3B    /    85 × 56',10.45,'black',ink,'center')
    rect(ox+6.1,oy+52,9,5.5,'bdcadd',.55)
    for y in [9,27,45.75]:
        rect(ox+69.5,oy+y-7.75,18,15.5,'cbd8de',.55,sub)
        label(ox+78.5,oy+y+1.3,'USB' if y<40 else 'LAN',sub)
    tx(ox+10.6,oy+63,'POWER',8.45,'black',sub,'center')
    tx(ox+42.5,oy+63,'58 × 49 centers',9.3,'bold',sub,'center')
    sx=158;sy=93.5
    rect(sx-15.6,sy-35.1,31.2,70.2,'f7f8fc',1.1,ink,.2)
    vec(surround(),sx,sy,'dbe3ff',cobalt)
    for x,y in holes():
        x=sx+x-SP[0];y=sy-y+SP[1]
        dot(x,y,1.5,white,ink)
        aim(x,y,2.35)
    for x,y,w,h in SLOTS:vec(roundrect(x-SP[0],y-SP[1],w,h,h/2-.005),sx,sy,ink)
    label(158,134,'24 × 63.3 centers')
    tx(15,144,'Print the Pi and speaker gauges first',13.7,'black')
    para(15,152,'Tube length equals the clear distance from the Pi upper face to the underside of the seated HAT. Nominal gap 11.70. Both PCBs assumed 1.60. Confirm that the Ø4.85 mic bores and 14.8 × 5 light window line up with the actual ports.',U,10.7,4.95,sub,'med',166)
    vec(surround(),39.55,208,None,ink,-1,.15)
    for j in range(4):
        x=63.4;y=184+12*j
        dot(x,y,2.825,None,ink,.16)
        dot(x,y,1.65,None,ink,.16)
    tx(74,182,'Cut the foam',13.6,'black')
    para(74,190,'Trace the left outline or use art/foam_cut.svg. Center the 28.3 × 47 opening on the grille. Aim for 3.0 installed thickness. Keep the surround clear of the moving cone. The four rings are Ø5.65 outside and Ø3.3 inside at 0.4 installed thickness.',125.5,10.5,4.83,sub,'med',211)
    para(74,219,'The supplier lists 63 mm between holes. Its drawing shows 63.6. This trial splits the difference. Check ear thickness, screws, actual exit and compressed foam. Rebuild for the measured pitch if needed.',125.5,10.5,4.83,cobalt,'sem',241)
    pdf.showPage()


def plate():
    head('Closure','The vented back','This pattern is seen from underneath the closed phone. The power exit sits at the lower left. Use the printed back, or cut a rigid 2 mm nonconductive sheet that reproduces the openings.',True)
    vec(bottom(work),X,Y,None,ink,1,.175)
    for x,y in FEET:
        dot(X+x,Y+y,5,'e1eaff',cobalt,.17)
        aim(X+x,Y+y,2.2)
    for x,y in MOUNTS:aim(X+x,Y+y,2.07)
    tx(X+26.6,Y+90.95,'A',9.3,'black',sub)
    stroke_line(X+12.5,Y+90,X+24.8,Y+90,sub,.18)
    tx(X+136.6,Y+78.04,'B',9.3,'black',sub)
    stroke_line(X+126,Y+77,X+135,Y+77,sub,.18)
    tx(X+76.5,Y+7.5,'FRONT',8.26,'black',sub,'center')
    tx(X+76.5,Y+136.4,'REAR',8.26,'black',sub,'center')
    info(15,211,U,33,'Cut only the black outlines','Four Ø3.1 screw holes, 17 vents and four slots. The blue circles show where to stick the feet. Tie the power jacket at A and speaker slack at B. Trim protrusions below foot height. Check the cover sits flat and the cord cannot rub an edge.',blue)
    pdf.showPage()

def finish():
    head('Graphics','The finishing touches','Print on suitable opaque adhesive stock. Trim around each graphic, then cut out the microphone holes and light window completely. Use the separate SVG files for vector artwork.',True)
    for i,f in enumerate(FINISHES):
        pal=colors(f)
        y=62+i*34
        tx(16,y+9,('Cobalt','Chalk','Carbon','Orchid')[i],10.6,'black',ink)
        rect(16,y+12,20,3.5,pal['shell'],1.4)
        # Scale is unchanged. These are separate pieces with extra cutting space.
        for j,(g,c,_) in enumerate(art(f)):
            logo_piece=g.centroid.x>95
            if logo_piece:
                a,b,d,e=g.bounds
                vec(g,59,y+131,c,sub if f in ('wave','carbon') else None,-1,.065)
            else:vec(g,38,y+131,c)
    stroke_line(15,191,R,191,line,.26)
    tx(15,201,'Name strips',13.5,'black')
    tx(R,201,'14 × 3.6 mm   /   1 through 9, then star, 0 and hash',9.7,'sem',sub,'right')
    for i,((k,x,y),t) in enumerate(zip(PAD,NAMES)):
        px=21+i%6*29.45
        py=208+int(i/6)*9.5
        tx(px,py+2.85,k,9,'black',ink,'center')
        rect(px+3,py,14,3.6,'fff9e9',.8,'7586ab',.12)
        vec(nameart(k,px+10,0,t),0,py-3.2,ink)
        rect(px+3,py+18.6,14,3.6,None,.8,'7586ab',.12)
    para(15,248,'Use Grid.html for custom names and clear-cap inserts. Allow ink to dry before fitting.',U,10.45,4.85,sub,'med',252)
    pdf.showPage()
    pdf.save()
def templates():
    hand();connector();switches();mounts();plate();finish()

if __name__=='__main__':
    if 'patterns' not in sys.argv:guide()
    if 'guide' not in sys.argv:templates()
