import * as T from 'three'
import {toCreasedNormals} from 'three/addons/utils/BufferGeometryUtils.js'
const canvas=document.querySelector('#model')
let source,gl,scene,body,camera,light,floor,az=0,el=0,zoom=1,frame=0,mode='phone',parts=[],tags=[],kinds={}
const geomCache=new Map(),ray=new T.Raycaster()
function start(){
  gl=new T.WebGLRenderer({canvas,antialias:true,alpha:true,powerPreference:'low-power'})
  gl.setPixelRatio(Math.max(1.5,Math.min(devicePixelRatio,2)))
  gl.shadowMap.enabled=true
  gl.shadowMap.type=T.PCFShadowMap
  scene=new T.Scene()
  body=new T.Group();scene.add(body)
  camera=new T.OrthographicCamera(-1,1,1,-1,.2,2200)
  camera.up.set(0,0,1)
  const ambient=new T.HemisphereLight(0xfffefb,0xe9eefb,1.54)
  ambient.position.set(0,0,1);scene.add(ambient)
  light=new T.DirectionalLight(0xfffbf6,1.84)
  light.position.set(-220,-180,790)
  light.castShadow=true
  light.shadow.mapSize.set(2048,2048)
  Object.assign(light.shadow.camera,{left:-244,right:244,top:244,bottom:-244,near:1,far:1330})
  light.shadow.normalBias=.18;light.shadow.bias=-.00012;light.shadow.radius=4
  const edge=new T.DirectionalLight(0xf4faff,1.06)
  edge.position.set(140,260,240)
  floor=new T.Mesh(new T.PlaneGeometry(2400,2400),new T.ShadowMaterial({opacity:.16,color:0x373f4a}))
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

const waiters=new Map()
let color,phone
export function start3d(raw,device){
  source=raw;phone=device;start()
  for(const r of phone.items){
    const mat=new T.MeshStandardMaterial({roughness:.54,metalness:r.color==='metal'?.48:0})
    const o=new T.Mesh(geometry(r.geom),mat)
    o.name=r.name
    o.position.set(-76.5,-72,0)
    o.userData=r
    o.castShadow=o.receiveShadow=!['paint','detail'].includes(r.kind)
    if(r.kind==='paint'||r.kind==='detail'){
      mat.polygonOffset=true;mat.polygonOffsetUnits=-1
    }
    let key=phone.keys.find(k=>r.name.endsWith(k.name))
    if(r.name.startsWith('mark5_'))key=phone.keys[4]
    if(key)r.key=key.k
    if(!kinds[r.layer])kinds[r.layer]=[]
    kinds[r.layer].push(o)
    parts.push(o);body.add(o)
  }
  for(const item of phone.keys.slice(0,12)){
    const m=new T.MeshBasicMaterial({transparent:true,depthWrite:false,polygonOffset:true,polygonOffsetUnits:-3})
    const tag=new T.Mesh(new T.PlaneGeometry(13.9,3.55),m)
    tag.position.set(item.x-76.5,item.y-5-72,53.79)
    tag.userData={layer:'keys',key:item.k}
    tags.push(tag);body.add(tag)
  }
  view('phone')
}
export function recolor(p,names){
  color=p
  for(const o of parts){
    o.material.color.set('#'+color[o.userData.color])
    if(o.userData.kind==='paint')o.material.roughness=.88
  }
  writeNames(names)
}
export function writeNames(names){
  for(const [i,o] of tags.entries()){
    const text=names[i]
    if(o.userData.letter===text)continue
    const c=document.createElement('canvas')
    c.width=560;c.height=144
    const g=c.getContext('2d')
    g.font='850 112px Fig, sans-serif'
    g.fillStyle='#'+color.text
    g.textAlign='center';g.textBaseline='middle'
    if(text)g.fillText(text,280,76,492)
    const map=new T.CanvasTexture(c)
    map.colorSpace=T.SRGBColorSpace;map.anisotropy=8
    o.material.map?.dispose();o.material.map=map;o.material.needsUpdate=true
    o.userData.letter=text
  }
  invalidate()
}
export function highlight(layer){
  for(const o of parts){
    const r=o.userData
    if(r.color==='light')continue
    o.material.emissive.set(layer&&r.layer===layer?0x1d3e92:0x000000)
    o.material.emissiveIntensity=.46
  }
  invalidate()
}
export function shine(lamps){
  for(const o of parts){
    const found=o.name.match(/^(?:glow|LED)(\d)$/)
    if(!found)continue
    const v=lamps[Number(found[1])]
    o.material.color.set(v||'#223935')
    o.material.emissive.set(v||0x000000)
    o.material.emissiveIntensity=.82
  }
  invalidate()
}
export function view(next){
  mode=next
  const under=mode==='inside'
  body.rotation.x=under?Math.PI:0
  body.position.z=under?54:0
  const lift={base:0,pi:34,hat:54,pico:38,speaker:44,switch:185,keys:212,shell:144}
  for(const o of [...parts,...tags]){
    const {layer,kind}=o.userData
    o.visible=mode==='shell'?o.name==='shell':!(under&&layer==='base')
    if(under&&(kind==='paint'||layer==='keys'))o.visible=false
    if(!under&&(o.name==='Power_route'||kind==='route'&&mode==='apart'))o.visible=false
    if(tags.includes(o))o.visible=mode==='phone'||mode==='apart'
    const z=(mode==='apart'?lift[layer]:0)+(tags.includes(o)?53.79:0)
    o.position.z=o.userData.rest=z
    waiters.delete(o.userData.key)
  }
  floor.position.z=under?-.12:(mode==='shell'?-.13:-6.11)
  floor.visible=mode!=='apart'
  highlight(null)
  home()
}
export function home(){
  zoom=1
  az=mode==='inside'?0:mode==='apart'?.30:.27
  el=mode==='inside'?1.56:mode==='apart'?.415:mode==='shell'?.87:1.087
  invalidate()
}
function invalidate(){if(!frame)frame=requestAnimationFrame(render)}
function render(){
  frame=0
  const w=canvas.clientWidth,h=canvas.clientHeight
  if(!w||!h||!gl)return
  if(Math.floor(w*gl.getPixelRatio())!==canvas.width||Math.floor(h*gl.getPixelRatio())!==canvas.height)gl.setSize(w,h,false)
  const exploded=mode==='apart'
  const W=exploded?226:mode==='inside'?174:204
  const H=exploded?344:mode==='inside'?178:194
  const s=Math.max(W/(w*.965),H/Math.max(120,h-(w<510?88:125)))/zoom
  Object.assign(camera,{top:h*s/2,bottom:-h*s/2,left:-w*s/2,right:w*s/2})
  const z=exploded?132:mode==='inside'?22:23
  camera.position.set(Math.sin(az)*Math.cos(el)*580,-Math.cos(az)*Math.cos(el)*580,z+Math.sin(el)*580)
  camera.lookAt(0,0,z);camera.updateProjectionMatrix()
  gl.render(scene,camera)
}
export function rescale(k){zoom=Math.max(.74,Math.min(2.45,zoom*k));invalidate()}
export function turn(dx,dy){
  az-=dx
  el=Math.max(mode==='apart'?-.3:.045,Math.min(1.569,el+dy))
  invalidate()
}
export function hit(e){
  if(!gl)return
  if(frame){cancelAnimationFrame(frame);render()}
  const r=canvas.getBoundingClientRect()
  ray.setFromCamera(new T.Vector2((e.clientX-r.left)*2/r.width-1,1-(e.clientY-r.top)*2/r.height),camera)
  const hit=ray.intersectObjects(parts.filter(o=>o.visible),false)[0]
  if(!hit)return
  return hit.object.userData
}
export function depress(k){
  if(mode!=='phone')return
  const targets=[...parts,...tags].filter(o=>o.userData.key===k&&
    (o.userData.layer==='keys'||o.name?.startsWith('slider_')||o.name?.startsWith('guard_')))
  if(!targets.length)return
  for(const o of targets)o.position.z=o.userData.rest-3.6
  const id=window.setTimeout(()=>{
    if(waiters.get(k)!==id)return
    for(const o of targets)o.position.z=o.userData.rest
    waiters.delete(k)
    invalidate()
  },155)
  waiters.set(k,id);invalidate()
}
export function wire(pick){
  let drag=null
  canvas.addEventListener('pointerdown',e=>{
    if(e.button!==0||!e.isPrimary)return
    drag={x:e.clientX,y:e.clientY,a:e.clientX,b:e.clientY,moved:false}
    canvas.setPointerCapture(e.pointerId)
  })
  canvas.addEventListener('pointermove',e=>{
    if(!e.isPrimary)return
    if(!drag){
      if(e.pointerType==='mouse')canvas.style.cursor=hit(e)?.key||mode!=='phone'?'pointer':'grab'
      return
    }
    if(Math.hypot(e.clientX-drag.a,e.clientY-drag.b)>5)drag.moved=true
    if(drag.moved){
      canvas.style.cursor='grabbing'
      turn(.008*(e.clientX-drag.x),.008*(e.clientY-drag.y))
      drag.x=e.clientX;drag.y=e.clientY
    }
  })
  canvas.addEventListener('pointerup',e=>{
    if(!drag||!e.isPrimary)return
    const stopped=drag.moved;drag=null;canvas.style.cursor='grab'
    if(!stopped){const item=hit(e);if(item)pick(item)}
  })
  canvas.addEventListener('lostpointercapture',()=>drag=null)
  canvas.addEventListener('pointercancel',()=>drag=null)
  canvas.addEventListener('wheel',e=>{
    e.preventDefault()
    rescale(Math.exp(-Math.max(-135,Math.min(135,e.deltaY))*.00145))
  },{passive:false})
  canvas.addEventListener('keydown',e=>{
    const turns={ArrowLeft:[-.12,0],ArrowRight:[.12,0],ArrowUp:[0,.12],ArrowDown:[0,-.12]}
    if(e.key in turns){e.preventDefault();turn(...turns[e.key])}
    else if(e.key==='Home')home()
    else if(e.key==='+'||e.key==='-')rescale(e.key==='+'?1.12:.89)
  })
}
