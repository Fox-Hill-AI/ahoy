// Renders the fun sounds of the app (web/app/js/sound.js) for old telephones,
// so that both ends of a call hear the same thing. Needs Playwright and sox:
//
//     NODE_PATH=$(npm root -g) node tools/voice/fun.mjs
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

const { chromium } = createRequire(import.meta.url)('playwright');
const root = fileURLToPath(new URL('../..', import.meta.url));
const web = createServer((q, r) => q.url.startsWith('/sound.js')
  ? r.writeHead(200, { 'content-type': 'text/javascript' }).end(readFileSync(root + 'web/app/js/sound.js'))
  : r.writeHead(200, { 'content-type': 'text/html' }).end('<!doctype html>')).listen(0, '127.0.0.1');
await new Promise(ok => web.once('listening', ok));
const b = await chromium.launch(), p = await b.newPage();
await p.goto(`http://127.0.0.1:${web.address().port}/`);
const sounds = await p.evaluate(async () => {
  let c;
  window.AudioContext = function () { return c; };
  const out = {}, names = Object.keys((await import('/sound.js')).FUN);
  for (const n of names) {
    c = new OfflineAudioContext(1, 48000 * 3, 48000);
    const { FUN } = await import('/sound.js?' + n); // a fresh copy for each sound
    FUN[n].play();
    const x = (await c.startRendering()).getChannelData(0);
    let end = x.length;
    while (end > 1 && Math.abs(x[end - 1]) < .003) end--;
    out[n] = [...x.subarray(0, end)];
  }
  return out;
});
for (const [n, x] of Object.entries(sounds)) {
  execFileSync('sox', ['-t', 'f32', '-r', '48000', '-c', '1', '-', '-t', 'ul', '-r', '8000', `${root}internal/bridge/voice/fun-${n}.ul`, 'highpass', '180', 'lowpass', '3500', 'norm', '-9'], { input: Buffer.from(Float32Array.from(x).buffer) });
  console.log(n.padEnd(8), (x.length / 48000).toFixed(2), 's');
}
await b.close();
web.close();
