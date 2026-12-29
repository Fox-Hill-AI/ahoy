"""Local release checks for the nominal kit. Run from a complete Grid folder."""
from pathlib import Path
from html.parser import HTMLParser
from urllib.parse import urlsplit, unquote
from xml.etree import ElementTree as ET
from zipfile import ZipFile
from decimal import Decimal
import ast, csv, json, re
from PIL import Image
import pymupdf

ROOT=Path(__file__).resolve().parents[1]
def read(path):return path.read_text(encoding="utf-8-sig")
def report(name):return json.loads(read(ROOT/"checks"/(name+".json")))
def table(name):
    with (ROOT/name).open("r",encoding="utf-8-sig",newline="") as f:
        return list(csv.DictReader(f))

class Anchors(HTMLParser):
    def __init__(self):
        super().__init__()
        self.links=[]
    def handle_starttag(self,tag,attrs):
        if tag=="a" and "href" in dict(attrs):self.links.append(dict(attrs)["href"])

def documents():
    keep={}
    for title,total in [("Build",10),("Templates",6)]:
        path=ROOT/(title+".pdf")
        with pymupdf.open(path) as doc:
            assert len(doc)==total and not doc.is_repaired,title
            keep[path]=len(doc)
            for n,page in enumerate(doc,1):
                text=page.get_text()
                assert len(text)>75 and not re.search(r"[\x00-\x08\ufffd]", text),(title,n)
                for block in page.get_text("dict",flags=0)["blocks"]:
                    for line in block.get("lines",[]):
                        r=pymupdf.Rect(line["bbox"])
                        assert page.rect.contains(r),(title,n,r)
                if title=="Templates":
                    mm=72/25.4
                    bars=[d["rect"] for d in page.get_drawings() if
                        abs(d["rect"].width/mm-50)<.01 and
                        abs(d["rect"].height)<.01 and abs(d["rect"].y0/mm-260)<.01]
                    assert len(bars)==1 and "50 mm" in text,(title,n,bars)
            print(path.name,total,"pages checked")
    app=read(ROOT/"Grid.html")
    assert not re.search(r"___(?:PAYLOAD|CONFIG|FONT|LICENSE|JS)___",app)
    html=Anchors()
    html.feed(app)
    assert len(html.links)>=9
    links=[(ROOT/"Grid.html",url) for url in html.links]
    for name in ["README.md","Engineering.md","keypad/README.md","checks/README.md","src/README.md"]:
        md=ROOT/name
        links.extend((md,url) for url in re.findall(r"\]\(([^()\n]+)\)",read(md)))
    local=0
    for origin,url in links:
        u=urlsplit(url)
        if u.scheme in ("http","https"):continue
        target=(origin.parent/unquote(u.path)).resolve() if u.path else origin
        assert target.is_relative_to(ROOT) and target.exists(),(origin,url)
        child=ROOT
        for s in target.relative_to(ROOT).parts:
            assert s in {item.name for item in child.iterdir()},(origin,url,"case")
            child=child/s
        if u.fragment.startswith("page="):
            assert 1<=int(u.fragment[5:])<=keep[target],(origin,url)
        elif u.fragment and target.suffix==".md":
            headers=re.findall(r"^#+ (.*)$",read(target),re.M)
            assert u.fragment in [re.sub(r"[^\w -]","",h.lower()).replace(" ","-") for h in headers],url
        local+=1
    assert all(not urlsplit(url).scheme for url in html.links)
    print(local,"local links checked including guide page numbers")

def files():
    images=sorted((ROOT/"views").glob("*.png"))
    assert len(images)==10
    for image in images:
        with Image.open(image) as p:
            assert p.width>=1000 and p.height>=500,image
            p.verify()
    patterns=sorted((ROOT/"art").glob("*.svg"))
    assert len(patterns)==8
    for path in patterns:
        svg=ET.parse(path).getroot()
        assert svg.get("width").endswith("mm") and svg.get("height").endswith("mm")
    for directory in ("src","keypad"):
        for p in (ROOT/directory).rglob("*.py"):
            ast.parse(read(p),filename=p.name)
    for p in ("LICENSE","TRADEMARKS.md","Figtree-OFL.txt","keypad/lib/adafruit_hid/LICENSE"):
        assert len(read(ROOT/p))>250,p
    print(len(images),"views,",len(patterns),"patterns, Python sources and notices checked")

def geometry():
    asm=report("assembly")
    solid=report("geometry")
    assert len(solid)==22 and all(x["watertight"] and x["solids"]==1 for x in solid.values())
    assert len(list((ROOT/"print").rglob("*.stl")))==22
    assert len(list((ROOT/"cad").rglob("*.step")))==17
    assert len(asm["valid_step_cm3"])==16 and not asm["grid"]["unexpected_interferences_mm3"]
    assert sum(i["solids"] for i in report("layout").values())==158
    plates=sorted((ROOT/"print").rglob("*.3mf"))
    assert len(plates)==11
    for plate in plates:
        with ZipFile(plate) as z:
            assert z.testzip() is None
            model=ET.fromstring(z.read("3D/3dmodel.model"))
        assert model.get("unit")=="millimeter"
        objects={o.get("id"):o.get("name") for o in model.findall(".//{*}object")}
        referenced=[item.get("objectid") for item in model.findall(".//{*}item")]
        assert sorted(objects)==sorted(referenced)
        assert len(objects)==asm["print_file_bodies"][plate.stem]
        assert set(objects.values())<=set(solid)
    jobs=report("slices")["parts"]
    assert len(jobs)==28 and not any(i["diagnostics"] for i in jobs.values())
    assert jobs["shell"]["switch_lip_top_mm"]==[1.5]*14
    assert list(jobs["all_14"]["first_legend_fill_layer_top_mm"].values())==[.75]*14
    assert len(report("browser")["viewports"])==7
    pins=table("keypad/Pins.csv")
    assert len(pins)==14 and len({i["Linux evdev"] for i in pins})==14
    assert [i["Pico GPIO"] for i in pins]==["GP"+str(j) for j in range(2,16)]
    parts=table("Parts.csv")
    plan=table("Print-map.csv")
    for row in plan:
        part=ROOT/row["Print file"]
        assert part.is_file() and jobs[part.stem]["grams"]==float(row["PETG g"]),row
        assert jobs[part.stem]["layer_mm"]==float(row["Layer mm"])
    for which in ("Printed","Clear"):
        column=which+" USD"
        weight=sum(Decimal(i["PETG g"])*int(i["Use for "+which.lower()+" caps"]) for i in plan)
        subtotal=sum(Decimal(i[column]) for i in parts[:-1])
        assert Decimal(parts[-1][column])==subtotal
        assert Decimal(parts[-2][column])==round(weight*Decimal(".02"),2)
        print(which,weight,"g, estimated USD",subtotal)
    print(len(plates),"plates,",len(jobs),"slice records and",len(pins),"pin assignments checked")

if __name__=="__main__":
    if not __debug__:raise RuntimeError("Run with assertions enabled")
    documents()
    files()
    geometry()
