"""Recalculate planning budgets from the slice smoke test. One route per column."""
from pathlib import Path
import csv,json
from decimal import Decimal as D
BASE=Path(__file__).resolve().parents[1]
slices=json.loads((BASE/'checks/slices.json').read_text())['parts']
routes=['Band','Orbit','Grid print','Grid clear','Grid film']
allroutes='BOPCF'
def write_csv(filename,fields,lines):
    with open(BASE/filename,'w',encoding='utf-8-sig',newline='') as f:
        w=csv.writer(f);w.writerow(fields);w.writerows(lines)
printmap=[
('First_fit',allroutes,'Both gauges on one plate. Install neither in the phone.'),
('button_test','','Alternate to First_fit. Combine with speaker_test.'),
('speaker_test','','Alternate to First_fit. Combine with button_test.'),
('mx_test','PC','Measure switch latch fit. Not installed.'),
('stem_test','P','Check one cap socket. Not installed.'),
('Band_full','B','One plate. Shell and back. Use instead of band and band_base.'),
('band','','Standalone if using sheet or printing the back separately.'),
('band_base','','For standalone band only. Omit with cut sheet.'),
('orbit','O','One shell with integral call paddle.'),
('orbit_base','O','Omit with cut sheet.'),
('grid_mx','PC','Twelve switch apertures.'),
('all_12','P','One set of 12 independent caps.'),
('grid_film','F','Tail slot for Adafruit 419.'),
('grid_base','PCF','For either Grid shell. Omit with cut sheet.')]
def build():
    material=[D('0')]*len(routes)
    plan=[]
    for name,picks,note in printmap:
        f=next((BASE/'print').glob('*/'+name+'.3mf'))
        numbers=slices[name]
        g=numbers['grams']
        slots=[int(k in picks) for k in allroutes]
        material=[x+D(str(g))*b for x,b in zip(material,slots)]
        plan.append([f.relative_to(BASE).as_posix(),*slots,numbers['layer_mm'],g,numbers['profile_time'],note])
    assert set(slices)=={n for n,_,_ in printmap}
    write_csv('Print-map.csv',['3MF file',*routes,'Layer mm','PETG g','Generic profile time','Notes'],plan)
    rows=[]
    def add(kind,label,qty,spec,usd=0,picks=allroutes,url=''):
        values=[str(D(str(usd)).quantize(D('.01'))) if k in picks else '' for k in allroutes]
        rows.append([kind,label,qty,spec,*values,url])
    add('Reuse','Pi 3 Model B V1.2','1','Bare 85 × 56 mm board. Keep its existing cooler if it clears.',url='https://pip-assets.raspberrypi.com/categories/520-raspberry-pi-3-model-b/documents/RP-008335-DS-1-raspberry-pi-3-b-mechanical-drawing.pdf')
    add('Reuse','Seeed 107100001','1','ReSpeaker 2-Mics Pi HAT V2.0, TLV320AIC3104. Check the revision.',url='https://wiki.seeedstudio.com/how-to-distinguish-respeaker_2-mics_pi_hat-hardware-revisions/')
    add('Reuse','Pi power supply','1','Known-good Pi 3B supply. Power only the Pi micro-USB.',url='https://www.raspberrypi.com/documentation/computers/sbcs.html')
    add('Reuse','Storage and Wi-Fi','1','Existing working Ahoy microSD. Set up networking before closing.')
    add('Reuse','Bench gear','1 set','Known wired headphones for J5, keyboard and second client for a test call.')
    add('Listed','DFRobot FIT0502','1','One passive 8 ohm enclosed speaker with 42 cm lead and PH2.0. Verify plug, polarity, flange and hole pitch.',3.50,url='https://www.dfrobot.com/product-1506.html')
    screw='https://www.spaldingfasteners.co.uk/PARENT348'
    add('Allowance','M2.5 × 6 socket cap','6','2 Pi rear + 4 backing. DIN 912, nominal Ø4.5 × 2.5 mm head, 2 mm hex.',2,url=screw)
    add('Allowance','M2.5 × 20 socket cap','2','Pi and HAT shared through screws. Verify 5.1 mm nominal engagement.',1.50,url=screw)
    add('Allowance','M2.5 × 8 socket cap','4','Speaker ears. Check actual flange thickness first.',1.50,url=screw)
    add('Allowance','Insulating tube','2','Trim to actual clear gap, nominal 11.7 mm each. OD 4.9, bore 2.85 mm.',1)
    add('Allowance','Foam stock and soft dot','1 set','Speaker surround compressed to 3 mm + four 0.4 mm isolators. Button silicone dot Ø5 × 1.1 mm nominal including adhesive.',2)
    add('Allowance','Grip feet','4','Self-adhesive Ø10 × 4 mm. See placement marks on the underside patterns.',1.50)
    add('Allowance','Cable retention and connector reserve','1 set','Insulated ties and matching keyed 2-way lead only if required. Do not force the plug.',1.50)
    add('Allowance','Finish','1 set','Color label stock or paint, small piece of frosted insulating film at most 0.3 mm thick.',1)
    add('Listed','Pico RP2040 bare','1','Original Pico without pin headers. CircuitPython USB HID.',4,'PCF','https://www.adafruit.com/product/4864')
    add('Listed','USB data cable','1','USB-A to Micro-B. Prefer 25–35 cm soft lead for the external loop. Price reference is 3 ft.',2.95,'PCF','https://www.adafruit.com/product/592')
    add('Allowance','Pico screws, solder and sleeving','4 + supplies','M2 × 5, head ≤Ø3.2 × 1.3 mm. Allow for 7-way 2.54 mm mating strip on Film.',2,'PCF','https://www.icshop.com.tw/en/products/368011300342')
    add('Listed','Black silicone wire','1 × 2 m','26 AWG stranded, common return.',.95,'PC','https://www.adafruit.com/product/1881')
    add('Listed','Gray silicone wire','2 × 2 m','26 AWG stranded, separate signals. Mark both ends.',1.90,'PC','https://www.adafruit.com/product/1884')
    add('Listed','Gray silicone wire','1 × 2 m','26 AWG stranded for 7 matrix leads.',.95,'F','https://www.adafruit.com/product/1884')
    add('Listed','Kailh BOX Red','12 from 35','CPG1511F01S04. Full height 3-pin. Confirm variant and stock.',15,'PC','https://www.kailh.net/products/kailh-box-switch-set?variant=43810892284146')
    add('Listed','Relegendable 1u MX caps','12 from 2 packs of 10','Adafruit 5039. Fit one and verify travel before fitting the rest.',9.90,'C','https://www.adafruit.com/product/5039')
    add('Listed','Membrane keypad','1','Adafruit 419. 3 × 4, 70 × 77 mm with 85 mm flex lead. Check supplied header.',3.95,'F','https://www.adafruit.com/product/419')
    add('Assumed','Tools','1 set','0.4 mm nozzle FDM printer, calipers, drivers, small bottoming taps M2.5 and Grid M2, meter and cutting tools. Adult soldering station if needed.')
    rows.append(['Material','PETG at 20 USD/kg','As sliced','Includes test prints and a printed back for each route.',*[str((v*D('.02')).quantize(D('.01'))) for v in material],'Print-map.csv'])
    totals=[sum(D(row[i+4] or '0') for row in rows) for i in range(5)]
    write_csv('Parts.csv',['Basis','Part','Quantity used or pack','Specification',*[r+' USD' for r in routes],'Source or file'],rows)
    data={r:dict(printed_g=float(m),budget_USD=float(v)) for r,m,v in zip(routes,material,totals)}
    (BASE/'checks/budgets.json').write_text(json.dumps(data,indent=2))
    print(data)
if __name__=='__main__':build()
