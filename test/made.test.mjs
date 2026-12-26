// A phone that somebody made and a browser call each other. The homemade phone is a hum on a WebSocket, see made.mjs. The
// server, the browser and the sound are real.
import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { addKid, answer, hangUp, hears, live, press, ring, setUp, start, toneShare } from './family.mjs';
import { Phone } from './made.mjs';

let v, dad;
const phones = [];
before(async () => { v = await start({ args: ['--debug'] }); dad = await setUp(v); });
after(async () => { phones.forEach(p => p.cut()); await v.stop(); });

// Theo's has only a button. It says how often somebody pressed that as a key.
for (const [kid, sound, keys] of [['Juniper', 'ulaw', true], ['Theo', 'pcm', false]]) test(`${kid}'s phone, with ${sound}`, async t => {
  const p = new Phone(v.url, { name: `${kid}'s tin can`, sound, keys });
  phones.push(p);
  const code = async () => {
    const before = v.log().match(/numbers="/g)?.length ?? 0;
    p.lift();
    for (let i = 0; i < 100; i++, await new Promise(ok => setTimeout(ok, 50))) {
      const all = [...v.log().matchAll(/numbers="(\d+) (\d+)"/g)];
      if (all.length > before) return all[before][1] + all[before][2];
    }
    throw new Error('it never read out its numbers');
  };

  await t.test('a captain adds it with the numbers it reads out', async () => {
    await addKid(dad, kid);
    await p.connect();
    assert.equal((await p.hears({ type: 'is' })).state, 'new');
    const six = await code();
    await dad.getByRole('button', { name: /^(Add another phone|Set up a phone)$/ }).first().click();
    await dad.getByRole('radio', { name: 'Six numbers' }).click();
    await dad.getByLabel('The six numbers on the new phone').fill(six);
    await press(dad, 'Next');
    await press(dad, 'Yes, add it');
    await p.hears({ type: 'is', state: 'ready' });
    p.hang();
    const row = dad.locator('.item').filter({ hasText: `${kid}'s tin can` });
    await row.filter({ hasText: 'Switched on' }).waitFor();
    assert.equal(/no keypad, so it can’t call 911 or Help/.test(await row.innerText()), !keys, await row.innerText());
  });

  await t.test('the browser calls it', async () => {
    await dad.goto(v.url + '#');
    await dad.reload();
    if (kid === 'Juniper') await press(dad, 'Switch on');
    else await dad.getByRole('button', { name: 'Switch on' }).click({ timeout: 2000 }).catch(() => {});
    await dad.locator('.home').waitFor();
    await ring(dad, kid);
    await p.hears({ type: 'ring', name: 'Dad' });
    p.hz = 600;
    p.lift();
    await p.hears({ type: 'quiet' });
    await live(dad);
    const h = await hears(dad);
    assert.ok(h.packets > 100, `Dad gets ${h.packets} packets in 2.5 seconds`);
    const share = await toneShare(dad, 600);
    assert.ok(share > .8, `only ${share.toFixed(2)} of what Dad hears is the hum of the phone`);
    await hangUp(dad);
    await p.tone(350, 'the dial tone after the call');
    p.hang();
  });

  await t.test('it calls the browser with one key', async () => {
    p.lift();
    await p.tone(350, 'the dial tone');
    p.key('1');
    await dad.locator('.over.ringing.in').getByText(kid, { exact: true }).waitFor();
    await p.tone(440, 'it ringing');
    await answer(dad);
    await live(dad);
    assert.ok(await toneShare(dad, 600) > .8, 'Dad does not hear the phone');
    p.hang();
    await dad.getByText('Bye!').waitFor();
  });
});
