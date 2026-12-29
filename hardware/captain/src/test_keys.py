"""Host-side logic and Linux mapping tests. No USB or physical assertions."""
import importlib.util
from pathlib import Path
import unittest
import re
base=Path(__file__).resolve().parents[1]
spec=importlib.util.spec_from_file_location('captain_keys',base/'keypad/code.py')
module=importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
Dial=module.Dial

class TestKeys(unittest.TestCase):
    def test_all_and_repeat(self):
        d=Dial(False,False,0)
        for i in range(14):
            self.assertEqual(d.transition(i,True,1),i)
            self.assertIsNone(d.transition(i,True,1.2))
            self.assertIsNone(d.transition(i,False,1.5))
        self.assertIsNone(d.transition(14,True,1.6))
        self.assertIsNone(d.transition(14,False,2))

    def test_boot_dock(self):
        d=Dial(False,True,0)
        self.assertIsNone(d.transition(14,True,.02))
        self.assertIsNone(d.transition(10,True,.05))
        self.assertIsNone(d.transition(10,False,.8))
        self.assertIsNone(d.transition(0,True,1))
        self.assertIsNone(d.transition(0,False,1.2))
        self.assertEqual(d.transition(14,False,2),12)
        self.assertIsNone(d.transition(14,False,2.1))
        self.assertEqual(d.transition(0,True,3),0)
        self.assertEqual(d.transition(14,True,4),13)

    def test_membrane(self):
        d=Dial(True,True,0)
        for k in range(11):
            self.assertEqual(d.transition(k,True,1),k)
            self.assertIsNone(d.transition(k,False,1.1))
        self.assertIsNone(d.transition(11,True,2))
        self.assertEqual(d.transition(11,False,2.99),11)
        self.assertIsNone(d.transition(11,True,3))
        self.assertEqual(d.tick(4),13)
        self.assertIsNone(d.tick(4.5))
        self.assertIsNone(d.transition(11,False,5))
        self.assertIsNone(d.transition(11,True,6))
        self.assertEqual(d.transition(11,False,7.2),13)
        self.assertIsNone(d.transition(11,True,8))
        self.assertEqual(d.transition(14,True,8.3),13)
        self.assertIsNone(d.transition(11,False,8.4))

    def test_two_keys(self):
        d=Dial(True,False,0)
        self.assertEqual(d.transition(1,True,1),1)
        self.assertIsNone(d.transition(4,True,1.1))
        self.assertIsNone(d.transition(1,False,1.2))
        self.assertIsNone(d.transition(4,False,1.3))
        self.assertEqual(d.transition(4,True,1.4),4)

    def test_host(self):
        host=base.parents[1]/'internal/hat/keys_linux.go'
        if not host.exists():self.skipTest('Place this package in ahoy/hardware/captain for host check')
        actual=re.findall(r'K\.(KEYPAD_[A-Z_]+|BACKSPACE)',(base/'keypad/code.py').read_text())
        expected=['KEYPAD_'+s for s in 'ONE TWO THREE FOUR FIVE SIX SEVEN EIGHT NINE ASTERISK ZERO FORWARD_SLASH ENTER'.split()]+['BACKSPACE']
        self.assertEqual(actual,expected)
        table=host.read_text()
        for k,s in zip([79,80,81,75,76,77,71,72,73,55,82,98,96,14],list(map(repr,'123456789*0#'))+['pickUp','putDown']):
            self.assertRegex(table,r'\b'+str(k)+r':\s*'+re.escape(s))
if __name__=='__main__': unittest.main(verbosity=2)
