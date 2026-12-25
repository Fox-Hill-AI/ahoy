// Help gets through to a grown-up who is in another call: real browsers, a real
// server, and real sound between them.
import assert from 'node:assert/strict';
import { after, afterEach, before, test } from 'node:test';
import { addKid, answer, hangUp, hears, live, pair, press, ring, setUp, start } from './family.mjs';

let v, dad, juniper, mia, leo;

// wire counts what a page does with its microphone and its loudspeaker, and lets a
// test take its line to the server away. What names the call "pretend" never gets
// to the server, and what holds the words in page.misses never gets to the page.
// While page.held is a list, what the server says waits there.
async function wire(page) {
  let up = true, lines = [];
  page.net = (on, { half } = {}) => { up = on; if (!on) for (const [here, there] of lines.splice(0)) { here.close(); if (!half) there.close(); } };
  await page.routeWebSocket(/api\/v1\/phone/, here => {
    if (!up) { here.close(); return; }
    const there = here.connectToServer();
    here.onMessage(m => { if (!m.includes('pretend')) there.send(m); });
    there.onMessage(m => { if (page.misses && m.includes(page.misses)) return; if (page.held) page.held.push(() => here.send(m)); else here.send(m); });
    lines.push([here, there]);
  });
  await page.addInitScript(() => {
    const make = AudioContext.prototype.createOscillator, ask = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
    window.tones = 0;
    AudioContext.prototype.createOscillator = function () { window.tones++; return make.call(this); };
    window.mics = [];
    navigator.mediaDevices.getUserMedia = async o => {
      if (window.slow && !await window.slow) throw new Error('refused');
      const s = await ask(o);
      window.mics.push(...s.getTracks());
      return s;
    };
  });
  await page.goto(v.url + '#');
  await page.reload();
  await press(page, 'Switch on');
  await page.locator('.home').waitFor();
}
const deaf = async page => assert.equal(await page.evaluate(() => window.mics.filter(t => t.readyState === 'live').length), 0, 'a microphone is still open');
// away is a short break in the line to the server.
async function away(page, meanwhile) {
  page.net(false);
  await page.waitForTimeout(100); // the page has seen it, and doesn't show it yet
  await meanwhile();
  page.net(true);
}
before(async () => {
  v = await start();
  dad = await setUp(v);
  const kid = async name => { await addKid(dad, name); return pair(v, dad, name); };
  juniper = await kid('Juniper');
  mia = await kid('Mia');
  leo = await kid('Leo');
  for (const page of [dad, juniper]) await wire(page);
});
after(async () => { await v.stop(); });

const heard = async (page, what) => {
  const h = await hears(page);
  assert.ok(h.packets > 60 && h.energy > 0, `${what}: ${h.packets} packets in 2.5 seconds, energy ${h.energy}`);
};
const wants = (name = 'Juniper') => dad.locator('.wants').filter({ hasText: `${name} needs you` });
const none = () => dad.locator('.wants').waitFor({ state: 'detached' });
const rings = (page, name) => page.locator('.over.ringing.in').getByRole('heading', { name }).waitFor();
const talk = async (from, name, to) => { await ring(from, name); await answer(to); await Promise.all([live(from), live(to)]); };
// home waits until every phone is back at its crew.
const home = (...pages) => Promise.all(pages.map(async page => {
  const done = page.locator('.over.over').getByRole('button', { name: 'Done' }), none = page.locator('body:not(:has(> .over))');
  await done.or(none).first().waitFor();
  await done.click({ timeout: 500 }).catch(() => {}); // "Bye!" goes away by itself
  await none.waitFor();
}));
afterEach(async () => { await home(dad, juniper, mia, leo); await deaf(dad); await deaf(juniper); });

test('help shows itself over a call, and one press hangs up and answers', async () => {
  await talk(dad, 'Leo', leo);
  await dad.evaluate(() => { window.tones = 0; });
  await press(juniper, 'Help');
  await wants().waitFor();
  await juniper.getByText('It’s ringing').waitFor();
  await heard(dad, 'Dad still hears Leo');
  await dad.waitForTimeout(2500);
  assert.ok(await dad.evaluate(() => window.tones) >= 6, 'it knocks more than once');
  await press(dad, 'Hang up and answer');
  await leo.getByText('Bye!').waitFor();
  await Promise.all([live(juniper), live(dad), none()]);
  const before = await dad.evaluate(() => window.tones);
  await Promise.all([heard(dad, 'Dad hears Juniper'), heard(juniper, 'Juniper hears Dad')]);
  await dad.waitForTimeout(2000);
  assert.equal(await dad.evaluate(() => window.tones), before, 'the knocking has stopped');
  await hangUp(juniper);
});

test('not now, or help that isn’t needed any more, leaves the call alone', async () => {
  await talk(leo, 'Dad', dad);
  await press(juniper, 'Help');
  await wants().waitFor();
  await hangUp(juniper);
  await none();
  await press(juniper, 'Help');
  await wants().getByRole('button', { name: 'Not now' }).click();
  await none();
  await juniper.getByRole('heading', { name: 'Find a grown-up' }).waitFor();
  await Promise.all([heard(dad, 'Dad hears Leo'), heard(leo, 'Leo hears Dad')]);
  await press(juniper, 'Done');
  await press(juniper, 'Help');
  await wants().waitFor();
  await hangUp(leo); // now nothing is in the way
  await rings(dad, 'Juniper');
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await hangUp(dad);
});

test('help gets through while a call only rings', async () => {
  await ring(dad, 'Leo');
  await rings(leo, 'Dad');
  await press(juniper, 'Help');
  await wants().waitFor();
  await press(dad, 'Hang up and answer');
  await leo.locator('.over').waitFor({ state: 'detached' });
  await Promise.all([live(juniper), live(dad)]);
  await heard(juniper, 'Juniper hears Dad');
  await hangUp(juniper);
  await home(dad, juniper);

  await ring(mia, 'Dad');
  await rings(dad, 'Mia');
  await press(juniper, 'Help');
  await rings(dad, 'Juniper'); // help goes first
  await dad.locator('.over').getByRole('button', { name: 'Not now' }).click();
  await rings(dad, 'Mia'); // and Mia still rings
  await answer(dad);
  await Promise.all([live(mia), live(dad)]);
  await hangUp(mia);
});

test('two kids need help at once, and both get through', async () => {
  await press(juniper, 'Help');
  await rings(dad, 'Juniper');
  await press(mia, 'Help');
  await wants('Mia').getByRole('button', { name: 'Answer', exact: true }).click();
  await Promise.all([live(mia), live(dad), wants().waitFor()]);
  await press(dad, 'Hang up and answer');
  await mia.getByText('Bye!').waitFor();
  await Promise.all([live(juniper), live(dad), none()]);
  await heard(juniper, 'Juniper hears Dad');
  await hangUp(dad);
});

test('help in the middle of a message that is being recorded', async () => {
  await ring(dad, 'Leo');
  await rings(leo, 'Dad');
  await press(leo, 'Not now');
  await press(dad, 'Leave a message');
  await dad.locator('.meter .wave').waitFor();
  await press(juniper, 'Help');
  await rings(dad, 'Juniper');
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await heard(juniper, 'Juniper hears Dad'); // the recording has not taken the microphone along
  await hangUp(juniper);
});

test('a message that is deleted at once records nothing', async () => {
  await ring(dad, 'Leo');
  await rings(leo, 'Dad');
  await press(leo, 'Not now');
  await press(dad, 'Leave a message');
  await press(dad, 'Delete');
  await dad.waitForTimeout(1500);
  await deaf(dad);
  await press(dad, 'Leave a message'); // and the next one does
  await dad.locator('.meter .wave').waitFor();
  await press(dad, 'Send');
  await dad.getByText('Message left').waitFor();
});

test('a refused microphone leaves a call for help on the screen', async () => {
  await ring(dad, 'Leo');
  await rings(leo, 'Dad');
  await press(leo, 'Not now');
  await dad.evaluate(() => { window.slow = new Promise(ok => { window.refuse = ok; }); });
  await press(dad, 'Leave a message');
  await dad.waitForTimeout(600);
  await press(juniper, 'Help');
  await rings(dad, 'Juniper');
  await dad.evaluate(() => { window.refuse(); window.slow = null; });
  await dad.waitForTimeout(300);
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await hangUp(dad);
});

test('the end of a double tap does nothing to the next call', async () => {
  const twice = async button => {
    await dad.locator('.over:not(.settling):not(:has(.settling))').waitFor();
    const b = await button.boundingBox(), x = b.x + b.width / 2, y = b.y + b.height / 2;
    await dad.touchscreen.tap(x, y);
    await dad.waitForTimeout(120);
    await dad.touchscreen.tap(x, y);
  };
  await talk(dad, 'Leo', leo);
  await press(juniper, 'Help');
  await wants().waitFor();
  await press(mia, 'Help');
  await dad.locator('.wants').getByText('Mia too').waitFor();
  await twice(dad.getByRole('button', { name: 'Hang up and answer' }));
  await Promise.all([live(juniper), live(dad), wants('Mia').waitFor()]);
  await twice(dad.locator('.wants').getByRole('button', { name: 'Not now' }));
  await mia.getByRole('heading', { name: 'Find a grown-up' }).waitFor();
  await press(mia, 'Done');
  await press(mia, 'Help');
  await wants('Mia').waitFor();
  await twice(dad.locator('.over').getByRole('button', { name: 'Hang up', exact: true }));
  await rings(dad, 'Mia'); // not answered by the second tap
  await answer(dad);
  await Promise.all([live(mia), live(dad)]);
  await hangUp(mia);
});

test('a second press on a keyboard does nothing to the next call either', async () => {
  const twice = async name => { await dad.getByRole('button', { name, exact: true }).focus(); for (let i = 0; i < 2; i++) await dad.keyboard.press('Enter'); };
  await talk(dad, 'Leo', leo);
  await press(juniper, 'Help');
  await wants().waitFor();
  await press(mia, 'Help');
  await dad.locator('.wants').getByText('Mia too').waitFor();
  await twice('Hang up and answer');
  await Promise.all([live(juniper), live(dad), wants('Mia').waitFor()]);
  await hangUp(mia);
  await none();
  await hangUp(juniper);
  await home(dad, juniper, mia, leo);

  // The focus is on a friend's call when Help takes the screen.
  await ring(leo, 'Dad');
  await rings(dad, 'Leo');
  await dad.getByRole('button', { name: 'Not now' }).focus();
  await press(juniper, 'Help');
  await rings(dad, 'Juniper');
  await dad.keyboard.press('Enter');
  await dad.waitForTimeout(700);
  await dad.keyboard.press('Enter');
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await hangUp(leo);
  await hangUp(juniper);
});

test('a phone on its side shows help, wherever it is scrolled to', async () => {
  const size = dad.viewportSize();
  await talk(dad, 'Leo', leo);
  await dad.setViewportSize({ width: 667, height: 375 });
  await dad.locator('.over').getByRole('button', { name: 'Hang up' }).scrollIntoViewIfNeeded();
  await press(juniper, 'Help');
  await wants().waitFor();
  const b = await dad.getByRole('button', { name: 'Hang up and answer' }).boundingBox();
  assert.ok(b.y >= 0 && b.y + b.height <= 375, `the button is at ${b.y}`);
  await wants().getByRole('button', { name: 'Not now' }).click();
  await dad.setViewportSize(size);
  await hangUp(leo);
});

test('hanging up in the middle of the connecting harms no later call', async () => {
  await ring(dad, 'Leo');
  await rings(leo, 'Dad');
  await press(juniper, 'Help');
  await wants().waitFor();
  await dad.evaluate(() => {
    const P = RTCPeerConnection.prototype, real = P.setRemoteDescription;
    P.setRemoteDescription = function (x) {
      P.setRemoteDescription = real;
      const done = real.call(this, x);
      document.querySelector('.wants .btn:not(.q)').click();
      return done;
    };
  });
  await answer(leo);
  await Promise.all([live(juniper), live(dad)]);
  await heard(juniper, 'Juniper hears Dad');
  await hangUp(juniper);
});

test('what a phone said while the server was away still counts', async () => {
  await talk(dad, 'Leo', leo);
  await press(juniper, 'Help');
  await wants().waitFor();
  await away(dad, () => press(dad, 'Hang up and answer'));
  await leo.getByText('Bye!').waitFor();
  await Promise.all([live(juniper), live(dad)]);
  await heard(dad, 'Dad hears Juniper');
  await hangUp(dad);
  await home(dad, juniper, leo);

  await talk(juniper, 'Leo', leo);
  await away(juniper, () => hangUp(juniper));
  await leo.getByText('Bye!').waitFor();
  await home(juniper);
  await ring(juniper, 'Leo');
  await rings(leo, 'Juniper');
  await away(juniper, () => hangUp(juniper));
  await leo.locator('.over').waitFor({ state: 'detached' });
  await press(juniper, 'Help'); // nothing is in the way
  await rings(dad, 'Juniper');
  await away(dad, () => press(dad, 'Not now'));
  await juniper.getByRole('heading', { name: 'Find a grown-up' }).waitFor();
});

test('help survives a change of networks', async () => {
  await press(juniper, 'Help');
  await rings(dad, 'Juniper');
  juniper.net(false, { half: true }); // the server hasn't noticed
  juniper.net(true);
  await juniper.waitForTimeout(1500);
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await heard(dad, 'Dad hears Juniper');
  await hangUp(dad);
});

test('help works when the server’s answer to it is lost', async () => {
  const lose = async does => { juniper.misses = '"type":"calling"'; await does(); juniper.net(false); };
  const back = () => { juniper.misses = ''; juniper.net(true); };
  await lose(async () => { await press(juniper, 'Help'); await rings(dad, 'Juniper'); });
  back();
  await juniper.getByText('It’s ringing').waitFor();
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await hangUp(juniper);
  await home(dad, juniper);

  // Dad answers before Juniper's phone is back.
  await lose(async () => { await press(juniper, 'Help'); await rings(dad, 'Juniper'); });
  await answer(dad);
  back();
  await Promise.all([live(juniper), live(dad)]);
  await heard(dad, 'Dad hears Juniper');
  await hangUp(dad);
  await home(dad, juniper);

  // Juniper gives up on a friend and wants help instead, before the server has said a word: the first call is not in the
  // way, and not taken for the second.
  await lose(async () => { await ring(juniper, 'Leo'); await rings(leo, 'Juniper'); });
  await hangUp(juniper);
  juniper.held = [];
  back();
  await juniper.waitForTimeout(900);
  await press(juniper, 'Help');
  await dad.locator('.over.ringing.in').getByText('needs you').waitFor(); // Leo's call rang here too
  await leo.locator('.over').waitFor({ state: 'detached' });
  for (const say of juniper.held.splice(0)) say();
  juniper.held = null;
  await juniper.getByText('It’s ringing').waitFor();
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await hangUp(dad);
});

test('who hears that nobody can come reads that before a friend rings', async () => {
  await juniper.evaluate(() => { window.slow = new Promise(ok => { window.open_ = ok; }); });
  await press(juniper, 'Help');
  await ring(leo, 'Juniper');
  await leo.getByText('It’s ringing').or(leo.getByText('Calling')).first().waitFor();
  await juniper.waitForTimeout(500);
  await juniper.evaluate(() => { window.open_(true); window.slow = null; });
  await rings(dad, 'Juniper');
  await press(dad, 'Not now');
  await juniper.getByRole('heading', { name: 'Find a grown-up' }).waitFor();
  await press(juniper, 'Try again'); // Leo has to wait
  await rings(dad, 'Juniper');
  await press(dad, 'Not now');
  await juniper.getByRole('heading', { name: 'Find a grown-up' }).waitFor();
  await press(juniper, 'Done');
  await rings(juniper, 'Leo');
  await answer(juniper);
  await Promise.all([live(juniper), live(leo)]);
  await hangUp(leo);
});

test('a phone that was away for long knows that its call is over', async () => {
  const broke = page => page.getByText('The connection broke. Try again.').waitFor();
  await press(juniper, 'Help');
  await rings(dad, 'Juniper');
  await juniper.getByText('It’s ringing').waitFor();
  juniper.net(false);
  await dad.locator('.over').waitFor({ state: 'detached' });
  juniper.net(true);
  await Promise.all([juniper.getByRole('heading', { name: 'Find a grown-up' }).waitFor(), broke(juniper)]);
  await home(juniper);

  // The same in the middle of a call, and before it rings anywhere.
  await talk(dad, 'Leo', leo);
  juniper.misses = '"state":"ringing"';
  await press(juniper, 'Help');
  await wants().waitFor();
  for (const page of [dad, juniper]) page.net(false);
  await broke(leo);
  await juniper.waitForTimeout(3000);
  juniper.misses = '';
  for (const page of [dad, juniper]) page.net(true);
  await Promise.all([broke(dad), broke(juniper)]);
});

test('a phone that was offline rings on only for somebody who still calls', async () => {
  await press(juniper, 'Help');
  await rings(dad, 'Juniper');
  dad.net(false);
  await dad.locator('.offline').waitFor({ state: 'attached' });
  await hangUp(juniper);
  dad.net(true);
  await dad.locator('.over').waitFor({ state: 'detached' });

  await talk(leo, 'Dad', dad);
  for (const still of [false, true]) {
    await press(juniper, 'Help');
    await wants().waitFor();
    dad.net(false);
    await dad.locator('.offline').waitFor({ state: 'attached' });
    if (!still) await hangUp(juniper);
    dad.net(true);
    await dad.locator('.offline').waitFor({ state: 'detached' });
    if (!still) await none();
  }
  await dad.waitForTimeout(2500);
  await press(dad, 'Hang up and answer');
  await Promise.all([live(juniper), live(dad)]);
  await heard(dad, 'Dad hears Juniper');
  await hangUp(juniper);
});

test('nobody hangs up on 911 to answer help', async () => {
  // 911 calls back: the server is left out of it.
  await dad.evaluate(async () => {
    const { tell } = await import(new URL('js/link.js', location.href).href);
    tell('ring', { call: 'pretend', peer: { name: '911', number: '911', via: 'number', grown: true, help: true } });
  });
  await dad.locator('.over.ringing.in').getByText('is calling you').waitFor();
  await answer(dad);
  await dad.evaluate(() => { window.tones = 0; });
  await press(juniper, 'Help');
  await wants().getByRole('button', { name: 'Not now' }).waitFor();
  assert.equal(await dad.getByRole('button', { name: 'Hang up and answer' }).count(), 0);
  await dad.waitForTimeout(4500);
  assert.equal(await dad.evaluate(() => window.tones), 3, 'it knocks once');
  await hangUp(dad);
  await rings(dad, 'Juniper');
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await hangUp(juniper);
});

test('no phone made a complaint', () => assert.deepEqual(v.problems, []));
