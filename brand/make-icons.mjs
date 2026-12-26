// Draws the app's icons from the logo files. Run it after a logo changes:
//   NODE_PATH=$(npm root -g) node brand/make-icons.mjs
import { createRequire } from 'node:module';
import { copyFileSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const { chromium } = createRequire(import.meta.url)('playwright');
const at = p => fileURLToPath(new URL(p, import.meta.url)), img = at('../web/app/img/');
for (const f of ['app-icon.svg', 'app-icon-maskable.svg', 'favicon.svg']) copyFileSync(at('logo/' + f), img + f);

const browser = await chromium.launch(), page = await browser.newPage();
for (const [from, size, to] of [['app-icon-maskable', 180, 'icon-180'], ['app-icon', 192, 'icon-192'], ['app-icon', 512, 'icon-512'], ['app-icon-maskable', 512, 'icon-maskable-512']]) {
  await page.setViewportSize({ width: size, height: size });
  await page.setContent(`<style>*{margin:0}img{display:block;width:100vw;height:100vh}</style><img src="data:image/svg+xml;base64,${readFileSync(at(`logo/${from}.svg`)).toString('base64')}">`);
  await page.screenshot({ path: `${img}${to}.png`, omitBackground: true });
}
await browser.close();
