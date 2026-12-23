// Decides what is on the screen.
import { act, api, connect, on, state, watchHelm } from './link.js';
import { $, closeSheets, h, icon, setZone, toast } from './ui.js';
import * as calls from './call.js';
import * as helm from './helm.js';
import * as phone from './phone.js';
import * as sound from './sound.js';
import * as start from './start.js';
import * as wake from './wake.js';

const app = $('#app');
if (localStorage.getItem('theme') === 'light') document.documentElement.dataset.theme = 'light';
let isOn = false, last = '';

function show(view, name) {
  const same = name === last, y = scrollY, focus = same && document.activeElement?.getAttribute('aria-label');
  last = name;
  app.replaceChildren(view);
  if (same) {
    scrollTo(0, y);
    if (focus) app.querySelector(`[aria-label="${CSS.escape(focus)}"]`)?.focus({ preventScroll: true });
  } else scrollTo(0, 0);
  const sky = getComputedStyle(view).backgroundColor;
  $('meta[name=theme-color]').content = sky;
  document.body.style.background = sky;
}

const views = { '': phone.home, keypad: phone.keypad, calls: phone.callsPage, you: phone.you };

function draw() {
  const me = state.phone;
  if (!me) return;
  if (!isOn && !(isOn = sound.unlocked())) {
    const first = !me.you.grown && !me.you.chose && !me.look?.lock;
    if (last === 'first' && first) return; // somebody is busy with it
    show(first ? start.firstFlag(me, fly) : start.switchOn(me, switchOn), first ? 'first' : 'off');
    return;
  }
  let at = location.hash.slice(1);
  if (/^(join|setup)=/.test(at)) return;
  const deep = at.split('/');
  if (deep[0] === 'helm' && !me.you.captain) at = '';
  if (deep[0] !== 'helm' || !me.you.captain) { show((views[at] || views[''])(), views[at] ? at : ''); return; }
  watchHelm();
  if (!state.helm) { show(h('main.scr.helm', h('p.sub', 'One moment…')), 'wait'); return; }
  if (deep[3] !== 'hours') helm.leaveHours();
  show(deep[1] === 'log' ? helm.log() : deep[1] === 'home' ? helm.homePage() : deep[1] === 'p' ? (deep[3] === 'hours' ? helm.hours(deep[2]) : helm.person(deep[2])) : helm.helm(), at);
}

// fly saves the first flag. The press also switches the phone on.
async function fly(flag) {
  sound.unlock();
  if (await act(api('PUT', 'me/flag', flag))) await switchOn();
}

async function switchOn() {
  sound.unlock();
  isOn = true;
  sound.clunk();
  if (state.phone.look?.names === 'yes') sound.say(''); // wakes the voices up
  draw();
  wake.stayAwake();
  try { await calls.openMic(); if (!calls.current()) calls.closeMic(); } catch (e) {
    toast(e?.message === 'insecure' ? 'The microphone works only when Ahoy is opened with https.' : 'Ahoy needs the microphone. Allow it in this browser’s settings.', { bad: true });
  }
}

phone.onRedraw(draw);
let waiting;
// News does not redraw the page while somebody types or a time field is open.
const soon = () => { clearTimeout(waiting); waiting = setTimeout(() => { if (['INPUT', 'SELECT'].includes(document.activeElement?.tagName) && app.contains(document.activeElement)) { soon(); return; } draw(); }, 20); };

on('phone', p => { setZone(p.tz); soon(); });
on('helm', soon);
on('call', c => { phone.callView(c); if (!c) draw(); });
on('unpaired', m => { closeSheets(); calls.clear(); show(start.gone(m.say), 'gone'); });
on('online', up => {
  let bar = $('.offline');
  clearTimeout(offline);
  if (up) { bar?.remove(); return; }
  offline = setTimeout(() => { if (!bar && state.phone) document.body.append(bar = h('div.offline', { role: 'status' }, icon('wifi-slash'), 'No connection. Calls can’t come through.')); }, 2500);
});
let offline;
addEventListener('hashchange', () => { if (/^#(join|setup)=/.test(location.hash)) location.reload(); else { closeSheets(); draw(); } });

(async function begin() {
  const [, what, token] = location.hash.match(/^#(join|setup)=([A-Za-z0-9]+)/) || [];
  wake.start();
  let info;
  try { info = await api('GET', 'info'); } catch (e) {
    show(h('main.scr.start', h('h1', 'Lost at sea'), h('p.sub', e.message)), 'lost');
    setTimeout(begin, 4000);
    return;
  }
  if (what === 'setup' && info.needsSetup) { show(start.setup(token), 'setup'); return; }
  if (what === 'join') { show(await start.join(token), 'join'); return; }
  if (what) history.replaceState(null, '', './');
  if (info.signedIn) { api('POST', 'me/renew', {}).catch(() => {}); connect(); return; }
  if (info.needsSetup) { show(start.needsSetup(), 'new'); return; }
  const welcome = () => show(start.welcome(() => show(start.pair(welcome), 'pair')), 'welcome');
  welcome();
})();
