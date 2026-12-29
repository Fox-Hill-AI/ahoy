"""Grouped STEP. Nominal mechanical layout for inspection, not a print plate."""
from hardware import *
from routes import BOOTS
from badges import colors
import sys
def export():
    pal=colors()
    root=cq.Assembly(name='Ahoy Grid R4')
    parts={}
    report={}
    def add(n,s,c,l,k):
        if k=='detail' and not (n.startswith(('slider_','guard_')) or '_head' in n):return
        if l not in parts:parts[l]=cq.Assembly(name='GROUP_'+l.upper())
        assert s.isValid(),n
        value=bytes.fromhex(pal[c])
        parts[l].add(s,name=n,color=cq.Color(*(i/255 for i in value)))
        report[n]=dict(layer=l,solids=len(s.Solids()),kind=k)
    for name,c,l in [('shell','shell','shell'),('back','base','base')]:
        obj=cq.importers.importStep(str(BASE/'cad'/(name+'.step'))).val()
        add(name,obj,c,l,'printed')
    hardware(add)
    for n,(lo,hi,c,l) in BOOTS.items():
        add(n,box((lo[0]+hi[0])/2,(lo[1]+hi[1])/2,hi[0]-lo[0],hi[1]-lo[1],lo[2],hi[2]),c,'plugs','gauge')
    for l,assembly in parts.items():root.add(assembly)
    directory=BASE/'cad/layout'
    directory.mkdir(exist_ok=True)
    path=directory/'Grid.step'
    root.save(str(path),exportType='STEP',mode='default')
    shapes=cq.importers.importStep(str(path)).solids().vals()
    assert sum(r['solids'] for r in report.values())==len(shapes)
    assert all(s.isValid() for s in shapes)
    print(len(shapes),'valid solids',path)
    (BASE/'checks/layout.json').write_text(json.dumps(report,indent=1))
if __name__=='__main__':export()
