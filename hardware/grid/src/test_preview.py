from pathlib import Path
from playwright.sync_api import sync_playwright
import json,math,sys,xml.etree.ElementTree as ET
root=Path(__file__).resolve().parents[1]
stage=Path(sys.argv[1]).resolve()
stage.mkdir(exist_ok=True,parents=True)
results=dict(renderer='Chrome with software WebGL and flat fallback',checks=[],viewports=[])
keys='123456789*0#'
def test(name,ok=True):
    assert ok,name
    print(name,flush=True)
    results['checks'].append(name)
with sync_playwright() as pw:
    b=pw.chromium.launch(channel='chrome',headless=True,args=['--enable-unsafe-swiftshader','--use-angle=swiftshader'])
    page=b.new_page(viewport=dict(width=1376,height=842),reduced_motion='reduce')
    errors=[];external=[]
    def wire(p):
        p.on('pageerror',lambda e:errors.append(str(e)[:150]))
        p.on('console',lambda e:errors.append(e.text[:150]) if e.type=='error' else None)
        p.on('request',lambda r:external.append(r.url) if r.url.startswith(('http://','https://')) else None)
        p.goto((root/'Grid.html').as_uri())
        p.wait_for_selector('#loading',state='hidden',timeout=14000)
    wire(page)
    click=lambda q:page.locator(q).click(timeout=7500)
    def isstate(msg):
        page.wait_for_function('m=>document.querySelector("#state").textContent===m',arg=msg,timeout=5500)
    def get(s):return page.locator(s).text_content()
    test('3D phone loads locally',page.locator('#model').is_visible())
    frame=page.locator('#model').bounding_box()
    def point(i):
        x,y=([(27+j%3*23.5,93.75-j//3*25.5) for j in range(12)]+[(108,17.25),(134.5,17.25)])[i]
        a,e=.27,1.087
        scale=max(204/(frame['width']*.965),194/(frame['height']-125))
        x,y=x-76.5,y-72
        u=x*math.cos(a)+y*math.sin(a)
        v=(-x*math.sin(a)+y*math.cos(a))*math.sin(e)+31*math.cos(e)
        return (frame['x']+frame['width']/2+u/scale,frame['y']+frame['height']/2-v/scale)
    def pick(i):page.mouse.click(*point(i))
    for key in ('chalk','carbon','orchid','wave'):
        click('[data-tone="'+key+'"]')
        assert page.locator('[data-tone="'+key+'"]').get_attribute('aria-pressed')=='true'
    test('four finishes')
    for i,t in enumerate(['LIV','MAX','JAY','NANA','KAI','BEA','LEO','ZOE','SAM','Messages','Home','Dial tone','Dial tone']):
        click('#reset')
        pick(i)
        if t in ('Messages','Dial tone'):isstate(t)
        else:page.wait_for_function('m=>document.querySelector("#state").textContent.endsWith(m)',arg=' '+t,timeout=5000)
        pick(13);isstate('Call ended')
    test('ray cast on every key top including both call controls')
    click('#ring');isstate('MAX is calling')
    pick(13);isstate('MAX is calling')
    pick(12);isstate('Talking to MAX');pick(13);isstate('Call ended')
    click('#ring');pick(2);isstate('Talking to MAX')
    test('ring, red ignored, green or number answers, red ends')
    click('#reset');pick(11);pick(4);pick(1);pick(12);isstate('Talking to 52')
    test('practice dial and send')
    click('[data-tab="labels"]');pick(4)
    assert page.evaluate('document.activeElement.id')=='name5'
    page.locator('#name5').fill('Alex')
    with page.expect_download() as save:
        click('#save')
    save.value.save_as(stage/'crew.svg')
    svg=ET.parse(stage/'crew.svg').getroot()
    test('live name edits and standalone SVG',svg.get('width')=='178mm' and len([x for x in svg.iter() if x.text=='ALEX'])==4)
    page.emulate_media(media="print")
    page.pdf(path=stage/'custom.pdf',format='Letter',print_background=True)
    page.pdf(path=stage/'custom_a4.pdf',format='A4',print_background=True)
    page.emulate_media(media="screen")
    click('[data-tab="demo"]');pick(4);isstate('Talking to ALEX')
    test('edited name reaches demo')
    click('[data-tab="test"]');pick(5)
    assert get('#meter')=='0 of 14'
    for i in [1,1,2,3,4,5,6,7,8,9,'Multiply',0,'Divide','Enter']:
        page.keyboard.press('Numpad'+str(i))
    assert get('#meter')=='13 of 14',get('#meter')
    page.keyboard.press('Backspace')
    test('14 distinct keypad codes counted, repeated key and mouse ignored',get('#meter')=='14 of 14')
    click('#again');assert get('#meter')=='0 of 14'
    pick(4)
    test('on-screen pin lookup cannot pass a physical key','GP6 · pin 9' in get('#last') and get('#meter')=='0 of 14')
    page.keyboard.press('Numpad5')
    assert 'Numpad5 · GP6 · pin 9' in get('#last')
    click('#guide')
    assert get('#meter')=='0 of 14' and 'Press 1 · GP2 · pin 4' in get('#last')
    for num in [1,2,3,4]:
        page.keyboard.press('Numpad'+str(num))
    page.keyboard.press('Numpad6')
    assert get('#meter')=='4 of 14' and get('#received .next')=='5' and get('#received .error')=='6'
    test('guided test pauses on a mismatched code and explains both pins','Expected 5 (GP6 · pin 9). Got 6 (GP7 · pin 10)' in get('#last'))
    page.screenshot(path=stage/'ui-wiring.png')
    pick(4)
    assert get('#meter')=='4 of 14'
    for num in [5,6,7,8,9,'Multiply',0,'Divide','Enter']:
        page.keyboard.press('Numpad'+str(num))
    assert 'Press End · GP15 · pin 20' in get('#last')
    page.keyboard.press('Backspace')
    test('guided test verifies ordered 14 and recovers after a mismatch',get('#meter')=='14 of 14' and get('#last')=='All 14 matched in order.')
    click('#again');assert get('#received .next')=='1'
    click('#guide');assert get('#meter')=='0 of 14' and get('#guide')=='Check in order'
    for v in ('inside','apart','shell','phone'):
        click('[data-view="'+v+'"]')
        assert page.locator('[data-view="'+v+'"]').get_attribute('aria-pressed')=='true'
        if v=='inside':
            page.screenshot(path=stage/'ui-inside.png');page.mouse.click(frame['x']+frame['width']*.425,frame['y']+frame['height']*.65)
            assert 'Pi 3 Model B' in get('#readout'),get('#readout')
    test('all views and internal part identification')
    click('#plus');click('#minus')
    page.mouse.move(470,425);page.mouse.down();page.mouse.move(610,515,steps=4);page.mouse.up()
    click('#home');click('[data-tab="demo"]');pick(4);isstate('Talking to ALEX')
    test('camera reset restores key picking')
    for w,h in [(320,664),(390,844),(740,960),(866,748),(1024,700),(1260,720),(1536,960)]:
        page.set_viewport_size(dict(width=w,height=h))
        for k in ('test','labels','demo'):
            click('[data-tab="'+k+'"]')
            if k=='test':
                click('#guide')
                page.keyboard.press('NumpadEnter')
                assert 'Expected 1 (GP2 · pin 4). Got Call (GP14 · pin 19)' in get('#last')
                if w in (320,866): page.screenshot(path=stage/('bench-'+str(w)+'.png'),full_page=True)
            assert page.evaluate('document.documentElement.scrollWidth<=innerWidth && document.querySelector("footer").getBoundingClientRect().top>=document.querySelector(".panel").getBoundingClientRect().bottom'),(w,k)
            if k=='test':click('#guide')
        results['viewports'].append([w,h])
    test('three workbench modes fit seven viewport widths')
    flat=b.new_page(viewport={'width':1060,'height':810})
    flat.add_init_script("const f=HTMLCanvasElement.prototype.getContext;HTMLCanvasElement.prototype.getContext=function(t,...args){return t.startsWith('webgl')?null:f.call(this,t,...args)}")
    wire(flat)
    flat.locator('[data-k="4"]').click()
    test('no-WebGL fallback keypad',flat.locator('#state').text_content().endswith('NANA'))
    errors=[e for e in errors if 'Error creating WebGL context' not in e and 'THREE.WebGLRenderer' not in e]
    test('no outbound network requests',not external)
    print(errors[:2],flush=True)
    test('no unexpected script errors',not errors)
    b.close()
import pymupdf
for paper in ('custom','custom_a4'):
    f=pymupdf.open(stage/(paper+'.pdf'))
    assert len(f)==1
    bars=f[0].get_drawings()
    strips=[d for d in bars if abs(d['rect'].width*25.4/72-14)<.025 and abs(d['rect'].height*25.4/72-3.6)<.025]
    test(paper+' single page includes a pair of 12 labels at 14 x 3.6 mm',len(strips)==24 and f[0].get_text().count('ALEX')==4)
(root/'checks/browser.json').write_text(json.dumps(results,indent=2))
