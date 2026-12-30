// A family gets a real phone number with the guide in the Helm. Callcentric is a pretend one here: an Asterisk on this
// computer, with an account that looks like theirs.
import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { here, startPBX } from './asterisk/asterisk.mjs';
import { addKid, answer, hangUp, live, oldPhone, pair, press, ring, setUp, start, toneShare } from './family.mjs';

const o = { skip: here ? false : 'needs the package asterisk' };
let v, pbx, dad, june;
before(async () => { if (here) { pbx = startPBX(); v = await start(); } });
after(async () => { await v?.stop(); pbx?.stop(); });

const step = name => dad.getByRole('button', { name: new RegExp(`^Step \\d: ${name}`) });
const isOpen = async name => { await dad.locator(`[aria-expanded=true][aria-label^="Step"][aria-label*="${name}"]`).waitFor(); };
const shot = name => process.env.SHOTS && dad.screenshot({ path: `${process.env.SHOTS}/${name}.png`, fullPage: true });

test('the guide leads from nothing to a line that works', o, async () => {
  dad = await setUp(v);
  // The one thing that is not real: where Callcentric is.
  await dad.context().route('**/js/helm-parts.js', async r => {
    const res = await r.fetch(), body = await res.text();
    assert.ok(body.includes("'sip.callcentric.net'"));
    r.fulfill({ response: res, body: body.replace("'sip.callcentric.net'", `'${pbx.sip}'`) });
  });
  await addKid(dad, 'June');
  await dad.reload();
  await press(dad, 'Switch on');
  june = await pair(v, dad, 'June');
  await dad.goto(v.url + '#helm/home');
  await shot('0-settings');
  await press(dad, 'Get a phone number');
  await dad.getByRole('heading', { name: 'Bring your own calling service' }).waitFor();
  await shot('0-choice');
  await dad.getByRole('button', { name: /Show me one that fits/ }).click();
  await isOpen('Open an account');
  assert.equal(await step('911').isDisabled(), true, '911 comes before there is a line');
  await shot('1-account');
  await press(dad, 'I have an account');
  await isOpen('Order a number and a plan');
  await shot('2-order');
  await press(dad, 'I’ve ordered both');
  await isOpen('Connect it to Ahoy');
  await dad.getByLabel('Your Callcentric number').fill('646 555 0123');
  await dad.getByLabel('Password').fill('wrong');
  await press(dad, 'Connect');
  await dad.getByText('That number starts with 1777').waitFor();
  await dad.getByLabel('Your Callcentric number').fill('1777 555-0123');
  await shot('3-connect');
  await press(dad, 'Connect');
  await dad.getByText('Callcentric said no').waitFor();
  await shot('3-connect-wrong');
  await dad.getByLabel('Password').fill('correct horse');
  await press(dad, 'Try again');
  await isOpen('Your new number');
  await dad.getByLabel('The phone number you ordered').fill('17775550123');
  await press(dad, 'Save');
  await dad.getByText('That’s your account at Callcentric').waitFor();
  await dad.getByLabel('The phone number you ordered').fill('646 555 0123');
  await shot('4-number');
  await press(dad, 'Save');
  await dad.getByText('(646) 555-0123').waitFor();
  await isOpen('911');
});

test('911 is switched on only after the test call', o, async () => {
  await shot('5-911');
  await dad.getByLabel('Your address').fill('12 Harbor Street, Brooklyn NY 11231');
  assert.equal(await dad.getByRole('button', { name: 'Yes, it did' }).count(), 0, 'nobody has heard an address yet');
  await press(dad, 'Make the test call');
  await live(dad);
  assert.ok(await toneShare(dad, 440) > .8, 'Dad doesn’t hear the test line');
  await shot('5-911-call');
  await hangUp(dad);
  await pbx.idle();
  assert.match(pbx.cli('dialplan show globals'), /LAST_CALLER=17775550123/);
  await dad.getByText('Did the voice read out this address?').waitFor();
  await dad.locator('.over').waitFor({ state: 'detached' });
  await shot('5-911-question');
  // The wrong address: 911 stays off, and the guide says what to do.
  await press(dad, 'No');
  await dad.getByText('Then 911 stays off for now').waitFor();
  await shot('5-911-no');
  await june.goto(v.url + '#you');
  await june.getByText('(646) 555-0123').waitFor();
  if (process.env.SHOTS) await june.screenshot({ path: process.env.SHOTS + '/you.png' });
  assert.equal(await june.getByRole('button', { name: 'Keys' }).count(), 0, 'June’s phone can’t call 911 yet');
  // Coming back later, nobody can say yes to the call that was wrong.
  await dad.goto(v.url + '#helm/home');
  await dad.goto(v.url + '#helm/number');
  await isOpen('911');
  assert.equal(await dad.getByRole('button', { name: 'Yes, it did' }).count(), 0, 'the wrong address can be confirmed');
  await press(dad, 'Make the test call');
  await live(dad);
  await hangUp(dad);
  await press(dad, 'Yes, it did');
  await isOpen('Who rings, and who can call');
  await june.getByRole('button', { name: 'Keys' }).click();
  await june.getByText('This phone can call 911.').waitFor();
  await shot('6-people');
});

test('a number in the crew, both ways, and 911', o, async () => {
  await press(dad, 'Add a number for June');
  const box = dad.locator('dialog');
  await box.getByLabel('Name').fill('Aunt Rose');
  await box.getByLabel('Number').fill('(505) 555-0142');
  await press(dad, 'Add to the crew');
  await dad.getByText('Connected. The address for 911 is confirmed.').waitFor();
  await dad.getByRole('button', { name: 'Step 6: Who rings, and who can call, done' }).waitFor();
  assert.equal(await dad.locator('[aria-label^="Step"][aria-label$=", done"]').count(), 6);
  await shot('7-done');
  await dad.goto(v.url + '#helm/home');
  await dad.getByRole('button', { name: /Home number.*\(646\) 555-0123\. Connected, 911 set up/ }).waitFor();
  await shot('8-settings');

  await june.goto(v.url + '#');
  await ring(june, 'Aunt Rose');
  await live(june);
  await hangUp(june);
  await pbx.idle();
  assert.match(pbx.cli('dialplan show globals'), /LAST_STATUS=15055550142/, 'a number is dialed with its 1');
  await june.locator('.over').waitFor({ state: 'detached' });

  pbx.from('stranger', '17775550123', '601');
  await june.waitForTimeout(1200);
  assert.equal(await june.locator('.over').count(), 0, 'a stranger got through');
  pbx.from('aunt', '17775550123', '601');
  await june.locator('.over.ringing.in').getByText('Aunt Rose').waitFor();
  await answer(june);
  await live(june);
  await hangUp(june);
  await pbx.idle();
  await june.locator('.over').waitFor({ state: 'detached' });

  await june.goto(v.url + '#keypad');
  for (const k of '911') await june.locator('.twelve').getByRole('button', { name: new RegExp('^' + k) }).click();
  await june.getByRole('button', { name: 'Call', exact: true }).click();
  await live(june);
  assert.match(pbx.cli('dialplan show globals'), /LAST_STATUS=911 from 17775550123/);
  await dad.getByText('June is calling 911.').waitFor();
  await hangUp(june);
  await pbx.idle();
});

test('a family that moves tests the new address', o, async () => {
  await dad.goto(v.url + '#helm/number');
  await step('911').click();
  await press(dad, 'We’re moving');
  assert.equal(await dad.getByRole('button', { name: 'Yes, it did' }).count(), 0, 'asks about the old test call');
  await dad.getByLabel('Your address').fill('7 Mill Lane, Hudson NY 12534');
  await press(dad, 'Make the test call');
  await live(dad);
  await hangUp(dad);
  // The call still covers the form during “Bye!”. A keyboard can't type
  // into a field behind it, even after the test result has arrived.
  await dad.locator('.over').waitFor({ state: 'detached' });
  await dad.getByText('Did the voice read out this address?').waitFor();
  // While another address is being typed, there is nothing to say yes to.
  await dad.getByLabel('Your address').fill('8 Mill Lane, Hudson NY 12534');
  assert.equal(await dad.getByLabel('Your address').inputValue(), '8 Mill Lane, Hudson NY 12534');
  await dad.getByRole('button', { name: 'Yes, it did' }).waitFor({ state: 'hidden' });
  await dad.getByLabel('Your address').fill('7 Mill Lane, Hudson NY 12534');
  await press(dad, 'No');
  await dad.getByText('911 sends help to the wrong place').waitFor();
  await shot('9-moved-no');
  await dad.goto(v.url + '#helm/home');
  await dad.getByRole('button', { name: /check the address for 911/ }).click();
  await isOpen('911');
  await dad.getByText('nobody has checked this address yet').waitFor();
  assert.equal(await dad.getByText('Your Ahoy phones can call 911').count(), 0, 'says that 911 works with a wrong address');
  await dad.getByLabel('Your address').press('Enter'); // the cursor stays in the field
  await live(dad);
  await hangUp(dad);
  await press(dad, 'Yes, it did');
  await dad.getByText('Connected. The address for 911 is confirmed.').waitFor();
  await step('911').click();
  await dad.getByText('7 Mill Lane, Hudson NY 12534').waitFor();
  await pbx.idle();
});

test('a home phone makes the test call, too', o, async () => {
  const kitchen = oldPhone(v);
  try {
    kitchen.type('lift');
    const [, a, b] = await kitchen.says(/numbers="(\d+) (\d+)"/);
    await dad.goto(v.url + '#helm/number');
    await press(dad, 'Kids');
    await dad.getByRole('button', { name: /June/ }).first().click();
    await dad.getByRole('button', { name: /^(Add another phone|Set up a phone)$/ }).first().click();
    await dad.getByRole('radio', { name: 'Six numbers' }).click();
    await dad.getByLabel('The six numbers on the new phone').fill(a + b);
    await press(dad, 'Next');
    await press(dad, 'Yes, add it');
    await kitchen.says(/this is June’s telephone/);
    kitchen.type('hang');
    // The Helm saves the address first. Then somebody dials 933 in the kitchen, and the Helm asks.
    await dad.goto(v.url + '#helm/number');
    await step('911').click();
    await press(dad, 'We’re moving');
    await dad.getByLabel('Your address').fill('9 Mill Lane, Hudson NY 12534');
    await press(dad, 'Or dial 933 on a home phone');
    await dad.getByText('Now dial 933 on a home phone.').waitFor();
    kitchen.type('lift');
    await kitchen.tone(350, 'the dial tone');
    kitchen.type('933');
    await kitchen.tone(440, 'the test line');
    kitchen.type('hang');
    await press(dad, 'Yes, it did');
    await dad.getByText('Connected. The address for 911 is confirmed.').waitFor();
    await pbx.idle();
  } finally { kitchen.stop(); }
});

test('the Helm says that a telephone without a keypad can’t call 911', o, async () => {
  const page = await dad.context().newPage();
  try {
    await page.routeWebSocket(/\/phone$/, ws => {
      const server = ws.connectToServer();
      server.onMessage(m => { const d = JSON.parse(m); for (const p of d.helm?.people || []) for (const x of p.devices) x.noKeys = x.kind === 'bridge'; ws.send(JSON.stringify(d)); });
    });
    await page.goto(v.url + '#helm');
    await press(page, 'Switch on');
    await page.getByText('The phone without a keypad can’t call 911 at all.').waitFor();
    await press(page, 'Hush');
    await page.getByText('The phone without a keypad has no Help.').waitFor();
    await page.goto(v.url + '#helm/number');
    await page.locator('.guide').getByRole('button', { name: /911/ }).click();
    await page.getByText('Your Ahoy phones can call 911.').waitFor();
    await page.getByText('Plug one in, and it can.').waitFor();
    if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/9-button.png`, fullPage: true });
    await press(page, 'We’re moving');
    await page.getByRole('button', { name: 'Make the test call' }).waitFor();
    assert.equal(await page.getByRole('button', { name: 'Or dial 933 on a home phone' }).count(), 0, 'nobody can dial 933 on it');
  } finally { await page.close(); }
});

test('another account has to be tested anew, and the line can go away under the page', o, async () => {
  await dad.goto(v.url + '#helm/number');
  // While the line is out of order, no phone says that it can call 911.
  await june.goto(v.url + '#keypad');
  await june.getByText('This phone can call 911.').waitFor();
  await press(dad, 'All settings of this line');
  await dad.locator('dialog').getByLabel('Password').fill('not this one');
  await press(dad, 'Save');
  await june.getByText('This phone can’t call 911 right now.').waitFor();
  await dad.goto(v.url + '#helm');
  await dad.getByText('Your phone line doesn’t work right now, so these phones can’t call 911.').waitFor();
  await dad.goto(v.url + '#helm/number');
  await press(dad, 'All settings of this line');
  await dad.locator('dialog').getByLabel('User name').fill('17775550199');
  await press(dad, 'Save');
  await dad.getByText('911 is off until you’ve checked it again').waitFor();
  await isOpen('Connect it to Ahoy');
  await dad.getByText('Callcentric said no').waitFor();
  await step('911').click();
  await dad.getByText('The line doesn’t work right now.').waitFor();
  assert.equal(await dad.getByText('Your Ahoy phones can call 911').count(), 0);
  await press(dad, 'All settings of this line');
  await press(dad, 'Remove this line');
  await press(dad, 'Remove');
  await press(dad, 'Get a phone number');
  await isOpen('Connect it to Ahoy');
  assert.equal(await step('911').isDisabled(), true);
});

test('nothing went wrong in the browser', o, () => assert.deepEqual(v.problems, []));
