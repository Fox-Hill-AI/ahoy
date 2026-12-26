// Waking up a phone that is closed, and keeping an open one awake.
import { api, state } from './link.js';

const bytes = s => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0));
const apple = /iPhone|iPad/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
const installed = () => matchMedia('(display-mode: standalone)').matches || navigator.standalone;

let worker, sub = null;
export async function start() {
  if (!('serviceWorker' in navigator) || !isSecureContext) return;
  try {
    worker = await navigator.serviceWorker.register('sw.js');
    sub = await worker.pushManager?.getSubscription() || null;
    clear();
    navigator.serviceWorker.addEventListener('message', e => { if (['helm', 'calls'].includes(e.data?.at)) location.hash = e.data.at; });
  } catch (e) { console.warn('no service worker', e); }
}

// clear takes away what was shown while Ahoy was closed: it is all in the app now.
async function clear() {
  if (document.visibilityState !== 'visible') return;
  for (const n of await worker?.getNotifications?.() || []) n.close();
}
document.addEventListener('visibilitychange', clear);

// ringing says whether this phone gets a notification while Ahoy is closed.
export function ringing() {
  if (apple && !installed()) return { why: 'To hear about calls when Ahoy is closed, add it to your Home Screen first: tap Share, then Add to Home Screen.' };
  if (!worker?.pushManager || !state.phone?.pushKey) return { why: 'This browser can’t tell you about calls while Ahoy is closed. Keep it open.' };
  if (Notification.permission === 'denied') return { why: 'Notifications are blocked for Ahoy. You can allow them in this browser’s settings.' };
  return { on: !!sub };
}

export async function turnOnRinging(on) {
  try {
    if (!on) { await api('PUT', 'me/push', null); await sub?.unsubscribe(); sub = null; return { ok: true }; }
    if (await Notification.requestPermission() !== 'granted') return { ok: false, say: 'Notifications stay off.' };
    sub = await worker.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: bytes(state.phone.pushKey) });
    await api('PUT', 'me/push', sub.toJSON());
    return { ok: true, say: 'You’ll hear about calls' };
  } catch (e) { return { ok: false, say: e.message || 'That didn’t work.' }; }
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
