// A real phone system for the browser tests: a private Asterisk on this computer.
import { execFileSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

export const here = existsSync('/usr/sbin/asterisk');

// Register the test family's line from the Helm. Asterisk answers local
// calls to full numbers with Echo(), so tests can listen for their own tone.
export async function connectLine(page, pbx) {
  await page.goto(new URL('#helm/home', page.url()).href);
  await page.getByRole('button', { name: 'Connect a phone line', exact: true }).click();
  const dialog = page.locator('dialog[open]').last();
  await dialog.getByLabel('Name', { exact: true }).fill('Home number');
  await dialog.getByLabel('Server').fill(pbx.sip);
  await dialog.getByLabel('User name').fill('17775550123');
  await dialog.getByLabel('Password').fill('correct horse');
  await dialog.getByLabel('Phone number', { exact: true }).fill('6465550188');
  await dialog.getByRole('button', { name: 'Connect', exact: true }).click();
  await page.getByRole('button', { name: /Home number.*Connected/ }).waitFor();
}

export function startPBX() {
  const env = { ...process.env, AHOY_AST_RUN: '/tmp/ahoy-ast3', AHOY_AST_SIP_PORT: '25080', AHOY_AST_TLS_PORT: '25081', AHOY_AST_RTP_START: '26400', AHOY_AST_RTP_END: '26599' };
  const run = (...a) => execFileSync(fileURLToPath(new URL('asterisk-fixture.sh', import.meta.url)), a, { env, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
  const facts = Object.fromEntries(run('start').split('\n').filter(l => l.includes('=')).map(l => l.split('=')));
  return {
    sip: facts.AHOY_AST_SIP,
    // from calls an extension: who is "aunt" (+1 505 555 0142) or "stranger", to what the caller hears and says (600 echo, 601 a tone).
    from: (who, extension, to) => run('from', who, extension, to),
    cli: c => run('cli', c),
    async idle() {
      for (let i = 0; i < 50; i++) { if (run('cli', 'core show channels count').includes('0 active channels')) return; await new Promise(ok => setTimeout(ok, 100)); }
      throw new Error('the phone system is still in a call: ' + run('cli', 'core show channels'));
    },
    stop: () => run('stop'),
  };
}
