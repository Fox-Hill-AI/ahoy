"""Planning bill, not a purchase quote. Run after slice.py. Amounts are per build."""
from pathlib import Path
import csv,json
from decimal import Decimal as D
BASE=Path(__file__).resolve().parents[1]
slices=json.loads((BASE/'checks/slices.json').read_text())['parts']
def write_csv(filename,fields,lines):
    with open(BASE/filename,'w',encoding='utf-8-sig',newline='') as f:
        w=csv.writer(f)
        w.writerow(fields)
        w.writerows(lines)

both=['try_a_key','pi_stack','speaker_pitch','shell','back']
order=both+['all_14','actions','sockets','first_checks','numbers','switch_plate']
schedule={
'try_a_key':'Start here. One 5, one answer cap and the three switch sizes. Budget treats both caps as samples.',
'pi_stack':'Four posts, light window and mic tubes. Fit gauge only.',
'speaker_pitch':'Seat the real speaker on its four mounting points. Fit gauge only.',
'shell':'One face-down shell with a 1.50 mm local switch plate and 14 holes.',
'back':'Ventilated closure. Omit only when using an equivalent cut insulating sheet.',
'all_14':'Printed route. Select and arrange by filament or print one color and paint the legends.',
'actions':'Clear route. Two round controls with the 12 purchased square caps. Split or paint the pair.',
'numbers':'Twelve square keys only. Add actions to get all 14. Do not duplicate all_14.',
'sockets':'Optional L, M and R test if the nominal M cap does not fit. Do not auto-arrange.',
'first_checks':'Alternate combined plate for switch_plate, pi_stack and speaker_pitch. Avoid duplicate trials.',
'switch_plate':'Alternate standalone switch sample. Already included in try_a_key and first_checks.'}
def budget():
    lines=[]
    g=[D(0),D(0)]
    for name in order+sorted(set(slices)-set(order)):
        p=next((BASE/'print').glob('*/'+name+'.3mf'),None)
        if p is None:p=next((BASE/'print').glob('*/'+name+'.stl'))
        row=slices[name]
        assert not row['diagnostics'],name
        picks=[int(name in both or name==k) for k in ('all_14','actions')]
        g=[old+use*D(str(row['grams'])) for old,use in zip(g,picks)]
        note=schedule.get(name,'Individual replacement. Already included in its grouped 3MF.')
        lines.append([p.relative_to(BASE).as_posix(),*picks,row['layer_mm'],row['grams'],row['profile_time'],note])
    write_csv('Print-map.csv',['Print file','Use for printed caps','Use for clear caps','Layer mm','PETG g','Generic estimate','When to print'],lines)
    bill=[]
    def add(kind,part,qty,usd,note,source=''):
        costs=[D(str(v)).quantize(D('.01')) for v in (usd if type(usd) in (list,tuple) else [usd,usd])]
        bill.append([kind,part,qty,*costs,note,source])
    add('Reuse','Raspberry Pi 3 Model B V1.2',1,0,'Existing 85 × 56 board. Confirm the version and cooler clearance.',
        'https://pip-assets.raspberrypi.com/categories/520-raspberry-pi-3-model-b/documents/RP-008335-DS-1-raspberry-pi-3-b-mechanical-drawing.pdf')
    add('Reuse','Seeed ReSpeaker 2-Mics Pi HAT V2.0',1,0,'Check for TLV320AIC3104, J2 and a fully seated header. Bare setup first.',
        'https://wiki.seeedstudio.com/how-to-distinguish-respeaker_2-mics_pi_hat-hardware-revisions/')
    add('Reuse','Pi supply',1,0,'Known good Pi 3 micro-USB supply, 2.5 A recommended. Check boot and bend on template. Only the Pi receives external power.',
        'https://www.raspberrypi.com/documentation/computers/raspberry-pi.html')
    add('Reuse','Ahoy microSD and Wi-Fi',1,0,'Set up the phone before assembly. Keep a backup of the working card.')
    add('Bench','Computer, test peer and tools','1 set',0,'USB data host, browser, headphones for the bare HAT, soldering station, wire tools, calipers, multimeter, taps and drivers. Costs excluded.')
    add('Listed','DFRobot FIT0502','1 speaker',3.5,'One 8 ohm passive enclosure, nominal PH2.0, 42 cm lead. Verify J2 mating, polarity and both pitches.',
        'https://www.dfrobot.com/product-1506.html')
    add('Listed','Raspberry Pi Pico RP2040','1 bare',4,'Original board without headers, not Pico H or W. Program with CircuitPython.',
        'https://www.adafruit.com/product/4864')
    add('Listed','StarTech USBAUB15CMBK','1 data lead',9.21,'15 cm USB-A to micro-B sync cable. Sizing candidate only. Check real molds, length and flex on the full-size template.',
        'https://www.startech.com/en-us/products/usbaub15cmbk')
    add('Listed','Kailh BOX Red CPG1511F01S04','14 from 35',15,'Same full-height 3-pin linear switch for all keys. Price is for a complete pack. Verify selected variant.',
        'https://www.kailh.net/products/kailh-box-switch-set?variant=43810892284146')
    add('Listed','Black flexible wire','1 × 2 m',.95,'26 AWG stranded. Common GND for 14 switches.',
        'https://www.adafruit.com/product/1881')
    add('Listed','Gray flexible wire','2 × 2 m',1.9,'26 AWG stranded, individual signal leads. Mark both ends.',
        'https://www.adafruit.com/product/1884')
    add('Listed','Adafruit 5039 clear-top 1u MX caps','12 from 2 × 10',(0,9.90),'Clear route only. Test one 18 mm cap. Print only the two round caps for installation.',
        'https://www.adafruit.com/product/5039')
    add('Allowance','M2.5 × 6 socket cap','6',2,'Two short Pi posts plus four back screws. Head at most Ø4.6 × 2.5 mm, 2 mm hex.',
        'https://www.spaldingfasteners.co.uk/PARENT348')
    add('Allowance','M2.5 × 20 socket cap','2',1.5,'Through the Pi, insulating spacers and HAT. Confirm length on your actual stack.')
    add('Allowance','M2.5 × 8 socket cap','4',1.5,'Speaker ears. Measure real ear thickness and check pilot depth before use.')
    add('Allowance','M2 × 5 low head machine screws','4',2,'Pico. Head at most Ø3.2 × 1.3 mm. Check screw clearance next to USB and pads.',
        'https://www.icshop.com.tw/en/products/368011300342')
    add('Allowance','Insulating spacers','2',1,'4.9 mm OD, bore 2.85 mm. Nominal clear height 11.7 mm. Cut to measured HAT gap.')
    add('Allowance','Closed-cell foam and isolators','1 surround + 4 rings',2,'Foam at 3.0 mm installed and four isolators at 0.4 mm installed. Use Template 4.')
    add('Allowance','Rubber feet','4',1.5,'Self-adhesive Ø10 × 4 mm. Keep back vents clear.')
    add('Allowance','Cable ties and J2 connector reserve','1 set',2,'Soft insulated lacing cord or slim ties up to 2.5 mm wide. Allow for a verified matching speaker pigtail.')
    add('Allowance','Solder and insulation','1 set',1.5,'Electronics solder and insulated sleeving for all exposed joints.')
    add('Allowance','Lettering and light window','1 set',1,'Opaque label stock, paint fill, optional diffusing film ≤0.3 mm thick. Adhesive clear of sound and light openings.')
    grams=' / '.join(str(x) for x in g)
    add('Filament','PETG at USD 20/kg',grams+' g',[v*D('.020') for v in g],
        'Consumed material, printed / clear. Includes try_a_key and two mounting gauges. Excludes optional socket test, spool minimums and failed prints.')
    cost=[sum(r[i] for r in bill) for i in (3,4)]
    bill.append(['Total','One build in USD','',*cost,'Choose one column. Existing Pi, HAT, tools, power and storage excluded. No shipping or tax. Supplier prices checked 2026-12-27.',''])
    write_csv('Parts.csv',['Basis','Item','Quantity','Printed USD','Clear USD','Selection and fit','Source'],bill)
    print('PETG',grams,'g, planning USD',*cost)
    return bill
if __name__=='__main__':budget()
