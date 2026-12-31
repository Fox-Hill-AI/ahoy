// Decides what is on the screen.
import { act, api, connect, on, state, watchHelm } from './link.js';
import { $, closeSheets, h, icon, setZone } from './ui.js';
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
  const same = name === last, y = scrollY, active = document.activeElement;
  const by = active?.hasAttribute('data-focus') ? 'data-focus' : 'aria-label';
  const focus = same && app.contains(active) && active.getAttribute(by);
  last = name;
  app.replaceChildren(view);
  if (same) {
    scrollTo(0, y);
    if (focus) app.querySelector(`[${by}="${CSS.escape(focus)}"]`)?.focus({ preventScroll: true });
  } else scrollTo(0, 0);
  const sky = getComputedStyle(view).backgroundColor;
  $('meta[name=theme-color]').content = sky;
  document.body.style.background = sky;
}

const views = { '': phone.home, keypad: phone.keypad, calls: phone.callsPage, you: phone.you };

function draw() {
  const me = state.phone;
  if (!me) return;
  if (!me.you.grown && !me.you.chose && !me.look?.lock) {
    if (last !== 'first') show(start.firstFlag(me, fly), 'first'); // else somebody is busy with it
    return;
  }
  if (!isOn && !(isOn = sound.unlocked())) { show(start.switchOn(me, switchOn), 'off'); return; }
  let at = location.hash.slice(1);
  if (/^(join|setup)=/.test(at)) return;
  const deep = at.split('/');
  if (deep[0] === 'helm' && !me.you.captain) at = '';
  if (deep[0] !== 'helm' || !me.you.captain) { show((views[at] || views[''])(), views[at] ? at : ''); return; }
  if (me.you.locked) { state.helm = null; if (last !== 'locked') { closeSheets(); show(helm.locked(), 'locked'); } return; }
  watchHelm();
  if (!state.helm) { show(h('main.scr.helm', h('p.sub', 'One moment…')), 'wait'); return; }
  if (deep[3] !== 'hours') helm.leaveHours();
  if (deep[1] !== 'log') helm.leaveLog();
  if (deep[1] !== 'changes') helm.leaveChanges();
  if (deep[1] !== 'number') helm.leaveNumber();
  if (deep[1] === 'box' && state.helm.server.box && state.helm.server.owner) { show(helm.homePhone(), at); return; }
  show(deep[1] === 'log' ? helm.log() : deep[1] === 'changes' ? helm.changes() : deep[1] === 'number' ? helm.number(deep[2], deep[3]) : deep[1] === 'home' ? helm.settings() : deep[1] === 'p' ? (deep[3] === 'hours' ? helm.hours(deep[2]) : helm.person(deep[2])) : helm.helm(), at);
}

// fly saves the first flag. The press also switches the phone on.
async function fly(flag) {
  sound.unlock();
  if (await act(api('PUT', 'me/flag', flag))) { state.phone.you.chose = true; state.phone.you.flag = flag; await switchOn(); }
}

async function switchOn() {
  sound.unlock();
  isOn = true;
  sound.clunk();
  if (state.phone.look?.names === 'yes') sound.say(''); // wakes the voices up
  draw();
  wake.stayAwake();
  await phone.tryMic();
}

phone.onRedraw(draw);
let waiting, held = 0;
// A press ends on the button where it began, or nothing happens. So a button stays until it's up again, and a moment longer: a
// tap becomes a click only then. A press that never ends holds nothing up for long.
for (const [what, ms] of [['pointerdown', 2000], ['keydown', 2000], ['pointerup', 50], ['pointercancel', 50], ['keyup', 50]]) addEventListener(what, () => { held = performance.now() + ms; }, true);
const typing = () => ['INPUT', 'SELECT'].includes(document.activeElement?.tagName) && app.contains(document.activeElement);
// News does not redraw the page while somebody types or a time field is open.
const soon = () => { clearTimeout(waiting); waiting = setTimeout(() => { if (typing() || performance.now() < held) soon(); else draw(); }, 20); };

on('phone', p => {
  setZone(p.tz);
  if (state.helm && (!p.you.captain || p.you.locked)) {
    state.helm = null;
    if (location.hash.startsWith('#helm')) { closeSheets(); draw(); return; }
  }
  soon();
});
on('helm', soon);
on('notifications', soon);
on('call', c => { phone.callView(c); if (!c) draw(); });
on('unpaired', m => { closeSheets(); calls.clear(); show(start.gone(m.say), 'gone'); });
on('online', up => {
  if (location.hash === '#helm/box') soon();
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
  const slow = setTimeout(() => show(h('main.scr.start', h('p.sub', { role: 'status' }, 'Connecting…')), 'connecting'), 600);
  try { info = await api('GET', 'info'); } catch (e) {
    show(start.lost(e.message, begin), 'lost');
    return;
  } finally { clearTimeout(slow); }
  if (what === 'setup' && info.needsSetup) { show(start.setup(token), 'setup'); return; }
  if (what === 'join') { show(await start.join(token), 'join'); return; }
  if (what) history.replaceState(null, '', './');
  if (info.signedIn) { api('POST', 'me/renew', {}).catch(() => {}); connect(); return; }
  if (info.needsSetup) { show(start.needsSetup(), 'new'); return; }
  const welcome = () => show(start.welcome(() => show(start.pair(welcome), 'pair')), 'welcome');
  welcome();
})();
