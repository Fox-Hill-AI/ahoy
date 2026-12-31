"""A single row per switch, with Pico physical pins counted from the USB end.
Test the emitted HID usage against the Linux key map independently of the demo.
"""
from pathlib import Path
import csv, sys, json, re
BASE=Path(__file__).resolve().parents[1]
KEYS=list('123456789*0#')+['Call','End']
PINS=[4,5,6,7,9,10,11,12,14,15,16,17,19,20]
USAGES=[89,90,91,92,93,94,95,96,97,85,98,84,88,42]
EVDEV=[79,80,81,75,76,77,71,72,73,55,82,98,96,14]
EVENTS=['KEY_KP'+str(i) for i in range(1,10)]+['KEY_KPASTERISK','KEY_KP0','KEY_KPSLASH','KEY_KPENTER','KEY_BACKSPACE']
MAP=list(zip(KEYS,range(2,16),PINS,USAGES,EVDEV,EVENTS))
if __name__=='__main__':
    with (BASE/'keypad/Pins.csv').open('w',newline='',encoding='utf-8-sig') as file:
        w=csv.writer(file)
        w.writerow(['Key','Pico GPIO','Pico physical pin','Other contact','HID usage decimal','Linux evdev','Linux event'])
        for key,gp,pin,usage,code,event in MAP:
            w.writerow([key,'GP'+str(gp),pin,'GND pin 3',usage,code,event])
    if len(sys.argv)>1:
        keymap=Path(sys.argv[1]).read_text(encoding='utf-8')
        table=keymap.split('var keyNames = ',1)[1].split('\n}',1)[0]
        for key,gp,pin,usage,code,event in MAP:
            val={'Call':'pickUp','End':'putDown'}.get(key,"'"+key+"'")
            assert re.search(r'\b'+str(code)+r':\s*'+re.escape(val)+r',',table), (key,code)
        print('Matched all 14 expected Linux codes with internal/hat/keys_linux.go')
