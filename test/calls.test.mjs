// Two families, real browsers, a real server, and real sound between them.
import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { addChild, answer, hangUp, hears, link, live, pair, press, ring, setUp, start } from './family.mjs';

let v, dad, juniper, gran, kim, leo;
before(async () => { v = await start(); });
after(async () => { await v.stop(); });

const sound = async (page, what) => {
  const h = await hears(page);
  assert.ok(h.packets > 60, `${what}: ${h.packets} packets in 2.5 seconds`);
  assert.ok(h.energy > 0, `${what}: the packets are silent`);
};

test('a captain sets up a home, a child and a phone', async () => {
  dad = await setUp(v);
  await addChild(dad, 'Juniper', 'cat');
  juniper = await pair(v, dad, 'Juniper');
  await juniper.locator('.plate').getByRole('button', { name: 'Dad' }).waitFor();
});

test('a grandparent joins with a link, and both hear each other', async () => {
  const at = await link(dad, /^A grown-up/, 'Gran');
  gran = await v.open(at);
  gran.who = 'Gran';
  await press(gran, 'Join the crew');
  await press(gran, 'Switch on');
  await gran.locator('.home').waitFor();
  await ring(juniper, 'Gran');
  await answer(gran);
  await Promise.all([live(juniper), live(gran)]);
  await Promise.all([sound(juniper, 'Juniper hears Gran'), sound(gran, 'Gran hears Juniper')]);
  await hangUp(gran);
  await juniper.getByText('Bye!').waitFor();
  await juniper.locator('.over').waitFor({ state: 'detached' });
});

test('another family joins, and the children can call', async () => {
  const at = await link(dad, /^A friend/, 'Leo');
  kim = await v.open(at);
  kim.who = 'Kim';
  await kim.getByLabel('Your first name').fill('Kim');
  await kim.getByLabel('What do you call your home?').fill('Mill Lane');
  await press(kim, 'Yes, they can call');
  await press(kim, 'Switch on');
  await kim.getByRole('button', { name: /Leo/ }).first().click();
  leo = await pair(v, kim, 'Leo');
  await dad.goto(v.url + '#helm');
  assert.equal(await dad.getByText('Mill Lane').count(), 0, 'one family sees the other one’s home');
});

test('friends of two families call each other', async () => {
  await ring(juniper, 'Leo');
  await leo.locator('.over.ringing.in').getByText('Juniper', { exact: true }).waitFor();
  await answer(leo);
  await Promise.all([live(juniper), live(leo)]);
  await Promise.all([sound(juniper, 'Juniper hears Leo'), sound(leo, 'Leo hears Juniper')]);
  await dad.getByText(/Juniper is talking with Leo/).waitFor();
  await dad.getByRole('button', { name: 'End call' }).click();
  await Promise.all([juniper, leo].map(p => p.locator('.over.over').getByRole('button', { name: 'Done' }).click()));
});

test('a missed call can leave a message', async () => {
  await ring(juniper, 'Gran');
  await gran.locator('.over.ringing.in').getByRole('button', { name: 'Not now' }).click();
  await press(juniper, 'Leave a message');
  await juniper.waitForTimeout(2600);
  await press(juniper, 'Send');
  await gran.getByRole('button', { name: /Messages/ }).click();
  const play = gran.getByRole('button', { name: 'Play the message from Juniper' });
  await play.click();
  await gran.locator('.msg.old').waitFor(); // heard to the end
  await gran.goto(v.url + '#');
});

test('help rings the captains, even when the phone is hushed', async () => {
  await dad.getByRole('button', { name: 'Hush' }).click();
  await press(dad, 'For an hour');
  await juniper.getByRole('heading', { name: 'Hushed' }).waitFor();
  await leo.locator('.plate').getByRole('button', { name: /Juniper/ }).click();
  await leo.locator('.home').getByRole('button', { name: 'Call', exact: true }).click();
  await leo.getByRole('heading', { name: 'No luck' }).waitFor();
  await press(leo, 'Done');
  await press(juniper, 'Help');
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await sound(dad, 'Dad hears Juniper');
  await hangUp(juniper);
  await dad.getByText('Bye!').waitFor();
});

test('a phone that is taken away stops at once', async () => {
  await kim.goto(v.url + '#helm');
  await kim.getByRole('button', { name: /Leo/ }).first().click();
  await kim.getByRole('button', { name: /^Change (Linux|Windows|Mac)/ }).click();
  await press(kim, 'Remove this phone');
  await press(kim, 'Remove');
  await leo.getByRole('heading', { name: 'Goodbye' }).waitFor();
});

test('no phone made a complaint', () => assert.deepEqual(v.problems, []));
