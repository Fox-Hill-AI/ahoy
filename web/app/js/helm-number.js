// A real phone number, step by step. The family has its own account at Callcentric, a phone company on the internet, and
// Ahoy signs in there like a telephone. What only a parent can do, on that website, stands here in the order it happens.
// Ahoy does the rest, and looks for itself what already works: only the first two steps have to be ticked off by hand.
import { act, api, state } from './link.js';
import { busy, field, h, icon, telephone, toast, toggle } from './ui.js';
import { CALLCENTRIC, captains, card, disc, frame, go, kids, ours, redraw, sure } from './helm-parts.js';
import { addNumber } from './helm-kid.js';
import { lineForm, test911 } from './helm-settings.js';

const seen = { get: k => localStorage.getItem('number ' + k), set: k => localStorage.setItem('number ' + k, '1') };

// What somebody has typed or opened here. News from the server draws the page again, and nothing of it may get lost.
let d = {};
// After a button, the page may be drawn again even if a field still has the cursor.
const next = () => { document.activeElement?.blur(); d = {}; redraw(); };
export const leaveNumber = () => { d = {}; };
const typed = (k, value, o) => h('input', { type: 'text', value: d[k] ?? value ?? '', autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false', oninput: e => { d[k] = e.target.value; }, ...o });
const open = n => { d.open = n; redraw(); };

export function number() {
  const l = state.helm.lines.find(ours);
  if (!state.helm.server.owner) return frame('', 'A real phone number', h('p.sub', 'Only the family that runs this Ahoy can connect one.'), 'helm/home');
  const list = [
    ['Open an account', 'At Callcentric, a phone company on the internet', !!l || seen.get('account'), account],
    ['Order a number and a plan', 'From about $8 a month', !!l || seen.get('order'), order],
    ['Connect it to Ahoy', 'With two things from Callcentric', l?.state === 'ready', connect],
    ['Your new number', 'So that people see who is calling', !!l?.number, itsNumber],
    ['911', 'One test call, then it works', !!l && sure(l), emergency],
    ['Who rings, and who can call', 'Grandma, for a start', kids().some(p => l?.rings.includes(p.id) && p.crew.some(c => c.via === 'number')), people],
  ].map(([title, sub, done, body]) => ({ title, sub, done, body }));
  const first = list.findIndex(s => !s.done), now = d.open > 2 && !l ? first : d.open ?? first;
  return frame('', 'A real phone number', [
    h('p.sub', 'Grandma can call it from any phone, and your kids can call her. Only people in their crew get through.'),
    h('div.grid.narrow',
      l?.number ? card('Your number', h('p.quote', telephone(l.number)), h('p', l.state !== 'ready' ? l.problem || 'Connecting…' : sure(l) ? 'It works, and it can call 911.' : l.emergency ? 'It works. Check the address for 911 in step 5.' : 'It works. 911 isn’t set up yet.')) : !l && card('How it works', h('ul.facts',
        h('li', icon('house'), h('span', 'The number is yours. Callcentric is your phone company, and you pay them, not Ahoy.')),
        h('li', icon('info'), h('span', 'You need a card to pay with, and the address where the phones are, for 911. Callcentric is for the US and Canada.')),
        h('li', icon('clock'), h('span', 'You can stop after any step and go on later. 911 can take an hour until it’s ready.')))),
      h('section.card.together.guide', h('ol', list.map((s, i) => h('li',
        h('button.item', { class: s.done ? 'done' : '', 'aria-label': `Step ${i + 1}: ${s.title}${s.done ? ', done' : ''}`, 'aria-expanded': String(i === now), disabled: i > 2 && !l, onclick: () => open(i === now ? -1 : i) },
          s.done ? disc('check', true) : h('span.disc', i + 1), h('span', h('b', s.title), !s.done && i !== now && h('small', s.sub)), icon(i === now ? 'caret-up' : 'caret-down')),
        i === now && h('div.body', s.body(l)))))),
      h('button.link', { onclick: () => lineForm(l) }, l ? 'All settings of this line' : 'I have a line from another company'))], 'helm/home');
}

const site = text => h('a.btn.wide.q', { href: 'https://www.callcentric.com/', target: '_blank', rel: 'noopener' }, icon('link'), text);
const tick = (k, text) => h('button.btn.wide', { onclick: () => { seen.set(k); d.open = undefined; redraw(); } }, icon('check'), text);

const account = () => [
  h('ol.steps',
    h('li', 'On their website, press ', h('b', 'Sign Up'), ' and make an account.'),
    h('li', 'When they ask if you’re in the US or Canada, say yes. That’s for 911.'),
    h('li', 'Open the email they send you, and press the link in it. Before that, there is no account.')),
  h('p.fine', 'Keep the password. You need it again in step 3.'),
  site('Open Callcentric'), tick('account', 'I have an account')];

const order = () => [
  h('p', 'Log in there and press ', h('b', 'Order products and services'), '. You need two things.'),
  h('div.items',
    h('div.item', h('span', h('b', '1. A phone number'), h('small', 'Press “Get a number” and look for your area. “Personal Unlimited” is $5.95 a month, and $5.95 once. Parts of New York, New Jersey, Massachusetts and Illinois have “Dollar Unlimited” for $1.'))),
    h('div.item', h('span', h('b', '2. A plan for calling out'), h('small', 'These three can call 911, too. How much do your kids call?'),
      h('ul.plans', [['North America Basic', '120 minutes', '$1.95'], ['North America 500', '500 minutes', '$6.95'], ['North America Residential', 'No limit', '$19.95']].map(([name, minutes, price]) => h('li', h('span', h('b', name), minutes), h('em', price))))))),
  h('p.fine', 'After the last of these minutes, each one costs a little extra.'),
  h('p', 'Then press ', h('b', 'Checkout'), '.'),
  h('ol.steps',
    h('li', 'When they ask for the address for 911, give the one where the phones are. It may not be the one on your bill.'),
    h('li', 'Pay by card, not with PayPal. PayPal can’t pay every month by itself. If they offer to refill your balance, say yes. When a month isn’t paid, the number and 911 stop.'),
    h('li', 'They email you your new number. In some areas that takes a while.')),
  h('p.fine', 'Prices for a month in December 2026, before tax. A plan is $1.50 more the first time. Their website has today’s prices.'),
  site('Open Callcentric'), tick('order', 'I’ve ordered both')];

function connect(l) {
  if (l?.state === 'ready') return [h('p', 'Ahoy is signed in at Callcentric. There’s nothing to do here.')];
  const user = typed('user', l?.user, { inputmode: 'numeric', required: true, placeholder: '1777…' });
  const no = l?.state === 'error' && /password|user name/.test(l.problem), password = typed('password', '', { type: 'password', autocomplete: 'new-password', required: !l, placeholder: l ? 'Unchanged' : '' });
  return h('form', { onsubmit: async e => {
    e.preventDefault();
    const x = { user: user.value.replace(/\D/g, '') };
    if (!/^1777\d{5,}$/.test(x.user)) { toast('That number starts with 1777. Callcentric gave it to you with your account.', { bad: true }); return; }
    if (password.value) x.password = password.value;
    // The page is drawn again as soon as the server says how the line is doing.
    if (await busy(e.submitter, () => act(l ? api('PATCH', 'lines/' + l.id, x) : api('POST', 'lines', { name: 'Home number', server: CALLCENTRIC, ...x, rings: kids().map(p => p.id) })))) { document.activeElement?.blur(); d = {}; }
  } },
  l && (l.state !== 'error' ? h('p', { role: 'status' }, 'Connecting…') : no ? h('p.warnbox', 'Callcentric said no. Check the number and the password.') : [h('p.warnbox', 'Ahoy can’t reach Callcentric right now. Check your internet. It connects again by itself.'), h('p.fine', l.problem)]),
  field('Your Callcentric number', user, 'The long one that starts with 1777. It’s in your account there. It isn’t the phone number you ordered.'),
  field('Password', password, 'The one you made for Callcentric.'),
  no && h('p.fine', 'Not sure? Set a new one there: “Extensions”, then “Modify”, then the password for the phone. Type the same one here.'),
  h('button.btn.wide', { type: 'submit' }, l ? 'Try again' : 'Connect'));
}

function itsNumber(l) {
  const tel = typed('number', telephone(l.number), { type: 'tel', required: true, maxlength: 24, placeholder: '(646) 555-0123' });
  return h('form', { onsubmit: async e => {
    e.preventDefault();
    if (/^1?777/.test(tel.value.replace(/\D/g, ''))) { toast('That’s your account at Callcentric. The phone number is the one you ordered.', { bad: true }); return; }
    if (!/^1?[2-9]\d{9}$/.test(tel.value.replace(/\D/g, ''))) { toast('Type all ten digits, with the area code.', { bad: true }); return; }
    if (await busy(e.submitter, () => act(api('PATCH', 'lines/' + l.id, { number: tel.value }), 'Saved'))) next();
  } },
  field('The phone number you ordered', tel, 'It’s in the email from Callcentric. Your kids find it on their phones, under “You”.'),
  h('p', 'Now tell Callcentric to show it when your kids call somebody:'),
  h('ol.steps', h('li', 'On their website, press ', h('b', 'Extensions'), ', then ', h('b', 'Modify'), '.'), h('li', 'Look for the caller ID, choose your number, and press ', h('b', 'Save'), '.')),
  h('p.fine', 'Without this, Grandma sees a number she doesn’t know: (646) 547-1111.'),
  h('button.btn.wide', { type: 'submit' }, 'Save'));
}

// heard says whether a test call got through since a captain last said that the address was right.
const heard = l => !!l.tested && (!l.confirmed || new Date(l.tested) > new Date(l.confirmed));

function emergency(l) {
  const patch = (x, done) => act(api('PATCH', 'lines/' + l.id, x), done);
  if (l.state !== 'ready') {
    return [l.state === 'error' ? h('p.warnbox', l.emergency ? 'The line doesn’t work right now, so your Ahoy phones can’t call 911.' : 'The line doesn’t work right now.') : h('p', { role: 'status' }, 'Connecting…'),
      l.state === 'error' && h('button.btn.wide.q', { onclick: () => open(2) }, 'Look at step 3')];
  }
  if (sure(l) && !d.move && !(d.again && heard(l))) {
    return [h('p', 'Your Ahoy phones can call 911. Help comes to this address, wherever the phone is:'), h('p.quote', l.address),
      h('p', 'Teach your kids to say this address. The person at 911 asks for it.'),
      h('p.fine', '911 fails when the power or the internet is out, or when Callcentric isn’t paid. Keep a cell phone in the house that can call 911, too.'),
      h('button.btn.wide.q', { onclick: () => { d.again = true; test911(l); } }, icon('phone-call'), 'Make the test call again'),
      h('button.link', { onclick: () => { d.move = true; redraw(); } }, 'We’re moving')];
  }
  const address = typed('address', l.address, { required: true, maxlength: 160, autocapitalize: 'words', autocomplete: 'street-address' });
  const question = h('div.part',
    h('p', h('b', 'Did the voice read out this address?')),
    h('div.pair',
      h('button.btn.q', { onclick: async e => { if (await busy(e.currentTarget, () => patch({ wrong: true }))) { d.wrong = true; redraw(); } } }, 'No'),
      h('button.btn', { onclick: async e => { if (await busy(e.currentTarget, () => patch({ address: l.address, emergency: true }, 'Your phones can call 911 now'))) next(); } }, 'Yes, it did')),
    h('button.link', { type: 'submit' }, 'I want to hear it again'));
  const call = h('div.part',
    d.wrong ? [h('p.warnbox', l.emergency ? 'Fix this now. Until then, 911 sends help to the wrong place.' : 'Then 911 stays off for now.'),
      h('ol.steps', h('li', 'Log in at Callcentric. At the top right there’s a link to change your 911 address.'), h('li', 'Wait for their email. It says if the address works.'), h('li', 'Make the test call again.'))]
      : [l.emergency && !l.confirmed && h('p.warnbox', '911 is on, but nobody has checked this address yet. Make the test call.'),
        h('p', 'Callcentric sends you an email when 911 is ready, mostly within an hour. Then make the test call. It goes to 933, not to 911: a voice reads out the address that 911 would get, and nobody comes.')],
    h('button.btn.wide', { type: 'submit' }, icon('phone-call'), 'Make the test call'),
    kids().some(p => p.devices.some(x => x.kind === 'bridge')) && h('p.fine', 'Or pick up a home phone and dial 933.'),
    !l.emergency && h('p.fine', 'Until then, 911 doesn’t work on your Ahoy phones.'),
    d.move ? h('button.link', { onclick: next }, 'Never mind') : !l.emergency && h('button.link', { onclick: () => open(5) }, 'Do this later'));
  // The question is about the address that the call read out, not about one that is being typed.
  const swap = () => { question.hidden = !heard(l) || address.value.trim() !== l.address; call.hidden = !question.hidden; };
  address.addEventListener('input', swap);
  swap();
  return h('form', { onsubmit: async e => {
    e.preventDefault();
    const now = address.value.trim();
    if (now.split(/\s+/).length < 3) { toast('Type the whole address, with the street and the town.', { bad: true }); return; }
    if (now !== l.address && !await busy(e.submitter, () => patch({ address: now }))) return;
    d = { open: d.open, again: true };
    document.activeElement?.blur();
    test911(l);
  } },
  d.move && h('p', 'First change the address at Callcentric: the link is at the top right, once you’ve logged in. Then type the new one here.'),
  field('Your address', address, 'The one you gave Callcentric'), question, call);
}

const people = l => [
  h('p', h('b', 'Who rings when somebody calls?')),
  h('div', kids().concat(captains()).map(p => toggle(p.name, l.rings.includes(p.id), on => act(api('PATCH', 'lines/' + l.id, { ring: { [p.id]: on } }))))),
  h('p', 'A phone rings only for numbers in its crew. You find everybody else under “Calls”.'),
  kids().map(p => h('button.btn.wide.q', { onclick: () => addNumber(p, l) }, icon('user-plus'), `Add a number for ${p.name}`)),
  !kids().length && h('button.btn.wide.q', { onclick: () => go('helm') }, icon('user-plus'), 'Add a kid first'),
  h('p.fine', 'When nobody picks up, Callcentric can take a message. That’s free, but you have to order it there: “Order products and services”, then voicemail.')];
