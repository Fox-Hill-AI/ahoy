// Settings of the home: the grown-ups, this phone, phone lines, the server.
import { act, api, sos, state } from './link.js';
import { ask, busy, field, flag, h, icon, names, sheet, telephone, toast, toggle, until } from './ui.js';
import * as calls from './call.js';
import { captains, card, chooser, company, disc, frame, go, guests, isMe, kids, moved, numberOf, redraw, row, sure } from './helm-parts.js';
import { address, homeOnly, invite } from './helm-links.js';
import { warn911 } from './helm-cards.js';
import { updates } from './helm-update.js';
import { awake, ringing, setAwake, turnOnRinging } from './wake.js';

const KEEP = [[0, 'Keep nothing'], [7, '7 days'], [30, '30 days'], [90, '90 days'], [365, 'A year']];
const WHAT = { friend: 'For a friend’s family', guest: 'For a grown-up', captain: 'For a captain', device: 'For a new phone' };

export function settings() {
  const s = state.helm, patch = (x, done) => act(api('PATCH', 'home', x), done), name = h('input', { type: 'text', maxlength: 30, value: s.home.name });
  const zones = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [s.home.tz];
  return frame('helm/home', 'Settings', h('div.grid',
    card('Grown-ups at the Helm', h('p', 'Captains. Each of them can change everything for the kids. Nobody can remove a captain who was here before them.'),
      h('div.items', captains().map(p => row(flag(p.flag), p.name, isMe(p) ? 'You' : p.devices.some(d => d.push || d.online) ? 'Hears Help' : 'Can’t hear Help while Ahoy is closed', null, () => go('helm/p/' + p.id)))),
      h('button.btn.q.wide', { onclick: () => invite('captain') }, icon('user-plus'), 'Add a grown-up')),
    guests().length > 0 && card('Grandparents and other guests', h('p', 'They can call the kids you invited them for, and nobody else.'), h('div.items', guests().map(p => row(flag(p.flag), p.name, `Can reach ${names(p.crew.map(c => c.name)) || 'nobody'}`, null, () => go('helm/p/' + p.id))))),
    s.invites.length > 0 && card('Links nobody has opened yet', h('div.items', s.invites.map(i => h('div.item', disc('link'), h('span', h('b', i.name), h('small', `${WHAT[i.kind] || ''}, works until ${until(i.expires)}`)), h('button.round', { 'aria-label': `Cancel the link for ${i.name}`, onclick: () => act(api('DELETE', 'invites/' + i.id), 'That link no longer works') }, icon('trash')))))),
    thisPhone(),
    card('Four digits for the Helm', h('p', s.home.code ? 'On. The Helm asks for them on every grown-up’s phone, 15 minutes after its last use.' : 'Off. If kids get hold of your phone, four digits keep them out of the Helm.'),
      h('div.pair', h('button.btn.q', { onclick: setCode }, icon('lock'), s.home.code ? 'Change them' : 'Set four digits'), s.home.code && h('button.btn.q', { onclick: () => act(api('PUT', 'helm/code', { code: '' }), 'The Helm opens without digits') }, 'Turn off'))),
    card('This home',
      field('Name', h('div.line', name, h('button.btn.q', { onclick: () => patch({ name: name.value }, 'Saved') }, 'Save'))),
      field('Time zone', chooser(zones.map(z => [z, z.replaceAll('_', ' ')]), s.home.tz, v => patch({ tz: v }, 'Saved'))),
      field('Keep the list of calls', chooser(KEEP, s.home.keepLog, v => patch({ keepLog: v }, 'Saved'))),
      field('Keep messages', chooser(KEEP.slice(0, 4).map(([v, t]) => [v, v ? t : 'Take no messages']), s.home.keepMessages, v => patch({ keepMessages: v }, 'Saved'))),
      row(disc('clock-countdown'), 'What changed', 'Who changed what at the Helm', null, () => go('helm/changes'))),
    (s.server.owner || s.lines.length > 0) && card('A real phone number', h('p', 'Optional. Grandma can call your kids from any phone, and they can call her. Only people in their crew get through.'),
      h('div.items', s.lines.map(l => row(disc('plugs-connected', l.state === 'ready'), l.name, [l.number && telephone(l.number), l.state === 'ready' ? `Works${sure(l) ? `, calls ${sos()}` : l.emergency ? `, but check the address for ${sos()}` : company(l) ? `, but not for ${sos()} yet` : ''}` : l.state === 'connecting' ? 'Connecting…' : l.problem || 'Doesn’t work right now', l.state === 'ready' && l.problem].filter(Boolean).join('. '), null, () => company(l) ? go('helm/number/' + l.id) : lineForm(l)))),
      s.server.owner && !s.lines.some(company) && h('button.btn.wide', { class: s.lines.length ? 'q' : '', onclick: () => go('helm/number') }, icon('phone-call'), 'Get a phone number'),
      s.server.owner && h('button.link', { onclick: () => lineForm() }, 'Connect a phone line')),
    s.server.others?.length > 0 && card('Other families on your Ahoy', h('p', 'They joined through a friend, and their phones use your box. You can’t see their kids or their settings.'), h('div.items', s.server.others.map(o => row(disc('users'), o.name, o.people === 1 ? '1 person' : `${o.people} people`, null, () => sendAway(o))))),
    s.server.box && copies(),
    updates(),
    health(),
    warn911()));
}

// A box can break. With a copy, a new one goes on where the old one stopped.
function copies() {
  const at = state.helm.server.copied;
  return card('A copy of everything', h('p', 'If your box ever breaks, a new one can go on with your copy: same phones, same friends, same address.'),
    h('p.fine', at ? `Last saved on ${new Date(at).toLocaleDateString('en-US', { month: 'long', day: 'numeric', year: 'numeric' })}. Save a new one now and then, and throw the old one away.` : 'Not saved yet. A good time is when your kids and their first friends are in.'),
    h('button.btn.q.wide', { onclick: saveCopy }, icon('copy'), 'Save a copy'));
}

function saveCopy() {
  const word = h('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', required: true, minlength: 10 });
  sheet('Save a copy', (close, body) => h('form', { onsubmit: async e => {
    e.preventDefault();
    const made = await busy(e.submitter, () => act(api('POST', 'copy', { password: word.value })));
    if (made) e.target.replaceWith(h('div.stack', h('p', 'The copy is ready. Keep it somewhere else than on the box: on this phone, on your computer, or where you keep your photos.'),
      h('a.btn.wide', { href: 'api/v1/' + made.path, download: '' }, 'Save it on this phone'),
      h('p.fine', 'To use it, open the page of the new box and press “I have a copy from my old box”.')));
  } },
    h('p', 'The copy holds your family’s names, messages and keys. So it gets locked with a password.'),
    field('Choose a password', word, 'Three or four words are good. Write it down: without it nobody can open the copy, and nobody can look it up for you.'),
    h('button.btn.wide', { type: 'submit' }, 'Make the copy')));
}

function thisPhone() {
  const ring = ringing();
  return card('This phone', ring.why ? h('p', ring.why) : toggle('Notifications', ring.on, async v => { const r = await turnOnRinging(v); if (r.say) toast(r.say, { bad: !r.ok }); return r.ok; }, 'For calls, Help and questions from your kids, while Ahoy is closed'),
    toggle('Keep the screen on', awake(), v => setAwake(v), 'While Ahoy is open'),
    toggle('Light colors', document.documentElement.dataset.theme === 'light', v => { document.documentElement.dataset.theme = v ? 'light' : 'dark'; localStorage.setItem('theme', v ? 'light' : 'dark'); redraw(); }, 'For the Helm on this phone'));
}

// health says in plain words what works, and what to do about what doesn't.
function health() {
  const s = state.helm.server, yes = (t, sub) => h('li', icon('check'), h('span', t, sub && h('small', sub))), no = (t, sub) => h('li.no', icon('warning-circle'), h('span', t, sub && h('small', sub)));
  const box = 'You can change that at home, on the page at ahoy.local.', guide = 'The install guide shows how.', how = s.owner ? (s.box ? box : guide) : 'The family that runs it can change that.';
  return card('Your Ahoy', h('p', s.owner ? (s.box ? 'It runs on a small computer in your home. Everything it knows stays there.' : 'It runs on a computer of yours. Everything it knows stays there.') : 'Another family runs this Ahoy. Your kids, hours and calls are kept on their computer. Ahoy never shows them to that family, but whoever runs the computer could look them up there.'),
    h('ul.facts', s.secure ? yes('Phones can use their microphone') : no('Phones can’t use their microphone', `They need a secure address. ${how}`),
      homeOnly() ? no('Works on your own Wi-Fi only', `Friends and grandparents need an address on the internet. ${how}`) : yes('Works away from home too', address().replace(/^https?:\/\//, '')),
      s.full && no('No room for new messages', 'The card in the box is full. Delete old messages, or keep them for fewer days.'),
      s.relay ? yes('Finds a way when two phones can’t reach each other directly') : no('Some calls away from home won’t connect', how),
      yes('Calls between two apps are encrypted from phone to phone', 'A phone made from the kit, or one that somebody programmed, talks through the computer Ahoy runs on.'), h('li', icon('info'), h('span', `Ahoy ${s.version}`))));
}

const sendAway = async o => await ask(`Remove ${o.name}?`, 'Their phones stop working at once, and your kids lose their friends there. This can’t be undone.', 'Remove this family', { danger: true }) && act(api('DELETE', 'homes/' + o.id), 'Removed');

function setCode() {
  const code = h('input.code', { inputmode: 'numeric', autocomplete: 'off', maxlength: 4, pattern: '[0-9]{4}', required: true, 'aria-label': 'Four digits' });
  sheet('Four digits', close => h('form', { onsubmit: async e => { e.preventDefault(); if (await busy(e.submitter, () => act(api('PUT', 'helm/code', { code: code.value }), 'The Helm is locked with these digits'))) close(); } },
    h('p', 'Every grown-up here types the same four digits to open the Helm. Tell the others.'), code, h('button.btn.wide', { type: 'submit' }, 'Use these')));
}

/* ---------- a phone line ---------- */

// test911 calls 933, where a voice reads out the address that 911 would get.
export const test911 = l => calls.dial({ digits: '933', line: l.id }, { name: '911 test line', via: 'number', grown: true });

// lineForm holds everything about a line on one sheet, for people who know what they are doing. The guide does the rest: what
// a calling service needs, and 911, for which there is one way only. guided says that it is open below the sheet.
export function lineForm(l, guided) {
  const v = l || { name: '', server: '', transport: 'udp', user: '', authUser: '', callerId: '', country: '1', prefix: '', register: true, rings: kids().map(p => p.id), number: '' }, x = { transport: v.transport, register: v.register, rings: [...v.rings] };
  const f = {}, input = (k, o = {}) => (f[k] = h('input', { type: 'text', value: v[k] || '', autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false', ...o }));
  sheet(l ? l.name : 'Connect a phone line', close => h('form', { onsubmit: async e => {
    e.preventDefault();
    for (const k in f) x[k] = f[k].value.trim();
    if (!x.password) delete x.password;
    // Without a + it would become a number in the US.
    if (sos() !== '911' && x.country === '1' && x.number && !x.number.startsWith('+') && x.number !== numberOf(v)) { toast('Start the phone number with + and the country, like +44 20 7946 0018.', { bad: true }); return; }
    const other = l?.emergency && (x.server !== l.server || x.user !== l.user); // another account may not know the address
    const made = await busy(e.submitter, () => act(api(l ? 'PATCH' : 'POST', l ? 'lines/' + l.id : 'lines', x), other ? `Saved. ${sos()} is off until you’ve checked it again` : moved(l, x) ? `Saved. Now check ${sos()} again` : 'Saved'));
    if (!made) return;
    close();
    if (!l) go(company(x) ? 'helm/number/' + made.id : 'helm/home');
  } },
  l?.problem && h('p.warnbox', l.problem),
  h('p.fine', 'You need an account for this, called SIP, from a calling service on the internet or from a phone system at home. They give you the next four things.'),
  field('Name', input('name', { placeholder: 'Home number', required: true, autocapitalize: 'sentences' }), 'Your own word for this line'), field('Server', input('server', { placeholder: 'sip.example.com', required: true, inputmode: 'url' })), field('User name', input('user', { required: true })), field('Password', input('password', { type: 'password', autocomplete: 'new-password', placeholder: l ? 'Unchanged' : '' })), field('Phone number', input('number', { type: 'tel', value: numberOf(v), maxlength: 24 }), `What people call to reach this line, if it has a number${sos() === '911' ? '' : '. Start it with + and the country'}`),
  h('h3', 'Who rings when somebody calls in'), h('p.fine', 'Only numbers in their crew get through.'), kids().concat(captains()).map(p => toggle(p.name, x.rings.includes(p.id), on => { x.rings = on ? [...x.rings, p.id] : x.rings.filter(i => i !== p.id); })),
  h('details', h('summary', 'For people who know phone systems'), connection(x.transport, t => { x.transport = t; }), toggle('Sign in', x.register, on => { x.register = on; }, 'Off for providers that know this server’s address'), field('Sign-in name', input('authUser'), 'Only if it differs from the user name'), field('Number shown to others', input('callerId')), field('Country code', input('country', { inputmode: 'numeric', maxlength: 4 })), field('Dial first', input('prefix', { maxlength: 9 }), DIALFIRST)),
  h('button.btn.wide', { type: 'submit' }, l ? 'Save' : 'Connect'),
  l && !guided && [h('h3', `${sos()} on this line`), h('p.fine', sure(l) ? `On, for ${l.address}.` : l.emergency ? 'On, but nobody has said yet that the address is right.' : `Off. It works only if this line can really reach ${sos()} with the right address.`), h('button.btn.q.wide', { onclick: () => { close(); go(`helm/number/${l.id}/911`); } }, sure(l) ? 'Test or change it' : `Set up ${sos()}`)],
  l && h('button.link.bad', { onclick: async () => { if (await ask(`Remove ${l.name}?`, 'Phone numbers in the crews stop working.', 'Remove', { danger: true }) && await act(api('DELETE', 'lines/' + l.id), 'Removed')) { close(); go('helm/home'); } } }, 'Remove this line')));
}

export const DIALFIRST = 'Goes in front of every full number. For example 9, or + for Twilio';
export const connection = (value, change) => field('Connection', chooser([['udp', 'UDP'], ['tcp', 'TCP'], ['tls', 'TLS (encrypted)']], value, change));
