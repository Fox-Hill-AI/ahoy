// The page a box shows at home. It asks the box how things are once a second and
// draws the step that is next. A parent and a kid read it side by side, so each
// step says who does it, and what is going on underneath for whoever wants to know.
import { h, icon, mark, field, busy } from '/js/ui.js';
import { qr } from '/js/qr.js';

// Some cell phones have no memory for the page that opens by itself on a Wi-Fi.
const memory = (() => { try { return window.sessionStorage; } catch { return null; } })();
let s, drawn, went = memory?.getItem('went') || '';
const go = where => { went = where; memory?.setItem('went', where); draw(); };

async function post(what, body = {}) {
  let r;
  try { r = await fetch('/' + what, body instanceof FormData ? { method: 'POST', body } : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }); } catch { return 'The box isn’t answering. Try again in a moment.'; }
  const { say } = await r.json().catch(() => ({ say: 'That didn’t work. Try again in a moment.' }));
  await look();
  return say;
}

// press makes a button that does something at the box, and says under it when that didn't work.
function press(cls, label, work, after) {
  const say = h('p.wrong', { role: 'alert' });
  return [h('button.btn.' + cls, { onclick: e => busy(e.currentTarget, async () => { say.textContent = await work() || ''; if (!say.textContent) after?.(); }) }, label), say];
}

const page = (step, title, ...inside) => h('main.scr.start.box', h('header.top', mark(), h('b', 'Your Ahoy box'), step > 0 && h('div.where', { role: 'img', 'aria-label': `Step ${step} of 3` }, [1, 2, 3].map(i => h('i', { class: i < step ? 'past' : i === step ? 'now' : '' })))), h('h1', title), ...inside);
const why = (...text) => h('details.why', h('summary', icon('cpu'), 'What’s going on here?'), text.map(t => h('p', t)));
const who = text => h('span.who2', text);
const out = (url, label) => h('a.btn.wide', { href: url, target: '_blank', rel: 'noopener' }, label);
const wait = text => h('p.wait', { role: 'status' }, text);
const bell = (cls, name = 'phone-fill') => h('div.bell', { class: cls, 'aria-hidden': 'true' }, icon(name));

/* ---------- the box's own Wi-Fi ---------- */

// Nothing else is here: this page is for whoever is near, see package gangway. The Wi-Fi goes away as soon as the box
// tries the one at home, and this page with it. So it says beforehand how things go on.
let chosen = null, sent = '', before = 0;

const bars = n => h('span.bars', { 'aria-label': `Signal ${n} of 4` }, [1, 2, 3, 4].map(i => h('i', { class: i <= n ? 'on' : '' })));

function ashore() {
  if (sent && s.why && s.tries > before) { // it's back, and so are we
    chosen = s.why === 'password' ? { ...chosen, name: s.tried } : null;
    sent = '';
  }
  if (sent) return ['sent', () => page(0, 'Now listen for your home phone', bell('on'),
    h('p.sub', `The box is trying “${sent}”. The Wi-Fi called Ahoy goes away while it does, and so does this page.`),
    h('ol.todo', h('li', h('span', h('b', 'Your home phone rings in about a minute'), 'Pick it up. It says whether it worked.')),
      h('li', h('span', h('b', 'Put this cell phone back on your home Wi-Fi'), 'Most do that by themselves.')),
      h('li', h('span', h('b', 'Open ahoy.local in your web browser'), 'There you go on. The home phone tells you that address, too.'))),
    h('details.why', h('summary', icon('question'), 'It doesn’t ring'), h('p', 'Give it two minutes. Then look at the Wi-Fi list on this cell phone. If Ahoy is there again, join it once more: most likely there is a typo in the password. If it’s gone, the box is on your Wi-Fi, and you can open ahoy.local.')))];
  if (chosen) return ['chosen' + chosen.name + s.tries, password];
  return ['near' + JSON.stringify([s.near, s.why, s.tried]), near];
}

const five = 'Some boxes don’t see Wi-Fi names that end in 5G. If yours has a second name without it, choose that one.';
const tried = () => s.tried && s.why && h('p.wrong', { role: 'alert' }, {
  password: `The box couldn’t get onto “${s.tried}”. Most likely there is a typo in the password.`,
  away: `The box can’t find “${s.tried}” from here. Check the name, or move the box closer to your router. ${five}`,
  silent: `“${s.tried}” let the box in, but didn’t give it an address. Restart your router, then try again.`,
}[s.why] || `The box couldn’t get onto “${s.tried}”. Try once more.`);

const hard = 'The box can’t use this one. It asks for a user name, or for WPA3. Is it WPA3? Then open your router’s settings, and under Wi-Fi security choose WPA2/WPA3.';

function near() {
  const pick = n => { chosen = n; draw(); };
  return page(0, ['Which ', h('span.nb', 'Wi-Fi'), ' is yours?'], tried(), h('p.sub', 'Your box needs it to reach your kid’s friends.'),
    h('div.nets', s.near.map(n => h('button', { disabled: n.hard, onclick: () => pick(n) }, h('b', n.name, n.hard && h('small', hard)), n.locked && !n.hard && icon('lock-fill'), bars(n.bars))), !s.near.length && h('p.fine', 'The box doesn’t see any Wi-Fi from here. Move it closer to your router.')),
    h('button.link', { onclick: () => pick({ name: '', locked: true }) }, 'It’s not in the list'));
}

function password() {
  const text = more => h('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', autocorrect: 'off', spellcheck: 'false', ...more });
  // Whatever somebody has typed is still there when this page comes back.
  const known = chosen.name, keep = what => e => { chosen[what] = e.target.value; };
  const name = text({ required: true, maxlength: 32, value: chosen.typed || '', oninput: keep('typed') }), word = text({ required: !!known, maxlength: 63, value: chosen.word || '', oninput: keep('word') }), say = h('p.wrong', { role: 'alert' });
  return page(0, known || 'Your Wi-Fi', known === s.tried && tried(),
    h('form.card', { onsubmit: e => { e.preventDefault(); busy(e.submitter, async () => {
      const to = known || name.value;
      say.textContent = await join(to, word.value);
      if (!say.textContent) { sent = to; before = s.tries; draw(); }
    }); } },
      !known && field('Its name', name, 'Exactly as your router spells it. ' + five),
      chosen.locked ? field('Its password', word, known ? 'Capital and small letters matter' : 'Leave it empty if there is none') : h('p', 'This Wi-Fi has no password.'), say,
      h('p.fine', h('b', 'This page closes when you press Connect.'), ' Your home phone rings in about a minute and says whether it worked. If it stays quiet, put this cell phone on your home Wi-Fi and open ', h('b', 'ahoy.local'), '.'),
      h('button.btn.wide', { type: 'submit' }, 'Connect')),
    why('The box has no screen, so it made this small Wi-Fi of its own to talk to your cell phone. Your password is locked before it leaves this page, and only the box can open it. It stays on the box.'),
    h('button.link', { onclick: () => { chosen = null; draw(); } }, icon('arrow-left'), 'Back'));
}

const bytes = text => Uint8Array.from(atob(text), c => c.charCodeAt(0)), base64 = b => btoa(String.fromCharCode(...b));

// The lock comes from the box as well. Some browsers don't ask again for a file that didn't arrive, unless it has another name.
let asked = 0;
const lock = async () => { if (!window.nacl) await import('/nacl.js?' + ++asked); };

// join locks the password for the box: everybody near can listen on a Wi-Fi without a password.
async function join(name, password) {
  if (s.near.some(n => n.name === name && n.hard)) return hard;
  try { await lock(); } catch { return 'The box isn’t answering. Try again in a moment.'; }
  try {
    const mine = nacl.box.keyPair(), nonce = nacl.randomBytes(24);
    return await post('join', { key: base64(mine.publicKey), nonce: base64(nonce), box: base64(nacl.box(new TextEncoder().encode(JSON.stringify({ name, password })), nonce, bytes(s.key), mine.secretKey)) });
  } catch { return 'This cell phone can’t lock the password. Try another one, or a computer.'; }
}

/* ---------- 1. the phone ---------- */

const cabled = () => s.cable === 'adapter';

const here = () => s.phones.filter(p => p.state !== 'gone');
let plugged = 0; // when somebody said so. They need a moment to do it
const own = () => s.board || cabled() || here().length || went === 'plug'; // a phone hangs on this box itself, or should

// server is for a computer that connects phones and isn't one. Those that talk to it over the network come later.
const server = () => page(1, 'Your Ahoy is running', bell('ok', 'check'), h('p.sub', 'This computer now connects the phones of your family and friends. Next it gets an address, so that they can find it from anywhere.'),
  h('button.btn.wide', { onclick: () => go('address') }, 'Next: an address'),
  why('A phone company is mostly a list. It knows who belongs to which phone, who may call whom, and when. Your computer keeps that list now, and you are the one who fills it in. It also gives everyone the app, which is a web page on this computer.'),
  h('button.link', { onclick: () => { plugged = Date.now(); go('plug'); } }, 'We have an ordinary home phone on an adapter'), copy());

function phone() {
  if (s.board) return board();
  if (!own()) return ['server', server];
  const on = here(), is = x => on.some(p => p.state === x);
  if (is('up') || is('used')) {
    return ['worked', () => page(1, 'It works!', bell('ok', 'check'), h('p.sub', 'Somebody picked up, and the box heard it.'),
      h('button.btn.wide', { onclick: () => go('address') }, 'Next: an address'),
      why('A home phone only knows two wires. The white adapter turns what comes down those wires into data, many thousand numbers a second, and back into sound. To the phone, your box is now the phone company.'))];
  }
  if (is('ringing')) {
    return ['ringing', () => page(1, 'Your phone is ringing', bell('on'), who('A job for your kid'), h('p.sub', 'Pick it up and listen. It has something to say.'),
      h('button.link', { onclick: () => go('address') }, 'It doesn’t ring, go on anyway'))];
  }
  if (on.length) {
    return ['found', () => page(1, 'We found your phone', bell(''), who('A job for your kid'), h('p.sub', 'Pick it up and listen, or make it ring first.'), press('wide', 'Ring it', () => post('ring')),
      h('details.why', h('summary', icon('question'), 'It doesn’t ring'), h('p', 'Many phones have a ringer switch on the side or underneath. A cordless phone needs its base plugged in. If you hear a voice when you pick it up, all is well and you can go on.')),
      h('button.link', { onclick: () => go('address') }, 'Go on'))];
  }
  if (s.install === 'busy') return ['install', () => page(1, 'Setting up the adapter', wait('This takes up to two minutes.'), h('p.sub', 'It gets a new password and everything it needs to know, and then it starts again.'))];
  if (s.install === 'done' && s.waited < 240) return ['installed', () => page(1, 'Almost', wait('The adapter is starting again.'), h('p.sub', 'Your phone rings in a minute or two.'))];
  if (s.waited < 120 || !s.adapters?.length && Date.now() - plugged < 120e3) {
    return ['plug' + s.cable, () => page(1, 'Plug the phone in', h('p.sub', 'Any ordinary home phone will do, new or old.'),
      h('ol.todo', h('li', h('span', h('b', 'The phone into the white adapter'), 'The small socket marked Phone.')), h('li', cabled() ? h('span', h('b', 'The adapter into the Raspberry Pi'), 'With the network cable that came with it.') : h('span', h('b', 'The adapter into your router'), 'With the network cable that came with it.')), h('li', h('span', h('b', 'The adapter into the wall'), 'It needs about two minutes to wake up. Then your phone rings.'))),
      wait('Looking for your phone'), skip(), copy())];
  }
  if (s.adapters?.length) return ['adapter' + s.adapters + s.install + s.left, adapter];
  return ['none' + s.cable, () => page(1, 'No phone yet', h('p.sub', cabled() ? 'The box can’t see the adapter. Check these four:' : 'The box can’t see an adapter on your network. Check these four:'),
    h('ol.todo', h('li', h('span', h('b', 'Does a light shine on the adapter?'), 'If not, it has no power.')), h('li', h('span', h('b', 'Is its network cable in?'), cabled() ? 'One end in the adapter, the other in the Raspberry Pi.' : 'One end in the adapter, the other in your router, where this box is plugged in too.')), h('li', h('span', h('b', 'Is the phone in the right socket?'), 'It goes into the small socket marked Phone.')), h('li', h('span', h('b', 'Has it had five minutes?'), 'The first start takes the longest.'))),
    press('wide', 'Look again', () => post('look')), skip(), copy())];
}

// board is for a box that is a phone itself: with a board that has microphones, a sound chip and a button, or with a
// headset or whatever sound card the computer has.
const button = () => s.board && (!s.plain || s.button);
const dialing = () => s.keypad ? 'k' : button() ? 'b' : '';

function board() {
  const is = x => here().some(p => p.state === x), by = dialing();
  const alone = !s.plain && h('details.why', h('summary', icon('question'), 'Try the sound without a call'), h('p', 'Hold the button on the board until all three lights turn pink. Speak after the beep, for as long as they stay pink. When one white light is left, you hear yourself.'));
  if (s.broke && s.plain) {
    return ['broke' + s.broke, () => page(1, 'The sound isn’t working yet', h('p.sub', 'This phone needs something to hear with and something to speak into.'),
      h('ol.todo', h('li', h('span', h('b', 'Plug in a headset or a speakerphone'), 'One with a USB plug always works. Headphones alone have no microphone.')), h('li', h('span', h('b', 'Close other programs that use the sound'), 'Only one at a time can have it.')), h('li', h('span', h('b', 'Wait a few seconds'), 'This page goes on by itself.'))),
      h('p.fine', 'What the box says: ' + s.broke), skip(), copy())];
  }
  if (s.broke) {
    return ['broke' + s.broke, () => page(1, 'The sound isn’t working yet', h('p.sub', 'The box can’t find or use the sound board on top of it.'),
      h('ol.todo', h('li', h('span', h('b', 'Unplug the box'), 'Never move the board while it has power.')), h('li', h('span', h('b', 'Press the board all the way down'), 'It has to sit on all 40 pins, and lie over the box, not beside it.')), h('li', h('span', h('b', 'Plug it in again'), 'This page goes on by itself.'))),
      h('p.fine', 'What the box says: ' + s.broke), skip(), copy())];
  }
  if (is('up') || is('used')) return ['worked' + by, () => page(1, 'It works!', bell('ok', 'check'), h('p.sub', by === 'b' ? 'You pressed the button, and the box answered.' : 'The box answered.'), h('button.btn.wide', { onclick: () => go('address') }, 'Next: an address'), alone)];
  if (is('ringing')) return ['ringing' + by, () => page(1, 'Your box is ringing', bell('on'), h('p.sub', `${by === 'b' ? 'Press its button once' : by ? 'Press any number' : 'Plug in a number pad, press any number,'} and listen. It has something to say.`), h('button.link', { onclick: () => go('address') }, 'It doesn’t ring, go on anyway'), copy())];
  if (is('quiet') && !by) {
    return ['keys', () => page(1, 'Plug in a number pad', h('p.sub', 'The sound works. Now this phone needs keys to dial with. Any number pad with a USB plug will do.'), wait('Looking for the keys'), skip(), copy())];
  }
  if (is('quiet')) {
    return ['found' + by, () => page(1, s.keypad ? 'Try the keypad' : 'Try the button', bell(''), h('p.sub', s.keypad ? 'Press any number and listen. The box talks to you.' : 'Press it once and listen. The box talks to you.'), press('wide', 'Ring it', () => post('ring')), alone,
      h('details.why', h('summary', icon('question'), 'I don’t hear anything'), h('p', s.plain ? 'Is the headset on, or the speaker switched on? A bare speaker needs more volume than headphones do. The guide shows how to turn it up, and how to choose another sound card.' : 'The board has no speaker of its own. Headphones or a speaker go into its round socket.')),
      h('button.link', { onclick: () => go('address') }, 'Go on'), copy())];
  }
  return ['waking', () => page(1, 'One moment', wait('The box is getting its sound ready'), skip(), copy())];
}

const skip = () => h('button.link', { onclick: () => go('address') }, 'No phone at hand? Go on without one');
let from = '';
const copy = () => h('button.link', { onclick: () => { from = went; go('copy'); } }, 'I have a copy from my old box');

function restore() {
  const word = h('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', required: true }), file = h('input', { type: 'file', required: true }), say = h('p.wrong', { role: 'alert' });
  return page(0, 'Go on where the old box stopped', h('p.sub', 'This box gets your family, your phones and your address from the copy, as they were on the day you saved it. The phones of your family and friends go on working.'),
    h('form.card', { onsubmit: e => { e.preventDefault(); busy(e.submitter, async () => {
      say.textContent = '';
      const body = new FormData();
      body.append('password', word.value); // the box reads it first
      body.append('copy', file.files[0]);
      say.textContent = await post('restore', body);
      if (!say.textContent) go('');
    }); } },
      field('The copy', file, 'Its name starts with ahoy-copy'), field('Its password', word, 'The one you chose when you saved it'), say, h('button.btn.wide', { type: 'submit' }, 'Use this copy')),
    h('p.fine', 'Unplug the old box first, if it still runs. Two boxes with one address get in each other’s way. When the copy is old, Tailscale may ask you to sign in once more.'),
    h('button.link', { onclick: () => go(from) }, icon('arrow-left'), 'Back'));
}

function adapter() {
  const one = s.adapters[0], input = h('input', { type: 'text', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false', required: true }), say = h('p.wrong', { role: 'alert' });
  say.textContent = {
    wrong: 'The adapter says that isn’t its password. Capital and small letters matter.' + (s.left ? ` It lets you try ${s.left === 1 ? 'one more time' : s.left + ' more times'}.` : ''),
    locked: 'The adapter has heard too many wrong passwords. Unplug it, wait ten seconds, plug it back in, and try again after five minutes.',
    silent: 'The adapter didn’t answer. A new one needs a few minutes after it’s plugged in. Try again then.',
    failed: 'That didn’t work. Unplug the adapter for ten seconds, wait five minutes, and try again.',
    done: 'The adapter was set up, but it hasn’t called back yet. Unplug it for ten seconds, then plug it back in.',
  }[s.install] || '';
  return page(1, 'We found the adapter', h('p.sub', 'It wants to know that it belongs to you. Look at the label underneath.'),
    h('form.card', { onsubmit: e => { e.preventDefault(); busy(e.submitter, async () => { say.textContent = await post('install', { adapter: one, password: input.value }); }); } },
      h('p', 'The MAC number on the label should end in'), h('p.name', one), field('Password on the label', input, 'Not the serial number. It’s often next to the word Password.'), say, h('button.btn.wide', { type: 'submit' }, 'Set it up')),
    h('p.fine', 'Did this adapter work with another Ahoy box before? Then bring back the copy of that box first.'),
    s.install && h('details.why', h('summary', icon('question'), 'The password is right, and it still says no'), h('p', 'Then somebody has set it up before, or tried it on a computer, and it has another password now. Give it back the one on the label: pull its network cable, leave it in the wall, and press a paper clip into the small reset hole for 7 seconds. Then plug the cable back in and wait five minutes.')),
    skip(), copy());
}

/* ---------- 2. the address ---------- */

function address() {
  switch (s.step) {
    case 'sign-in': return ['sign-in' + s.url, () => page(2, 'Sign in at Tailscale', who('A job for the grown-up'), h('p.sub', 'It opens on a new page. Choose how you sign in, say yes to the box called ahoy, and come back here.'),
      s.url ? out(s.url, 'Open Tailscale') : wait('Getting the page ready'),
      h('p.fine', 'Whoever signs in owns the address, so use a grown-up’s account. This page goes on by itself when you’re done.'), copy())];
    case 'approve': return ['approve', () => page(2, 'Let the box in', h('p.sub', 'Your Tailscale account asks before a new computer joins. Find the one called ahoy and approve it.'), out(s.url, 'Open Tailscale'), copy())];
    case 'turn-on': return ['turn-on' + s.url, () => page(2, 'One more yes', who('A job for the grown-up'), h('p.sub', 'Tailscale calls this Funnel, and asks whether people outside your home may reach the box. They have to, or your friends’ phones can’t.'),
      s.url ? out(s.url, 'Open Tailscale') : wait('Getting the page ready'),
      why('Your home has a front door that only opens from the inside. That’s good: nobody on the internet can walk up to your computers. Funnel is a mail slot in that door, for this one box. Whoever uses it only gets as far as Ahoy, and Ahoy only lets in phones you have added.'), copy())];
    case 'naming': return ['naming' + s.name + (s.since > 900), () => page(2, 'Your address is on its way', h('section.card', h('p.name', s.name)), wait('Ten minutes at most, usually'),
      h('p.sub', 'You can leave this page and come back. Good moment for a snack.'),
      s.since > 900 && h('p.fine', 'This is taking longer than usual. The box keeps trying. What it says: ' + (s.why || 'nothing')),
      why('Computers find each other by numbers. A kind of phone book for the whole internet, called DNS, turns names into numbers, and right now your box’s name is being written into it. The box also gets a certificate, which proves to every phone that it really is the one with this name.'), copy())];
    case 'ready': return ['ready' + s.link, ready];
  }
  return ['starting', () => page(2, 'One moment', wait('The box is talking to Tailscale'), s.since > 40 && h('p.sub', 'This is taking a while. Is your internet working?'), copy())];
}

function choose() {
  const at = h('input', { type: 'url', placeholder: 'https://…', autocomplete: 'off', 'aria-label': 'Address of your Ahoy' }), say = h('p.wrong', { role: 'alert' });
  return page(2, 'Give it an address', h('p.sub', 'Friends’ and grandparents’ phones have to find this box from where they live. So it gets a web address of its own.'),
    h('section.card', h('h3', 'Get a free address'), h('p', 'It comes from Tailscale, a company that connects computers. You need a free account there: sign in with Google, Apple, Microsoft or GitHub. No credit card.'), press('wide', 'Get our address', () => post('address'))),
    h('section.card', h('h3', 'We already have Ahoy'), h('p', 'Is your family on a friend’s or relative’s Ahoy? ' + (own() ? `Then this box only connects your ${s.board ? '' : 'home '}phone to it.` : 'Then you need no box of your own. Use it only if you want to plug a home phone into it.')),
      h('form.line', { onsubmit: e => { e.preventDefault(); busy(e.submitter, async () => { say.textContent = await post('there', { server: at.value }); }); } }, at, h('button.btn.q', { type: 'submit' }, 'Use it')), say),
    why('At home, this box has a number like a hotel room: ' + s.here.replace('http://', '') + '. Inside the hotel everybody can find room 20. From outside you need the hotel’s address, and somebody at the desk. That’s what the box gets now. Your calls are locked before they leave the box, so the people at the desk can’t listen.'),
    copy(),
    h('button.link', { onclick: () => go('') }, icon('arrow-left'), own() ? 'Back to the phone' : 'Back'));
}

/* ---------- 3. the captain ---------- */

function ready() {
  return page(3, 'Ready for its captain', who('A job for the grown-up'), h('p.sub', 'Open Ahoy on your own cell phone. You become the captain: the one who decides who can call, and when.'),
    s.link ? [h('a.btn.wide', { href: s.link }, 'Open it on this phone'), h('section.card', h('h3', 'On another phone?'), h('p', 'Point its camera here.'), qr(s.link, 'Code that opens Ahoy'))] : wait('Getting the link ready'),
    h('section.card', h('h3', 'What comes after that'), h('ol.todo', h('li', h('span', h('b', 'Add your kid'), 'And set the hours for friends.')), h('li', s.phones.length ? h('span', h('b', 'Say whose phone this is'), 'It’s waiting there already.') : h('span', h('b', 'Set up their phone'), 'The app on a cell phone, a tablet, or a computer, or a phone you built.')), h('li', h('span', h('b', 'Invite the first friend'), 'Their parent gets a link and has to say yes too.')))),
    h('p.fine', 'Your address from now on: ' + s.name + '. It works everywhere, not only at home.'), copy());
}

/* ---------- a box that is set up ---------- */

const PHONE = { gone: ['off', 'Unplugged', 'Check the adapter’s power and cable.'], quiet: ['', 'Ready'], used: ['', 'Ready'], up: ['', 'In use'], ringing: ['', 'Ringing'] };
const row = (cls, title, small) => h('div.state', h('i', { class: cls }), h('span', h('b', title), small && h('small', small)));
const unknown = act => s.where === 'there' ? act + ' It reads out six numbers for the Helm.' : 'Open the Helm in Ahoy and say whose it is.';
const phones = () => [s.board && onTop(), ...s.phones.filter(p => p.name !== 'hat').map(p => { const [cls, say, more] = PHONE[p.state] || PHONE.quiet; return row(p.ours || cls ? cls : 'new', 'Home phone: ' + (p.ours || cls ? say : 'new'), more || (p.ours ? 'Adapter ' + p.name : unknown('Pick it up.'))); })];
const onTop = () => {
  const p = s.phones.find(p => p.name === 'hat');
  if (s.broke || !p) return row('off', 'This box: no sound', s.broke || 'It is getting ready.');
  if (p.state === 'gone') return row('off', 'This box: disconnected', 'Check the sound board and power supply.');
  if (!dialing()) return row('new', 'This box: no keys', 'Plug in a number pad with a USB plug, so that it can dial and answer.');
  return p.ours ? row('', 'This box: ' + ({ up: 'in use', ringing: 'ringing' }[p.state] || 'ready'), s.keypad ? `Dial on its keypad. Every number answers, and Backspace${button() ? ' or the button' : ''} hangs up.` : 'Its button calls, answers, and hangs up. Press once for the first person, twice for the second, up to nine. Without a keypad, you can’t dial emergency numbers or use Help.') : row('new', 'This box: new', unknown(s.keypad ? 'Press any number.' : 'Press its button.'));
};
const asleep = () => s.wake || s.moved && s.waited > 180;
const moved = () => asleep() && h('section.card', h('h3', 'Wake up the adapter'), h('p', s.wake ? 'This box has taken over from the old one, and the white adapter doesn’t know yet. Unplug it for ten seconds, then plug it back in. After two minutes the phone works again.' : 'The white adapter is still looking for this box in the old place. Unplug it for ten seconds, then plug it back in.'));
const when = d => new Date(d).toLocaleDateString('en-US', { month: 'long', day: 'numeric', year: 'numeric' });

function ship() {
  const says = { ready: s.down ? ['off', 'Can’t be reached from outside', 'Until that’s back, only home phones that are plugged in here can call each other. The box keeps trying. Often it’s the internet at home, sometimes Tailscale.'] : ['', 'Reachable from everywhere', s.name], naming: ['new', 'On its way', s.name], 'sign-in': ['off', 'Needs you to sign in', 'Until then no phone outside your home can reach it.'], 'turn-on': ['off', 'Needs a yes at Tailscale', s.name], approve: ['off', 'Needs a yes at Tailscale', s.name] }[s.step] || ['new', 'Starting', s.name];
  const soon = s.ends && new Date(s.ends) - Date.now() < 45 * 864e5;
  const trouble = s.down || s.taken || asleep() || s.step !== 'ready' || s.phones.some(p => p.ours && p.state === 'gone')
    || s.board && (s.broke || !dialing() || !s.phones.some(p => p.name === 'hat'));
  return page(0, trouble ? 'Something needs a look' : 'All is well',
    s.taken && h('section.card', h('h3', 'Somebody has lost all their phones'), h('p', 'That’s what they said on another screen here at home, and now they have to sign in at Tailscale to show that they’re a captain. If you don’t know who it is, don’t sign in there for the next fifteen minutes.')),
    h('section.card', row(...says), phones(), cabled() && !s.board && !s.phones.length && row('new', 'No home phone', 'Plug the adapter into the Raspberry Pi and the wall.'), s.wifi && row('', 'On your Wi-Fi', s.wifi)),
    moved(),
    s.url && (s.step !== 'ready' || soon) && h('section.card', h('h3', soon && s.step === 'ready' ? 'Sign in again' : 'A job for the grown-up'), h('p', soon && s.step === 'ready' ? `The sign-in at Tailscale runs out on ${when(s.ends)}. Then phones outside your home couldn’t call any more.` : 'Use the same account as last time, so that your address stays the same.'), out(s.url, 'Open Tailscale')),
    soon && !s.url && h('section.card', h('h3', 'Sign in again soon'), h('p', `The sign-in at Tailscale runs out on ${when(s.ends)}. It takes a minute, and nothing changes for your phones.`), press('wide', 'Sign in again', () => post('renew'))),
    s.name && !s.down && s.step === 'ready' && [
      h('a.btn.wide', { href: 'https://' + s.name + '/#helm/box' }, 'Manage home phone'),
      h('p.fine', 'On a captain’s phone, check the speed dials, backup numbers, and phone lines.'),
      h('a.btn.wide.q', { href: 'https://' + s.name }, 'Open Ahoy')],
    h('section.card', h('h3', 'A copy of everything'), h('p', 'If this box ever breaks, a new one can go on with your copy: same phones, same friends, same address. To save one, open the Helm in Ahoy, then Settings.'), row(s.copied ? '' : 'new', s.copied ? `Last saved on ${when(s.copied)}` : 'Not saved yet')),
    h('div.also', !cabled() && press('wide.q', 'Add a home phone', () => post('welcome'), () => go('more')),
      s.version && h('p.fine', 'Ahoy ' + s.version),
      s.ends && h('p.fine', `The sign-in at Tailscale lasts until ${when(s.ends)}. ${soon ? '' : 'This page reminds you. '}To make it last for good, open `, h('a', { href: 'https://login.tailscale.com/admin/machines', target: '_blank', rel: 'noopener' }, 'Machines'), ' there, press the three dots next to ahoy, and choose Disable key expiry.'),
      s.step === 'ready' && press('wide.q', 'I’ve lost all my phones', () => post('lost'))));
}

const more = () => page(0, 'Another home phone', h('p.sub', 'Plug the new adapter into your router and the wall now. For the next fifteen minutes the box lets it in.'), h('section.card', phones()), h('p.fine', 'When its phone rings or gives a dial tone, open the Helm in Ahoy and say whose it is.'), h('button.btn.wide.q', { onclick: () => go('') }, 'Done'));

const other = () => page(0, 'Your phone is on board', h('p.sub', 'This box connects your home phone to the Ahoy at ' + s.server.replace('https://', '') + '.'),
  h('section.card', phones(), !s.board && !s.phones.length && row('new', 'No home phone yet', cabled() ? 'Plug the adapter into the Raspberry Pi and the wall.' : 'Plug the adapter into your router and the wall.')), moved(),
  s.phones.some(p => !p.ours) && h('section.card', h('h3', 'Give the phone to somebody'), h('ol.todo', h('li', h('span', h('b', s.keypad ? 'Press any number on its keypad' : button() ? 'Press the button on the box' : s.board ? 'Plug in a number pad and press any number' : 'Pick up the home phone'), 'It reads out six numbers. A good job for your kid.')), h('li', h('span', h('b', 'Open Ahoy on your own phone'), 'Go to the Helm and choose your kid.')), h('li', h('span', h('b', 'Press Set up a phone and type the numbers'), 'Done.')))),
  h('a.btn.wide', { href: s.server }, 'Open Ahoy'),
  !s.phones.some(p => p.ours) && press('wide.q', 'Use another Ahoy', () => post('there', { server: '' }), () => go('address')));

const lost = () => s.lost === 'done'
  ? page(0, 'Welcome back', h('p.sub', 'Open this on your new phone within an hour. It works once, and makes that phone yours.'), h('a.btn.wide', { href: s.link }, 'Open it on this phone'), h('section.card', h('p', 'Or point the other phone’s camera here.'), qr(s.link, 'Code that signs you in')), h('p.fine', 'Lost phones can still get in until you take them out: in the Helm, open your own page and remove them there.'))
  : page(0, 'Show that it’s you', h('p.sub', 'Sign in at Tailscale with the account this box belongs to. Then a link for your new phone comes up here. If the Helm had four digits, they’re turned off then.'), s.url ? out(s.url, 'Open Tailscale') : wait('Getting the page ready'), h('p.fine', 'That way nobody else at home can become the captain. The phones that are still signed in as a captain hear about this.'));

/* ---------- drawing ---------- */

const wrecked = () => page(0, 'The box can’t read its card', h('p.sub', 'Unplug the box, wait ten seconds, plug it in again, and give it two minutes.'),
  h('section.card', h('h3', 'Is this page still here after that?'), h('p', 'Then the memory card is probably worn out. Put a fresh one into the box, the way you did at the start, and use the copy you saved.')),
  h('p.fine', 'No copy? Then the box starts from the beginning, and your family sets it up again.'));

// typed are commands for people to type. A line breaks between two words only, so that nobody reads "ahoy-" for "ahoy".
const typed = (...lines) => lines.map(l => h('pre', l.split(' ').map((w, i) => [i > 0 && ' ', h('span.nb', w)])));

const elsewhere = () => page(0, 'This computer has another Ahoy', h('p.sub', 'Your family is on it already, as a server with an address of its own. It’s off while this one is on, so nobody can call.'),
  h('section.card', h('h3', 'Turn it on again'), h('p', 'Type this on the computer:'), typed('sudo systemctl disable --now ahoy-box', 'sudo systemctl enable --now ahoy')),
  h('section.card', h('h3', 'Should this computer be a phone, too?'), h('p', 'Then turn on ahoy-phone next to it. The guide “Make a phone from any Linux computer” shows how.')));

function view() {
  if (s.own) {
    if (!asked) lock().catch(() => {}); // so that it is here when somebody presses Connect
    return ashore();
  }
  if (s.wrecked) return ['wrecked', wrecked];
  const all = JSON.stringify([s.phones, asleep(), s.taken, s.step, s.url, s.name, s.down, s.ends, s.link, s.install, s.adapters, s.copied, s.cable, s.wifi, dialing(), s.button, s.broke, s.board, s.version]);
  if (s.elsewhere) return ['elsewhere', elsewhere];
  if (s.lost) return ['lost' + s.lost + s.url + s.link, lost];
  if (s.home) return went === 'more' ? ['more' + JSON.stringify(s.phones), more] : ['ship' + all, ship];
  if (went === 'copy') return ['copy', restore];
  if (s.where === 'there') return ['there' + s.server + all, other];
  if (s.where === 'here') return address();
  return went === 'address' ? ['choose', choose] : phone();
}

function draw() {
  if (!s) return;
  const [key, build] = view();
  if (key === drawn) return;
  drawn = key;
  document.getElementById('app').replaceChildren(build());
}

let failed = 0, looked = 0;
async function look() {
  try {
    const r = await fetch('/state', { cache: 'no-store' });
    if (!r.ok) throw 0;
    s = await r.json();
    failed = 0;
    draw();
    // Nobody has to press a button for us to look around, but not all the time either.
    if (!s.own && !s.home && (cabled() || went === 'plug') && s.waited > 110 && !here().length && s.install !== 'busy' && Date.now() - looked > 45e3) { looked = Date.now(); post('look'); }
  } catch {
    if (sent) return; // the box has gone to try it, as we said
    if (++failed === 5) {
      drawn = 'away';
      document.getElementById('app').replaceChildren(s?.own
        ? page(0, 'Back to Ahoy', h('p.sub', 'This device has left the Wi-Fi called Ahoy. Some do that, because there is no internet on it. Open Settings, then Wi-Fi, and choose Ahoy once more. This page goes on by itself then.'), wait('Looking for the box'))
        : page(0, 'Where did the box go?', h('p.sub', 'It isn’t answering. Is it plugged in, and is this device on your home Wi-Fi?'), wait('Trying again')));
    }
  }
}

(async () => { for (;;) { await look(); await new Promise(r => setTimeout(r, 1000)); } })();
