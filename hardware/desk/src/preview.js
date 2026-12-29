import * as T from 'three'
import {toCreasedNormals} from 'three/addons/utils/BufferGeometryUtils.js'
const $=s=>document.querySelector(s),all=s=>[...document.querySelectorAll(s)]
const devices={
 band:{name:'Band',tone:'Chalk',center:[68.5,22],wh:'157 × 92',intro:'One button and room for three favorite names. The Pi and speaker tuck underneath.'},
 orbit:{name:'Orbit',tone:'Night',center:[43,8],wh:'Ø156',intro:'A round speaker for a nightstand. The lime paddle handles every call. The dial marks are a decal.'},
 grid_mx:{name:'Grid',tone:'Iris',center:[68,-18.5],wh:'156 × 173',intro:'Twelve mechanical keys in the shell. Print the caps or fit full-height MX caps with clear tops.'},
 grid_film:{name:'Grid',tone:'Iris',center:[68,-18.5],wh:'156 × 173',intro:'A thin stick-on pad with seven wires. A hidden Pico sends the numbers over a short USB lead.'}
}
const layers={
 shell:['Body','The call paddle bends down onto K1, the switch on the sound board. Press the end with the receiver mark.'],
 pi:['Pi 3 Model B','Runs Ahoy. Set up Wi-Fi first and fit the microSD card before closing the phone.'],
 hat:['ReSpeaker V2','Two microphones, one button and three LEDs. The speaker connects to J2.'],
 speaker:['Speaker','One 8 Ω box, four screws and a foam surround. Check its plug and hole spacing before fitting.'],
 keys:['Keypad','A Pico turns the 12 keys into ordinary USB keyboard events.'],
 switch:['Switches','Each mechanical key closes a pair of contacts. The Pico reads it as a number, star or hash.'],
 base:['Back','Print the two-millimeter guard or trace it onto insulating sheet. Fit the feet clear of the vents.'],
 pico:['Pico','Reads the keys. The small board connects to the Pi by USB.']
}
const hints={
 open:['Inside','The green board is the Pi. The black speaker faces down in this view. Select a part to see how it works.'],
 apart:['Exploded','Select any part to learn what it does. Drag to see the audio board between the Pi and the shell.'],
 raw:['As printed','One solid with a built-in paddle and grille. The colored graphics go on after printing.']
}
const sheet=$('#sheet'), canvas=$('#model'), inputs=all('.selectors input')
let source,gl,phone='band',pad='mx',tone='studio',mode='whole',parts=[],tags=[],scene,body,camera,floor,light,activeColors
let az,el,zoom,frame,drag,pressedAt=null,demo='idle',count=0,clockId=0,pending=0,liveKey='',holdId
const geomCache=new Map(),ray=new T.Raycaster()
const modelKey=()=>phone==='grid'?'grid_'+pad:phone
const nick=i=>inputs[i-1]?.value.trim().slice(0,5)||'Crew '+i
function meta(pair){
  const strong=document.createElement('strong')
  strong.textContent=pair[0]+'. '
  const div=document.createElement('div')
  div.append(strong,document.createTextNode(pair[1]))
  $('#details').replaceChildren(div)
}
function defaultMeta(){
  meta(hints[mode]||['First print','Use the shared 18.5 g fit plate to check the button and speaker before printing the shell.'])
}
function selected(attr,value){
  for(const el of all('[data-'+attr+']'))el.setAttribute('aria-pressed',el.dataset[attr]===value)
}
function start(){
  gl=new T.WebGLRenderer({canvas,antialias:true,alpha:true,powerPreference:'low-power'})
  gl.setPixelRatio(Math.min(devicePixelRatio,2))
  gl.shadowMap.enabled=true
  gl.shadowMap.type=T.PCFShadowMap
  scene=new T.Scene()
  body=new T.Group();scene.add(body)
  camera=new T.OrthographicCamera(-1,1,1,-1,.2,2200)
  camera.up.set(0,0,1)
  const ambient=new T.HemisphereLight(0xfffefb,0xe9eefb,1.68)
  ambient.position.set(0,0,1);scene.add(ambient)
  light=new T.DirectionalLight(0xfffaf1,1.99)
  light.position.set(-270,-320,680)
  light.castShadow=true
  light.shadow.mapSize.set(1536,1536)
  Object.assign(light.shadow.camera,{left:-244,right:244,top:244,bottom:-244,near:1,far:1330})
  light.shadow.normalBias=.18;light.shadow.bias=-.00012;light.shadow.radius=4
  const edge=new T.DirectionalLight(0xf4faff,1.06)
  edge.position.set(140,260,240)
  floor=new T.Mesh(new T.PlaneGeometry(2400,2400),new T.ShadowMaterial({opacity:.195,color:0x373f4a}))
  floor.receiveShadow=true
  scene.add(light,edge,floor)
  new ResizeObserver(invalidate).observe(canvas)
}
function geometry(id){
  if(!geomCache.has(id)){
    const [v,t]=source.geometry[id]
    let g=new T.BufferGeometry()
    g.setAttribute('position',new T.Float32BufferAttribute(v,3))
    g.setIndex(t)
    g=toCreasedNormals(g,Math.PI*.19)
    geomCache.set(id,g)
  }
  return geomCache.get(id)
}
function discard(){
  for(const mesh of parts.concat(tags)){
    if(mesh.material.map){mesh.material.map.dispose();mesh.geometry.dispose()}
    mesh.material.dispose()
  }
  body.clear();parts=[];tags=[]
}
function updatePhone(){
  resetDemo()
  discard()
  const name=modelKey(),opt=devices[name]
  $('#gridOptions').hidden=phone!=='grid'
  $('#shellLink').href='print/01_shell/'+name+'.3mf'
  $('#shellLink').title='Shell only. Add the matching back or trace a sheet.'
  selected('pad',pad);selected('phone',phone)
  $('#title').firstChild.nodeValue=opt.name
  $('#intro').textContent=opt.intro
  $('#spec').textContent=opt.wh+' mm  /  '+source.models[name].grams.toFixed(1)+' g shell'
  $('#legend').textContent=phone==='orbit'?'Print a desk card for Orbit. Only the Helm sets the actual order.':'Names stay on this page. Set the real numbers in the Helm.'
  const [x,y]=opt.center
  for(const r of source.models[name].items){
    const mat=new T.MeshStandardMaterial({roughness:.51,metalness:r.color==='metal'?.48:0})
    const o=new T.Mesh(geometry(r.geom),mat)
    o.name=r.name
    o.position.set(-x,-y,0)
    o.userData=r
    o.castShadow=o.receiveShadow=r.kind!=='paint'
    if(r.kind==='paint'){mat.polygonOffset=true;mat.polygonOffsetUnits=-1}
    parts.push(o);body.add(o)
  }
  if(phone!=='orbit')for(let i=0;i<3;i++){
    const wide=phone==='grid',w=wide?37:23.6,h=wide?8:8.6
    const o=new T.Mesh(new T.PlaneGeometry(w,h),new T.MeshBasicMaterial({transparent:true,depthWrite:false}))
    o.position.set((wide?114:13+i*26)-x,(wide?26.6-i*9.8:-7)-y,39.33)
    tags.push(o);body.add(o)
  }
  paint();setView('whole')
}
function paint(){
  const palette=source.models[modelKey()].styles
  const names={studio:devices[modelKey()].tone,carbon:'Carbon',tide:'Tide',haze:'Haze'}
  activeColors=palette[tone]
  for(const e of all('[data-color]')){
    const k=e.dataset.color
    e.title=names[k];e.setAttribute('aria-label',names[k])
    e.style.setProperty('--col','#'+palette[k].shell)
    e.style.setProperty('--accent','#'+palette[k].button)
  }
  selected('color',tone);$('#finish').textContent=names[tone]
  document.documentElement.style.setProperty('--back','#'+activeColors.wall)
  for(const o of parts){
    o.material.color.set('#'+activeColors[o.userData.color])
    if(o.userData.kind==='paint')o.material.roughness=.88
  }
  drawTags()
  refresh()
}
function drawTags(){
  for(const [i,o] of tags.entries()){
    const w=phone==='grid'?37:23.6,h=phone==='grid'?8:8.6
    const c=document.createElement('canvas')
    c.width=w*30;c.height=h*30
    const g=c.getContext('2d')
    g.scale(30,30);g.fillStyle='#'+activeColors.stripe
    g.beginPath();g.roundRect(0,0,w,h,1.35);g.fill()
    g.fillStyle='#'+activeColors.mark
    for(let n=0;n<=i;n++){g.beginPath();g.arc(3.1+2.06*n,h*.5,.72,0,2*Math.PI);g.fill()}
    g.save()
    g.scale(.1,.1)
    g.font='850 '+(phone==='grid'?43:39)+'px Figtree, sans-serif'
    g.textAlign='center';g.textBaseline='middle';g.fillStyle='#'+activeColors.paper
    g.fillText(nick(i+1).toUpperCase().slice(0,5),5*w+36,h*5+1,(w-10)*10)
    g.restore()
    const map=new T.CanvasTexture(c);map.colorSpace=T.SRGBColorSpace;map.anisotropy=4
    o.material.map?.dispose();o.material.map=map;o.material.needsUpdate=true
  }
  invalidate()
}
function setView(next){
  mode=next
  selected('mode',next);defaultMeta()
  const under=mode==='open'||mode==='apart'
  body.rotation.x=under?Math.PI:0
  body.position.z=under?39.2:0
  const gap={base:122,pi:68,hat:44,pico:52,speaker:45,keys:0,switch:0,shell:0}
  for(const o of parts){
    const {layer,kind}=o.userData
    o.visible=mode==='raw'?o.name==='shell':!(mode==='open'&&layer==='base')
    if(under&&kind==='paint')o.visible=false
    o.position.z=mode==='apart'?-gap[layer]:0
  }
  for(const o of tags)o.visible=mode==='whole'
  floor.position.z=under?(phone==='grid'&&pad==='mx'?-12.6:-1.58):(mode==='raw'?-.14:-6.1)
  floor.visible=mode!=='apart'
  home()
}
function home(){
  zoom=1
  az=mode==='open'?.16:mode==='apart'?.31:phone==='grid'?.23:.385
  el=mode==='open'?1.39:mode==='apart'?.48:1.08
  invalidate()
}
function invalidate(){if(!frame)frame=requestAnimationFrame(render)}
function render(){
  frame=0
  const w=canvas.clientWidth,h=canvas.clientHeight
  if(!w||!h||!gl)return
  if(Math.floor(w*gl.getPixelRatio())!==canvas.width||Math.floor(h*gl.getPixelRatio())!==canvas.height)gl.setSize(w,h,false)
  const isApart=mode==='apart'
  const [ww,hh]=isApart?(phone==='grid'?[250,288]:phone==='band'?[219,240]:[230,263]):
          phone==='band'?[214,158]:phone==='grid'?[231,232]:[198,196]
  const s=Math.max(ww/w,hh/Math.max(160,h-105))/zoom
  Object.assign(camera,{top:h*s/2,bottom:-h*s/2,left:-w*s/2,right:w*s/2})
  const z=isApart?81:mode==='open'?21:phone==='grid'&&pad==='mx'?21:15
  camera.position.set(Math.sin(az)*Math.cos(el)*580,-Math.cos(az)*Math.cos(el)*580,z+Math.sin(el)*580)
  camera.lookAt(0,0,z);camera.updateProjectionMatrix()
  gl.render(scene,camera)
}
function relativeZoom(k){zoom=Math.max(.64,Math.min(2.25,zoom*k));invalidate()}
function turn(dx,dy){
  az-=dx
  el=Math.max(.08,Math.min(1.57,el+dy))
  invalidate()
}
function stopTimers(){
  clearTimeout(clockId);clearTimeout(holdId);clearTimeout(pending)
  pending=clockId=holdId=0;pressedAt=null
}
function resetDemo(){
  stopTimers();count=0;demo='idle';liveKey=''
  refresh()
}
function showLights(n,color,index=-1){
  const active=Array.from({length:3},(_,i)=>index>=0?i===index:i<n)
  all('.lamps i').forEach((v,i)=>v.style.background=active[i]?color:'#536060')
  for(const o of parts){
    const found=o.name.match(/^(?:glow|LED)(\d)$/)
    if(!found)continue
    const lit=active[Number(found[1])]
    o.material.color.set(lit?color:'#234240')
    o.material.emissive.set(lit?color:0x000000)
    o.material.emissiveIntensity=.85
  }
  invalidate()
}
function refresh(){
  let title='Ready',msg='Tap once for '+nick(1)+', twice for '+nick(2)+', three times for '+nick(3)+'. Hold for messages.'
  let lamps=[1,'#29c679',1],press='Tap or hold',bell='Test a ring'
  switch(demo){
    case 'tapping':
      title=count+' '+(count===1?'tap':'taps')+' · '+nick(count)
      msg='Tap again within 0.8 seconds, or pause to call. Up to nine people.'
      lamps=[1+(count-1)%3,['#ffffeb','#ff9f27','#ff5e9b'][Math.floor((count-1)/3)]]
      break
    case 'out':
      title='Calling '+nick(count)
      msg='Tap now to end this simulated call.'
      lamps=[1,'#54bcff',0];press='Hang up';bell='Reset';break
    case 'ring':
      title=nick(2)+' is calling'
      msg='All three lights signal a ring. Tap the paddle to answer.'
      lamps=[3,'#56f18b'];press='Answer';bell='Dismiss';break
    case 'talk':
      title='Speaking with '+nick(count)
      msg='Green lights follow speech. Tap once to end the call.'
      lamps=[3,'#56f18b'];press='Hang up';bell='Reset';break
    case 'mail':
      title='Messages'
      msg='The paired phone plays your messages after a 1.2 second hold.'
      lamps=[1,'#54bcff',1];press='End playback';bell='Reset';break
    case 'key':
      title=liveKey==='0'?'Call a grown-up':liveKey==='#'?'Dial tone':'Key '+liveKey+' · '+nick(Number(liveKey))
      msg=liveKey==='0'?'The home configures this contact. Ahoy cannot call emergency services on its own.':'Preview of a Grid key. The actual Pi routes digits through Ahoy.'
      lamps=[1,'#54bcff',2];press='Hang up';bell='Reset';break
  }
  if(pressedAt!=null)lamps=[1,'#fffbea',0]
  $('#state').textContent=title;$('#hint').textContent=msg
  $('#ring').textContent=bell;$('#press span').textContent=press
  showLights(...lamps)
}
function pressDown(){
  if(pressedAt!=null)return
  clearTimeout(pending);pressedAt=performance.now()
  if(demo==='idle'||demo==='tapping')holdId=setTimeout(()=>{
    stopTimers();demo='mail';count=0;refresh()
  },1200)
  refresh()
}
function release(){
  if(pressedAt==null)return
  clearTimeout(holdId)
  const duration=performance.now()-pressedAt;pressedAt=null
  if(demo==='ring'){demo='talk';count=2}
  else if(demo!=='idle'&&demo!=='tapping')return resetDemo()
  else if(duration>=1200){demo='mail';count=0}
  else{
    count=Math.min(count+1,9);demo='tapping'
    pending=setTimeout(()=>{
      demo='out';refresh()
      clockId=setTimeout(()=>{demo='talk';refresh()},1350)
    },800)
  }
  refresh()
}
function key(k){
  stopTimers()
  if(demo==='ring'){count=2;demo='talk'}
  else if(k==='*'){demo='mail'}
  else{demo='key';liveKey=k}
  refresh()
}
function pick(e){
  const rect=canvas.getBoundingClientRect()
  ray.setFromCamera(new T.Vector2((e.clientX-rect.left)*2/rect.width-1,1-(e.clientY-rect.top)*2/rect.height),camera)
  const hit=ray.intersectObjects(parts.filter(o=>o.visible),false)[0]
  if(!hit)return
  const {object:o,point:q}=hit
  if(mode!=='whole'){meta(layers[o.userData.layer]);return}
  const [x0,y0]=devices[modelKey()].center,x=q.x+x0,y=q.y+y0
  if(Math.abs(x-70.5)<8&&y>3&&y<46&&q.z>37)return 'paddle'
  if(phone==='grid'&&o.userData.layer==='keys'){
    let col=Math.round((x-43)/(pad==='mx'?23:15.65))+1
    let row=Math.round(((pad==='mx'?-14.5:-20.975)-y)/(pad==='mx'?23:15.35))
    if(col>=0&&col<3&&row>=0&&row<4)return '123456789*0#'[row*3+col]
  }
}
function wire(){
  const each=(attr,fn)=>all('[data-'+attr+']').forEach(b=>b.addEventListener('click',()=>fn(b.dataset[attr])))
  each('phone',k=>{phone=k;updatePhone()})
  each('pad',k=>{pad=k;updatePhone()})
  each('mode',setView)
  each('color',k=>{tone=k;paint()})
  $('#ring').onclick=()=>{
    const prior=demo
    resetDemo()
    if(prior==='idle'||prior==='tapping'){demo='ring';refresh()}
  }
  const press=$('#press')
  press.onpointerdown=e=>{if(e.button===0){press.setPointerCapture(e.pointerId);pressDown()}}
  press.onpointerup=release;press.onpointercancel=resetDemo
  press.oncontextmenu=e=>e.preventDefault()
  press.onkeydown=e=>{if([' ','Enter'].includes(e.key)){e.preventDefault();if(!e.repeat)pressDown()}}
  press.onkeyup=e=>{if([' ','Enter'].includes(e.key)){e.preventDefault();release()}}
  press.onclick=e=>{if(e.detail===0&&!e.pointerType){pressDown();release()}}
  window.addEventListener('blur',()=>{if(pressedAt!=null)resetDemo();drag=null})
  $('#minus').onclick=()=>relativeZoom(1/1.16);$('#plus').onclick=()=>relativeZoom(1.16)
  $('#reset').onclick=()=>{home();defaultMeta();resetDemo()}
  canvas.onwheel=e=>{e.preventDefault();relativeZoom(Math.exp(-e.deltaY*.0013))}
  canvas.onpointerdown=e=>{
    if(!e.isPrimary||e.button!==0)return
    canvas.setPointerCapture(e.pointerId)
    const hit=pick(e)
    drag={x:e.clientX,y:e.clientY,sx:e.clientX,sy:e.clientY,hit}
    if(hit==='paddle')pressDown()
  }
  canvas.onpointermove=e=>{
    if(!drag||!e.isPrimary)return
    if(!drag.moved&&Math.hypot(e.clientX-drag.sx,e.clientY-drag.sy)>5){
      drag.moved=true
      if(drag.hit==='paddle')resetDemo()
    }
    if(drag.moved)turn((e.clientX-drag.x)*.011,(e.clientY-drag.y)*.009)
    drag.x=e.clientX;drag.y=e.clientY
  }
  canvas.onpointerup=e=>{
    if(!drag||!e.isPrimary)return
    if(!drag.moved&&drag.hit){
      if(drag.hit==='paddle')release()
      else key(drag.hit)
    }
    drag=null
  }
  canvas.onpointercancel=()=>{drag=null;resetDemo()}
  canvas.onkeydown=e=>{
    const actions={ArrowUp:()=>turn(0,.13),ArrowDown:()=>turn(0,-.13),ArrowLeft:()=>turn(.13,0),ArrowRight:()=>turn(-.13,0),Home:home,'+':()=>relativeZoom(1.12),'-':()=>relativeZoom(.88)}
    if(Object.hasOwn(actions,e.key)){e.preventDefault();actions[e.key]()}
  }
  inputs.forEach(input=>input.addEventListener('input',()=>{drawTags();refresh()}))
  $('#print').onclick=()=>{makeSheet();window.print()}
  window.addEventListener('beforeprint',makeSheet)
}
function makeSheet(){
  const safe=t=>t.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;')
  const strips=(w,h,n)=>{
    let body=''
    for(let i=1;i<=3;i++){
      let marks=''
      for(let j=0;j<i;j++)marks+='<circle cx="'+(3.05+j*2.14)+'" cy="'+(h/2)+'" r=".73" fill="#'+activeColors.mark+'"/>'
      const plain=nick(i).toUpperCase().slice(0,5),t=safe(plain)
      const ctx=document.createElement('canvas').getContext('2d')
      ctx.font='840 100px Figtree, sans-serif'
      const dim=Math.min(w===23.6?3.8:w===37?4.2:5,100*(w-11)/Math.max(1,ctx.measureText(plain).width))
      body+='<g transform="translate('+((i-1)*(w+2))+' 0)"><rect width="'+w+'" height="'+h+'" rx="1.25" fill="#'+activeColors.stripe+'"/>'+marks+
        '<text x="'+(w/2+3.87)+'" y="'+(h/2+.13)+'" font-size="'+dim+'" dominant-baseline="central" text-anchor="middle" fill="#'+activeColors.paper+'" font-weight="840">'+t+'</text></g>'
    }
    const width=w*3+4
    return '<svg width="'+width+'mm" height="'+h+'mm" viewBox="0 0 '+width+' '+h+'" xmlns="http://www.w3.org/2000/svg">'+body+'</svg>'
  }
  sheet.innerHTML='<div class="brand">ahoy<b>.</b></div><h1>My first three.</h1><p>Tap once, twice or three times. Pause to call. Tap once to answer or hang up.</p>'
  for(const [title,w,h] of [['Band  /  23.6 × 8.6 mm',23.6,8.6],['Grid  /  37 × 8 mm',37,8],['Orbit  /  desk card',42,14]]){
    sheet.innerHTML+='<h2>'+title+'</h2>'+strips(w,h)+strips(w,h)
  }
  sheet.innerHTML+='<p>Match the first three crew members in the Helm. Print in color at actual size with backgrounds enabled. Cut one sample. Keep all holes and the moving paddle clear.</p><div id="rule"></div>50 mm'
}
async function boot(){
  const compressed=Uint8Array.from(atob('___PAYLOAD___'),c=>c.charCodeAt(0))
  const stream=new Blob([compressed]).stream().pipeThrough(new DecompressionStream('gzip'))
  source=await new Response(stream).json()
  await document.fonts.ready
  start();wire();updatePhone()
  $('#loading').hidden=true
}
boot().catch(e=>{
  $('#loading').innerHTML='<div>Open in a current browser with WebGL 2 enabled.<br><a href="views/Desk.png">See all three designs</a> or <a href="Build.pdf">open the build guide</a>.</div>'
  console.error(e)
})
