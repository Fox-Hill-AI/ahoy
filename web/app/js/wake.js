// Waking up a phone that is closed, and keeping an open one awake.
import { api, state, tell } from './link.js';
import { busy, h, toast, toggle } from './ui.js';

const bytes = s => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0));
const apple = /iPhone|iPad/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
const installed = () => matchMedia('(display-mode: standalone)').matches || navigator.standalone;

let worker, sub = null, checking = false, uncertain = false;
export async function start() {
  if (!('serviceWorker' in navigator) || !isSecureContext) return;
  try {
    worker = await navigator.serviceWorker.register('sw.js');
  } catch { return; }
  navigator.serviceWorker.addEventListener('message', e => { if (['helm', 'calls'].includes(e.data?.at)) location.hash = e.data.at; });
  clear();
  if (worker.pushManager) await check();
}

// A phone can register the worker and still be unable to check for a
// subscription. Checking again must not ask for permission or enroll it.
async function check() {
  checking = true;
  try {
    sub = await worker.pushManager.getSubscription();
    uncertain = false;
  } catch { uncertain = true; }
  checking = false;
  tell('notifications');
}

// clear takes away what was shown while Ahoy was closed: it is all in the app now.
async function clear() {
  if (document.visibilityState !== 'visible') return;
  try {
    for (const n of await worker?.getNotifications?.() || []) n.close();
  } catch { /* some browsers don't let a page dismiss notifications */ }
}
document.addEventListener('visibilitychange', clear);

// ringing says whether this phone gets a notification while Ahoy is closed.
export function ringing() {
  if (apple && !installed()) return { why: 'To hear about calls when Ahoy is closed, add it to your Home Screen first: tap Share, then Add to Home Screen.' };
  if (!worker?.pushManager || !state.phone?.pushKey || !('Notification' in window)) return { why: 'This browser can’t tell you about calls while Ahoy is closed. Keep it open.' };
  if (Notification.permission === 'denied') return { why: 'Notifications are blocked for Ahoy. You can allow them in this browser’s settings.' };
  if (checking) return { why: 'Checking notifications…' };
  if (uncertain) return { why: 'Ahoy couldn’t check notifications on this phone. Keep Ahoy open for calls.', retry: true };
  const here = state.helm?.people.find(p => p.id === state.phone.you.id)?.devices.find(d => d.this);
  return { on: !!sub && here?.push !== false };
}

export function notificationSetting(label, hint) {
  const ring = ringing();
  if (ring.why) return [h('p', { role: 'status' }, ring.why),
    ring.retry && h('button.btn.q', { onclick: e => busy(e.currentTarget, check) }, 'Check notifications again')];
  return toggle(label, ring.on, async v => {
    const r = await turnOnRinging(v);
    if (r.say) toast(r.say, { bad: !r.ok });
    return r.ok;
  }, hint);
}

export async function turnOnRinging(on) {
  try {
    if (!on) {
      await api('PUT', 'me/push', null);
      const old = sub;
      sub = null;
      await old?.unsubscribe().catch(() => {}); // the hub has already forgotten it
      return { ok: true };
    }
    if (await Notification.requestPermission() !== 'granted') return { ok: false, say: 'Notifications stay off.' };
    const next = await worker.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: bytes(state.phone.pushKey) });
    await api('PUT', 'me/push', next.toJSON());
    sub = next;
    return { ok: true, say: 'You’ll hear about calls' };
  } catch { return { ok: false, say: 'Ahoy couldn’t change notifications. Keep it open for calls and try again.' }; }
}

/* ---------- keep the screen on ---------- */

let lock = null, wanted = localStorage.getItem('awake');
export const awake = () => wanted ? wanted === 'yes' : !state.phone?.you.grown;
export async function stayAwake(on = awake()) {
  if (!on) { lock?.release().catch(() => {}); lock = null; return; }
  if (lock || document.visibilityState !== 'visible') return;
  try { lock = await navigator.wakeLock?.request('screen'); lock?.addEventListener('release', () => { lock = null; }); } catch { /* the battery is low, or the browser can't */ }
}
export function setAwake(on) { wanted = on ? 'yes' : 'no'; localStorage.setItem('awake', wanted); stayAwake(on); }
document.addEventListener('visibilitychange', () => { if (state.phone) stayAwake(); });
