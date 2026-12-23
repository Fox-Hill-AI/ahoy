// An old telephone and a browser call each other. The telephone is a pretend
// one; the box software behind it, the server and the sound are real.
import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { addKid, answer, hangUp, hears, live, oldPhone, press, ring, setUp, start, toneShare } from './family.mjs';

let v, dad, kitchen;
before(async () => { v = await start(); });
after(async () => { kitchen?.stop(); await v.stop(); });

test('a captain adds the old telephone with the numbers it reads out', async () => {
  dad = await setUp(v);
  await addKid(dad, 'Juniper');
  kitchen = oldPhone(v);
  kitchen.type('lift');
  const [, a, b] = await kitchen.says(/numbers="(\d+) (\d+)"/);
  await dad.getByRole('button', { name: /^(Add another phone|Set up a phone)$/ }).first().click();
  await dad.getByRole('radio', { name: 'Six numbers' }).click();
  await dad.getByLabel('The six numbers on the new phone').fill(a + b);
  await press(dad, 'Next');
  await dad.getByText('Is this the home phone in front of you?').waitFor();
  await press(dad, 'Yes, add it');
  await kitchen.says(/this is Juniper’s telephone/);
  kitchen.type('hang');
  await dad.getByText('Home phone', { exact: true }).waitFor();
});

test('the browser calls the old telephone', async () => {
  await dad.goto(v.url + '#');
  await dad.reload();
  await press(dad, 'Switch on');
  await dad.locator('.home').waitFor();
  await ring(dad, 'Juniper');
  await kitchen.says(/ring ring: Dad/);
  kitchen.type('talk 600');
  kitchen.type('lift');
  await live(dad);
  const h = await hears(dad);
  assert.ok(h.packets > 100, `Dad gets ${h.packets} packets in 2.5 seconds`);
  const share = await toneShare(dad, 600);
  assert.ok(share > .8, `only ${share.toFixed(2)} of what Dad hears is the hum from the kitchen`);
  assert.ok(await kitchen.sound(), 'the kitchen hears nothing');
  await hangUp(dad);
  await kitchen.tone(350, 'the dial tone after the call');
  kitchen.type('hang');
});

test('the old telephone calls the browser with one key', async () => {
  kitchen.type('lift');
  await kitchen.tone(350, 'the dial tone');
  kitchen.type('1');
  await dad.locator('.over.ringing.in').getByText('Juniper', { exact: true }).waitFor();
  await kitchen.tone(440, 'it ringing');
  await answer(dad);
  await live(dad);
  assert.ok(await toneShare(dad, 600) > .8, 'Dad does not hear the kitchen');
  await press(dad, 'Boat horn'); // both hear it, the old telephone too
  kitchen.type('hang');
  await dad.getByText('Bye!').waitFor();
});

test('nothing went wrong in the browser', () => assert.deepEqual(v.problems, []));
