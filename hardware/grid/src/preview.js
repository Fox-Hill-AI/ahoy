import * as scene from './scene.js'
import {page,flatPhone} from './labels.js'
const $=s=>document.querySelector(s),all=s=>[...document.querySelectorAll(s)]
const config=JSON.parse(atob('___CONFIG___'))
const {keys,styles,labels:examples}=config
const count=new Set()
let guided=false
const freeHint=$('#testHint').textContent
const pinLabel=i=>'GP'+(i+2)+' · pin '+keys[i].pin
const keyAt=i=>keyText(keys[i].k)
const nextKey=()=>count.size===14?'All 14 matched in order.':'Press '+keyAt(count.size)+' · '+pinLabel(count.size)+'.'
const legends={
  shell:['One shell','The switch clips, speaker grille, mic channels and screw posts all print as one solid.'],
  keys:['Keycaps','Pull one cap straight up to change it. The two dots mark 5.'],
  switch:['Mechanical switches','Each switch closes a circuit to ground. A Pico reads all fourteen.'],
  pico:['Pico','Sends the keys over the blue USB lead to a lower port on the Pi.'],
  pi:['Pi 3 Model B','Runs Ahoy and connects to Wi-Fi. The only lead leaving the case supplies power.'],
  hat:['ReSpeaker V2','Two microphones and three signal lights sit above the keypad. J2 feeds the speaker.'],
  speaker:['Enclosed speaker','Four screws hold the 8 ohm speaker against a foam surround. The orange line is a cable route.'],
  base:['Back cover','Four screws open the phone. Four rubber feet lift the vents off the desk.']
}
const modes={
  inside:['Inside','Select a part to see what it does. Colored paths show the audio and USB leads. Key wiring is in the guide.'],
  shell:['Shell','One 153 × 144 mm print with 14 switch openings. Turn it over to see the mounts.'],
  apart:['Exploded','Select a part to explore it. Electronics are approximate. Wires are hidden.']
}
let names=examples.slice(),tone='wave',mode='phone',tab='demo',three=false,status='idle',who='',digits='',lamps=[null,'#74edac',null],timer,loading=true
const codes=['Numpad1','Numpad2','Numpad3','Numpad4','Numpad5','Numpad6','Numpad7','Numpad8','Numpad9','NumpadMultiply','Numpad0','NumpadDivide','NumpadEnter','Backspace']
const keyText=k=>k==='call'?'Call':k==='end'?'End':k
const person=k=>k==='0'?'Home':names[Number(k)-1]||'Key '+k
function selected(field,value){
  for(const el of all('[data-'+field+']'))el.setAttribute('aria-pressed',el.dataset[field]===value)
}
function meta(pair){
  const out=$('#readout')
  $('#drag').hidden=!!pair||!three
  out.hidden=!pair
  if(!pair)return
  const title=document.createElement('b')
  title.textContent=pair[0]+'. '
  out.replaceChildren(title,document.createTextNode(pair[1]))
}
function flat(){
  if(!three&&!loading)flatPhone($('#flat'),keys,names,styles[tone],lamps,k=>pick({key:k,layer:'keys'}))
}
function color(next){
  tone=next
  selected('tone',tone)
  document.documentElement.style.setProperty('--bg','#'+styles[tone].wall)
  $('#finish').textContent=$('[data-tone="'+tone+'"]').title
  if(three){scene.recolor(styles[tone],names);scene.shine(lamps)}
  else flat()
}
function view(next){
  if(!three&&next!=='phone')return
  mode=next;selected('view',next)
  if(three)scene.view(mode)
  meta(modes[next]);stamp()
}
function pick(item){
  if(mode!=='phone'){
    if(three)scene.highlight(item.layer)
    return meta(legends[item.layer])
  }
  if(!item.key)return
  const k=item.key
  if(tab==='labels'&&/^[1-9]$/.test(k)){
    const input=$('#name'+k)
    input.focus();input.select()
  }else if(tab==='test'){
    const id=keys.findIndex(x=>x.k===k)
    if(guided)meter(nextKey())
    else meter(keyAt(id)+' · '+pinLabel(id)+' · return to GND pin 3. Press the physical switch to test it.')
  }else if(tab==='demo')press(k)
}
function stamp(){
  const active=mode==='phone'&&((tab==='demo'&&status!=='idle')||tab==='test')
  $('#stamp').hidden=!active
  $('#stamp').textContent=tab==='test'?$('#meter').textContent+' keys checked':$('#state').textContent
}
function display(){
  let title='Ready to call',desc='Tap a name on the phone or try an incoming call.',lit=[null,'#79eeb0',null]
  const blue='#83baff',green='#7cf1a9'
  if(status==='ring'){
    title=who+' is calling';desc='Answer with the green key or any key except red. Red leaves the phone ringing.'
    lit=[green,green,green]
  }else if(status==='calling'){
    title='Calling '+who;desc='The red key ends the call.';lit=[blue,blue,null]
  }else if(status==='talk'){
    title='Talking to '+who;desc=digits?'Keypad tones · '+digits:'Tap the red key to hang up. Number keys send tones during a call.';lit=[green,green,green]
  }else if(status==='mail'){
    title='Messages';desc='Star plays messages on the real phone. Tap red to leave the mailbox.';lit=[null,blue,null]
  }else if(status==='dial'){
    title=digits||'Dial tone';desc=digits?'Green or hash finishes this practice number. Red hangs up.':'Tap a number, then green or hash. The real phone follows your Ahoy setup.'
    lit=[blue,null,blue]
  }else if(status==='end'){
    title='Call ended';desc='Tap another name whenever you’re ready.';lit=[null,green,null]
  }
  if(tab==='test')lit=count.size===14?[green,green,green]:[blue,null,null]
  $('#state').textContent=title;$('#hint').textContent=desc
  $('#ring span').textContent=status==='ring'?'Stop ringing':'Try a ring'
  stamp();lamps=lit
  all('.leds i').forEach((v,i)=>v.style.background=lit[i]||'#586882')
  if(three)scene.shine(lit)
  else flat()
}
function reset(){
  clearTimeout(timer);status='idle';who='';digits='';display()
}
function ring(){
  if(status==='ring')return reset()
  view('phone')
  clearTimeout(timer);who=person(2);status='ring';digits='';display()
}
function call(person){
  status='calling';who=person;digits=''
  timer=setTimeout(()=>{status='talk';display()},1250)
}
function press(k){
  if(mode!=='phone')view('phone')
  if(three)scene.depress(k)
  if(status==='ring'){
    if(k!=='end')status='talk'
  }else if(k==='end'){
    clearTimeout(timer)
    if(!['idle','end'].includes(status))status='end'
    digits=''
  }else if(status==='dial'){
    if(k==='call'||k==='#'){if(digits)call(digits)}
    else digits=(digits+k).slice(0,12)
  }else if(status==='talk'||status==='calling'){
    if(k!=='call')digits=(digits+k).slice(-12)
  }else if(status==='mail')return
  else if(k==='*')status='mail'
  else if(k==='#'||k==='call'){digits='';status='dial'}
  else call(person(k))
  display()
}
function setTab(next){
  tab=next
  selected('tab',next)
  for(const k of ['demo','labels','test'])$('#'+k).hidden=k!==tab
  if(next!=='demo'&&mode!=='phone')view('phone')
  reset()
}
function updateLabels(){
  for(let i=0;i<9;i++){
    const value=$('#name'+(i+1)).value
    names[i]=value.trim().toUpperCase().slice(0,6)
  }
  if(three)scene.writeNames(names)
  else flat()
  $('#print').replaceChildren(page(names,keys))
}
function download(){
  const svg=page(names,keys,true)
  const url=URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(svg)],{type:'image/svg+xml;charset=utf-8'}))
  const a=document.createElement('a')
  a.href=url;a.download='Ahoy-Grid-labels.svg';document.body.append(a);a.click();a.remove()
  setTimeout(()=>URL.revokeObjectURL(url),2000)
}
function startTest(ordered){
  guided=ordered
  count.clear()
  if(mode!=='phone')view('phone')
  $('#testHint').textContent=ordered?'Press the highlighted key on the physical keypad. A different code pauses the check.':freeHint
  $('#guide').textContent=ordered?'Free test':'Check in order'
  meter(ordered?nextKey():'Waiting for a keypad event.')
}
function meter(text,wrong=-1){
  for(const [i,el] of all('#received span').entries()){
    el.classList.toggle('pass',count.has(i))
    const target=guided&&count.size===i
    el.classList.toggle('next',target)
    el.classList.toggle('error',wrong===i)
    el.setAttribute('aria-label',keyAt(i)+(wrong===i?' unexpected key':target?' press this key':count.has(i)?' received':' waiting'))
  }
  $('#meter').textContent=count.size+' of 14'
  $('.track i').style.width=(count.size*100/14)+'%'
  $('#last').classList.toggle('err',wrong>=0)
  $('#last').textContent=text
  display()
}
function keyboard(e){
  if(e.isComposing||e.ctrlKey||e.altKey||e.metaKey||e.target.matches('input,textarea,[contenteditable]')||tab==='labels')return
  const id=codes.indexOf(e.code)
  if(tab==='test'){
    if(id===-1)return
    e.preventDefault()
    if(e.repeat)return
    if(mode!=='phone')view('phone')
    const k=keys[id].k
    if(three)scene.depress(k)
    if(guided){
      if(count.size===14)return
      if(id!==count.size){
        meter('Expected '+keyAt(count.size)+' ('+pinLabel(count.size)+'). Got '+keyAt(id)+' ('+pinLabel(id)+'). Retry the highlighted key.',id)
        return
      }
      count.add(id)
      meter(count.size===14?nextKey():keyText(k)+' matched. '+nextKey())
    }else{
      count.add(id)
      meter(count.size===14?'All 14 codes received. Try Check in order to look for swapped wires.':keyText(k)+' received · '+e.code+' · '+pinLabel(id))
    }
    return
  }
  if(e.target.matches('button,a')&&e.key==='Enter'&&e.code!=='NumpadEnter'&&status!=='ring')return
  const k=id>=0?keys[id].k:/^[0-9*#]$/.test(e.key)?e.key:({Enter:'call',Backspace:'end','/':'#',Escape:'end'})[e.key]
  if(!k)return
  e.preventDefault()
  if(!e.repeat)press(k)
}
function setup(){
  for(const btn of all('[data-tone]')){
    const p=styles[btn.dataset.tone]
    btn.style.setProperty('--sw','#'+p.shell)
    btn.style.setProperty('--cap','#'+p.key)
    btn.onclick=()=>color(btn.dataset.tone)
  }
  for(const b of all('[data-tab]'))b.onclick=()=>setTab(b.dataset.tab)
  for(const b of all('[data-view]'))b.onclick=()=>view(b.dataset.view)
  for(const [i,{k}] of keys.entries()){
    const dot=document.createElement('span')
    dot.textContent=keyText(k);$('#received').append(dot)
    if(i>=9)continue
    const holder=document.createElement('label'),num=document.createElement('b'),input=document.createElement('input')
    input.id='name'+k;input.maxLength=6;input.value=names[i]
    input.spellcheck=false;input.autocomplete='off'
    input.setAttribute('aria-label','Name on key '+k)
    input.addEventListener('input',updateLabels)
    num.textContent=k;holder.append(num,input);$('#names').append(holder)
  }
  $('#clear').onclick=()=>{for(const n of all('#names input'))n.value='';updateLabels();$('#name1').focus()}
  $('#examples').onclick=()=>{all('#names input').forEach((n,i)=>n.value=examples[i]);updateLabels()}
  $('#printNames').onclick=()=>{updateLabels();window.print()}
  $('#save').onclick=download
  $('#reset').onclick=reset;$('#ring').onclick=ring
  $('#again').onclick=()=>startTest(guided)
  $('#guide').onclick=()=>startTest(!guided)
  $('#home').onclick=()=>{scene.home();scene.highlight(null);meta(modes[mode])}
  $('#plus').onclick=()=>scene.rescale(1.19)
  $('#minus').onclick=()=>scene.rescale(1/1.19)
  document.addEventListener('keydown',keyboard)
  updateLabels();color(tone)
}
async function init(){
  setup()
  try{
    await document.fonts.load('850 15px Fig')
    const binary=atob('___PAYLOAD___')
    const raw=new Uint8Array(binary.length)
    for(let i=0;i<raw.length;i++)raw[i]=binary.charCodeAt(i)
    const data=JSON.parse(await new Response(new Blob([raw]).stream().pipeThrough(new DecompressionStream('gzip'))).text())
    scene.start3d(data,data.models.grid)
    scene.wire(pick);three=true
  }catch(err){
    console.warn('Using the flat keypad view.',err)
    for(const el of all('.viewBar,.controls,#model'))el.hidden=true
    $('#flat').hidden=false
    $('#drag').hidden=true
  }
  loading=false;$('#loading').hidden=true
  color(tone);view('phone');setTab('demo')
}
init()
