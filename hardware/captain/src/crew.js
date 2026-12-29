// A local insert maker. Points stay in memory. Output is vector art on US Letter.
const glyphs = JSON.parse("___GLYPHS___")
const $ = s=>document.getElementById(s)
const names=['Sun','Moon','Heart','Fish','Anchor','Bolt','Flower','Star','Mountains']
const colors=['#ffbd36','#bca6fa','#ff8c76','#67e4cd','#fff3d1']
const ink='#132f47'
const colorNames=['Mango','Lilac','Coral','Mint','Cream']
const keyColors=[0,1,2,3,4,0,2,1,3,3,0,1]
const presets = Array.from({length:12},(_,i)=>({color:keyColors[i],shape:i,strokes:[]}))
const undo=presets.map(()=>[])
const keyIds=Array.from('123456789*0#')
const drawPath=(d)=>'<path fill-rule="evenodd" fill="'+ink+'" d="'+d+'"/>'
function svg(i,paths=true){
  const {color,shape,strokes}=presets[i]
  return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 130 130" width="260" height="260" aria-hidden="true">'+
    '<rect width="130" height="130" fill="'+colors[color]+'"/>'+
    (shape>=0 ? drawPath(glyphs.sign[shape]):'')+
    (paths ? strokes.map(points=>'<polyline points="'+points.map(p=>p.join(',')).join(' ')+'" stroke="'+ink+'" fill="none" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"/>').join(''):'')+
    (i<9?'<rect x="3" y="3" width="30" height="35" rx="5" fill="'+colors[color]+'"/>'+drawPath(glyphs.num[i]):'')+
    '</svg>'
}
function sheet(){
  const grid=(size,count=12)=>'<div class="papergrid" style="--sq:'+size+'mm">'+keyIds.slice(0,count).map((k,i)=>svg(i)).join('')+'</div>'
  const sizes=[[11,'Small insert'],[13,'Large insert'],[15,'Sticker']]
  const card=()=>'<div class="papercard"><b>AHOY! &nbsp; MY CREW</b>'+grid(17,9)+'<small>✱ &nbsp;Messages &nbsp; &nbsp; 0 &nbsp;Grown-ups</small></div>'
  $('crewPrint').innerHTML='<div class="printtop"><b>AHOY! &nbsp; / &nbsp; CAPTAIN</b><span>100% &nbsp; / &nbsp; US LETTER</span></div>'+
  '<h2>Who’s on your crew?</h2><p>Print at actual size. Measure the line below. Let an adult cut a sample and try it before cutting the rest. Match each number to the crew order in the Helm.</p>'+
  '<div class="printrow">'+sizes.map(([n,t])=>'<section><strong>'+t+' &nbsp; / &nbsp; '+n+' mm</strong>'+grid(n)+'</section>').join('')+'</div>'+
  '<div class="printrow">'+card()+card()+'</div>'+
  '<div class="printtop"><b>Keep loose pieces away from young children.</b><div class="measure">50 mm</div></div>'
}
function makeButton(parent,label,content,click){
  const b=document.createElement('button')
  b.type='button';b.setAttribute('aria-label',label);b.title=label
  b.innerHTML=content;b.onclick=click;$(parent).appendChild(b)
  return b
}
export function crewStudio(){
  let active=0,stroke=null,dirty=false,live=null,waiting=false
  const modal=$('crewDialog'),board=$('writer')
  const keys=names.map((name,i)=>makeButton('keymap','Edit key '+(i+1),'',()=>{active=i;refresh()}))
  const paints=colors.map((color,i)=>makeButton('paints',colorNames[i],'<span style="background:'+color+'"></span>',()=>update(p=>p.color=i)))
  const symbols=names.map((name,i)=>makeButton('symbols',name,'<svg viewBox="13 13 116 116" aria-hidden="true">'+drawPath(glyphs.sign[i])+'</svg>',()=>update(p=>{p.shape=i;p.strokes=[]})))
  function remember(){
    const stack=undo[active]
    if(stack.length>=75)stack.shift()
    stack.push(structuredClone(presets[active]))
    dirty=true
  }
  function update(fn){remember();fn(presets[active]);refresh()}
  function redraw(){
    keys[active].innerHTML=board.innerHTML=svg(active)
  }
  function refresh(){
    const p=presets[active]
    $('keyname').textContent='Key '+(active+1)
    keys.forEach((b,i)=>{b.innerHTML=svg(i);b.setAttribute('aria-pressed',active===i)})
    paints.forEach((b,i)=>b.setAttribute('aria-pressed',p.color===i))
    symbols.forEach((b,i)=>b.setAttribute('aria-pressed',p.shape===i))
    $('undo').disabled=!undo[active].length
    redraw()
  }
  function point(e){
    const {left,top,width,height}=board.querySelector('svg').getBoundingClientRect()
    const coord=p=>Math.max(7,Math.min(123,Math.round(130*p)))
    return [coord((e.clientX-left)/width),coord((e.clientY-top)/height)]
  }
  board.onpointerdown=e=>{
    if(!e.isPrimary||e.button!==0)return
    e.preventDefault()
    remember()
    board.setPointerCapture(e.pointerId)
    const p=point(e)
    stroke=[p,p]
    presets[active].strokes.push(stroke)
    redraw()
  }
  board.onpointermove=e=>{
    if(!stroke||!board.hasPointerCapture(e.pointerId))return
    const xy=point(e)
    if(xy[0]!==stroke.at(-1)[0]||xy[1]!==stroke.at(-1)[1]){stroke.push(xy);redraw()}
  }
  board.onlostpointercapture=()=>{stroke=null;refresh()}
  $('blank').onclick=()=>update(p=>{p.shape=-1;p.strokes=[]})
  $('undo').onclick=()=>{if(undo[active].length){presets[active]=undo[active].pop();refresh();dirty=true}}
  function open(){
    if(!modal.open)modal.showModal()
    modal.scrollTop=0
    refresh()
  }
  function preview(){
    modal.close()
    if(!live){waiting=true;return}
    live(dirty?keys.map((_,i)=>svg(i)):null, presets.map(p=>p.strokes.length||p.shape<0?'Your drawing':names[p.shape]))
    dirty=false
    if(matchMedia('(max-width:850px)').matches)$('stage').scrollIntoView({block:'start'})
  }
  $('make').onclick=open
  $('closeCrew').onclick=()=>modal.close()
  $('preview').onclick=preview
  $('printkeys').onclick=()=>{
    sheet()
    modal.close()
    window.addEventListener('afterprint',open,{once:true})
    window.print()
  }
  window.addEventListener('beforeprint',()=>{if($('crewPrint').hasChildNodes()||modal.open)sheet()})
  window.addEventListener('hashchange',()=>{if(location.hash==='#crew')open()})
  if(location.hash==='#crew')open()
  return callback=>{live=callback;if(waiting)preview()}
}
