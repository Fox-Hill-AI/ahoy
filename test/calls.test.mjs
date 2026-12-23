// Two families, real browsers, a real server, and real sound between them.
import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { addKid, answer, hangUp, hears, link, live, met, pair, press, ring, setUp, start } from './family.mjs';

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
  await addKid(dad, 'Juniper');
  juniper = await pair(v, dad, 'Juniper');
  await juniper.locator('.dial').getByRole('button', { name: 'Dad' }).waitFor();
});

test('a grandparent joins with a link, and both hear each other', async () => {
  const at = await link(dad, /^A grandparent/, 'Gran');
  gran = await v.open(at);
  gran.who = 'Gran';
  await press(gran, 'I’m in');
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
  const told = await kim.locator('.four').getAttribute('aria-label');
  await dad.goto(v.url + '#helm');
  assert.equal(await dad.locator('.four').getAttribute('aria-label'), told, 'both parents see the same four numbers');
  await kim.getByRole('button', { name: /^Leo/ }).first().click();
  leo = await pair(v, kim, 'Leo');
  await leo.locator('.dial').getByRole('button', { name: /^Juniper/ }).click();
  await leo.locator('.act').getByRole('button', { name: /^Call/ }).click();
  await leo.getByRole('heading', { name: 'No luck' }).waitFor(); // Dad has the last word
  await press(leo, 'Done');
  await met(dad);
  await dad.getByRole('heading', { name: 'Was it really Leo’s family?' }).waitFor({ state: 'detached' });
  assert.equal(await dad.getByText('Mill Lane').count(), 0, 'one family sees the other one’s home');
});

test('only the family that runs the server has phone lines, and sees who else is there', async () => {
  await dad.goto(v.url + '#helm/home');
  await dad.getByRole('button', { name: /Mill Lane.*2 people/ }).waitFor();
  await dad.getByRole('button', { name: 'Connect a phone line' }).waitFor();
  await kim.goto(v.url + '#helm/home');
  await kim.getByRole('heading', { name: 'Your Ahoy' }).waitFor();
  assert.equal(await kim.getByText('Phone lines').count() + await kim.getByText('Harbor Street').count(), 0, 'Kim sees what is not Kim’s');
  await kim.goto(v.url + '#');
  await dad.goto(v.url + '#helm');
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
  await gran.locator('.tabs').getByRole('button', { name: /Calls/ }).click();
  const play = gran.getByRole('button', { name: 'Play the message from Juniper' });
  await play.click();
  await gran.locator('.msg.old').waitFor(); // heard to the end
  await gran.goto(v.url + '#');
});

test('help rings the captains, even when the phone is hushed', async () => {
  await dad.getByRole('button', { name: 'Hush' }).click();
  await dad.getByRole('button', { name: /^For an hour/ }).click();
  await juniper.getByRole('heading', { name: 'Hushed' }).waitFor();
  await leo.locator('.dial').getByRole('button', { name: /Juniper/ }).click();
  await leo.locator('.act').getByRole('button', { name: /^Call/ }).click();
  await leo.getByRole('heading', { name: 'No luck' }).waitFor();
  await press(leo, 'Done');
  await press(juniper, 'Help');
  await answer(dad);
  await Promise.all([live(juniper), live(dad)]);
  await sound(dad, 'Dad hears Juniper');
  await hangUp(juniper);
  await dad.getByText('Bye!').waitFor();
});

test('somebody asks for a friend and for more time, and a captain says yes', async () => {
  await juniper.locator('.tabs').getByRole('button', { name: 'You' }).click();
  await press(juniper, 'Something else');
  await press(juniper, 'More time today');
  await dad.goto(v.url + '#helm');
  await dad.getByRole('heading', { name: 'Juniper would like more time' }).waitFor();
  await press(dad, 'Yes, open it');
  await dad.getByRole('button', { name: /^Until .*15 minutes/ }).click();
  await juniper.locator('.home,.scr').getByText(/^Open until/).first().waitFor();
  await press(juniper, 'Somebody new');
  await juniper.getByLabel('Who would you like to call?').fill('Max');
  await press(juniper, 'Ask');
  await dad.getByRole('heading', { name: 'Juniper would like to call Max' }).waitFor();
  await press(dad, 'Say yes');
  assert.match(await dad.locator('.linkbox').textContent(), /#join=/);
  await press(dad, 'Done');
  await juniper.getByText('Waiting for an answer').waitFor({ state: 'detached' });
  await juniper.goto(v.url + '#');
});

test('a new flag shows on the phones of friends', async () => {
  const emblem = leo.locator('.dial').getByRole('button', { name: /Juniper/ }).locator('.flag path'), before = await emblem.getAttribute('d');
  await juniper.locator('.tabs').getByRole('button', { name: 'You' }).click();
  await press(juniper, 'Change');
  await juniper.getByRole('radio', { name: 'crown', exact: true }).click();
  await press(juniper, 'Fly this flag');
  await juniper.getByText('You fly a new flag').waitFor();
  await leo.waitForTimeout(300);
  assert.notEqual(await emblem.getAttribute('d'), before);
  await juniper.goto(v.url + '#');
});

test('a phone that is taken away stops at once', async () => {
  await kim.goto(v.url + '#helm');
  await kim.getByRole('button', { name: /Leo/ }).first().click();
  await kim.getByRole('button', { name: /^Change (Linux|Windows|Mac)/ }).click();
  await press(kim, 'Remove this phone');
  await press(kim, 'Remove');
  await leo.getByRole('heading', { name: 'Goodbye' }).waitFor();
});

test('a family that was sent away is gone', async () => {
  await dad.goto(v.url + '#helm/home');
  await dad.getByRole('button', { name: /Mill Lane/ }).click();
  await press(dad, 'Remove this family');
  await dad.getByRole('button', { name: /Mill Lane/ }).waitFor({ state: 'detached' });
  await leo.locator('.home').waitFor({ state: 'detached' });
});

test('no phone made a complaint', () => assert.deepEqual(v.problems, []));
