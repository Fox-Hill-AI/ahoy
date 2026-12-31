"""Exercise code.py with the Adafruit HID library, fake pins and a memory sink.
Run on desktop CPython. Never accesses a real USB device.
"""
from types import SimpleNamespace as Obj
import importlib.util, sys, unittest
from unittest.mock import patch
from pathlib import Path

class Done(Exception): pass
class Sink:
    usage_page=1
    usage=6
    def __init__(self): self.reports=[]
    def send_report(self,report): self.reports.append(bytes(report))

def simulate(matrix,hook):
    p=Path(__file__).resolve().parents[1]/'keypad/code.py'
    spec=importlib.util.spec_from_file_location('captain_keys',p)
    m=importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    m.HOOK,m.MATRIX=hook,matrix
    sink=Sink()
    tick=0
    buttons={}
    actuators={}
    if hook:
        actuators.update({1:(2,True),5:(2,False),38:(2,True)})
    for i in range(12):
        buttons[6+i*2]=(i,True)
        buttons[7+i*2]=(i,False)
    if matrix:
        buttons[31]=(11,True)
        buttons[45]=(11,False)
    else:
        actuators.update({32:(0,True),33:(0,False),34:(1,True),35:(1,False)})
    def sleep(_):
        nonlocal tick
        tick+=1
        if tick>=48:raise Done
    def scanner(table):
        def get():
            if tick not in table:return None
            k,down=table[tick]
            return Obj(key_number=k,pressed=down)
        return Obj(events=Obj(get=get))
    def keyscan(pins,**cfg):
        if pins==(14,15,16):return scanner(actuators)
        assert pins==tuple(range(2,14)) and not matrix
        assert cfg['pull'] and not cfg['value_when_pressed']
        return scanner(buttons)
    def matrixscan(rows,cols,**cfg):
        assert rows==(2,3,4,5) and cols==(6,7,8) and matrix
        return scanner(buttons)
    shims=dict(board=Obj(**{'GP'+str(i):i for i in range(2,17)}),
               usb_hid=Obj(devices=(sink,),Device=type('Unused',(),{})),
               keypad=Obj(Keys=keyscan,KeyMatrix=matrixscan),
               time=Obj(monotonic=lambda:tick*.1,sleep=sleep),
               micropython=Obj(const=lambda n:n))
    with patch.dict(sys.modules,shims):
        try: m.run()
        except Done:pass
    return sink.reports

class Reports(unittest.TestCase):
    def verify(self,matrix,hook):
        expected=([88] if hook else [])+list(range(89,98))+[85,98,84]+([42] if matrix else [88,42])+([42] if hook else [])
        reports=simulate(matrix,hook)
        self.assertEqual(reports[::2],[bytes([0,0,c,0,0,0,0,0]) for c in expected])
        self.assertEqual(reports[1::2],[bytes(8)]*len(expected))
    def test_direct(self):self.verify(False,False)
    def test_hook(self):self.verify(False,True)
    def test_film(self):self.verify(True,False)

if __name__=='__main__': unittest.main(verbosity=2)
