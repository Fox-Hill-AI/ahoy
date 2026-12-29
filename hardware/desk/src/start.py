"""Make the Band-only handoff in a new folder. python src/start.py .work output"""
import csv,shutil
from book import *

def starter(out):
    out.mkdir(parents=True,exist_ok=False)
    begin(out/'Band.pdf','Ahoy Band • Start here')
    head('BAND   /   DESK R3','A phone in two prints.',
         'First, a small test. Then one print job for the body and cover. Band uses the switch and microphones on your sound board. There is no extra keypad to wire.',cream)
    image('Band',15,57,115,86,4,True)
    sign('ON YOUR DESK',137,65)
    heading(137,76,'157 × 92 mm',63,16)
    para(137,84,'Reuse a Pi 3 Model B, ReSpeaker 2-Mics V2.0, working card and power supply. Set up Wi-Fi before closing the case.',62,10.5,4.95,end=111)
    heading(137,122,'About $19',62,15)
    para(137,130,'Check Parts.csv for the speaker, supplies and budget. Assumes the Pi stack is on hand.',61,10.3,4.85,end=145)
    bullet(1,15,157,'First_fit.3mf     /     19 g',
        'Print pages 3 and 4 on US Letter at actual size. Verify the 50 mm ruler. Check the board and speaker against the patterns and then the test parts. The two small prints are gauges. Keep them out of the finished phone.',h=23)
    bullet(2,15,188,'Band_full.3mf     /     141 g',
        'Check the open speaker call first. Use a 200 × 200 mm usable bed for both parts together, printed layer by layer. For one printed part, omit the back and cut a 2 mm insulating sheet using page 4.',h=23)
    rect(15,214,U,34,ink,3)
    tx(20,224,'Both plates    /    PETG at 100%',13,'black',green)
    para(20,232,'0.4 mm nozzle, 0.2 mm layers, four walls, five top and bottom layers, 22% gyroid. Keep the supplied orientation. Inspect the bridge. Keep brim and supports out of the spring gap. Use your printer profile.',U-10,10.7,4.9,white,end=246)
    end('R3    /    CAD render with decals. Adult prototype. Physical fit and audio still need testing.')
    head('BAND   /   ASSEMBLY','Check the fit. Then call.',
         'An adult handles cutting, tapping and wiring. Use a nonconductive work surface. Disconnect all power before any change to the speaker, cables, card or board.')
    sign('CROSS-SECTION   /   FRONT SCREW',15,65)
    x=36
    rect(15,70,41,6,ink,.8)
    rect(x-5,75,10,14,ink,.5)
    rect(16,89,39,3,teal)
    rect(x-4,92,8,14,'c6d0ce')
    rect(16,106,39,3,teal)
    rect(x-1.8,82,3.6,27,orange,.4)
    rect(x-3.9,109,7.8,4.1,orange,.6)
    for j,(yy,lab) in enumerate([(73,'Face down'),(84,'Post'),(90.5,'HAT'),(99,'Sleeve'),(107.5,'Pi'),(113,'20 mm')]):
        stroke_line(56,yy,59,yy,line)
        tx(60,yy+1.1,lab,8.9,'bold',ink)
    heading(88,67,'A.  Check the spring and spacing',112,12)
    para(88,74,'Seat the HAT fully. The front posts touch the HAT. Rear posts touch the Pi. Fit two sleeves matching the clear board gap, nominal 11.7 mm. The Ø5 soft dot on the peg is about 1.1 mm thick. Leave 0.25 mm above the idle switch. Check free return and the 1.3 mm gap under the stop. If the fit differs, use the refit notes in the full R3 package.',111,10.2,4.73,end=113)
    stroke_line(15,121,R,121,line)
    heading(15,130,'B.  Listen on the open bench',U,12.6)
    para(15,137,'Test headphones at J5. Shut down and unplug them. For the speaker, verify the keyed two-pin plug and polarity. Use HAT J2 SPEAKER only, pin 1 SPK+ and pin 2 SPK minus. Neither wire goes to ground. Start at volume = 1 in hat.txt and use only Pi power. Make a quiet call with the other device in a different room. Stop for echo, distortion or heat.',n=10.5,sp=4.8,end=157)
    heading(15,168,'C.  Assemble from the open side with power off',U,12.6)
    para(15,175,'Hand-tap the empty 2.10 mm pilots M2.5 with a bottoming tap. Limit depth to 5 mm at the speaker and 7.6 elsewhere. Remove chips. Set the fixed speaker rim on the 3 mm foam ring. With 0.4 mm pads under the ears, check the four 8 mm screws fit without bottoming. Install the speaker toward the grille. Place the film behind the LED slot and the dot on the peg.',n=10.5,sp=4.8,end=195)
    para(15,203,'Plug in J2 before lowering the paired boards. Route the lead around the right rear post and secure slack behind the speaker. Use two 20 mm screws at the GPIO edge and two 6 mm screws at the rear. Close with four 6 mm screws, add feet and repeat the call test. Keep vents clear.',n=10.5,sp=4.8,end=220)
    rect(15,226,U,26,'e2eeeb',2)
    para(20,235,'When paired, tap once for your first person, twice for the next. Pause 0.8 seconds to place the call. Tap once to answer or hang up. Hold 1.2 seconds for messages. Keep a separate emergency phone available.',U-10,10.65,4.97,teal,'bold',end=248)
    end('Speakerphone only. The straight headphone plug conflicts with a support. Keep the speaker away from ears.')
    patterns(append_pair=True)
    with open(BASE/'Parts.csv',encoding='utf-8-sig',newline='') as fi, open(out/'Parts.csv','w',encoding='utf-8-sig',newline='') as fo:
        w=csv.writer(fo)
        for row in csv.reader(fi):
            if row[4]:
                src=row[-1] if row[-1]!='Print-map.csv' else '159.48 g including test plate'
                w.writerow([*row[:5],src])
    for f in ['First_fit.3mf','Band_full.3mf']:shutil.copyfile(BASE/'print/04_one_job'/f,out/f)
    (out/'Notices').mkdir()
    for f in ['LICENSE','TRADEMARKS.md','Figtree-OFL.txt']:shutil.copyfile(BASE/f,out/'Notices'/f)
if __name__=='__main__':starter(Path(sys.argv[2]).resolve())
