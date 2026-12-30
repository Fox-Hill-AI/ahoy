// What a captain can check and change from a paired phone. Sound, WiFi and
// hardware diagnostics stay on the box's local page.
import { on, state } from './link.js';
import { flag, h, icon, sheet, telephone, toggle } from './ui.js';
import { card, company, disc, frame, go, row } from './helm-parts.js';
import { homePhones, lineWarning, warn911 } from './helm-cards.js';
import { copies, lineForm } from './helm-settings.js';
import { reloadNotice, updates } from './helm-update.js';
import { addToCrew, contact, sortCrew } from './helm-kid.js';
import { device } from './helm-links.js';
import { canRoute, chooseBackup, routeName } from './helm-routing.js';

const phones = p => p.devices.filter(d => d.kind === 'bridge');

export function homePhone() {
  const { people, server, lines, waiting } = state.helm;
  const owners = people.filter(p => phones(p).length);
  return frame('helm/home', 'Home phone', h('div.grid',
    reloadNotice(),
    homePhones(),
    !owners.length && !waiting?.length && card('Set up your home phone',
      h('p', 'Turn on the phone and give it a minute to connect. If it reads out six digits, open your kid’s page and choose “Set up a phone.”'),
      h('button.btn.wide', { onclick: () => go('helm') }, icon('users'), 'Go to Kids')),
    owners.map(speedDial),
    card('Phone lines',
      lines.length ? h('div.items', lines.map(l => row(disc('plugs-connected', l.state === 'ready'), l.name,
        [telephone(l.number), l.state === 'ready' ? 'Connected' : l.problem || 'Connecting…'].filter(Boolean).join(' · '),
        null, () => company(l) ? go('helm/number/' + l.id) : lineForm(l))))
        : [h('p', 'You can call other Ahoy phones now. To call a cell or landline, connect a calling service first.'),
          h('button.btn.wide.q', { onclick: () => go('helm/number') }, icon('phone-call'), 'Get a phone number'),
          h('button.link', { onclick: () => lineForm() }, 'Connect a phone line')],
      lineWarning()),
    card('Your Raspberry Pi',
      row(disc('check', state.online), `Ahoy ${server.version}`, state.online ? 'Connected to your home hub' : 'Waiting for the hub to reconnect'),
      server.full && h('p.warnbox', 'The card is full. Delete old messages to make room.'),
      h('p', 'On your home WiFi, open the Pi’s local page to check the sound board, keypad, and internet connection.'),
      server.version !== 'demo' && h('a.btn.q.wide', { href: 'http://ahoy.local/', target: '_blank', rel: 'noreferrer' }, 'Open ahoy.local')),
    copies(),
    updates(),
    warn911()), 'helm/home');
}

function speedDial(p) {
  const devices = phones(p), button = devices.every(d => d.noKeys);
  const keys = p.crew.slice(0, 9);
  return card(`${p.name}’s phone`,
    h('div.items', devices.map(device)),
    h('div.speed-head', h('h3', 'Speed dial'), keys.length > 0 && h('button.link', { onclick: () => showCard(p.id) }, 'Print a card')),
    h('p', button ? 'Press once for the first person, twice for the second, and so on. Pause to call.' : 'Dial a single digit to call. The first nine people in the crew get a key.'),
    keys.length > 0 && h('div.speed-dial', { role: 'group', 'aria-label': `Speed dial for ${p.name}` },
      keys.map((c, i) => {
        const how = !c.out ? 'Paused' : c.break ? 'On a break' : c.waiting ? 'Waiting' : routeName(c);
        return h('button', { 'data-focus': c.id, onclick: () => contact(p, c.id) },
          h('span.unseen', 'Edit key'), h('kbd', i + 1), flag(c.flag), h('b', c.name), h('small', how));
      })),
    keys.length > 0 && h('p.fine', 'Tap a flag to change how calls work.'),
    p.crew.length > 9 && h('p.fine', `${p.crew.length - 9} more in the crew without a key.`),
    h('div.items',
      keys.length > 1 && row(disc('numpad'), 'Change the order', 'Pick who gets each key', null, () => sortCrew(p)),
      p.crew.some(canRoute) && row(disc('phone-call'), 'Backup numbers', 'Try Ahoy first, then a phone number', null, () => chooseBackup(p)),
      row(disc('user-plus'), 'Add somebody', '', null, () => addToCrew(p))),
    h('button.btn.wide.q', { onclick: () => go('helm/p/' + p.id) }, icon('users'), p.grown ? 'See the crew' : 'Crew and hours'));
}

// Only the labels and flags go next to the phone. Never print the Helm, a
// line account, or the number behind a flag. Refresh if another captain edits.
function showCard(id) {
  const preview = h('section.key-card'), labels = h('section.key-labels', { hidden: true });
  let include = false;
  const option = toggle('Include key labels', false, on => { include = on; labels.hidden = !on; },
    'Add 10 mm squares with the flags and digits. Print at 100% and check one for fit.');
  const paint = () => {
    const p = state.helm?.people.find(p => p.id === id);
    if (!p || !phones(p).length || !p.crew.length) { close(); return; }
    const button = phones(p).every(d => d.noKeys);
    const keys = Array.from({ length: 9 }, (_, i) => {
      const c = p.crew[i];
      return h('li', h('b', i + 1), c && [flag(c.flag), h('span', c.name), (!c.out || c.break || c.waiting) && h('small', 'Paused')]);
    });
    preview.replaceChildren(h('h2', `${p.name}’s phone`), h('ol', keys),
      h('p', button ? 'Press once for 1, twice for 2, and so on. Pause to call. Press once to answer or hang up.' : 'Dial one digit to call. Press 0 for Help to ring the captains on Ahoy.'),
      h('b', 'Ask a grown-up which phone to use in an emergency.'));
    option.hidden = button;
    labels.hidden = button || !include;
    labels.replaceChildren(
      h('div', keys.map((_, i) => {
        const c = p.crew[i];
        return h('span', c && c.out && !c.break && !c.waiting && flag(c.flag), h('b', i + 1));
      })),
      h('small', '50 mm at actual size'));
  };
  const off = on('helm', paint);
  const close = sheet('Speed dial card', () => [preview, h('p.fine', 'Put this beside the phone. Print a new card when you change the order.'),
    option, labels,
    h('button.btn.wide', { onclick: () => window.print() }, 'Print speed dial')], { onclose: off });
  paint();
}
