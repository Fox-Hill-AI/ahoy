// A Raspberry Pi with a 2-Mics Pi HAT and a browser call each other. The Raspberry
// Pi is an emulated computer with a pretend sound card and button, see README.md.
// With KIND=phone it is any computer, with a sound card like that of a USB headset.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createConnection } from 'node:net';
import { after, before, test } from 'node:test';
import { addKid, answer, hangUp, hears, live, press, ring, setUp, start, toneShare } from '../family.mjs';

const wait = ms => new Promise(ok => setTimeout(ok, ms));
let v, dad, pi;

// emulate starts the computer. Its room listens at a port of ours.
function emulate(server) {
  const at = 40000 + Math.floor(Math.random() * 9000);
  const p = spawn(process.env.EMULATOR, [server, String(at)], { stdio: ['ignore', 'pipe', 'inherit'] });
  let out = '', all = '';
  p.stdout.setEncoding('utf8');
  p.stdout.on('data', d => { out += d; all += d; });
  const ask = what => new Promise((ok, no) => {
    const c = createConnection(at, '127.0.0.1', () => c.write(what + '\n'));
    c.once('data', d => { c.end(); ok(JSON.parse(d)); });
    c.once('error', no);
  });
  const it = {
    ask, log: () => all,
    async says(what, ms = 30000) {
      for (const end = Date.now() + ms; Date.now() < end; await wait(20)) {
        const m = out.match(what);
        if (m) { out = out.slice(m.index + m[0].length); return m; }
      }
      throw new Error(`it never said ${what}:\n${out}`);
    },
    async push(times = 1) { for (; times > 0; times--) { await ask('press 120'); await wait(200); } },
    async loud(least, what, ms = 15000) {
      let h;
      for (const end = Date.now() + ms; Date.now() < end; await wait(200)) if ((h = await ask('hear 440')).loud > least) return h;
      throw new Error(`${what}: only ${h.loud} loud`);
    },
    async quiet(what, ms = 15000) {
      let h;
      for (const end = Date.now() + ms; Date.now() < end; await wait(200)) if ((h = await ask('hear 440')).loud < .0005) return;
      throw new Error(`${what}: still ${h.loud} loud`);
    },
    stop: () => p.kill('SIGTERM'),
  };
  return it;
}

before(async () => { v = await start(); });
after(async () => { if (process.env.SHOW) console.log(pi.log()); pi?.stop(); await v.stop(); });

test('it starts, and reads out its numbers after a press', async () => {
  dad = await setUp(v, 'Dad', 'The Rivers', { reducedMotion: 'reduce', deviceScaleFactor: 1 });
  await addKid(dad, 'Juniper');
  pi = emulate(v.url.replace('localhost', '10.0.2.2').replace(/\/$/, ''));
  await pi.says(/this (board|computer) is a telephone now/, 60000);
  await pi.push();
  const [, a, b] = await pi.says(/numbers="(\d+) (\d+)"/);
  await pi.loud(.01, 'the numbers');
  await dad.getByRole('button', { name: /^(Add another phone|Set up a phone)$/ }).first().click();
  await dad.getByRole('radio', { name: 'Six numbers' }).click();
  await dad.getByLabel('The six numbers on the new phone').fill(a + b);
  await press(dad, 'Next');
  await press(dad, 'Yes, add it');
  await pi.says(/this is Juniper’s telephone/);
  await dad.getByText('Home phone', { exact: true }).waitFor();
  await pi.quiet('after the welcome it hangs up by itself');
});

test('the browser calls it, and hears no echo', async () => {
  await dad.goto(v.url + '#');
  await dad.reload();
  await press(dad, 'Switch on');
  await dad.locator('.home').waitFor();
  await ring(dad, 'Juniper');
  await pi.loud(.05, 'the bell');
  await pi.push();
  await live(dad);
  await pi.loud(.002, 'the beeps of the browser');
  await wait(3000);
  // In an emulated computer the sound has holes, and after each one the room must be learned again. So this looks
  // for a while without a hole, and asks for less than the tests in internal/hat.
  let echo;
  for (let i = 0; i < 4; i++) { const h = await hears(dad); if (!echo || h.energy < echo.energy) echo = h; }
  await pi.ask('say 600');
  await wait(1500);
  const h = await hears(dad);
  let share = 0;
  for (let i = 0; i < 4 && share < .8; i++) share = await toneShare(dad, 600); // each looks at a sixth of a second, and a hole in there is a sound too
  console.log(`echo ${echo.energy.toExponential(1)}, voice ${h.energy.toExponential(1)}, ${h.packets} packets, ${h.lost} lost, ${share.toFixed(2)} is the hum`);
  assert.ok(h.packets > 100, `${h.packets} packets in 2.5 seconds`);
  assert.ok(share > .8, `only ${share.toFixed(2)} of what Dad hears is the hum`);
  // At the microphones both are about equally loud.
  assert.ok(echo.energy < h.energy / 50, 'Dad hears himself');
  await pi.ask('say 0');
  await hangUp(dad);
  await pi.quiet('it hangs up by itself after the call');
});

test('one press calls the browser, another one hangs up', async () => {
  await wait(1600); // a press right after a call does nothing
  await pi.push();
  await dad.locator('.over.ringing.in').getByText('Juniper', { exact: true }).waitFor();
  await pi.loud(.01, 'it ringing over there');
  await answer(dad);
  await live(dad);
  await pi.ask('say 600');
  await wait(1500);
  assert.ok(await toneShare(dad, 600) > .8, 'Dad does not hear it');
  await pi.push();
  await dad.getByText('Bye!').waitFor();
  await pi.quiet('after hanging up');
});

test('a number pad is plugged in: it calls, answers and hangs up', async () => {
  const one = 79, five = 76, enter = 96, back = 14; // as the kernel calls its keys
  await pi.ask('plug');
  await pi.says(/a keypad is here/);
  await wait(1600);
  await pi.ask(`keys ${one}`);
  await dad.locator('.over.ringing.in').getByText('Juniper', { exact: true }).waitFor();
  await answer(dad);
  await live(dad);
  // The other side hears the keys, as it has to for the menu of a voice mail.
  await wait(1500);
  const press = pi.ask(`keys ${Array(16).fill(five).join(' ')}`);
  const [low, high] = await Promise.all([toneShare(dad, 770), toneShare(dad, 1336)]);
  await press;
  assert.ok(low > .2 && high > .2 && low + high > .8, `key 5 is ${low.toFixed(2)} at 770 Hz and ${high.toFixed(2)} at 1336 Hz`);
  await pi.ask(`keys ${back}`);
  await dad.getByText('Bye!').waitFor();
  await pi.quiet('after hanging up with a key');

  await dad.goto(v.url + '#');
  await ring(dad, 'Juniper');
  await pi.loud(.05, 'the bell');
  await pi.ask(`keys ${five}`);
  await live(dad);
  await hangUp(dad);
  await pi.quiet('it hangs up by itself after the call');

  await wait(1600);
  await pi.ask(`keys ${enter}`);
  await pi.loud(.01, 'the dial tone');
  await pi.ask(`keys ${back}`);
  await pi.quiet('after putting the handset down with a key');

  await pi.ask('plug');
  await pi.says(/a keypad is gone/);
});

test('nothing went wrong in the browser', () => assert.deepEqual(v.problems, []));
