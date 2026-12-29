const ns='http://www.w3.org/2000/svg'
function node(tag,attrs={},parent=null,content=null){
  const el=document.createElementNS(ns,tag)
  for(const [k,v] of Object.entries(attrs))el.setAttribute(k,String(v))
  if(content!==null)el.textContent=content
  if(parent)parent.append(el)
  return el
}
function line(parent,x,y,u,v,col='#2946be',w=.23){
  return node('path',{d:'M'+x+' '+y+' L'+u+' '+v,stroke:col,'stroke-width':w,fill:'none'},parent)
}
function label(parent,value,x,y,size,opts={}){
  return node('text',{x,y,'font-size':size,'font-family':'Fig, Arial, sans-serif','font-weight':780,
    'text-anchor':'middle',fill:'#182343',stroke:'none',...opts},parent,value)
}
function rectangle(parent,x,y,w,h,r,fill,stroke='none',weight=.18){
  return node('rect',{x,y,width:w,height:h,rx:r,fill,stroke,'stroke-width':weight},parent)
}
function dot(parent,x,y,r,fill){return node('circle',{cx:x,cy:y,r,fill},parent)}
function fitted(g,s,x,y,size,span){
  const t=label(g,s,x,y,size)
  if(s.length>=5){t.setAttribute('textLength',span);t.setAttribute('lengthAdjust','spacingAndGlyphs')}
  return t
}
export function page(names,keys,download=false){
  const svg=node('svg',{width:'178mm',height:'226mm',viewBox:'0 0 178 226',xmlns:ns})
  if(download){
    const font=document.querySelector('style').textContent.match(/@font-face\{[^}]*\}/)?.[0]
    if(font)node('style',{},svg,font)
  }
  const text=(s,x,y,size=3.7,wt=625)=>label(svg,s,x,y,size,{'text-anchor':'start','font-weight':wt})
  text('ahoy.',2,11,9,900);text('GRID    /    KEY LABELS',127,10,3.35,845)
  line(svg,2,15,175,15)
  text('My crew',2,29,8,870)
  text('Print at 100% with headers off. Measure this bar before cutting.',2,36,3.55)
  line(svg,125,32,175,32,'#162343',.42)
  for(let i=0;i<=5;i++)line(svg,125+i*10,29.9,125+i*10,34,'#162343',.23)
  label(svg,'50 mm',150,28.3,3.24)
  text('01   Printed caps',2,53,5.2,850)
  text('Cut just inside each outline. Stick one 14 × 3.6 mm strip below each number.',2,60,3.56)
  text('Spare set',95,53,4.1,820)
  for(const start of [3,96]){
    names.forEach((s,i)=>{
      const x=start+9+27*(i%3),y=69+8*Math.floor(i/3)
      label(svg,keys[i].k,x-1.9,y+2.85,3.1,{'text-anchor':'end',fill:'#334ebe'})
      rectangle(svg,x,y,14,3.6,.78,'#fff','#7081a0',.12)
      fitted(svg,s,x+7,y+2.83,2.92,11.9)
    })
  }
  text('02   Clear caps',2,112,5.2,850)
  text('Start with one paper insert. Try 11 mm or 12 mm, then trim to your actual window.',2,119,3.5)
  for(const [index,size] of [11,12].entries()){
    const sx=index?96:3
    text(size+' mm',sx,129,3.4,840)
    names.forEach((s,i)=>{
      const x=sx+5+23*(i%3),y=133+15.2*Math.floor(i/3)
      rectangle(svg,x,y,size,size,.55,'#fff','#7081a0',.12)
      label(svg,keys[i].k,x+size/2,y+size*.593,size*.60,{'font-weight':870})
      fitted(svg,s,x+size/2,y+size*.867,size*.201,size*.895)
    })
  }
  line(svg,2,202,175,202,'#ced5df')
  text('Match names 1–9 to the crew order in the Helm. The 0 key rings the grown-ups.',2,210,3.4)
  text('Star plays messages. Hash opens the dial tone. This sheet changes the labels only.',2,216,3.4)
  return svg
}
export function flatPhone(host,keys,names,p,leds,handler){
  const svg=node('svg',{viewBox:'0 0 153 148',role:'group','aria-label':'Ahoy Grid keypad'})
  rectangle(svg,0,3,153,144,20,'#'+p.base)
  rectangle(svg,0,0,153,144,20,'#'+p.shell)
  rectangle(svg,11,12,76,18,8.99,'#'+p.stripe)
  for(const x of [20,78])dot(svg,x,20,2.7,'#5e7098')
  for(const [i,v] of leds.entries())dot(svg,45.5+3.5*i,22.7,1.4,v||'#63727e')
  label(svg,'ahoy.',121.25,24,14,{'font-weight':900,'letter-spacing':-.5,fill:'#'+p.ink})
  label(svg,'G R I D',121.25,35,3.6,{fill:'#'+p.ink})
  ;[9,16,22,25,26,26,26,25,22,16,9].forEach((w,j)=>rectangle(svg,121.25-w/2,55.8+4.02*j,w,2.4,1.2,'#131b39'))
  for(const [{k,x,y:v},i] of keys.map((a,i)=>[a,i])){
    const y=144-v
    let g=node('g',{'data-k':k,role:'button',tabindex:0,'aria-label':k+(names[i]?' '+names[i]:'')},svg)
    if(i<12){
      const aux=i===9||i===11
      rectangle(g,x-10.2,y-10.2,20.4,20.4,4.9,'#'+(aux?p.aux:p.key))
      label(g,k,x,y+1,12,{fill:'#'+(aux?p.auxink:p.keyink)})
      rectangle(g,x-7,y+3.2,14,3.6,1.1,'#'+p.paper)
      fitted(g,names[i],x,y+6.05,3,12.2)
    }else{
      dot(g,x,y,11.85,'#'+p[k])
      node('path',{d:'M-7 2 Q0 -4 7 2 M-7 2l2 0 M5 2l2 0',stroke:'#'+(k==='call'?p.dark:p.ivory),'stroke-width':3.3,fill:'none',transform:'translate('+x+' '+y+') rotate('+(k==='call'?220:0)+')'},g)
    }
    g.onclick=()=>handler(k)
    g.onkeydown=e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();e.stopPropagation();handler(k)}}
  }
  host.replaceChildren(svg)
}
