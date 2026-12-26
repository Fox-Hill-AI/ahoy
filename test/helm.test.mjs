// What a parent can do from the Helm, and what a kid can ask for.
import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { addKid, answer, hangUp, link, live, met, pair, press, ring, setUp, start } from './family.mjs';

let v, dad, mia, theo, eva, leo;
before(async () => { v = await start(); });
after(async () => { await v.stop(); });

const at = (page, where) => page.goto(v.url + '#helm' + where);
const kid = async (page, name) => { await at(page, ''); await page.locator('.kidcard').getByRole('button', { name: new RegExp('^' + name) }).first().click(); await page.getByRole('heading', { name, level: 1 }).waitFor(); };
const over = page => page.locator('.over').waitFor({ state: 'detached' });

test('five steps lead a parent and a kid to the first call', async () => {
  dad = await setUp(v);
  await dad.getByRole('heading', { name: 'Who gets the first phone?' }).waitFor();
  await addKid(dad, 'Mia');
  await at(dad, '');
  await dad.getByText('0 of 5 steps to the first call').waitFor();
  await press(dad, 'Go through the hours');
  await dad.getByRole('heading', { name: 'Mia’s hours' }).waitFor();
  await press(dad, 'Save the hours');
  await dad.getByRole('heading', { name: 'Mia', level: 1 }).waitFor();
  mia = await pair(v, dad, 'Mia', { flag: 'bolt' });
  await at(dad, '');
  await dad.getByRole('button', { name: 'Add the first friend or grandparent' }).waitFor(); // hours, phone and flag are done
  await dad.getByText('3 of 5 steps to the first call').waitFor();
});

test('a phone is set up with a picture to scan', async () => {
  await addKid(dad, 'Theo');
  const made = dad.waitForResponse(r => r.url().endsWith('/api/v1/invites'));
  await dad.getByRole('button', { name: 'Set up a phone', exact: true }).last().click();
  await dad.getByRole('img', { name: 'A code that makes a phone Theo’s' }).waitFor();
  theo = await v.open((await (await made).json()).path.slice(1));
  theo.who = 'Theo';
  await theo.getByRole('heading', { name: 'Theo’s new phone' }).waitFor();
  await press(theo, 'Yes, set it up');
  await press(theo, 'That’s my flag');
  await theo.locator('.home').waitFor();
  await dad.locator('dialog').waitFor({ state: 'detached' }); // the picture goes away by itself
});

test('a link opened on the wrong phone changes nothing', async () => {
  await kid(dad, 'Mia');
  const to = await link(dad, /^A grandparent/, 'Grandma'), tab = await dad.context().newPage();
  await tab.goto(v.url + to);
  await tab.getByRole('heading', { name: 'This is Dad’s phone' }).waitFor();
  await tab.getByRole('button', { name: 'Copy the link' }).waitFor();
  await press(tab, 'Back to my phone');
  await press(tab, 'Switch on');
  await tab.locator('.home').waitFor();
  await tab.close();
  const gran = await v.open(to);
  gran.who = 'Grandma';
  await press(gran, 'I’m in');
  await press(gran, 'Switch on');
  await gran.locator('.home').waitFor();
  await mia.locator('.dial').getByRole('button', { name: 'Grandma' }).waitFor();
});

test('a stranger who got hold of a friend’s link gets nowhere', async () => {
  await kid(dad, 'Mia');
  const to = await link(dad, /^A friend/, 'Leo'), thief = await v.open(to);
  thief.who = 'a stranger';
  await thief.getByLabel('Your first name').fill('Mallory');
  await thief.getByLabel('What do you call your home?').fill('Nowhere');
  await press(thief, 'Yes, they can call');
  await press(thief, 'Switch on');
  await thief.getByRole('heading', { name: 'Almost there: Leo and Mia' }).waitFor();
  await mia.locator('.dial').getByRole('button', { name: 'Grandma' }).waitFor();
  assert.equal(await mia.locator('.dial').getByRole('button', { name: /^Leo/ }).count(), 0, 'Mia sees somebody whom Dad hasn’t confirmed');
  await at(dad, '');
  await press(dad, 'Not them');
  await thief.getByRole('heading', { name: 'Almost there: Leo and Mia' }).waitFor({ state: 'detached' });
  await at(dad, '/home');
  await dad.getByRole('button', { name: /^Nowhere/ }).click();
  await press(dad, 'Remove this family');
  await thief.context().close();
});

test('the right family gets in, with the same four numbers on both sides', async () => {
  await kid(dad, 'Mia');
  eva = await v.open(await link(dad, /^A friend/, 'Leo'));
  eva.who = 'Eva';
  await eva.getByText('Before you say yes').waitFor();
  await eva.getByLabel('Your first name').fill('Eva');
  await eva.getByLabel('What do you call your home?').fill('Mill Lane');
  await press(eva, 'Yes, they can call');
  await press(eva, 'Switch on');
  const told = await eva.locator('.four').getAttribute('aria-label');
  await at(dad, '');
  assert.equal(await dad.locator('.four').getAttribute('aria-label'), told);
  await met(dad);
  await kid(eva, 'Leo');
  leo = await pair(v, eva, 'Leo');
});

test('hushing a phone during a call lets them say goodbye', async () => {
  await ring(mia, 'Leo');
  await answer(leo);
  await Promise.all([live(mia), live(leo)]);
  await at(dad, '');
  await dad.getByText('Mia is talking with Leo').waitFor();
  await kid(dad, 'Mia');
  await dad.getByRole('button', { name: 'Hush' }).first().click();
  await dad.getByRole('button', { name: /^For an hour/ }).click();
  await dad.getByRole('button', { name: /^Let them say goodbye/ }).click();
  await mia.getByText(/Two more minutes/).waitFor();
  await leo.getByText(/Two more minutes/).waitFor();
  await hangUp(leo);
  await Promise.all([over(mia), over(leo)]);
  await mia.getByRole('heading', { name: 'Hushed' }).waitFor();
});

test('a kid asks to call now, and a parent opens the phone', async () => {
  await mia.locator('.dial').getByRole('button', { name: /^Leo/ }).click();
  await press(mia, 'Ask to call Leo');
  await at(dad, '');
  await dad.getByRole('heading', { name: 'Mia would like to call Leo now' }).waitFor();
  await press(dad, 'Yes, open it');
  await dad.getByRole('button', { name: /^Until .*15 minutes/ }).click();
  await dad.getByRole('heading', { name: 'Mia would like to call Leo now' }).waitFor({ state: 'detached' });
  await mia.getByText(/^Your whole crew can call until/).waitFor();
  await press(mia, 'Call Leo');
  await answer(leo);
  await live(mia);
  await hangUp(mia);
  await Promise.all([over(mia), over(leo)]);
});

test('hushing can also end a call at once', async () => {
  await ring(mia, 'Leo');
  await answer(leo);
  await live(mia);
  await kid(dad, 'Mia');
  await press(dad, 'Usual hours'); // it’s afternoon, so the call goes on
  await dad.getByRole('button', { name: 'Hush' }).first().click();
  await dad.getByRole('button', { name: /^For an hour/ }).click();
  await dad.getByRole('button', { name: /^End it now/ }).click();
  await mia.locator('.over.over').getByText('A grown-up ended the call.').waitFor();
  await Promise.all([mia, leo].map(p => p.locator('.over.over').getByRole('button', { name: 'Done' }).click()));
});

test('a kid asks in their own words', async () => {
  await mia.goto(v.url + '#you');
  await press(mia, 'Something else');
  await mia.getByLabel('Or in your own words').fill('Can I stay up later on Friday?');
  await press(mia, 'Ask');
  await at(dad, '');
  await dad.getByText('“Can I stay up later on Friday?”').waitFor();
  await dad.locator('.ask', { hasText: 'stay up' }).getByRole('button', { name: 'Yes' }).click();
  await mia.getByText(/^Dad said yes/).first().waitFor();
  await mia.goto(v.url + '#');
});

test('a day off counts for all kids', async () => {
  await kid(dad, 'Mia');
  await dad.getByRole('button', { name: /^Days off/ }).click();
  await press(dad, 'Tomorrow');
  await dad.locator('dialog .item', { hasText: 'Tomorrow' }).waitFor();
  await dad.keyboard.press('Escape');
  await kid(dad, 'Theo');
  await dad.getByRole('button', { name: /^Days off/ }).click();
  await dad.locator('dialog .item', { hasText: 'Tomorrow' }).waitFor();
  await dad.keyboard.press('Escape');
});

test('a call for help that nobody answers waits at the Helm', async () => {
  await at(dad, '');
  await press(mia, 'Help');
  await dad.locator('.over.ringing.in').getByRole('button', { name: 'Not now' }).click();
  await mia.getByRole('heading', { name: 'Find a grown-up' }).waitFor();
  await press(mia, 'Done');
  await dad.getByRole('heading', { name: 'Mia pressed Help, and nobody answered' }).waitFor();
  await press(dad, 'I’ve seen it');
  await dad.getByRole('heading', { name: /pressed Help/ }).waitFor({ state: 'detached' });
});

test('an open page never hides a call for help', async () => {
  await kid(dad, 'Mia');
  await press(dad, 'Add somebody');
  await press(mia, 'Help');
  await answer(dad);
  await live(mia);
  await hangUp(mia);
  await dad.locator('.over').waitFor({ state: 'detached' });
  await dad.locator('dialog').getByRole('heading', { name: 'Who can call Mia?' }).waitFor(); // and comes back after it
  await dad.keyboard.press('Escape');
});

test('news doesn’t take away the button that is being pressed', async () => {
  await mia.goto(v.url + '#you');
  await press(mia, 'Something else');
  await mia.getByLabel('Or in your own words').fill('Can we get pizza?');
  await at(dad, '');
  const b = await dad.locator('.kidcard').getByRole('button', { name: /^Theo/ }).first().boundingBox();
  await dad.mouse.move(b.x + b.width / 2, b.y + b.height / 2);
  await dad.mouse.down();
  await press(mia, 'Ask');
  await mia.locator('dialog').waitFor({ state: 'detached' });
  await dad.waitForTimeout(300);
  assert.equal(await dad.getByText('“Can we get pizza?”').count(), 0, 'draws the page again under the finger');
  await dad.mouse.up();
  await dad.getByRole('heading', { name: 'Theo', level: 1 }).waitFor();
  await at(dad, '');
  await dad.locator('.ask', { hasText: 'pizza' }).getByRole('button', { name: 'Yes' }).click();
  await mia.goto(v.url + '#');
});

test('everything a parent changed is written down', async () => {
  await at(dad, '/changes');
  for (const what of [/^Dad added Mia/, /^Dad hushed Mia’s phone until/, /^Dad opened Mia’s phone until/, /^Dad gave Mia and Theo .* off/]) await dad.getByText(what).first().waitFor();
});

// The server of a box tells the Helm about telephones that belong to nobody yet. Only that part is pretend here.
test('a new home phone at the box is given to a kid', async () => {
  let waits = true, sent;
  await dad.routeWebSocket(/\/phone$/, ws => {
    const server = ws.connectToServer();
    server.onMessage(m => { const d = JSON.parse(m); if (d.helm && waits) d.helm.waiting = [{ code: '123456', name: 'Home phone' }]; ws.send(JSON.stringify(d)); });
  });
  await dad.route('**/pair/decide', r => { sent = r.request().postDataJSON(); waits = false; return r.fulfill({ json: {} }); });
  const again = async () => { await dad.reload(); await press(dad, 'Switch on'); await at(dad, ''); };
  await again();
  await dad.getByRole('heading', { name: 'A new home phone is here' }).waitFor();
  await press(dad, 'Choose whose phone it is');
  await dad.locator('dialog').getByRole('button', { name: 'Mia' }).click();
  await dad.getByText('It’s Mia’s phone now').waitFor();
  assert.deepEqual({ ...sent, person: !!sent.person }, { code: '123456', name: 'Home phone', person: true });
  await dad.unroute('**/pair/decide');
  await again();
  await dad.locator('.kidcard').first().waitFor();
  assert.equal(await dad.getByText('A new home phone is here').count(), 0);
});

test('four digits keep kids out of the Helm', async () => {
  await at(dad, '/home');
  await press(dad, 'Add a grown-up');
  await dad.locator('dialog input').first().fill('Mom');
  await press(dad, 'Make the link');
  const url = await dad.locator('.linkbox').textContent();
  await press(dad, 'Done');
  const mom = await v.open(url.slice(url.indexOf('#join=')));
  mom.who = 'Mom';
  await press(mom, 'Go to the Helm');
  await press(mom, 'Switch on');
  await mom.locator('.kidcard').first().waitFor();
  await dad.getByRole('heading', { name: 'Look here' }).waitFor(); // a new captain is never a secret
  await press(dad, 'Got it');
  await press(dad, 'Set four digits');
  await dad.getByRole('textbox', { name: 'Four digits' }).fill('2468');
  await press(dad, 'Use these');
  await mom.getByRole('heading', { name: 'Four digits' }).waitFor();
  assert.equal(await mom.locator('.kidcard').count(), 0, 'the Helm is still open on Mom’s phone');
  await mom.getByLabel('The four digits of the Helm').fill('2468');
  await mom.locator('.kidcard').first().waitFor();
});

test('no page made a complaint', () => assert.deepEqual(v.problems, []));
