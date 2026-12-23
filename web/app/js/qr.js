// A QR code for a link, so that another phone can open it with its camera. Only
// what a link needs: bytes, the medium level of repair, versions 1 to 15.
import { svg } from './ui.js';

// For each version: codewords of repair per block, then the blocks as [how many, codewords of data].
const PLAN = [
  [10, [1, 16]], [16, [1, 28]], [26, [1, 44]], [18, [2, 32]], [24, [2, 43]], [16, [4, 27]], [18, [4, 31]], [22, [2, 38], [2, 39]],
  [22, [3, 36], [2, 37]], [26, [4, 43], [1, 44]], [30, [1, 50], [4, 51]], [22, [6, 36], [2, 37]], [22, [8, 37], [1, 38]], [24, [4, 40], [5, 41]], [24, [5, 41], [5, 42]],
];
const MARKS = [[], [6, 18], [6, 22], [6, 26], [6, 30], [6, 34], [6, 22, 38], [6, 24, 42], [6, 26, 46], [6, 28, 50], [6, 30, 54], [6, 32, 58], [6, 34, 62], [6, 26, 46, 66], [6, 26, 48, 70]];

// Numbers of the field with 256 elements that the repair code counts in.
const EXP = [], LOG = [];
for (let i = 0, x = 1; i < 255; i++) { EXP[i] = x; LOG[x] = i; x = x << 1 ^ (x > 127 ? 0x11d : 0); }
const mul = (a, b) => a && b ? EXP[(LOG[a] + LOG[b]) % 255] : 0;

function repair(data, n) {
  let gen = [1];
  for (let i = 0; i < n; i++) gen = [...gen, 0].map((g, j) => g ^ mul(gen[j - 1] || 0, EXP[i]));
  const rest = [...data, ...Array(n).fill(0)];
  for (let i = 0; i < data.length; i++) {
    const f = rest[i];
    if (f) for (let j = 0; j < gen.length; j++) rest[i + j] ^= mul(gen[j], f);
  }
  return rest.slice(data.length);
}

const holds = v => PLAN[v].slice(1).reduce((s, [n, d]) => s + n * d, 0);

function codewords(bytes, v) {
  const bits = [], put = (x, n) => { while (n--) bits.push(x >> n & 1); };
  put(4, 4);
  put(bytes.length, v < 9 ? 8 : 16);
  bytes.forEach(b => put(b, 8));
  const room = holds(v) * 8;
  put(0, Math.min(4, room - bits.length));
  while (bits.length % 8) bits.push(0);
  for (let pad = 0xec; bits.length < room; pad ^= 0xfd) put(pad, 8);
  const data = [];
  for (let i = 0; i < room; i += 8) data.push(parseInt(bits.slice(i, i + 8).join(''), 2));
  const [n, ...groups] = PLAN[v], blocks = [];
  for (const [many, d] of groups) for (let i = 0; i < many; i++) blocks.push(data.splice(0, d));
  const fix = blocks.map(b => repair(b, n)), out = [];
  for (let i = 0; i < Math.max(...blocks.map(b => b.length)); i++) for (const b of blocks) if (i < b.length) out.push(b[i]);
  for (let i = 0; i < n; i++) for (const f of fix) out.push(f[i]);
  return out;
}

const MASKS = [(r, c) => (r + c) % 2, r => r % 2, (r, c) => c % 3, (r, c) => (r + c) % 3, (r, c) => ((r >> 1) + Math.floor(c / 3)) % 2, (r, c) => r * c % 2 + r * c % 3, (r, c) => (r * c % 2 + r * c % 3) % 2, (r, c) => ((r + c) % 2 + r * c % 3) % 2];
const bch = (x, poly, n) => { let r = x << n; for (let i = 31 - Math.clz32(r); r >= 1 << n; i = 31 - Math.clz32(r)) r ^= poly << i - n; return x << n | r; };

// matrix gives rows of true (dark) and false.
export function matrix(text) {
  const bytes = [...new TextEncoder().encode(text)], v = PLAN.findIndex((_, v) => holds(v) >= bytes.length + (v < 9 ? 2 : 3));
  if (v < 0) return null;
  const size = 21 + 4 * v, m = Array.from({ length: size }, () => Array(size).fill(null)), set = (r, c, on) => { if (m[r]?.[c] !== undefined) m[r][c] = !!on; };
  for (const [r0, c0] of [[0, 0], [0, size - 7], [size - 7, 0]]) {
    for (let r = -1; r < 8; r++) for (let c = -1; c < 8; c++) { const d = Math.max(Math.abs(r - 3), Math.abs(c - 3)); set(r0 + r, c0 + c, d !== 2 && d < 4); }
  }
  for (const r of MARKS[v]) for (const c of MARKS[v]) if (m[r][c] === null) for (let i = -2; i < 3; i++) for (let j = -2; j < 3; j++) set(r + i, c + j, Math.max(Math.abs(i), Math.abs(j)) !== 1);
  for (let i = 8; i < size - 8; i++) { m[6][i] = i % 2 === 0; m[i][6] = i % 2 === 0; }
  const info = mask => { // level M is 00
    const f = bch(mask, 0x537, 10) ^ 0x5412, bit = i => f >> i & 1;
    for (let i = 0; i < 6; i++) { set(i, 8, bit(i)); set(8, 5 - i, bit(9 + i)); }
    set(7, 8, bit(6)); set(8, 8, bit(7)); set(8, 7, bit(8));
    for (let i = 0; i < 8; i++) set(8, size - 1 - i, bit(i));
    for (let i = 8; i < 15; i++) set(size - 15 + i, 8, bit(i));
    set(size - 8, 8, true);
  };
  info(0);
  if (v > 5) { const f = bch(v + 1, 0x1f25, 12); for (let i = 0; i < 18; i++) { const a = Math.floor(i / 3), b = size - 11 + i % 3; set(a, b, f >> i & 1); set(b, a, f >> i & 1); } }
  const free = [], words = codewords(bytes, v);
  for (let right = size - 1, up = true; right > 0; right -= 2, up = !up) {
    if (right === 6) right--;
    for (let i = 0; i < size; i++) for (const c of [right, right - 1]) { const r = up ? size - 1 - i : i; if (m[r][c] === null) free.push([r, c]); }
  }
  let best, least = Infinity;
  MASKS.forEach((mask, k) => {
    free.forEach(([r, c], i) => { m[r][c] = !!((words[i >> 3] || 0) >> 7 - i % 8 & 1) !== !mask(r, c); });
    info(k);
    const p = ugly(m);
    if (p < least) { least = p; best = m.map(r => [...r]); }
  });
  return best;
}

// ugly counts what makes a pattern hard to read for a camera.
function ugly(m) {
  const n = m.length, lines = [...m, ...m.map((_, c) => m.map(r => r[c]))];
  let sum = 0, dark = 0;
  for (const l of lines) {
    const s = l.map(Number).join('');
    for (const run of s.match(/0{5,}|1{5,}/g) || []) sum += run.length - 2;
    for (let i = 0; i <= n - 11; i++) { const x = s.slice(i, i + 11); if (x === '10111010000' || x === '00001011101') sum += 40; }
  }
  for (let r = 0; r < n; r++) for (let c = 0; c < n; c++) { dark += m[r][c]; if (r && c && m[r][c] === m[r - 1][c] && m[r][c] === m[r][c - 1] && m[r][c] === m[r - 1][c - 1]) sum += 3; }
  return sum + 10 * Math.floor(Math.abs(dark * 20 / (n * n) - 10));
}

// qr draws the code, dark on light in every theme, with the quiet border it needs.
export function qr(text, label) {
  const m = matrix(text);
  if (!m) return null;
  const d = m.flatMap((row, r) => row.map((on, c) => on ? `M${c + 4} ${r + 4}h1v1h-1z` : '')).join(''), size = m.length + 8;
  return svg('svg', { class: 'qr', viewBox: `0 0 ${size} ${size}`, role: 'img', 'aria-label': label, 'shape-rendering': 'crispEdges' }, svg('rect', { width: size, height: size, fill: '#fff' }), svg('path', { d, fill: '#2A0C18' }));
}
