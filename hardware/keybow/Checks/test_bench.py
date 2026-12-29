"""Run with Python, Playwright, PyMuPDF and local Chrome. Use a scratch directory."""
import sys, csv
from pathlib import Path
from playwright.sync_api import sync_playwright
import pymupdf

root=Path(__file__).resolve().parents[1]
out=Path(sys.argv[1]).absolute()
out.mkdir(exist_ok=True,parents=True)
codes=['Numpad'+str(x) for x in range(1,10)]+['NumpadMultiply','Numpad0','NumpadDivide','NumpadEnter','Backspace']
errors=[]
with sync_playwright() as pw:
    browser=pw.chromium.launch(channel='chrome')
    page=browser.new_page(viewport={'width':1320,'height':814})
    page.on('request',lambda r:errors.append(r.url) if r.url.startswith(('http:','https:')) else None)
    page.on('pageerror',lambda err: errors.append(str(err)))
    page.goto((root/'Bench.html').as_uri())
    page.evaluate('document.fonts.ready')
    page.screenshot(path=out/'preview.png',full_page=True)
    page.emulate_media(media='print')
    page.pdf(path=out/'Labels.pdf',format='Letter',print_background=True)
    page.emulate_media(media='screen')
    click=lambda s:page.locator(s).click()
    text=lambda s:page.locator(s).text_content()
    page.keyboard.press('Numpad5')
    page.keyboard.press('Numpad5')
    assert text('#count')=='1 of 14'
    click('#strict')
    page.keyboard.press('Numpad2')
    assert text('#count')=='0 of 14' and 'Expected Numpad1' in text('#detail')
    for i,c in enumerate(codes):
        page.keyboard.press(c)
        assert text('#count')==str(i+1)+' of 14',c
    assert text('#message')=='All 14 matched'
    click('#strict')
    for c in codes[:12]+['NumpadAdd','NumpadSubtract']: page.keyboard.press(c)
    assert text('#count')=='14 of 14'
    click('[data-tab="label"]')
    page.locator('#names input').first.fill('Avery')
    assert text('[data-key="1"] small')=='AVERY'
    page.emulate_media(media='print')
    page.pdf(path=out/'Custom.pdf',format='A4',print_background=True)
    page.emulate_media(media='screen')
    for w in [320,390,745,781,900,1040,1320]:
        page.set_viewport_size({'width':w,'height':805})
        for section in ['label','sound','check']:
            click('[data-tab="'+section+'"]')
            assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),(w,section)
        if w==390:page.screenshot(path=out/'mobile.png',full_page=True)
    assert not errors,errors
    browser.close()
for label in ('Labels','Custom'):
    with pymupdf.open(out/(label+'.pdf')) as doc:
        assert len(doc)==1,len(doc)
        pg=doc[0]
        pg.get_pixmap(matrix=pymupdf.Matrix(.98,.98)).save(out/(label+'.png'))
        assert '50 mm' in pg.get_text()
        assert pg.get_text().count('AVERY' if label=='Custom' else 'LIV')==2,pg.get_text()[:250]
        rects=[q['rect'] for q in pg.get_drawings()]
        stickers=[r for r in rects if abs(r.width*25.4/72-10)<.025 and abs(r.height*25.4/72-10)<.025]
        bars=[r for r in rects if abs(r.width*25.4/72-50)<.1]
        dims=lambda v:v*25.4/72
        for edge in (52,76):
            assert any(abs(dims(r.width)-edge)<.05 and abs(dims(r.height)-edge)<.05 for r in rects), edge
        print(label,len(stickers),'label outlines,',len(bars),'bars, 52 and 76 mm outlines')
        assert len(stickers)==32 and bars
print('Passed. 14 codes, mismatch, standard pad aliases, custom labels, seven widths and no network requests.')
