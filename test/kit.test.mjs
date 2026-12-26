// The program of the kit's phone and a real server. Its hands, its voice and its ear are pretended, see kit/pretend. It runs
// as a Linux program here. KIT=esp32 takes the program for the chip instead, on an emulated one: see kit/esp32/README.md.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { connect, createServer } from 'node:net';
import { join } from 'node:path';
import { createInterface } from 'node:readline';
import { after, before, test } from 'node:test';
import { addKid, answer, hangUp, live, press, ring, setUp, start, toneShare } from './family.mjs';
import { Phone } from './made.mjs';

const kit = join(import.meta.dirname, '../kit'), chip = process.env.KIT === 'esp32';

// Way is a way to the server that can break.
class Way {
  async open(to) {
    this.all = new Set();
    this.server = createServer(a => {
      if (this.shut) return a.destroy();
      const b = connect(to, '127.0.0.1');
      for (const [x, y] of [[a, b], [b, a]]) {
        this.all.add(x);
        x.on('data', d => y.write(d)).on('error', () => {}).on('close', () => { this.all.delete(x); y.destroy(); });
        if (this.held) x.pause();
      }
    });
    await new Promise(ok => this.server.listen(0, '0.0.0.0', ok));
    this.port = this.server.address().port;
    return this;
  }
  hold(on) { this.held = on; for (const x of this.all) on ? x.pause() : x.resume(); }
  cut(shut) { this.shut = shut; for (const x of this.all) x.destroy(); }
  close() { this.cut(true); this.server.close(); }
}

// Made is the phone. It prints what is going on.
class Made {
  news = [];
  constructor(port, dir, web = 0) {
    if (chip) {
      this.p = spawn(join(kit, 'esp32/emulate.sh'), [port && `http://10.0.2.2:${port}`, join(dir, 'flash.bin'), web], { stdio: 'pipe' });
    } else {
      execFileSync('make', ['-C', join(kit, 'linux')], { stdio: 'pipe' });
      this.p = spawn(join(kit, 'linux/phone'), ['-pretend', `127.0.0.1:${port}`], { stdio: 'pipe', env: { ...process.env, AHOY_PHONE: join(dir, 'phone') } });
    }
    this.log = '';
    createInterface(this.p.stdout).on('line', l => { this.log += l + '\n'; const m = l.match(/phone: (.*)/); if (m) this.news.push(m[1].trim()); });
    this.p.stderr.on('data', d => { this.log += d; });
  }
  do(what) { this.p.stdin.write(what + '\n'); }
  async says(want, ms = 15000) {
    for (const end = Date.now() + ms; Date.now() < end; await new Promise(ok => setTimeout(ok, 20))) {
      const i = this.news.findIndex(x => want instanceof RegExp ? want.test(x) : x === want);
      if (i >= 0) return this.news.splice(0, i + 1).at(-1);
    }
    throw new Error(`the phone never said ${want}, but ${JSON.stringify(this.news)}\n${this.log.slice(-3000)}`);
  }
  async stop() { const gone = new Promise(ok => this.p.on('exit', ok)); this.p.stdin.end(); this.p.kill(); await gone; }
}

let v, dad, way, p, friend;
before(async () => {
  v = await start({ args: ['--debug'] });
  dad = await setUp(v);
  way = await new Way().open(new URL(v.url).port);
  p = new Made(way.port, v.dir);
}, { timeout: 60000 });
after(async () => { await p?.stop(); friend?.cut(); way?.close(); await v?.stop(); });

async function add(name, lift) {
  await addKid(dad, name);
  const before = v.log().match(/numbers="/g)?.length ?? 0;
  lift();
  for (let i = 0; ; i++, await new Promise(ok => setTimeout(ok, 50))) {
    const m = [...v.log().matchAll(/numbers="(\d+) (\d+)"/g)][before];
    assert.ok(i < 200, 'it never read out its numbers');
    if (!m) continue;
    await dad.getByRole('button', { name: /^(Add another phone|Set up a phone)$/ }).first().click();
    await dad.getByRole('radio', { name: 'Six numbers' }).click();
    await dad.getByLabel('The six numbers on the new phone').fill(m[1] + m[2]);
    await press(dad, 'Next');
    return press(dad, 'Yes, add it');
  }
}

test('a captain adds the phone with the numbers it reads out', async () => {
  await p.says('new', 60000);
  await add('Juniper', () => p.do('up'));
  await p.says('up');
  await p.says('hears 350 440', 30000); // the dial tone, after all it had to say
  p.do('down');
  await p.says('ready');
});

test('the browser calls the phone', async () => {
  await dad.goto(v.url + '#');
  await dad.reload();
  await press(dad, 'Switch on');
  await dad.locator('.home').waitFor();
  await ring(dad, 'Juniper');
  await p.says('ringing Dad 1');
  await p.says('hears 880');
  p.do('hum 600');
  p.do('up');
  await live(dad);
  const share = await toneShare(dad, 600);
  assert.ok(share > .8, `only ${share.toFixed(2)} of what Dad hears is the hum of the phone`);
  await hangUp(dad);
  await p.says('hears 350 440');
  p.do('down');
  await p.says('ready');
});

test('the phone calls the browser with one key', async () => {
  p.do('up');
  await p.says('hears 350 440');
  p.do('key 1');
  await dad.locator('.over.ringing.in').getByText('Juniper', { exact: true }).waitFor();
  await p.says('hears 440 480');
  await answer(dad);
  await live(dad);
  assert.ok(await toneShare(dad, 600) > .8, 'Dad does not hear the phone');
  p.do('down');
  await dad.getByText('Bye!').waitFor();
  await p.says('ready');
});

test('two phones that people made, and bad Wi-Fi', async () => {
  friend = await new Phone(v.url, { name: 'Tin can' }).connect();
  await friend.hears({ type: 'is', state: 'new' });
  await add('Theo', () => friend.lift());
  await friend.hears({ type: 'is', state: 'ready' });
  friend.hang();
  friend.hz = 900;
  p.do('up');
  await p.says('hears 350 440');
  p.do('key 2');
  await friend.hears({ type: 'ring', name: 'Juniper' });
  friend.lift();
  await friend.tone(600, 'the hum of the phone');
  await p.says('hears 900');

  // The connection breaks, and the call goes on.
  way.cut();
  await p.says('hears nothing');
  await p.says('hears 900');
  friend.heard = [];
  await friend.tone(600, 'the hum after the break');

  // Nothing gets through for a second. What was said meanwhile isn't heard late: the other side changes its hum during the
  // hole, and after it nobody hears more than a blink of the old one.
  way.hold(true);
  await new Promise(ok => setTimeout(ok, 500));
  friend.hz = 480;
  await p.says('hears nothing');
  await new Promise(ok => setTimeout(ok, 700));
  p.news = [];
  way.hold(false);
  await p.says('hears 480', 1000);
  await new Promise(ok => setTimeout(ok, 1000));
  assert.deepEqual(p.news, [], 'something was heard late');
  p.do('hum 350');
  await friend.tone(350, 'the new hum');
  p.do('down');
  await p.says('ready');
  await friend.tone(440, 'the dial tone after the call');
  friend.hang();
});

test('Ahoy is gone, and comes back', async () => {
  way.cut(true);
  await p.says('alone');
  p.do('up');
  await p.says('hears 480 620', 8000);
  way.shut = false;
  await p.says('hears 350 440', 15000);
  p.do('down');
  await p.says('ready');
});

test('the power goes, and it is still the same phone', async () => {
  await p.stop();
  p = new Made(way.port, v.dir);
  await p.says('ready', 60000);
});

/* ---------- only with the chip ---------- */

test('it takes the shorter way at home only with the right certificate', { skip: !chip }, async t => {
  const s = await start({ args: ['--debug'], tls: true, authority: join(kit, 'esp32/build/ca') }), port = new URL(s.url).port;
  const other = new Made('', s.dir);
  t.after(async () => { await other.stop(); await s.stop(); });
  await other.says('starts', 60000);
  other.do(`set near 10.0.2.2:${port}`);
  other.do(`set at https://pirates.test:${port}`);
  await other.says(/^at is/);
  other.do('set typed ahoy.example');
  await other.says('alone');
  await new Promise(ok => setTimeout(ok, 5000));
  assert.ok(!other.news.includes('new'), 'it trusts anybody');
  other.do(`set at https://ahoy.test:${port}`);
  await other.says('new', 30000);
  other.do('up');
  for (let i = 0; !s.log().includes('numbers="'); i++, await new Promise(ok => setTimeout(ok, 50))) assert.ok(i < 200, 'nobody reads out numbers');
});

test('somebody tells it about the Wi-Fi', { skip: !chip }, async t => {
  await p.stop();
  const web = 40000 + Math.floor(Math.random() * 9000), page = await v.browser.newPage({ viewport: { width: 393, height: 852 }, deviceScaleFactor: 2 });
  p = new Made(way.port, v.dir, web);
  t.after(() => page.close());
  await p.says('ready', 60000);
  p.do('setup');
  await p.says('starts', 30000);
  await p.says('setup');
  await page.goto(`http://127.0.0.1:${web}/`);
  await page.getByLabel('Your Wi-Fi').selectOption('<b>Pirates</b>');
  if (process.env.SHOTS) await page.screenshot({ path: join(process.env.SHOTS, 'setup.png') });
  await page.getByLabel('Its password').fill('short');
  await page.getByRole('button', { name: 'Connect' }).click();
  await page.getByText('8 to 63 letters').waitFor();
  await page.getByLabel('Your Wi-Fi').selectOption('Library');
  await page.getByLabel('Its password').waitFor({ state: 'hidden' });
  await page.getByLabel('Name of this phone').fill('Tiny “kitchen” & phone');
  await page.getByRole('button', { name: 'Connect' }).click();
  await page.getByText('Now look at the light').waitFor();
  if (process.env.SHOTS) await page.screenshot({ path: join(process.env.SHOTS, 'done.png') });
  await p.says('starts', 30000);
  await p.says('ready', 30000);

  // It moves to another family, and there it is nobody's phone.
  p.do('set at https://ahoy.test:1');
  await p.says(/^at is/);
  p.do('setup');
  await p.says('starts', 30000);
  await p.says('setup');
  await page.goto(`http://127.0.0.1:${web}/`);
  await page.getByLabel('Your Wi-Fi').selectOption('Library');
  await page.getByLabel('This phone moves to another Ahoy').check();
  await page.getByRole('button', { name: 'Connect' }).click();
  await page.getByText('Now look at the light').waitFor();
  await p.says('starts', 30000);
  await p.says('new', 30000);
});
