// The Helm's page for newer versions, in every state it can be in. The box itself is tested in cmd/ahoy and internal/update.
import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { addKid, press, setUp, start } from './family.mjs';

let v, dad, page, view;
const box = { update: undefined, build: 'one' }, asked = [];
const show = async update => { box.update = update; page.send(change(view)); };
const change = text => {
  const m = JSON.parse(text);
  if (m.type === 'phone') m.phone.build = box.build;
  if (m.type === 'helm') {
    m.helm.server.update = box.update;
    if (box.home) Object.assign(m.helm.server, { box: true, owner: true });
  }
  return JSON.stringify(m);
};
const pictures = process.env.PICTURES; // a folder, for people who want to look at it
const picture = name => pictures && dad.screenshot({ path: `${pictures}/${name}.png`, fullPage: true });

before(async () => {
  v = await start();
  dad = await setUp(v);
  await addKid(dad, 'Mia');
  await dad.routeWebSocket(/\/api\/v1\/phone/, to => {
    const server = to.connectToServer();
    page = to;
    server.onMessage(text => { if (JSON.parse(text).type === 'helm') view = text; to.send(change(text)); });
  });
  await dad.route(/\/api\/v1\/update/, async r => {
    const q = r.request();
    asked.push(`${q.method()} ${new URL(q.url()).pathname.split('/v1/')[1]}`, q.postData());
    await r.fulfill(box.answer || { json: { ok: true } });
  });
  await dad.goto(v.url + '#helm');
  await dad.reload();
  await press(dad, 'Switch on');
  await dad.getByRole('heading', { name: 'At the helm' }).waitFor();
});
after(async () => { await v.stop(); });

const fits = async what => assert.ok(await dad.evaluate(() => document.documentElement.scrollWidth <= innerWidth), what + ' is wider than the phone');
const card = title => dad.locator('section.card').filter({ has: dad.getByRole('heading', { name: title, exact: true }) });
const first = async () => { await dad.goto(v.url + '#helm'); await dad.getByRole('heading', { name: 'At the helm' }).waitFor(); };
const settings = async () => { await dad.goto(v.url + '#helm/home'); await dad.getByRole('heading', { name: 'Settings', level: 1 }).waitFor(); };

// A click can finish before the request reaches the route above. Wait for
// its reply before checking the exact method, path, body and request count.
async function request(button, path, scope = dad) {
  const [reply] = await Promise.all([
    dad.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/' + path, { timeout: 5000 }),
    press(scope, button),
  ]);
  assert.equal(reply.status(), 200);
}

test('a server that can’t update itself says nothing about it', async () => {
  await settings();
  await dad.getByRole('heading', { name: 'New versions' }).waitFor({ state: 'detached' });
});

test('a captain can check for a signed release from Manage home phone', async () => {
  box.home = true;
  await show({ test: true });
  await dad.getByRole('button', { name: /^Manage home phone/ }).click();
  await dad.getByRole('heading', { name: 'Home phone', exact: true }).waitFor();
  await card('New versions').getByText(/newer signed release/).waitFor();
  assert.equal(await dad.getByRole('button', { name: 'Send a test build' }).count(), 0);
  await request('Look now', 'update/look');
  assert.deepEqual(asked.splice(0), ['POST update/look', '{}']);
  await show({ new: '0.4.0', notes: 'Use one key for Dad.' });
  await card('Ahoy 0.4.0 is here').getByText('Use one key for Dad.').waitFor();
  await fits('the home phone update');
  await request('Update now', 'update');
  assert.deepEqual(asked.splice(0), ['POST update', '{"version":"0.4.0"}']);
  await show({ state: 'trying', new: '0.4.0' });
  await card('Your box is trying out Ahoy 0.4.0').waitFor();
  await show({ off: true });
  await card('New versions').getByText(/can’t check for releases/).waitFor();
  assert.equal(await dad.getByRole('button', { name: 'Look now' }).count(), 0);
  box.home = false;
  await show(undefined);
  await settings();
});

test('looking for a newer version, and installing it', async () => {
  const now = new Date().toISOString();
  await show({ looked: now });
  await card('New versions').getByText(/You have the newest one, Ahoy/).waitFor();
  await card('New versions').getByText(/^Last looked on/).waitFor();
  await picture('settings-newest');
  await request('Look now', 'update/look');
  assert.deepEqual(asked.splice(0), ['POST update/look', '{}']);
  await show({ state: 'looking', looked: now });
  await dad.getByRole('button', { name: 'Looking…' }).waitFor();
  await show({ looked: now, problem: 'The box couldn’t reach the place where new versions are. Try again later.' });
  await dad.getByText(/couldn’t reach the place/).waitFor();
  assert.equal(await card('New versions').getByText(/You have the newest one/).count(), 0);
  const newer = { looked: now, new: '0.5.0', notes: 'The bell is louder now, and your kids can choose from three new flags.' };
  await show(newer);
  await card('Ahoy 0.5.0 is here').getByText(/The bell is louder/).waitFor();
  await fits('the card in Settings');
  await picture('settings-newer');

  await first();
  await card('Ahoy 0.5.0 is here').getByText(/The bell is louder/).waitFor();
  await fits('the first page');
  await picture('first-newer');
  await request('Update now', 'update');
  assert.deepEqual(asked.splice(0), ['POST update', '{"version":"0.5.0"}']);
  for (const [state, title, more] of [['coming', 'Ahoy 0.5.0 is on its way', { percent: 40 }], ['waiting', 'Ahoy 0.5.0 is on your box'], ['starting', 'Your box is starting again'], ['trying', 'Your box is trying out Ahoy 0.5.0']]) {
    await show({ ...newer, state, ...more });
    await card(title).waitFor();
    await fits(title);
    await picture('first-' + state);
  }
  await press(dad, 'Go back to the version from before');
  await request('Go back', 'update/trial', dad.getByRole('dialog'));
  await dad.locator('dialog').waitFor({ state: 'detached' });
  assert.deepEqual(asked.splice(0), ['DELETE update/trial', null]);
  await show({ looked: now, state: 'returning' });
  await card('The version from before is coming back').getByText('It starts as soon as nobody is on the phone.').waitFor();
  await show({ ...newer, problem: 'There isn’t enough room on the box’s memory card.' });
  await card('Ahoy 0.5.0 is here').getByText(/enough room/).waitFor();
  await settings();
  await card('Ahoy 0.5.0 is here').getByText(/enough room/).waitFor();
  await show({ looked: now, passed: '0.5.0' });
  await card('New versions').getByText(/went back from Ahoy 0\.5\.0/).waitFor();
  await first();
});

test('“not now” is for one version, and only for the first page', async () => {
  await show({ new: '0.5.0', notes: 'The bell is louder.' });
  await press(dad, 'Not now');
  await card('Ahoy 0.5.0 is here').waitFor({ state: 'detached' });
  await settings();
  await card('Ahoy 0.5.0 is here').waitFor();
  await first();
  assert.equal(await card('Ahoy 0.5.0 is here').count(), 0);
  await show({ new: '0.6.0' });
  await card('Ahoy 0.6.0 is here').waitFor();
});

test('a version that didn’t run well', async () => {
  await show({ back: '0.6.0' });
  await card('Ahoy 0.6.0 didn’t run well').getByText(/went back to the version from before/).waitFor();
  await picture('first-back');
  await request('I’ve seen it', 'update/back');
  assert.deepEqual(asked.splice(0), ['DELETE update/back', null]);
});

test('sending a test build', async () => {
  await show({ files: true, test: true, off: true });
  await settings();
  await picture('settings-files');
  await press(dad, 'Send a test build');
  await dad.getByLabel('The file with your build').setInputFiles({ name: 'ahoy-hat-card.zip', mimeType: 'application/zip', buffer: Buffer.from('a program') });
  await picture('sheet-send');
  box.answer = { status: 400, json: { say: 'There is no Ahoy program in that file.', why: 'no-ahoy' } };
  await press(dad, 'Send it to the box');
  await dad.getByText('There is no Ahoy program in that file.').waitFor();
  box.answer = undefined;
  await press(dad, 'Send it to the box');
  await dad.locator('dialog').waitFor({ state: 'detached' });
  assert.deepEqual(asked.splice(0), ['PUT update/file', 'a program', 'PUT update/file', 'a program']);
});

test('after an update, the page asks to be loaded again', async () => {
  await show(undefined);
  await first();
  assert.equal(await card('Load this page again').count(), 0);
  box.home = true;
  box.build = 'two';
  box.update = { state: 'trying', new: '0.6.0' };
  await dad.evaluate(() => dispatchEvent(new Event('offline')));
  page.close(); // the box starts again
  await card('Load this page again').waitFor({ timeout: 15000 });
  await card('Your box is trying out Ahoy 0.6.0').waitFor();
  await picture('first-new');
  await settings();
  await card('Load this page again').getByText(/current controls/).waitFor();
  await dad.getByRole('button', { name: /^Manage home phone/ }).click();
  await card('Load this page again').waitFor();
  await card('Your box is trying out Ahoy 0.6.0').waitFor();
  await fits('the new version notice on the home phone');
  await picture('home-new');
  await Promise.all([dad.waitForEvent('load'), press(dad, 'Load it')]);
  await press(dad, 'Switch on');
  await dad.getByRole('heading', { name: 'Home phone', exact: true }).waitFor();
  assert.equal(await card('Load this page again').count(), 0);
  await settings();
  assert.equal(await card('Load this page again').count(), 0);
  await first();
  assert.equal(await card('Load this page again').count(), 0);
});
