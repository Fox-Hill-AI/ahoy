// The phone in one page of Python, from docs/make-a-phone.md, calls a real server. Only its sound card is pretended.
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { join } from 'node:path';
import { after, test } from 'node:test';
import { addKid, hangUp, live, press, ring, setUp, start, toneShare } from './family.mjs';

const python = process.env.PYTHON || 'python3', skip = spawnSync(python, ['-c', 'import websockets']).status !== 0 && 'it needs "pip install websockets"';
let v, p, log = '';
after(async () => { p?.kill(); await v?.stop(); });

const says = async (want, ms = 15000) => {
  for (const end = Date.now() + ms, from = log.length; Date.now() < end; await new Promise(ok => setTimeout(ok, 20))) {
    const m = log.slice(Math.max(0, from - 200)).match(want);
    if (m) { log = ''; return m; }
  }
  throw new Error(`it never said ${want}, but ${log}`);
};

test('a phone in one page of Python', { skip }, async () => {
  v = await start({ args: ['--debug'] });
  const dad = await setUp(v);
  await addKid(dad, 'Juniper');
  p = spawn(python, ['-u', join(import.meta.dirname, '../kit/python/phone.py'), v.url], { env: { ...process.env, HOME: v.dir, PYTHONPATH: join(import.meta.dirname, 'pretend') } });
  p.stdout.on('data', d => { log += d; });
  p.stderr.on('data', d => { log += d; });
  await says(/Hello! Type u/);
  p.stdin.write('u\n');
  let m;
  for (let i = 0; !(m = v.log().match(/numbers="(\d+) (\d+)"/)); i++, await new Promise(ok => setTimeout(ok, 50))) assert.ok(i < 200, log);
  await dad.getByRole('button', { name: /^(Add another phone|Set up a phone)$/ }).first().click();
  await dad.getByRole('radio', { name: 'Six numbers' }).click();
  await dad.getByLabel('The six numbers on the new phone').fill(m[1] + m[2]);
  await press(dad, 'Next');
  await press(dad, 'Yes, add it');
  await says(/Ready for calls/);
  await says(/hears 350 440/, 30000);
  p.stdin.write('d\n');

  await dad.goto(v.url + '#');
  await dad.reload();
  await press(dad, 'Switch on');
  await dad.locator('.home').waitFor();
  await ring(dad, 'Juniper');
  await says(/Dad is calling/);
  p.stdin.write('u\n');
  await live(dad);
  assert.ok(await toneShare(dad, 600) > .8, 'Dad does not hear it');
  await hangUp(dad);
  await says(/hears 350 440/);
  p.stdin.write('1\n');
  await dad.locator('.over.ringing.in').getByText('Juniper', { exact: true }).waitFor();
  await says(/hears 440 480/);
});
