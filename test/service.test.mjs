// A family brings its own calling service, one that the guide in the Helm has never heard of. Two pretend ones are here, both in
// an Asterisk on this computer: the first wants a + in front of every number, the second has its test line for 911 at
// another number than 933.
import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { here, startPBX } from './asterisk/asterisk.mjs';
import { addKid, answer, hangUp, live, pair, press, ring, setUp, start } from './family.mjs';

const o = { skip: here ? false : 'needs the package asterisk' };
let v, pbx, dad, june;
before(async () => { if (here) { pbx = startPBX(); v = await start(); } });
after(async () => { await v?.stop(); pbx?.stop(); });

const step = name => dad.getByRole('button', { name: new RegExp(`^Step \\d: ${name}`) });
const isOpen = async name => { await dad.locator(`[aria-expanded=true][aria-label^="Step"][aria-label*="${name}"]`).waitFor(); };
const shot = name => process.env.SHOTS && dad.screenshot({ path: `${process.env.SHOTS}/own-${name}.png`, fullPage: true });
const said = async words => { await dad.locator('.toast').filter({ hasText: words }).last().waitFor(); };

// The one thing that is not real: a service on the internet doesn’t have the address of this computer.
const faraway = page => page.context().route('**/js/helm-parts.js', async r => {
  const res = await r.fetch(), body = await res.text();
  assert.ok(body.includes('/^(127|10|'));
  r.fulfill({ response: res, body: body.replace('/^(127|10|', '/^(10|') });
});

test('the guide connects any service that lets a phone sign in', o, async () => {
  dad = await setUp(v);
  await faraway(dad);
  await addKid(dad, 'June');
  await dad.reload();
  await press(dad, 'Switch on');
  june = await pair(v, dad, 'June');
  await dad.goto(v.url + '#helm/home');
  await press(dad, 'Get a phone number');
  await dad.getByRole('button', { name: /I bring my own/ }).click();
  await isOpen('Choose a calling service');
  assert.equal(await dad.locator('main').getByText(/Callcentric|1777/).count(), 0, 'talks about Callcentric');
  // Whoever has none yet can change their mind, and back.
  await press(dad, 'Show me one that fits');
  await isOpen('Open an account');
  await press(dad, 'I want another calling service');
  await isOpen('Choose a calling service');
  await shot('1-choose');
  await press(dad, 'I have one that fits');
  await isOpen('Get a number, a login and 911');
  await shot('2-four');
  await press(dad, 'I have them');
  await isOpen('Connect it to Ahoy');

  // Half a server name can't be a calling service, and an email address isn't cut into something that looks like a user name.
  await dad.getByLabel('Server').fill('newyork1');
  await dad.getByLabel('User name').fill('dad@gmail.com');
  await dad.getByLabel('Password').fill('the one for the website');
  await press(dad, 'Connect');
  await said('Type the whole name of their server');
  // Somebody copies the whole address from the website, twice, and takes the wrong one of two passwords.
  await dad.getByLabel('Server').fill(`sip:123456_ahoy@${pbx.sip}`);
  await dad.getByLabel('User name').fill(`123456_ahoy@${pbx.sip}`);
  await shot('3-connect');
  await press(dad, 'Connect');
  await dad.getByText('said no. Check the user name and the password.').waitFor();
  await dad.getByText('Many services have two passwords').waitFor();
  await shot('3-connect-wrong');
  // News in the very moment of the press draws the page again, too, before the browser says that something has opened.
  await dad.getByText('They gave me more than that').evaluate(e => { e.click(); dispatchEvent(new HashChangeEvent('hashchange')); });
  assert.equal(await dad.getByLabel('Dial first').isVisible(), true, 'news has closed what was just opened');
  await dad.getByLabel('Connection').selectOption('TCP');
  await dad.getByLabel('Dial first').fill('+');
  // News from the server draws the page again. What is open and typed stays.
  await june.goto(v.url + '#you');
  await dad.evaluate(() => { document.activeElement.blur(); dispatchEvent(new HashChangeEvent('hashchange')); });
  assert.equal(await dad.getByLabel('Dial first').inputValue(), '+');
  assert.equal(await dad.getByLabel('Dial first').isVisible(), true, 'what was open has closed');
  await dad.getByLabel('Password').fill('battery staple');
  await shot('3-connect-more');
  await press(dad, 'Try again');
  await isOpen('Your new number');
  await dad.getByLabel('Your phone number').fill('646 555 018');
  await press(dad, 'Save');
  await said('Type all ten digits');
  await dad.getByLabel('Your phone number').fill('+1 646 555 018');
  await press(dad, 'Save');
  await said('Type all ten digits');
  // A number of another country keeps its +, so the sheet with all settings can be saved, too.
  await dad.getByLabel('Your phone number').fill('+44 20 7946 0018');
  await press(dad, 'Save');
  await dad.getByText('+442079460018').waitFor();
  await isOpen('911');
  await dad.getByText('This works in the US and Canada only.').waitFor();
  await press(dad, 'All settings of this line');
  await press(dad, 'Save');
  await dad.locator('dialog').waitFor({ state: 'detached' });
  await step('Your new number').click();
  assert.equal(await dad.getByLabel('Your phone number').inputValue(), '+442079460018');
  await dad.getByLabel('Your phone number').fill('+1 646 555 0188');
  await shot('4-number');
  await press(dad, 'Save');
  await dad.getByText('(646) 555-0188').waitFor();
  await isOpen('911');
});

test('911 takes the address and the test call, as with Callcentric', o, async () => {
  await shot('5-911');
  await dad.getByLabel('Your address').fill('Harbor');
  await press(dad, 'Make the test call');
  await said('Type the whole address');
  await dad.getByLabel('Your address').fill('12 Harbor Street, Brooklyn NY 11231');
  await press(dad, 'Make the test call');
  await live(dad);
  await hangUp(dad);
  await pbx.idle();
  await press(dad, 'No');
  await dad.getByText('look that 911 is on for your number, and that it has this address').waitFor();
  await shot('5-911-no');
  await press(dad, 'Make the test call');
  await live(dad);
  await hangUp(dad);
  await press(dad, 'Yes, it did');
  await isOpen('Who rings, and who can call');
  await june.goto(v.url + '#keypad');
  await june.getByText('This phone can call 911.').waitFor();
  await shot('6-people');
});

test('calls both ways, with the + that this service wants', o, async () => {
  await press(dad, 'Add a number for June');
  const box = dad.locator('dialog');
  await box.getByLabel('Name').fill('Aunt Rose');
  await box.getByLabel('Number').fill('(505) 555-0142');
  await press(dad, 'Add to the crew');
  await dad.getByText('Connected. The address for 911 is confirmed.').waitFor();
  await dad.getByText('Some want a + in front').waitFor(); // when it can be tried, and not before
  await shot('6-try');
  await press(dad, 'Both work');
  await dad.getByText('Some want a + in front').waitFor({ state: 'detached' });
  await dad.getByRole('button', { name: 'Step 6: Who rings, and who can call, done' }).waitFor();
  assert.equal(await dad.locator('[aria-label^="Step"][aria-label$=", done"]').count(), 6);
  await june.goto(v.url + '#');
  await ring(june, 'Aunt Rose');
  await live(june);
  await hangUp(june);
  await pbx.idle();
  assert.match(pbx.cli('dialplan show globals'), /LAST_STATUS=\+15055550142/);
  await june.locator('.over').waitFor({ state: 'detached' });
  pbx.from('aunt', '123456_ahoy', '601');
  await june.locator('.over.ringing.in').getByText('Aunt Rose').waitFor();
  await answer(june);
  await live(june);
  await hangUp(june);
  await pbx.idle();
  await june.goto(v.url + '#keypad');
  for (const k of '911') await june.locator('.twelve').getByRole('button', { name: new RegExp('^' + k) }).click();
  await june.getByRole('button', { name: 'Call', exact: true }).click();
  await live(june);
  assert.match(pbx.cli('dialplan show globals'), /LAST_STATUS=911 from 16465550188/, 'the + went in front of 911, too');
  await hangUp(june);
  await pbx.idle();
});

test('911 can be switched off, and a line goes away', o, async () => {
  await dad.goto(v.url + '#helm/home');
  await dad.getByRole('button', { name: /Home number.*\(646\) 555-0188\. Connected, 911 set up/ }).click();
  await step('911').click();
  await press(dad, 'Switch 911 off');
  await shot('7-off');
  await press(dad, 'Switch it off');
  await june.goto(v.url + '#keypad');
  await june.getByText('This phone can’t call 911.').waitFor();
  // Another captain removes the line while the page is open.
  await dad.getByLabel('Your address').fill('13 Harbor Street, Brooklyn NY 11231');
  await dad.getByLabel('Your address').blur();
  await dad.evaluate(() => fetch('api/v1/lines/' + location.hash.split('/')[2], { method: 'DELETE' }));
  await dad.getByRole('button', { name: 'Get a phone number' }).waitFor();
});

test('the form for people who know leads to the same steps, and a test line can have another number', o, async () => {
  await dad.goto(v.url + '#helm/home');
  await press(dad, 'Connect a phone line');
  const box = dad.locator('dialog');
  await box.getByLabel('Name', { exact: true }).fill('The other one');
  await box.getByLabel('Server').fill(pbx.sip);
  await box.getByLabel('User name').fill('654321_ahoy');
  await box.getByLabel('Password').fill('battery staple');
  await box.getByLabel('Phone number').fill('646 555 0199');
  await press(dad, 'Connect');
  await isOpen('911');
  await dad.getByLabel('Your address').fill('7 Mill Lane, Hudson NY 12534');
  await press(dad, 'Make the test call');
  await dad.getByText('The test call didn’t get through').first().waitFor();
  await shot('8-no-test-line');
  await press(dad, 'Done');
  await dad.locator('.over').waitFor({ state: 'detached' });
  assert.equal(await dad.getByRole('button', { name: 'Yes, it did' }).count(), 0, 'nobody has heard an address');
  await dad.getByText('I don’t hear my address').click();
  await shot('8-other-number');
  await dad.getByLabel('Number of their test line').fill('1 (555) 555-0911');
  await press(dad, 'Call this number');
  await live(dad);
  await hangUp(dad);
  await pbx.idle();
  await dad.getByText('Did the voice say that 911 works?').waitFor();
  await shot('8-question');
  // It didn't read out an address. So somebody has to look it up, and can still change their mind.
  await press(dad, 'Yes, it did');
  await dad.locator('dialog').getByText('Go on only if 911 gets this address: 7 Mill Lane, Hudson NY 12534').waitFor();
  await shot('8-address');
  await press(dad, 'Never mind');
  await dad.locator('dialog').waitFor({ state: 'detached' });
  assert.equal(await dad.getByText('Connected. The address for 911 is confirmed.').count(), 0, 'nobody has said that the address is right');
  await press(dad, 'Yes, it did');
  await press(dad, 'Yes, I checked');
  await dad.getByText('Connected. The address for 911 is confirmed.').waitFor();
  await june.getByText('This phone can call 911.').waitFor();
  // From every phone of the home, 933 still reaches it.
  for (const k of '933') await june.locator('.twelve').getByRole('button', { name: new RegExp('^' + k) }).click();
  await june.getByRole('button', { name: 'Call', exact: true }).click();
  await live(june);
  await hangUp(june);
  await pbx.idle();
});

test('if the test line says that 911 is off, no phone claims it any more', o, async () => {
  await step('911').click();
  await press(dad, 'Make the test call again');
  await live(dad);
  await hangUp(dad);
  await press(dad, 'No');
  await dad.getByText('Then 911 stays off for now').waitFor();
  await june.getByText('This phone can’t call 911.').waitFor();
  await pbx.idle();
});

test('a service without a test line has to confirm 911 itself', o, async () => {
  await dad.getByLabel('Your address').fill('9 Orchard Road, Hudson NY 12534');
  await dad.getByText('I don’t hear my address').click();
  await press(dad, 'They have no test line');
  await dad.locator('dialog').getByText('gets this address: 9 Orchard Road, Hudson NY 12534').waitFor();
  await shot('8-confirm');
  await dad.locator('dialog').getByRole('button', { name: 'Never mind' }).click();
  await press(dad, 'They have no test line');
  await press(dad, 'Yes, they have');
  await dad.getByText('Your phones can call 911 now').waitFor();
  await dad.goto(v.url + '#helm/home');
  await dad.getByRole('button', { name: /The other one.*Connected, 911 set up/ }).click();
  await step('911').click();
  await dad.getByText('9 Orchard Road, Hudson NY 12534').waitFor();
  // A new number: 911 may know the address of the old one only.
  await step('Your new number').click();
  await dad.getByLabel('Your phone number').fill('646 555 0177');
  await press(dad, 'Save');
  await said('Now check 911 again');
  await isOpen('911');
  await dad.getByText('nobody has checked this address yet').waitFor();
  await june.getByText('This phone can call 911.').waitFor();
});

test('a second line speaks for itself, and not for the whole home', o, async () => {
  await dad.goto(v.url + '#helm/home');
  await press(dad, 'Connect a phone line');
  const box = dad.locator('dialog');
  await box.getByLabel('Name', { exact: true }).fill('Second');
  await box.getByLabel('Server').fill(pbx.sip);
  await box.getByLabel('User name').fill('123456_ahoy');
  await box.getByLabel('Password').fill('battery staple');
  await press(dad, 'Connect');
  await step('911').click();
  await dad.getByText('Never call 911 to try it').waitFor();
  assert.equal(await dad.getByText('Until then').count(), 0, 'says that 911 doesn’t work, but it does over the first line');
  await dad.getByLabel('Your address').fill('7 Mill Lane, Hudson NY 12534');
  await press(dad, 'Make the test call');
  await live(dad);
  await hangUp(dad);
  await press(dad, 'Yes, it did');
  await said('Your phones can call 911 now');
  await step('911, done').click(); // before the news, this step is still open, and the press closes it
  // The other one has a new number, and nobody has checked it since.
  await dad.getByText('The other one can call 911, too, but nobody has checked its address yet').waitFor();
  await shot('9-two');
  await press(dad, 'Switch 911 off');
  await dad.locator('dialog').getByText('your Ahoy phones call 911 over The other one. Nobody has checked its address yet').waitFor();
  await press(dad, 'Never mind');
  await dad.locator('dialog').waitFor({ state: 'detached' });
  await dad.goto(v.url + '#helm/home');
  await dad.getByRole('button', { name: /The other one/ }).click();
  await dad.getByText('nobody has checked this address yet').waitFor();
  await dad.getByText('I don’t hear my address').click();
  await press(dad, 'They have no test line');
  await press(dad, 'Yes, they have');
  await dad.getByText('Your phones can call 911 now').waitFor();
  // Its calling service has said so. Nobody has made a test call that could be made again.
  await step('911, done').click();
  await dad.getByText('Second can call 911, too, and sends help to 7 Mill Lane').waitFor();
  assert.equal(await dad.getByRole('button', { name: 'Make the test call again' }).count(), 0);
  await dad.getByRole('button', { name: 'Make the test call', exact: true }).waitFor();
  await press(dad, 'Switch 911 off');
  await dad.locator('dialog').getByText('Your Ahoy phones still call 911 over Second, and help goes to 7 Mill Lane').waitFor();
  await press(dad, 'Switch it off');
  await dad.getByText('Never call 911 to try it').waitFor();
  assert.equal(await dad.getByRole('button', { name: 'Yes, it did' }).isVisible(), false, 'an old test call switches 911 on again');
  await june.getByText('This phone can call 911.').waitFor();
  await pbx.idle();
});

test('in another country, the calling service confirms its own number for help', o, async () => {
  const w = await start({ args: ['--emergency', '999,112'] });
  try {
    const mum = await setUp(w);
    await faraway(mum);
    await addKid(mum, 'Finn');
    await mum.reload();
    await press(mum, 'Switch on');
    const finn = await pair(w, mum, 'Finn');
    await mum.goto(w.url + '#helm/home');
    await press(mum, 'Connect a phone line');
    const box = mum.locator('dialog');
    await box.getByLabel('Name', { exact: true }).fill('Home');
    await box.getByLabel('Server').fill(pbx.sip);
    await box.getByLabel('User name').fill('654321_ahoy');
    await box.getByLabel('Password').fill('battery staple');
    await box.getByLabel('Phone number').fill('20 7946 0018'); // ten digits, but not in the US
    await press(mum, 'Connect');
    await mum.locator('.toast').filter({ hasText: 'Start the phone number with + and the country' }).waitFor();
    await box.getByLabel('Phone number').fill('+44 20 7946 0018');
    await press(mum, 'Connect');
    await mum.getByRole('button', { name: 'Step 5: 999', exact: true }).waitFor();
    await mum.getByRole('button', { name: /^Step 4: Your new number/ }).click();
    await mum.getByLabel('Your phone number').fill('20 7946 0018'); // ten digits, but not in the US
    await press(mum, 'Save');
    await mum.locator('.toast').filter({ hasText: 'Start with + and the country' }).waitFor();
    await mum.getByRole('button', { name: 'Step 5: 999', exact: true }).click();
    await mum.getByLabel('Your address').fill('4 Quay Street, Bristol BS1 4AA');
    if (process.env.SHOTS) await mum.screenshot({ path: `${process.env.SHOTS}/own-999.png`, fullPage: true });
    await press(mum, 'They’ve confirmed it');
    await press(mum, 'Yes, they have');
    await mum.getByText('Connected. The address for 999 is confirmed.').waitFor();
    assert.equal(await mum.locator('main').getByText('911').count(), 0, 'talks about 911');
    await finn.goto(w.url + '#keypad');
    await finn.getByText('This phone can call 999.').waitFor();
    assert.deepEqual(w.problems, []);
  } finally { await w.stop(); }
});

test('nothing went wrong in the browser', o, () => assert.deepEqual(v.problems, []));
