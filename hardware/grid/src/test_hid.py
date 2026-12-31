"""Host-only checks. Real Adafruit Keyboard library, simulated scan and report sink."""
import importlib.util, sys, unittest
from unittest.mock import patch
from types import SimpleNamespace as Obj
from pathlib import Path
p=Path(__file__).resolve().parents[1]/'keypad/code.py'
sys.path.insert(0,str(p.parent/'lib'))
spec=importlib.util.spec_from_file_location('grid_keys',p)
m=importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)

class Done(Exception): pass
class Sink:
    usage_page=1
    usage=6
    def __init__(self):self.reports=[]
    def send_report(self,report):self.reports.append(bytes(report))

def simulate(timeline):
    sink=Sink()
    tick=0
    def sleep(_):
        nonlocal tick
        tick+=1
        if tick>max(timeline)+2:raise Done
    def get():
        if tick not in timeline:return None
        k,down=timeline[tick]
        return Obj(key_number=k,pressed=down)
    def keyscan(pins,**cfg):
        assert pins==tuple(range(2,16))
        assert cfg==dict(value_when_pressed=False,pull=True,interval=.010,debounce_threshold=3,max_events=64)
        return Obj(events=Obj(get=get))
    shims=dict(board=Obj(**{'GP'+str(i):i for i in range(2,16)}),
               usb_hid=Obj(devices=(sink,),Device=type('Unused',(),{})),keypad=Obj(Keys=keyscan),
               time=Obj(monotonic=lambda:tick*.1,sleep=sleep),micropython=Obj(const=lambda n:n))
    with patch.dict(sys.modules,shims):
        try:m.run()
        except Done:pass
        assert Path(sys.modules['adafruit_hid'].__file__).resolve().is_relative_to(p.parent/'lib')
    return sink.reports

class Reports(unittest.TestCase):
    def check_reports(self,timeline,expected):
        reports=simulate(timeline)
        self.assertEqual(reports[::2],[bytes([0,0,c,0,0,0,0,0]) for c in expected])
        self.assertEqual(reports[1::2],[bytes(8)]*len(expected))
    def test_all_fourteen(self):
        self.check_reports({6+i:(i//2,i%2==0) for i in range(28)},list(range(89,98))+[85,98,84,88,42])
    def test_startup_suppresses_held_button(self):
        for i in range(14):
            self.check_reports({1:(i,True),6:(i,True),30:(i,False)},[])
    def test_repeat_after_release(self):
        self.check_reports({6:(4,True),8:(4,True),12:(4,False),13:(4,True),29:(4,True)},[93,93])
    def test_end_while_number_held(self):
        self.check_reports({8:(3,True),11:(13,True),12:(3,False),15:(13,False)},[92,42])
    def test_early_release_and_unknown_key(self):
        self.check_reports({4:(10,True),6:(10,False),7:(14,True),8:(-1,True),10:(10,True)},[98])
    def test_separate_call_and_end(self):
        self.check_reports({6:(12,True),7:(12,False),8:(13,True),9:(13,False)},[88,42])
if __name__=='__main__':unittest.main(verbosity=2)
