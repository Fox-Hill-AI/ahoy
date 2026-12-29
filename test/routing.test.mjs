// One key, two ways to reach Dad. Asterisk answers for the cell and echoes
// the actual audio. Nothing leaves the test machine.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { connectLine, here, startPBX } from './asterisk/asterisk.mjs';
import { addKid, answer, hangUp, live, oldPhone, pair, press, ring, setUp, start, toneShare } from './family.mjs';

test('Dad keeps one flag and one speed dial when the app misses a call', { skip: !here && 'needs the package asterisk', timeout: 120000 }, async t => {
  const pbx = startPBX();
  t.after(() => pbx.stop());
  const v = await start();
  t.after(() => v.stop());
  const dad = await setUp(v);
  dad.setDefaultTimeout(10000);
  const shot = async name => {
    if (!process.env.SHOTS) return;
    await dad.locator('.toast').first().waitFor({ state: 'detached' });
    await dad.screenshot({ animations: 'disabled', path: `${process.env.SHOTS}/route-${name}.png` });
  };
  await addKid(dad, 'June');
  const june = await pair(v, dad, 'June'), kidURL = dad.url();
  june.setDefaultTimeout(10000);
  const pi = oldPhone(v);
  t.after(() => pi.stop());
  pi.type('lift');
  const [, a, b] = await pi.says(/numbers="(\d+) (\d+)"/);
  await press(dad, 'Add another phone');
  await dad.getByRole('radio', { name: 'Six numbers' }).click();
  await dad.getByLabel('The six numbers on the new phone').fill(a + b);
  await press(dad, 'Next');
  await press(dad, 'Yes, add it');
  await pi.says(/this is June’s telephone/);
  pi.type('hang');

  await connectLine(dad, pbx);
  const dialog = dad.locator('dialog[open]').last();
  await dad.goto(kidURL);
  await press(dad, 'Add somebody');
  await dad.getByRole('button', { name: /^A phone number/ }).click();
  await dialog.getByLabel('Name', { exact: true }).fill('Dad cell');
  await dialog.getByLabel('Number', { exact: true }).fill('5055550142');
  await press(dad, 'Add to the crew');
  await dad.getByText('Dad cell', { exact: true }).waitFor();
  const edit = async () => {
    await press(dad, 'Change Dad');
    await dad.getByRole('button', { name: /^(Add a backup number|Ahoy, then phone)/ }).click();
  };
  await edit();
  const number = dialog.getByLabel('Backup number', { exact: true });
  await number.fill('911');
  await press(dad, 'Save backup number');
  await dialog.getByRole('alert').getByText(/full phone number/).waitFor();
  await press(dad, 'Use a number in this crew');
  await dialog.getByRole('button', { name: /^Dad cell/ }).click();
  assert.equal(await number.inputValue(), '+15055550142');
  await press(dad, 'Save backup number');
  await dialog.getByText(/Dad will be on key 1/).waitFor();
  await press(dad, 'Never mind');
  assert.equal(await dad.locator('.crewcard kbd').count(), 2);
  await press(dad, 'Save backup number');
  await press(dad, 'Combine entries');
  await dad.locator('.crewcard').getByText(/Ahoy, then phone/).waitFor();
  assert.deepEqual(await dad.locator('.crewcard kbd').allTextContents(), ['1']);
  await edit();
  assert.equal(await dialog.getByRole('switch').getAttribute('aria-checked'), 'false');
  await shot('dad');
  await press(dad, 'Close');

  const key = async () => {
    pi.type('talk 600');
    pi.type('lift');
    await pi.tone(350, 'the dial tone');
    pi.type('1');
  };
  await key();
  await answer(dad);
  await live(dad);
  assert.ok(await toneShare(dad, 600) > .8, 'the app hears the home phone');
  pi.type('hang');
  await dad.locator('.over').waitFor({ state: 'detached' });
  await ring(june, 'Dad');
  await press(dad, 'Not now');
  await june.locator('.over.live').waitFor({ state: 'detached' });
  assert.doesNotMatch(pbx.cli('dialplan show globals'), /LAST_STATUS=15055550142/);

  // A phone that rings but goes unanswered gets just one attempt on the line.
  await key();
  await dad.locator('.over.ringing.in').waitFor();
  await pi.tone(440, 'ringback from Dad’s app');
  await dad.locator('.over.ringing.in').waitFor({ state: 'detached', timeout: 20000 });
  await pi.tone(600, 'echo from the backup number');
  assert.match(pbx.cli('dialplan show globals'), /LAST_STATUS=15055550142/);
  pi.type('hang');
  await pbx.idle();
  await dad.goto(v.url + '#helm/log');
  await dad.getByText(/by phone/).first().waitFor();
  await june.goto(v.url + '#calls');
  await june.getByText(/by phone/).first().waitFor();
  assert.doesNotMatch(await june.locator('body').innerText(), /0142/);

  // A callback is a separate permission, even for the number we just dialed.
  pbx.from('aunt', '17775550123', '601');
  await pbx.idle();
  assert.equal(await june.locator('.over.ringing.in').count(), 0);
  await dad.goto(kidURL);
  await edit();
  await dialog.getByRole('switch').click();
  await dialog.getByText(/at any hour/).waitFor();
  await press(dad, 'Save backup number');
  await dialog.waitFor({ state: 'detached' });
  pbx.from('aunt', '17775550123', '601');
  await june.locator('.over.ringing.in').getByText('is calling you by phone').waitFor();
  await answer(june);
  await live(june);
  assert.ok(await toneShare(june, 440) > .8, 'incoming audio from the same number');
  await hangUp(june);
  await pbx.idle();

  // The browser is gone. Redial from Recents uses the same flag, and reaches
  // the line without waiting out the 15 seconds.
  await dad.close();
  await june.locator('.over').waitFor({ state: 'detached' });
  await june.locator('.recent').getByRole('button', { name: 'Call Dad' }).first().click();
  await live(june);
  await hangUp(june);
  await pbx.idle();
  assert.deepEqual(v.problems.filter(m => !m.includes('400 (Bad Request)')), []);
});
