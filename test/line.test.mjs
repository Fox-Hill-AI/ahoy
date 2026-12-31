// A family connects a phone line in the Helm and calls ordinary numbers from a
// browser. The phone system on the other side is a real Asterisk.
import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { here, startPBX } from './asterisk/asterisk.mjs';
import { addKid, answer, hangUp, hears, live, pair, press, ring, setUp, start, toneShare } from './family.mjs';

const o = { skip: here ? false : 'needs the package asterisk' };
let v, pbx, dad, june;
before(async () => { if (here) { pbx = startPBX(); v = await start({ tls: true }); } });
after(async () => { await v?.stop(); pbx?.stop(); });

test('the Helm says what is wrong with a line, and when it is ready', o, async () => {
  dad = await setUp(v);
  await addKid(dad, 'June');
  june = await pair(v, dad, 'June', { only: 'tls' }); // she is far away: only the relay on the website’s own port reaches her
  await dad.goto(v.url + '#helm/home');
  await press(dad, 'Connect a phone line');
  await dad.getByLabel('Name', { exact: true }).last().fill('Home number');
  await dad.getByLabel('Server').fill(pbx.sip);
  await dad.getByLabel('User name').fill('101');
  await dad.getByLabel('Password').fill('nonsense');
  await press(dad, 'Connect');
  await dad.getByText('Check the user name and the password').waitFor();
  await dad.getByRole('button', { name: /Home number/ }).click();
  await dad.getByLabel('Password').fill('secret101');
  await dad.locator('dialog button[type=submit]').click();
  await dad.getByRole('button', { name: /Home number.*Connected/ }).waitFor();
});

test('911 on a phone system at home takes the same way as everywhere: the test call first', o, async () => {
  await dad.getByRole('button', { name: /Home number/ }).click();
  await dad.locator('dialog').getByText('Off. It works only if this line can really reach 911').waitFor();
  await press(dad, 'Set up 911');
  await dad.locator('[aria-expanded=true][aria-label="Step 5: 911"]').waitFor();
  await dad.getByLabel('Your address').waitFor();
  assert.equal(await dad.getByRole('button', { name: 'Yes, it did' }).count(), 0, 'nobody has heard an address yet');
  // When the line is out of order, step 3 takes the address of a phone system at home, too.
  await press(dad, 'All settings of this line');
  await dad.locator('dialog').getByLabel('Password').fill('changed at home');
  await press(dad, 'Save');
  await press(dad, 'Look at step 3');
  await dad.getByLabel('Password').fill('secret101');
  await press(dad, 'Try again');
  await dad.getByLabel('Your address').waitFor();
});

async function add(name, number) {
  await dad.goto(v.url + '#helm');
  await dad.getByRole('button', { name: /June/ }).first().click();
  await press(dad, 'Add somebody');
  await dad.getByRole('button', { name: /A phone number/ }).click();
  const box = dad.locator('dialog');
  await box.locator('input').nth(0).fill(name);
  await box.locator('input').nth(1).fill(number);
  await box.locator('button[type=submit]').click();
  await dad.getByText(name).first().waitFor();
}

test('a browser far away calls an ordinary number', o, async () => {
  await add('Dinger', '601');
  await add('Echo', '600');
  await ring(june, 'Dinger');
  await live(june);
  const h = await hears(june);
  assert.ok(h.packets > 100, `June gets ${h.packets} packets in 2.5 seconds`);
  const share = await toneShare(june, 440);
  assert.ok(share > .8, `only ${share.toFixed(2)} of what June hears is the tone`);
  await hangUp(june);
  await pbx.idle();
  await june.locator('.over').waitFor({ state: 'detached' });
  await ring(june, 'Echo');
  await live(june);
  assert.ok((await hears(june)).energy > 1e-5, 'June does not hear herself');
  await hangUp(june);
  await pbx.idle();
  await june.locator('.over').waitFor({ state: 'detached' });
});

test('an ordinary phone rings the browser, if it is in the crew', o, async () => {
  await add('Aunt Rose', '(505) 555-0142');
  pbx.from('stranger', '101', '601');
  await june.waitForTimeout(1500);
  assert.equal(await june.locator('.over').count(), 0, 'a stranger got through');
  pbx.from('aunt', '101', '601');
  await june.locator('.over.ringing.in').getByText('Aunt Rose').waitFor();
  await answer(june);
  await live(june);
  assert.ok(await toneShare(june, 440) > .8, 'June does not hear Aunt Rose');
  pbx.cli('channel request hangup all');
  await june.getByText('Bye!').waitFor();
  await pbx.idle();
});

test('nothing went wrong in the browser', o, () => assert.deepEqual(v.problems, []));
