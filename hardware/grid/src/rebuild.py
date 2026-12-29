"""Rebuild the nominal Grid files in the source tree and verify the result.
For custom dimensions use grid.py --out with a new directory instead.
"""
from pathlib import Path
import argparse,subprocess,sys,shutil,os
src=Path(__file__).resolve().parent
root=src.parent
def run(script,*args):
    print('>',script,*args,flush=True)
    subprocess.run([sys.executable,'-B',str(src/script),*map(str,args)],check=True,cwd=root)
if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('scratch',type=Path)
    parser.add_argument('--slicer',required=True,help='path to PrusaSlicer command-line executable')
    parser.add_argument('--modules',type=Path,default=root/'node_modules')
    parser.add_argument('--render',action='store_true',help='rebuild the included product views via bpy and Cycles')
    args=parser.parse_args()
    work=args.scratch.resolve()
    work.mkdir(exist_ok=True,parents=True)
    for rel in ['cad','views','art','checks','print']:
        (root/rel).mkdir(exist_ok=True)
    run('grid.py',work)
    run('hardware.py',work)
    run('verify.py',work)
    run('layout.py')
    run('slice.py',args.slicer)
    run('parts.py')
    run('pinmap.py')
    run('test_hid.py')
    run('badges.py',work)
    run('diagrams.py',work)
    run('pack.py',work,args.modules.resolve())
    if args.render:
        for mode,title,width,samples in [
         ('wave','Grid',1800,64),('sample','Fit',1000,40),('top','Top',1520,48),
         ('palette','Finishes',2200,52),('macro','Keys',1520,48),('open','Inside',1520,48),
         ('raw','Shell',1520,48),('rear','Rear',1520,48),('explode','Exploded',1560,56)]:
            run('studio.py',work,'grid',mode,width,samples)
            shutil.copyfile(work/('grid-'+mode+'.png'),root/'views'/(title+'.png'))
        run('deskshot.py',work,'grid','carbon',2200,88)
        shutil.copyfile(work/'grid-desk.png',root/'views/Carbon.png')
    run('book.py',work)
    print('Generated the nominal kit. Run test_preview.py separately with Chrome.',flush=True)
