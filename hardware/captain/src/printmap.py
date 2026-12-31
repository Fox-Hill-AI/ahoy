"""Turn the nominal slice log into a shopping and batch sheet, without double counts."""
from pathlib import Path
import csv,json
from decimal import Decimal as D
base=Path(__file__).resolve().parents[1]
slices=json.loads((base/'checks'/'slices.json').read_text())['parts']
paths={f.stem:f.relative_to(base).as_posix() for f in (base/'print').glob('*/*.3mf')}
assert set(paths)==set(slices)
tone={
 'shell':('Reef #35CABA','Marigold #FFB32A','Lilac #B49AFE'),
 'base':('Navy #153453','Plum #422643','Violet #302348'),
 'deck':('Ocean #123E57','Ink #37253E','Indigo #2A2260'),
 'seat':('Brick #9D3438','Berry #B62430','Purple #38338A'),
 'receiver':('Coral #FF5538','Poppy #FB3828','Blue #4358ED'),
 'rim':('Gold #FFCD41','Apricot #FFBD58','Peach #FD9679'),
 'end':('Coral #FF5538','Poppy #FB3828','Salmon #FF808C'),
 'call':('Green #0D665D','Green #008A73','Green #008673'),
 'cream':('Ivory #FFF4D9',)*3,'gold':('Amber #FFB11D',)*3,
 'lilac':('Lilac #CAADFF',)*3,'mint':('Mint #56DFC2',)*3,
 'test':('Match final material',)*3,'all':('Paint after printing',)*3
}
allcaps=['key_'+c for c in [*'123456789','star','0','hash','call','end']]
tones={'01_hull':'base','02_face':'shell','03_switchboard':'deck','seat_left':'seat','seat_right':'seat',
       'hook_button':'gold','cover_listen':'rim','cover_star':'rim','receiver':'receiver',
       'face_simple':'shell','blank':'deck','membrane_419':'deck','all_14_as_one_plate':'all',
       **{k:'cream' for k in allcaps},'key_plain':'cream',
       'key_star':'mint','key_0':'gold','key_hash':'lilac','key_call':'call','key_end':'end'}
tests=['first_plate','pi_grid']
body=['01_hull','02_face','03_switchboard']
receiver=['seat_left','seat_right','hook_button','receiver','cover_listen','cover_star']
simple=['pi_grid','01_hull','face_simple','seat_left','seat_right']+receiver[3:]
runs={
 'Printed keys':tests+body+allcaps+receiver,
 'Clear caps':tests+body+allcaps[-2:]+receiver,
 'Membrane':simple+['membrane_419'],
 'USB keyboard':simple+['blank']
}
def note(n):
    if n=='first_plate':return 'Four test pieces. Keep caps in L M R order'
    if n in ('fit_strip','stem_L','stem_M','stem_R'):return 'Already on first_plate'
    if n=='all_14_as_one_plate':return 'Replaces the 14 individual key files for single-color printing'
    if n=='key_plain':return 'Optional blank. Print one per custom key in place of that numbered cap'
    if n in ['cover_star','cover_listen','receiver']:return 'Skip for headphone-only bench trial'
    if n=='hook_button':return 'Print even with automatic pickup disabled on the full build'
    if n.startswith('key_'):return 'Paint recessed symbol in ivory' if n in allcaps[-2:] else 'Paint recessed symbol in dark navy'
    return ''
with (base/'Print-map.csv').open('w',newline='',encoding='utf-8-sig') as f:
    w=csv.writer(f)
    w.writerow(['File','Layer mm','PETG g per file',*runs.keys(),'Reef finish','Mango finish','Moon finish','Notes'])
    for k in sorted(paths,key=paths.get):
        v=slices[k]
        w.writerow([paths[k],v['layer_mm'],v['grams'],*(runs[run].count(k) for run in runs),*tone[tones.get(k,'test')],note(k)])
    total=[sum(D(str(slices[k]['grams'])) for k in seq) for seq in runs.values()]
    w.writerow(['Total PETG g incl listed tests','','',*total,'','','','Choose one build column. 1 means print once and 0 means skip. Colors are finish targets.'])
    print({run:str(t) for run,t in zip(runs,total)})
