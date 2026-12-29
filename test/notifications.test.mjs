// A browser can have a working service worker but no access to Web Push.
// Use the real worker and hub, with a stand-in for the browser's push service.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { press, setUp, start } from './family.mjs';

test('a parent can check notifications again without turning them on', async t => {
  const v = await start();
  t.after(() => v.stop());
  const dad = await setUp(v);
  dad.setDefaultTimeout(10000);
  await dad.addInitScript(() => {
    window.asked = 0;
    let checks = 0;
    PushManager.prototype.getSubscription = async () => {
      if (!checks++) throw new DOMException('Push service unavailable', 'AbortError');
      return null;
    };
    Object.defineProperty(Notification, 'permission', { get: () => window.asked ? 'granted' : 'default' });
    Notification.requestPermission = async () => { window.asked++; return 'granted'; };
    PushManager.prototype.subscribe = async () => ({
      toJSON: () => ({ endpoint: 'https://example.invalid/notifications' }),
      unsubscribe: async () => true,
    });
  });
  await dad.reload();
  await press(dad, 'Switch on');
  await press(dad, 'Settings');
  const control = dad.getByRole('switch', { name: 'Notifications', exact: true });
  await dad.getByText(/couldn’t check notifications/).waitFor();
  assert.equal(await control.count(), 0);
  await press(dad, 'Check notifications again');
  assert.equal(await control.getAttribute('aria-checked'), 'false');
  assert.equal(await dad.evaluate(() => window.asked), 0);

  // An enrollment the hub did not save must not show as enabled.
  await dad.route('**/api/v1/me/push', r => r.fulfill({ json: { say: 'Unavailable' }, status: 503 }), { times: 1 });
  await control.click();
  await dad.getByText(/couldn’t change notifications/).waitFor();
  assert.equal(await control.getAttribute('aria-checked'), 'false');
  const saved = () => dad.waitForResponse(r => r.url().endsWith('/api/v1/me/push') && r.ok());
  const [on] = await Promise.all([saved(), control.click()]);
  assert.ok(on.request().postDataJSON().endpoint.endsWith('/notifications'));
  await dad.locator('[aria-label="Notifications"][aria-checked=true]').waitFor();
  const [off] = await Promise.all([saved(), control.click()]);
  assert.equal(off.request().postData(), 'null');
  await dad.locator('[aria-label="Notifications"][aria-checked=false]').waitFor();
  assert.equal(await dad.evaluate(() => window.asked), 2);
  assert.deepEqual(v.problems.filter(m => !m.includes('503')), []);
});
