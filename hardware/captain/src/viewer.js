import * as T from "three"
import {crewStudio} from "./crew.js"
const onCrew=crewStudio()
import {toCreasedNormals} from "three/addons/utils/BufferGeometryUtils.js"
const $=s=>document.querySelector(s), all=s=>Array.from(document.querySelectorAll(s))
const labels={
  paper:["Your people on the keys","Clear snap-top caps take a paper label. Our sheet has nine crew symbols plus blanks for your own art. Purchased parts are size references."],
  film:["Seven wires, twelve keys","This $3.95 adhesive keypad needs its own plate and the simple face. Hold # to hang up. The pad art is illustrative. The receiver rests on passive seats."],
  printed:["Make your own caps","Print the three test sockets first. Pick a fit and paint the recessed numbers. The dimple under 5 helps you find your way by touch."],
  whole:["Who gets key 1?", "Pick a crew member for each number from 1 to 9. Tap a key to learn what it does."],
  lift:["Hello, Captain!", "The button under the star end springs up. The Pico can send Enter on lift and Backspace on return. Enable this after testing."],
  open:["Two computers", "The little Pico listens to the keys. The bigger Pi runs Ahoy. Pick a board to see what it does."],
  apart:["Where does a voice go?", "Find the sound board above the Pi. Then look for the small round speaker inside the receiver."],
  base:["Hull","Four posts locate the Pi. Four smaller posts hold the Pico. The open slots under the boards let air in."],
  pi:["Raspberry Pi 3B","The phone and its server can run on this one computer. An old phone or laptop can join without a kit."],
  pico:["Raspberry Pi Pico","Each switch connects an input to ground. The little board sends the corresponding USB key to the Pi."],
  hat:["Two ears, three lights","The ReSpeaker HAT hears you through both eye holes. Its three LEDs shine through the smile."],
  face:["The mask","The eye holes pass sound. The smile shows the lights. Cut the eye holes out of your sticker before applying it."],
  pad:["Switch plate","Twelve square cutouts hold the switches. Four screws let you replace the entire plate with a membrane keypad."],
  switch:["Mechanical switch","A press closes two metal contacts. The Pico reads the switch, just like a computer keyboard."],
  side:["Extra switches","These three switches answer, end and sense the receiver. They plug into the Pico circuit, away from the Pi header."],
  seat:["Cradle","The ledges carry the receiver’s weight. Test the right switch for a clean click without hitting its hard stop."],
  covers:["Two ends","The grille covers the driver. Keep it off ears until sound levels have been measured. The star end sits over the hook switch."],
  driver:["28 mm earpiece","This 32-ohm driver uses one headphone channel. Check sound levels on the bench before anyone listens."],
  receiver:["Pick up the hat","The end with five slots houses the driver. Talk near the base. Tap the receiver to lift or replace it."],
  star:["★   Messages","The Pico sends keypad multiply. Ahoy uses it to play your messages."],
  0:["0   Grown-ups","Calls the grown-ups set up in your home. Ahoy alone cannot call 911."],
  hash:["#   Hash","The Pico sends keypad slash. Ahoy translates that into the hash key. On the membrane version hold for one second to hang up."],
  call:["Answer","Enter gives you a dial tone or answers a ringing call. After dialing, it asks Ahoy to call right away."],
  end:["Hang up","One press sends Backspace to end the call. This still works if you leave the hook switch disabled."]
}
const palettes={
  reef:{deck:'123e57',base:'16354e',shell:'33cbb9',red:'ff5237',seat:'ab3731',lip:'ffbd37',wall:'#abece4',ink:'112842'},
  sunrise:{deck:'37253e',base:'422643',shell:'ffb32a',red:'fb3828',seat:'ae2430',lip:'ffbd58',wall:'#ffc9ae',ink:'29172e'},
  moon:{deck:'312562',base:'302348',shell:'b49afe',red:'4856ee',seat:'43368a',lip:'ff9481',wall:'#d9d3ff',ink:'241756'}
}
const pos={base:0,pi:45,pico:45,hat:81,face:163,pad:197,switch:221,side:183,keys:256,seat:206,covers:264,driver:298,receiver:325}
const info=t=>{$('#part').textContent=t[0];$('#desc').textContent=t[1]}
const drag=$('#view'), loader=$('#load'), pick=new T.Raycaster(), pointer=new T.Vector2()
async function build(){
const response=new Response(new Blob([Uint8Array.from(atob("___DATA___"),x=>x.charCodeAt(0))]).stream().pipeThrough(new DecompressionStream('gzip')))
const parts=await response.json()
const scene=new T.Scene(),camera=new T.OrthographicCamera(-160,160,160,-160,.1,2400)
const gl=new T.WebGLRenderer({canvas:drag,antialias:true,alpha:true,preserveDrawingBuffer:true})
gl.setPixelRatio(Math.min(devicePixelRatio,2))
gl.shadowMap.enabled=true
gl.shadowMap.type=T.PCFShadowMap
const fill=new T.HemisphereLight(0xfffcf8,0xf3e4fe,1.85)
fill.position.set(0,0,1)
scene.add(fill)
const light=new T.DirectionalLight(0xfff9ec,2.28)
light.position.set(-240,-360,660)
light.castShadow=true
light.shadow.mapSize.set(2048,2048)
Object.assign(light.shadow.camera,{left:-310,right:310,bottom:-310,top:310,near:1,far:1400})
light.shadow.normalBias=.22
light.shadow.bias=-.00011
light.shadow.radius=5
scene.add(light)
const edge=new T.DirectionalLight(0xcdf0ff,1.32)
edge.position.set(240,210,180)
scene.add(edge)
const floor=new T.Mesh(new T.PlaneGeometry(1400,1400),new T.ShadowMaterial({opacity:.13,transparent:true}))
floor.position.z=-4.1;floor.receiveShadow=true;scene.add(floor)
let variant='printed',mode='whole',palette='reef',az=.37,el=1.08,zoom=1,span=295,z=38,start,active='',pressed=0,raf=0,last=0
const objects=[]
let keyNames=['Sun','Moon','Heart','Fish','Anchor','Bolt','Flower','Star','Mountains']
let customArt=false
for(const r of parts){
  let geo=new T.BufferGeometry()
  geo.setAttribute('position',new T.Float32BufferAttribute(r.v,3))
  geo.setIndex(r.t)
  geo=toCreasedNormals(geo,Math.PI*.19)
  const mat=new T.MeshStandardMaterial({roughness:.46,metalness:r.color==='metal'?.42:0})
  const obj=new T.Mesh(geo,mat)
  obj.castShadow=obj.receiveShadow=true
  obj.name=r.name
  obj.userData={l:r.layer,c:r.color,v:r.variant,k:r.key||(r.name==='dot'?'5':/^(?:key|legend)_/.test(r.name)?r.name.split('_')[1]:'')}
  objects.push(obj);scene.add(obj)
}
function tint(p){
  palette=p
  const colors={plastic:'eee5d2',mint:'70e2c5',gold:'ffb51b',green:'008573',cream:'fff4d9',lilac:'c9a4ff',pink:'ff735c',black:'2a2130',metal:'aaa9ab',pcb:'217555',turq:'046257',brass:'dea336',light:'39ef86',...palettes[p]}
  document.documentElement.style.setProperty('--sea',colors.wall)
  for(const btn of all('[data-palette]')){
    const on=btn.dataset.palette===p
    btn.setAttribute('aria-pressed',on)
    if(on)$('#color').textContent=btn.getAttribute('aria-label')
  }
  for(const obj of objects){
    if(obj.name.startsWith('design_'))continue
    obj.material.color.set('#'+(obj.name==='key_end'?'fa4634':colors[obj.userData.c]))
    if(obj.name.startsWith('led'))obj.material.emissive.set('#35df77')
  }
  invalidate()
}
const less=matchMedia('(prefers-reduced-motion: reduce)').matches
function reset(){
  zoom=1;az=mode==='open'?.28:.37;el=mode==='apart'?.38:mode==='open'?1.22:1.06
  invalidate()
}
function change(m){
  mode=m;reset()
  for(const btn of all('[data-mode]'))btn.setAttribute('aria-pressed',btn.dataset.mode===m)
  if(variant==='film'&&m==='lift')info(['Lift the receiver','The simple seats have no hook switch. Answer a call with a digit. Hold # for one second to hang up.'])
  else info(m==='whole'&&variant!=='printed'?labels[variant]:labels[mode])
  $('#size').textContent={whole:'166 × 196 mm base',lift:'134 mm cup spacing',open:'Pi 3B + 2-Mics V2',apart:variant==='printed'?'23 printed parts':'Assembly view'}[m]
}
function invalidate(){if(!raf)raf=requestAnimationFrame(draw)}
function draw(now){
  raf=0
  let go=false
  const a=less?1:1-Math.exp(-Math.min(35,now-(last||now-25))/85)
  last=now
  const mix=(v,t)=>{if(Math.abs(v-t)<.09)return t;go=true;return v+(t-v)*a}
  const w=drag.clientWidth,h=drag.clientHeight
  if (Math.floor(w*gl.getPixelRatio())!==drag.width||Math.floor(h*gl.getPixelRatio())!==drag.height) gl.setSize(w,h,false)
  for(const obj of objects){
    let {l,k,v}=obj.userData
    let hide=(customArt&&/^art_[1-9]$/.test(obj.name))||(v&&v!==variant)||(!v&&variant==='paper'&&l==='keys'&&!['call','end'].includes(k))||
      (!v&&variant==='film'&&(['02_face','03_switchboard','hook_button'].includes(obj.name)||['switch','side','keys'].includes(l)))
    obj.visible=!hide&&(mode!=='open'||['pi','hat','pico','base'].includes(l))
    let dz=mode==='apart'?pos[l]+(obj.name==='hook_button'?21:0):mode==='lift'?(['receiver','driver','covers'].includes(l)?55:obj.name==='hook_button'?2.8:0):0
    if(active&&active===k&&pressed>now){dz-=variant==='film'?0.05:3.4;go=true}
    obj.position.z=mix(obj.position.z,dz)
  }
  z=mix(z,mode==='apart'?210:mode==='lift'?65:mode==='open'?13:39)
  let size=mode==='apart'?Math.max(315,530*w/h):Math.max(281,(mode==='lift'?315:286)*w/h)
  span=mix(span,size/zoom)
  let p=new T.Vector3(0,99,z)
  camera.up.set(0,0,1)
  camera.position.copy(p).addScaledVector(new T.Vector3(Math.cos(el)*Math.sin(az),-Math.cos(el)*Math.cos(az),Math.sin(el)),900)
  camera.lookAt(p)
  Object.assign(camera,{left:-span/2,right:span/2,top:span*h/w/2,bottom:-span*h/w/2})
  camera.updateProjectionMatrix()
  floor.visible=el>.05&&mode!=='apart'
  gl.render(scene,camera)
  if(go)invalidate()
}
function key(k){
  if(mode==='open')change('whole')
  active=k;pressed=performance.now()+220
  if(variant==='paper'&&/^[1-9]$/.test(k))return info([k+'   '+keyNames[k-1],'Give this symbol to someone on your crew. Or draw your own and slide the paper under a clear cap.']),invalidate()
  info(labels[k]||[k+'   Crew key','One press calls person '+k+' in the crew. The grown-up sets the order in the Helm. While ringing, a number also answers.'])
  invalidate()
}
function tap(e){
  const rect=drag.getBoundingClientRect()
  pointer.set((e.clientX-rect.left)*2/rect.width-1,1-(e.clientY-rect.top)*2/rect.height)
  pick.setFromCamera(pointer,camera)
  const found=pick.intersectObjects(objects.filter(o=>o.visible),false)[0]
  if(!found)return
  const {l,k}=found.object.userData
  if(k)return key(k)
  if(['receiver','covers'].includes(l)&&['whole','lift'].includes(mode)){change(mode==='lift'?'whole':'lift');return}
  info(labels[l])
}
function tilt(v){el=T.MathUtils.clamp(v,-1.53,1.564);invalidate()}
function scale(f){zoom=T.MathUtils.clamp(zoom*f,.55,3);invalidate()}
drag.onpointerdown=e=>{start=[e.clientX,e.clientY,az,el];drag.setPointerCapture(e.pointerId)}
drag.onpointermove=e=>{if(!start)return;az=start[2]-(e.clientX-start[0])*.009;tilt(start[3]+(e.clientY-start[1])*.008)}
drag.onpointerup=e=>{if(start&&Math.hypot(e.clientX-start[0],e.clientY-start[1])<5)tap(e);start=null}
drag.onpointercancel=()=>start=null
drag.onwheel=e=>{e.preventDefault();scale(Math.exp(-e.deltaY*.001))}
drag.onkeydown=e=>{
  let k=e.key
  if(/^[0-9*#]$/.test(k))key(k==='*'?'star':k==='#'?'hash':k)
  else if(k==='ArrowUp'||k==='ArrowDown')tilt(el+(k==='ArrowUp'?.1:-.1))
  else if(k==='ArrowLeft'||k==='ArrowRight'){az+=k==='ArrowRight'?.13:-.13;invalidate()}
  else if(k==='+'||k==='-')scale(k==='+'?1.18:1/1.18)
  else return
  e.preventDefault()
}
$('#caps').onchange=e=>{variant=e.target.value;change('whole');info(labels[variant])}
for(const btn of all('[data-palette]'))btn.onclick=()=>tint(btn.dataset.palette)
for(const btn of all('[data-mode]'))btn.onclick=()=>change(btn.dataset.mode)
$('#in').onclick=()=>scale(1.24);$('#out').onclick=()=>scale(1/1.24);$('#reset').onclick=()=>change('whole')
new ResizeObserver(invalidate).observe(drag)
let generation=0
onCrew((images,names)=>{
  keyNames=names
  variant=$('#caps').value='paper'
  change('whole')
  zoom=1.21;az=.07;el=1.24
  info(['Your crew is on board','Use Print keys & cards in the designer to save your labels. This model does not change the contact order in the Helm.'])
  if(!images)return
  customArt=true
  const gen=++generation
  images.forEach((svg,i)=>{
    const img=new Image()
    img.onload=()=>{
      if(gen!==generation)return
      const tex=new T.Texture(img)
      tex.colorSpace=T.SRGBColorSpace;tex.needsUpdate=true
      let obj=objects.find(o=>o.name==='design_'+(i+1))
      if(!obj){
        const plane=new T.PlaneGeometry(12.98,12.98)
        plane.translate((i%3-1)*23,92.5-23*Math.floor(i/3),59.965)
        obj=new T.Mesh(plane,new T.MeshBasicMaterial({map:tex}))
        obj.name='design_'+(i+1)
        obj.userData={l:'keys',v:'paper',k:String(i+1)}
        objects.push(obj);scene.add(obj)
      }else{
        obj.material.map.dispose()
        obj.material.map=tex
        obj.material.needsUpdate=true
      }
      invalidate()
    }
    img.src='data:image/svg+xml;charset=utf-8,'+encodeURIComponent(svg)
  })
})
tint('reef')
loader.hidden=true
}
build().catch(e=>{console.error(e);loader.innerHTML='This browser needs WebGL 2 and gzip support.<br><a href="Build-book.pdf">See the illustrated build book</a>'})
