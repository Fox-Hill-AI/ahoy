// A real phone number, step by step. The family brings a calling service: a company that gives it a phone number over the
// internet, where Ahoy signs in like a telephone. Any one works that lets a phone of your own sign in. For a family that has
// none yet, the guide shows Callcentric button by button. What only a parent can do, on the website of the service, stands
// here in the order it happens. Ahoy does the rest, and looks for itself what already works: only the first two steps have to
// be ticked off by hand.
import { act, api, sos, state } from './link.js';
import { ask, busy, field, h, icon, telephone, toast, toggle } from './ui.js';
import { CALLCENTRIC, captains, card, company, disc, frame, go, keyless, kids, moved, numberOf, ours, redraw, sure } from './helm-parts.js';
import { addNumber } from './helm-kid.js';
import { connection, DIALFIRST, lineForm, test911 } from './helm-settings.js';

const seen = { get: k => localStorage.getItem('number ' + k), set: (k, v = '1') => localStorage.setItem('number ' + k, v) };

// What somebody has typed or opened here. News from the server draws the page again, and nothing of it may get lost.
let d = {};
// After a button, the page may be drawn again even if a field still has the cursor.
const next = () => { document.activeElement?.blur(); d = {}; redraw(); };
export const leaveNumber = () => { d = {}; };
const typed = (k, value, o) => h('input', { type: 'text', value: d[k] ?? value ?? '', autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false', oninput: e => { d[k] = e.target.value; }, ...o });
// part is something to open. The press itself is remembered: the browser says a moment later that something has opened, and
// by then the page may be drawn again.
const part = (k, title, ...inside) => h('details', { open: d[k] }, h('summary', { onclick: e => { d[k] = !e.currentTarget.parentElement.open; } }, title), ...inside);
const us = () => sos() === '911'; // the test line, and what a wrong call costs, are the same in the US and Canada only
const WHERE = 'You find it in “All settings of this line” below, under “For people who know phone systems”.';
const open = n => { d.open = n; redraw(); };
const choose = way => { seen.set('way', way); d = {}; redraw(); scrollTo(0, 0); };

// number is the guide for the line id, or for the one that goes to a calling service, or for one that doesn't exist yet.
export function number(id, at) {
  const { lines, server } = state.helm, l = id ? lines.find(l => l.id === id) : lines.find(company), way = l ? (ours(l) ? 'callcentric' : 'own') : seen.get('way');
  if (!server.owner) return frame('', 'A real phone number', h('p.sub', 'Only the family that runs this Ahoy can connect one.'), 'helm/home');
  if (id && !l) return gone(id);
  const intro = h('p.sub', 'Grandma can call it from any phone, and your kids can call her. Only people in their crew get through.');
  if (!way) return frame('', 'A real phone number', [intro, h('div.grid.narrow', begin())], 'helm/home');
  const cc = way === 'callcentric';
  const list = [
    ...cc ? [['Open an account', 'At Callcentric, a calling service', !!l || seen.get('account'), account], ['Order a number and a plan', 'From about $8 a month', !!l || seen.get('order'), order]]
      : [['Choose a calling service', 'One that lets your own phone sign in', !!l || seen.get('own account'), service], [`Get a number, a login and ${sos()}`, 'On their website', !!l || seen.get('own order'), four]],
    ['Connect it to Ahoy', cc ? 'With two things from Callcentric' : 'With three things from them', l?.state === 'ready', cc ? connect : connectOwn],
    ['Your new number', 'So that people see who is calling', !!l?.number, itsNumber],
    [sos(), us() ? 'One test call, then it works' : 'With your address', !!l && sure(l), emergency],
    ['Who rings, and who can call', 'Grandma, for a start', kids().some(p => l?.rings.includes(p.id) && p.crew.some(c => c.via === 'number')), people],
  ].map(([title, sub, done, body]) => ({ title, sub, done, body }));
  const first = list.findIndex(s => !s.done), now = d.open > 2 && !l ? first : d.open ?? (l && at === '911' ? 4 : first);
  return frame('', 'A real phone number', [
    intro,
    h('div.grid.narrow',
      l?.state === 'ready' && l.problem && h('p.warnbox', l.problem),
      l?.number && card('Your number', h('p.quote', telephone(l.number)), h('p', l.state !== 'ready' ? l.problem || 'Connecting…' : sure(l) ? `It works, and it can call ${sos()}.` : l.emergency ? `It works. Check the address for ${sos()} in step 5.` : `It works. ${sos()} isn’t set up yet.`)),
      !l && !seen.get(cc ? 'account' : 'own account') && facts(cc),
      h('section.card.together.guide', h('ol', list.map((s, i) => h('li',
        h('button.item', { class: s.done ? 'done' : '', 'aria-label': `Step ${i + 1}: ${s.title}${s.done ? ', done' : ''}`, 'aria-expanded': String(i === now), disabled: i > 2 && !l, onclick: () => open(i === now ? -1 : i) },
          s.done ? disc('check', true) : h('span.disc', i + 1), h('span', h('b', s.title), !s.done && i !== now && h('small', s.sub)), icon(i === now ? 'caret-up' : 'caret-down')),
        i === now && h('div.body', s.body(l)))))),
      l?.state === 'ready' && !cc && list[5].done && !seen.get('tried ' + l.id) && tryIt(l),
      l ? h('button.link', { onclick: () => lineForm(l, true) }, 'All settings of this line') : h('button.link', { onclick: () => choose(cc ? 'own' : 'callcentric') }, cc ? 'I want another calling service' : 'Show me one that fits'))], 'helm/home');
}

// A line that was just connected comes with the next news. One that doesn't come has been removed.
function gone(id) {
  d = {};
  setTimeout(() => { if (location.hash.includes(id) && !state.helm?.lines.some(l => l.id === id)) go('helm/home'); }, 1500);
  return frame('', 'A real phone number', h('p.sub', 'One moment…'), 'helm/home');
}

/* ---------- which calling service ---------- */

const begin = () => [
  card('Bring your own calling service',
    h('p', 'That’s a company that gives you a phone number over the internet. Ahoy signs in there, like a phone.'),
    h('div.choices',
      h('button.choice', { onclick: () => choose('own') }, h('b', 'I bring my own'), h('small', 'Any one works that lets a phone of your own sign in. They call it SIP.')),
      h('button.choice', { onclick: () => choose('callcentric') }, h('b', 'Show me one that fits'), h('small', 'Callcentric, for homes in the US and Canada. We show you every button.')))),
  facts(),
  h('button.link', { onclick: () => lineForm() }, 'I have a phone system at home')];

const facts = cc => card('How it works', h('ul.facts',
  h('li', icon('house'), h('span', `The number is yours. You pay ${cc ? 'Callcentric' : 'the calling service'} directly, usually every month. None of it goes to Ahoy.`)),
  h('li', icon('info'), h('span', `You need a card to pay with, and the address where the phones are, for ${sos()}.`)),
  h('li', icon('clock'), h('span', `You can stop after any step and go on later. ${sos()} can take a while until it’s ready.`))));

/* ---------- step by step ---------- */

const site = text => h('a.btn.wide.q', { href: 'https://www.callcentric.com/', target: '_blank', rel: 'noopener' }, icon('link'), text);
const tick = (k, text) => h('button.btn.wide', { onclick: () => { seen.set(k); d.open = undefined; redraw(); } }, icon('check'), text);
const things = list => h('div.items', list.map(([title, text], i) => h('div.item', h('span', h('b', `${i + 1}. ${title}`), h('small', text)))));

const service = () => [
  h('p', 'It has to do the first two things. The other two are good to have. Their website or their support can tell you.'),
  things([
    ['It lets your own phone sign in', 'They call it SIP, or “bring your own device”. You get a server, a user name and a password. A service that works only with its own box or its own app doesn’t fit.'],
    ['It takes families', 'Some sell only to businesses.'],
    [`It has ${sos()} for your address`, `Not all of them do. Without it, your Ahoy phones can’t call ${sos()}.${us() ? ' The best ones let you dial 933 to hear the address they have.' : ''}`],
    ['You can limit what it costs', 'Somebody who finds out the password could make calls on your bill.']]),
  h('p.fine', 'Google Voice doesn’t fit. It gives you no server, user name and password for a phone.'),
  tick('own account', 'I have one that fits')];

const four = () => [
  h('p', 'Get these four things from them.'),
  things([
    ['A phone number', 'Look for your area. You also need a plan or some credit, so that your kids can call out.'],
    ['A login for a phone', 'They may call it a SIP account, a sub-account, a device, an extension or a trunk. Some email it to you. If you can make several, make one just for Ahoy. You need its server, user name and password in step 3.'],
    ['Calls to your number go to that login', 'On many websites you choose that in the settings of the number.'],
    [sos(), `Give them the address where the phones are. It may not be the one on your bill. Often ${sos()} costs a little extra. If they don’t have it, go on without it. Then your Ahoy phones can’t call ${sos()}.`]]),
  h('p.fine', 'If they offer a limit on spending, or to block calls to other countries, say yes. The same if they offer to refill your balance: when nobody pays, everything stops.'),
  tick('own order', 'I have them')];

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
    h('div.item', h('span', h('b', '1. A phone number'), h('small', 'Press “Get a number”, choose your area, and press “Lookup”. Then press “Order Now” next to the one you want. “Personal Unlimited” is $5.95 a month, and $5.95 once. Parts of New York, New Jersey, Massachusetts and Illinois have “Dollar Unlimited” for $1.'))),
    h('div.item', h('span', h('b', '2. A plan for calling out'), h('small', 'These three can call 911, too. How much do your kids call? Press “Order Now” next to the one you want.'),
      h('ul.plans', [['North America Basic', '120 minutes', '$1.95'], ['North America 500', '500 minutes', '$6.95'], ['North America Residential', 'No limit', '$19.95']].map(([name, minutes, price]) => h('li', h('span', h('b', name), minutes), h('em', price))))))),
  h('p.fine', 'After the last of these minutes, each one costs about 2 cents, from the balance of your account. With no money in it, calls out stop.'),
  h('p', 'Then press ', h('b', 'Checkout'), '.'),
  h('ol.steps',
    h('li', 'When they ask for the address for 911, give the one where the phones are. It may not be the one on your bill.'),
    h('li', 'Pay by card, not with PayPal. PayPal can’t pay every month by itself. If they offer to refill your balance, say yes. When a month isn’t paid, the number and 911 stop.'),
    h('li', 'They email you your new number. In some areas that takes a while.')),
  h('p.fine', 'Prices for a month in December 2026, before tax. A plan is $1.50 more the first time. If you order after the 20th, you pay for the rest of the month and for the next one at once. Their website has today’s prices.'),
  site('Open Callcentric'), tick('order', 'I’ve ordered both')];

// save connects the line, or tries again with what has changed. The page is drawn again as soon as the server says how it is doing.
async function save(button, l, x, password) {
  if (password) x.password = password;
  const made = await busy(button, () => act(l ? api('PATCH', 'lines/' + l.id, x) : api('POST', 'lines', { name: 'Home number', ...x, rings: kids().map(p => p.id) })));
  if (!made) return;
  document.activeElement?.blur();
  d = {};
  if (!l) go('helm/number/' + made.id);
}
const secret = l => typed('password', '', { type: 'password', autocomplete: 'new-password', required: !l, placeholder: l ? 'Unchanged' : '' });
const refused = l => l?.state === 'error' && /password|user name/.test(l.problem);

function connect(l) {
  if (l?.state === 'ready') return [h('p', 'Ahoy is signed in at Callcentric. There’s nothing to do here.')];
  const user = typed('user', l?.user, { inputmode: 'numeric', required: true, placeholder: '1777…' }), password = secret(l), no = refused(l);
  return h('form', { onsubmit: e => {
    e.preventDefault();
    const x = { user: user.value.replace(/\D/g, ''), ...!l && { server: CALLCENTRIC } };
    if (!/^1777\d{5,}$/.test(x.user)) { toast('That number starts with 1777. Callcentric gave it to you with your account.', { bad: true }); return; }
    save(e.submitter, l, x, password.value);
  } },
  l && (l.state !== 'error' ? h('p', { role: 'status' }, 'Connecting…') : no ? h('p.warnbox', 'Callcentric said no. Check the number and the password.') : [h('p.warnbox', 'Ahoy can’t reach Callcentric right now. Check your internet. It connects again by itself.'), h('p.fine', l.problem)]),
  field('Your Callcentric number', user, 'The long one that starts with 1777. It’s in your account there. It isn’t the phone number you ordered.'),
  field('Password', password, 'The one you made for Callcentric.'),
  no && h('p.fine', 'Not sure? Set a new one there: “Extensions”, then “Modify”, then the password for the phone. Type the same one here. If they still say no, wait a few minutes and press “Try again”.'),
  h('button.btn.wide', { type: 'submit' }, l ? 'Try again' : 'Connect'));
}

function connectOwn(l) {
  if (l?.state === 'ready') return [h('p', `Ahoy is signed in at ${l.server}. There’s nothing to do here.`)];
  const server = typed('server', l?.server, { inputmode: 'url', required: true, placeholder: 'sip.example.com' }), user = typed('user', l?.user, { required: true }), password = secret(l);
  const auth = typed('auth', l?.authUser), prefix = typed('prefix', l?.prefix, { maxlength: 9 });
  return h('form', { onsubmit: e => {
    e.preventDefault();
    // Some websites write it all in one: sip:12345@sip.example.com
    const bare = s => s.trim().replace(/^(sips?|https?):(\/\/)?/i, '').replace(/\/$/, ''), plain = s => s.replace(/:\d+$/, '').toLowerCase();
    const at = bare(server.value).replace(/^.*@/, ''), name = bare(user.value), cut = name.lastIndexOf('@');
    if ((!l || company(l)) && !company({ server: at })) { toast('Type the whole name of their server, like sip.example.com. For a phone system at home, use “Connect a phone line” in Settings.', { bad: true, slow: true }); return; }
    save(e.submitter, l, { server: at, user: cut > 0 && plain(name.slice(cut + 1)) === plain(at) ? name.slice(0, cut) : name, authUser: auth.value.trim(), prefix: prefix.value.trim(), transport: d.transport ?? l?.transport ?? 'udp' }, password.value);
  } },
  l && (l.state !== 'error' ? h('p', { role: 'status' }, 'Connecting…') : [h('p.warnbox', l.problem || 'That didn’t work.'), h('p.fine', /know the user name/.test(l.problem) ? 'Take the user name for the phone, not the one for their website. It’s often a number, and seldom your email address.' : refused(l) ? 'Many services have two passwords: one for their website, and one for the phone. You need the one for the phone. If you can’t find it, set a new one there.' : 'Did it work before? Then check your internet. It connects again by itself. If it never worked, compare every letter with their website. Their support may call this “registering a SIP phone”.')]),
  field('Server', server, 'They may call it the SIP server, domain, registrar or proxy. If they have several, take the one that your number is set to.'),
  field('User name', user, 'The one for the phone. It’s often a number, and seldom your email address.'),
  field('Password', password, 'The one for the phone. It’s often not the one for their website.'),
  part('more', 'They gave me more than that',
    h('p.fine', 'A port? Type it behind the server, with a colon: sip.example.com:5080.'),
    field('Sign-in name', auth, 'Only if it differs from the user name. Some call it the authentication ID.'),
    connection(d.transport ?? l?.transport ?? 'udp', t => { d.transport = t; }),
    field('Dial first', prefix, DIALFIRST)),
  h('button.btn.wide', { type: 'submit' }, l ? 'Try again' : 'Connect'));
}

function itsNumber(l) {
  const cc = ours(l), tel = typed('number', numberOf(l), { type: 'tel', required: true, maxlength: 24, placeholder: '(646) 555-0123' });
  return h('form', { onsubmit: async e => {
    e.preventDefault();
    const n = tel.value.replace(/\D/g, '');
    if (cc && /^1?777/.test(n)) { toast('That’s your account at Callcentric. The phone number is the one you ordered.', { bad: true }); return; }
    // Ten digits without a country are a number in the US and Canada, but only there.
    const plus = /^\s*\+/.test(tel.value), here = cc || us(), ten = /^1?[2-9]\d{9}$/.test(n) && (here || plus);
    if (!ten && tel.value !== numberOf(l) && (cc || !plus || n[0] < '2')) { toast(here ? 'Type all ten digits, with the area code.' : 'Start with + and the country, like +44 20 7946 0018.', { bad: true }); return; }
    if (await busy(e.submitter, () => act(api('PATCH', 'lines/' + l.id, { number: tel.value }), moved(l, { number: tel.value }) ? `Saved. Now check ${sos()} again` : 'Saved'))) next();
  } },
  field(cc ? 'The phone number you ordered' : 'Your phone number', tel, (cc ? 'It’s in the email from Callcentric.' : 'The one that people call. Outside the US and Canada, start every number with + and the country, the ones in the crew, too.') + ' Your kids find it on their phones, under “You”.'),
  h('p', `Now tell ${cc ? 'Callcentric' : 'your calling service'} to show it when your kids call somebody:`),
  cc ? h('ol.steps', h('li', 'On their website, press ', h('b', 'Extensions'), ', then ', h('b', 'Modify'), '.'), h('li', 'Look for the caller ID, choose your number, and press ', h('b', 'Save'), '.'))
    : h('ol.steps', h('li', 'On their website, open the login that Ahoy uses.'), h('li', 'Look for the caller ID, and choose your number.')),
  h('p.fine', cc ? 'Without this, Grandma sees a number she doesn’t know: (646) 547-1111.' : `Without this, Grandma may see a number she doesn’t know, and ${sos()} may not find your address. If their website has no caller ID, type your number at “Number shown to others”. ${WHERE}`),
  h('button.btn.wide', { type: 'submit' }, 'Save'));
}

/* ---------- 911 ---------- */

// heard says whether a test call got through since a captain last said that the address was right.
const heard = l => !!l.tested && (!l.confirmed || new Date(l.tested) > new Date(l.confirmed));

function emergency(l) {
  const cc = ours(l), help = sos(), them = cc ? 'Callcentric' : 'your calling service', patch = (x, done) => act(api('PATCH', 'lines/' + l.id, x), done);
  // Another line may call 911 already. The one that 911 would take comes first: it works, and its address was checked last.
  const [other] = state.helm.lines.filter(x => x.id !== l.id && x.emergency).sort((a, b) => (b.state === 'ready') - (a.state === 'ready') || new Date(b.confirmed || 0) - new Date(a.confirmed || 0)), works = other?.state === 'ready';
  const without = !other ? `Your Ahoy phones can’t call ${help} after that.` : !works ? `Your Ahoy phones can’t call ${help} after that. ${other.name} is set up for it, but it doesn’t work right now.`
    : sure(other) ? `Your Ahoy phones still call ${help} over ${other.name}, and help goes to ${other.address}.` : `After that, your Ahoy phones call ${help} over ${other.name}. Nobody has checked its address yet, so help may go to the wrong place.`;
  const off = () => h('button.link', { onclick: async () => { if (await ask(`Switch ${help} off?`, without, 'Switch it off', { danger: true }) && await patch({ emergency: false }, `${help} is off`)) next(); } }, `Switch ${help} off`);
  const later = () => l.emergency ? off() : h('button.link', { onclick: () => open(5) }, 'Do this later');
  if (l.state !== 'ready') {
    return [l.state === 'error' ? h('p.warnbox', l.emergency && !works ? `The line doesn’t work right now, so your Ahoy phones can’t call ${help}.` : 'The line doesn’t work right now.') : h('p', { role: 'status' }, 'Connecting…'),
      l.state === 'error' && h('button.btn.wide.q', { onclick: () => open(2) }, 'Look at step 3'),
      l.state === 'error' && l.emergency && off()];
  }
  if (sure(l) && !d.move && !(d.again && heard(l))) {
    return [h('p', other ? `This line can call ${help}. Then help comes to this address, wherever the phone is:` : `Your Ahoy phones can call ${help}. Help comes to this address, wherever the phone is:`), h('p.quote', l.address),
      other && h('p', !works ? `${other.name} is set up for ${help}, too, but it doesn’t work right now.` : sure(other) ? `${other.name} can call ${help}, too, and sends help to ${other.address}.` : `${other.name} can call ${help}, too, but nobody has checked its address yet.`),
      keyless() && h('p.warnbox', `The phone without a keypad can’t call ${help}. Plug one in, and it can.`),
      h('p', `Teach your kids to say this address. The person at ${help} asks for it.`),
      h('p.fine', `${help} fails when the power or the internet is out, or when ${them} isn’t paid. Keep a cell phone in the house that can call ${help}, too.`),
      us() && h('button.btn.wide.q', { onclick: () => { d.again = true; test911(l); } }, icon('phone-call'), l.tested ? 'Make the test call again' : 'Make the test call'),
      h('button.link', { onclick: () => { d.move = true; redraw(); } }, 'We’re moving'),
      off()];
  }
  const address = typed('address', l.address, { required: true, maxlength: 160, autocapitalize: 'words', autocomplete: 'street-address' });
  // whole gives the address that is typed, if it can be one.
  const whole = () => { const now = address.value.trim(); if (now.split(/\s+/).length >= 3) return now; toast('Type the whole address, with the street and the town.', { bad: true }); };
  const DONE = `Your phones can call ${help} now${keyless() ? ', but not the one without a keypad' : ''}`;
  // Most calling services have their test line at 933. Some have it somewhere else, and some have none: then their word has to do.
  const theirWord = async button => {
    const now = whole();
    if (now && await ask('Have they confirmed it?', `Ask your calling service, or look in your account there. Go on only if they say that ${help} is on for your number, and that it gets this address: ${now}${company(l) ? '' : `. Your phone system has to pass on ${help} as it is, with nothing in front.`}`, 'Yes, they have') && await busy(button, () => patch({ address: now, emergency: true, testNumber: '' }, DONE))) next();
  };
  const form = (submit, ...inside) => h('form', { onsubmit: e => { e.preventDefault(); submit(e.submitter); } },
    d.move && h('p', cc ? 'First change the address at Callcentric: the link is at the top right, once you’ve logged in. Then type the new one here.' : `First change the address for ${help} at your calling service. Then type the new one here.`),
    field('Your address', address, `The one you gave ${cc ? 'Callcentric' : 'them'} for ${help}`), ...inside);
  if (!us()) {
    return form(theirWord,
      l.emergency && !l.confirmed && h('p.warnbox', `${help} is on, but nobody has checked this address yet.`),
      h('p', `Your calling service has to switch on ${help} for your number, with your address. Ask them, or look in your account there.`),
      h('button.btn.wide', { type: 'submit' }, icon('check'), 'They’ve confirmed it'),
      !l.emergency && !works && h('p.fine', `Until then, ${help} doesn’t work on your Ahoy phones.`),
      d.move ? h('button.link', { onclick: next }, 'Never mind') : later());
  }
  // A test line at 933 reads out the address. Another one may say only that 911 works, so somebody has to look the address up,
  // and a no means that 911 isn't there at all, not that it goes to an old address.
  const yes = async e => {
    const button = e.currentTarget;
    if (l.testNumber && !await ask('Does 911 have this address?', `If the voice didn’t say it, look on their website, or ask them. Go on only if 911 gets this address: ${l.address}`, 'Yes, I checked')) return;
    if (await busy(button, () => patch({ address: l.address, emergency: true }, DONE))) next();
  };
  const no = async e => { if (await busy(e.currentTarget, () => patch({ wrong: true, ...l.testNumber && { emergency: false } }))) { d.wrong = true; redraw(); } };
  const question = h('div.part',
    h('p', h('b', l.testNumber ? 'Did the voice say that 911 works?' : 'Did the voice read out this address?')),
    h('div.pair', h('button.btn.q', { onclick: no }, 'No'), h('button.btn', { onclick: yes }, 'Yes, it did')),
    h('button.link', { type: 'submit' }, 'I want to hear it again'));
  const test = typed('test', telephone(l.testNumber) || '933', { type: 'tel', maxlength: 24 });
  const call = h('div.part',
    l.number && !/^1\d{10}$/.test(l.number) && h('p.warnbox', `This works in the US and Canada only. In another country, set its emergency number on your Ahoy first. The install guide shows how.`),
    d.wrong ? [h('p.warnbox', !l.emergency ? `Then 911 stays off${other ? ' on this line' : ''} for now.` : cc ? 'Fix this now. Until then, 911 sends help to the wrong place.' : 'Fix this now. Until then, 911 may not find your home.'),
      h('ol.steps', cc ? [h('li', 'Log in at Callcentric. At the top right there’s a link to change your 911 address.'), h('li', 'Wait for their email. It says if the address works.')]
        : [h('li', 'On their website, look that 911 is on for your number, and that it has this address. The address on your bill doesn’t count.'), h('li', 'Look that the login for Ahoy shows your number (step 4).'), h('li', 'Wait until they say that it’s ready.')], h('li', 'Make the test call again.'))]
      : [l.emergency && !l.confirmed && h('p.warnbox', '911 is on, but nobody has checked this address yet. Make the test call.'),
        h('p', cc ? 'Callcentric sends you an email when 911 is ready, mostly within an hour. Then make the test call.' : 'Your calling service has to switch on 911 for your number, with your address. Wait until they say that it’s ready. Then make the test call.', l.testNumber ? ' It goes to their test line, not to 911, and nobody comes.' : ' It goes to 933, not to 911: a voice reads out the address that 911 would get, and nobody comes.')],
    !company(l) && h('p', 'Your phone system has to pass on 911 and 933 as they are, with nothing in front.'),
    h('button.btn.wide', { type: 'submit' }, icon('phone-call'), 'Make the test call'),
    state.helm.lines.length === 1 && kids().some(p => p.devices.some(x => x.kind === 'bridge' && !x.noKeys)) && h('button.link', { type: 'submit', value: 'home' }, 'Or dial 933 on a home phone'),
    !cc && h('p.fine', 'Never call 911 to try it. Without 911 on your account, that can cost $75 or more.'),
    !l.emergency && !works && h('p.fine', 'Until then, 911 doesn’t work on your Ahoy phones.'),
    !cc && part('other', 'I don’t hear my address',
      h('p', '911 may not be on yet: ask them. Or their test line has another number.'),
      field('Number of their test line', test, '1 555 555 0911 at VoIP.ms, for example'),
      h('button.btn.wide.q', { type: 'submit' }, icon('phone-call'), 'Call this number'),
      h('button.link', { onclick: e => theirWord(e.currentTarget) }, 'They have no test line')),
    d.move ? h('button.link', { onclick: next }, 'Never mind') : later());
  // The question is about the address that the call read out, not about one that is being typed.
  const swap = () => { question.hidden = !heard(l) || !l.address || address.value.trim() !== l.address; call.hidden = !question.hidden; };
  address.addEventListener('input', swap);
  swap();
  return form(async button => {
    const now = whole(), x = {}, digits = s => s.replace(/\D/g, '');
    if (!now) return;
    if (now !== l.address) x.address = now;
    if (!cc && digits(test.value) !== digits(telephone(l.testNumber) || '933')) x.testNumber = test.value;
    if (Object.keys(x).length && !await busy(button, () => patch(x))) return;
    d = { open: d.open, again: true, address: now }; // the news with this address comes a moment later
    document.activeElement?.blur();
    if (button?.value === 'home') { toast('Now dial 933 on a home phone.', { slow: true }); redraw(); return; }
    test911(l);
  }, question, call);
}

const people = l => [
  h('p', h('b', 'Who rings when somebody calls?')),
  h('div', kids().concat(captains()).map(p => toggle(p.name, l.rings.includes(p.id), on => act(api('PATCH', 'lines/' + l.id, { ring: { [p.id]: on } }))))),
  h('p', 'A phone rings only for numbers in its crew. You find everybody else under “Calls”.'),
  kids().map(p => h('button.btn.wide.q', { onclick: () => addNumber(p, l) }, icon('user-plus'), `Add a number for ${p.name}`)),
  !kids().length && h('button.btn.wide.q', { onclick: () => go('helm') }, icon('user-plus'), 'Add a kid first'),
  ours(l) ? h('p.fine', 'When nobody picks up, Callcentric can take a message. That’s free, but you have to order it there: “Order products and services”, then voicemail.')
    : h('p.fine', 'When nobody picks up, your calling service may take a message. Look on their website for voicemail.')];

// tryIt comes when all six steps are done. What a calling service wants to be dialed is the one thing that Ahoy can't find out.
const tryIt = l => card('Now try it',
  h('p', 'Let your kid call Grandma, and let her call back.'),
  h('p.fine', h('b', 'Your kid can’t call out? '), `Ask your calling service how a number has to look when you dial it. Some want a + in front. Type that at “Dial first”. ${WHERE}`),
  h('p.fine', h('b', 'Grandma can’t call in? '), 'Look on their website that calls to your number go to the login that Ahoy uses, on the server from step 3.'),
  h('button.btn.wide.q', { onclick: () => { seen.set('tried ' + l.id); redraw(); } }, icon('check'), 'Both work'));
