// One crew entry and one key. The server decides which phone to ring.
import { api, on, state } from './link.js';
import { ask, busy, field, flag, h, icon, sheet, telephone, toast, toggle } from './ui.js';
import { chooser, disc, find, go, row } from './helm-parts.js';

export const canRoute = c => state.helm.server.owner && c.grown && !!c.person;
export const routeName = c => c.fallback ? c.fallback.ready ? 'Ahoy, then phone' : 'Check backup number' : c.via === 'number' ? 'Phone line' : 'Ahoy';

export function routeButton(p, c, close) {
  if (!canRoute(c)) return;
  return row(disc('phone-call', c.fallback?.ready), c.fallback ? routeName(c) : 'Add a backup number',
    c.fallback ? telephone(c.fallback.number) : `Keep one flag for ${c.name}’s app and cell phone`,
    null, () => { close(); routing(p, c); });
}

export function chooseBackup(p, line) {
  sheet('Whose number?', close => [
    h('p', `Choose a grown-up in ${p.name}’s crew. Both calls will use the same flag.`),
    h('div.items', p.crew.filter(canRoute).map(c => row(flag(c.flag), c.name, routeName(c), null, () => { close(); routing(p, c, line); }))),
  ]);
}

function reach(them) {
  if (them?.devices.some(d => d.online)) return 'Connected now';
  if (them?.devices.some(d => d.push)) return 'Can try a notification';
  return 'Offline. Skip to the number if it’s ready.';
}

export function routing(p, c, preferred) {
  const saved = c.fallback, lines = state.helm.lines;
  const tel = h('input', { type: 'tel', maxlength: 24, required: true, autocomplete: 'off', placeholder: '+1 505 555 0142', value: saved ? '+' + saved.number : '' });
  const choices = p.crew.filter(m => m.via === 'number' && m.grown && m.out && !m.break && lines.some(l => l.id === m.line));
  let selected = saved?.line ?? preferred?.id ?? (lines.length === 1 ? lines[0].id : ''), incoming = !!saved?.incoming, replace;
  const app = h('small'), lineState = h('small'), problem = h('p.warnbox.route-error', { role: 'alert' });
  const warning = h('p.fine.route-hint');
  const options = lines.map(l => [l.id, l.name]);
  if (!selected) options.unshift(['', 'Choose a line']);
  const via = chooser(options, selected, id => { selected = id; changed(); });
  const update = () => {
    if (!state.helm) return;
    const line = state.helm.lines.find(l => l.id === selected);
    app.textContent = reach(find(c.person));
    lineState.textContent = !line ? 'Needs a phone line' : line.state === 'ready' ? `${line.name} is connected` : `${line.name} is offline. Only Ahoy can ring.`;
    warning.textContent = incoming && !c.in ? `Allow ${c.name} to call ${p.name} in the crew first.`
      : incoming && line && !line.rings.includes(p.id) ? `Turn on ringing for ${p.name} in the settings for ${line.name}, too.`
      : incoming && c.always ? `Calls from this number can ring ${p.name} at any hour, even during quiet time.` : '';
  };
  const callbacks = toggle('Allow calls from this number', incoming, v => { incoming = v; update(); },
    'Caller ID can be faked. Leave this off for outgoing calls only.');
  // Permission to call in belongs to the number and the line originally approved.
  function changed() {
    replace = undefined;
    incoming = false;
    callbacks.querySelector('button').setAttribute('aria-checked', 'false');
    problem.textContent = '';
    update();
  }
  tel.oninput = changed;
  const choose = () => sheet('Use a number in this crew', close => h('div.items', choices.map(m =>
    row(flag(m.flag), m.name, telephone(m.number), null, () => {
      tel.value = '+' + m.number;
      selected = m.line;
      via.selectedIndex = options.findIndex(([id]) => id === selected);
      changed();
      replace = m;
      close();
    }))));
  const step = (n, label, note) => h('li', h('span.disc', n), h('span', h('b', label), note));
  update();
  const off = on('helm', update);
  sheet(`How to reach ${c.name}`, close => {
    const save = async (fallback, done) => {
      try {
        await api('PATCH', 'crew/' + c.id, { fallback });
        close();
        toast(done);
      } catch (e) {
        problem.textContent = e.message;
        problem.scrollIntoView({ block: 'nearest' });
      }
    };
    const submit = async e => {
      e.preventDefault();
      if (!selected) { problem.textContent = 'Choose the phone line for these calls.'; via.focus(); return; }
      const button = e.submitter, previous = replace;
      if (previous) {
        const crew = find(p.id)?.crew || [];
        const slot = Math.min(...[c, previous].map(who => crew.findIndex(m => m.id === who.id))) + 1;
        if (!slot) { problem.textContent = 'The crew changed. Close this page and check the number again.'; return; }
        const place = slot <= 9 ? `on key ${slot}` : `in place ${slot}`;
        const calls = incoming ? 'The number can call back if the line and crew allow it.' : 'Calls from this number will be off.';
        if (!await ask('Combine entries?', `${c.name} will be ${place} with the same flag, hours, and calling permissions as in Ahoy. We’ll remove ${previous.name} (${telephone(previous.number)}). People after the later entry move up one place. ${calls}`, 'Combine entries')) return;
      }
      return busy(button, () => save({ number: tel.value, line: selected, incoming, replace: previous?.id }, 'Backup number saved'));
    };
    return [
      h('ol.route-steps', step(1, 'Ring Ahoy for up to 15 seconds', app), step(2, 'Try the backup number', lineState)),
      h('p', `${p.name} picks ${c.name} once. If ${c.name} answers in Ahoy or taps “Not now,” the number won’t ring. Your phone company may charge for calls to the number.`),
      !c.out && h('p.warnbox', `${p.name} can’t call ${c.name} until you allow it in the crew.`),
      saved && !saved.ready && h('p.warnbox', 'This backup isn’t available. Check the number and the phone line.'),
      lines.length ? h('form', { onsubmit: submit },
        field('Backup number', tel, 'Include the country code.'),
        choices.length > 0 && h('button.link', { onclick: choose }, 'Use a number in this crew'),
        (lines.length > 1 || !lines.some(l => l.id === selected)) && field('Phone line', via),
        callbacks, warning, problem, h('button.btn.wide', { type: 'submit' }, 'Save backup number'))
        : [h('button.btn.wide', { onclick: () => { close(); go('helm/number'); } }, icon('plus'), 'Connect a phone line'), problem],
      saved && h('button.link.bad', { onclick: async e => {
        const button = e.currentTarget;
        if (await ask('Remove backup number?', `${p.name} and ${c.name} will still have each other on Ahoy.`, 'Remove number', { danger: true })) {
          await busy(button, () => save({ remove: true }, 'Backup number removed'));
        }
      } }, 'Remove backup number'),
    ];
  }, { onclose: off });
}
