// What the designs share: where things go, never how they look.
const HOME = { cpu: ['2', 'cpu'], mem: ['3', 'mem'], net: ['4', 'net'], io: ['5', 'disk'] };
const along = (s, w) => Array.from({ length: w }, (_, i) => { const a = i / w * s.length, z = Math.max(a + 1, (i + 1) / w * s.length); let m = 0; for (let k = a | 0; k < z && k < s.length; k++) m = Math.max(m, s[k]); return m; });
const ticks = wk => wk ? ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri'].map((d, i) => [(i + .95) / 7, d]) : [3, 6, 9, 12, 15, 18, 21].map(h => [step(h, 0) / N, P2(h)]);
const hours = (b, x, w, y, wk, f = WHITE) => ticks(wk).forEach(([p, s], i) => { if (w < 50 && i % 2 == 0) return; if (p * w + s.length < w) b.text(x + Math.round(p * w) - 1, y, s, f); });
const needle = (b, x, w, y, h, t, f = WHITE) => { if (t == NOW) return; const X = x + Math.round(t / NOW * (w - 1)); for (let j = y; j < y + h; j++) { const c = b.at(X, j); c.f = mix(c.f, f, .65); c.b = mix(c.b, f, .65); } };
const REST = () => PAGES.filter(p => !MAIN.includes(p[1]));
// What a phone's menu says about each page it hides: colour, figure, words, chart.
const glance = id => ({ mem: ['mem', (MEM[NOW] * 11.5).toFixed(1) + 'G', 'of 11.5G', MEM], net: ['net', rate(NET[NOW] * 42), 'coming in', NET], disk: ['io', pc(DISK[NOW]), 'full on Tuesday', DISK], sec: ['seen', '444', 'failed logins, nobody got in', HITS], ai: ['tok', '91%', 'Claude’s week is nearly used', LIMITS[0][4]], set: [null, '', '3 updates, 1 backup not copied'] })[id];
// The pages along the top, or on a phone the main ones and the menu.
function navBar(a, b, L, bar) {
  const s = a.st, tone = t => t == 2 ? L.bad : t ? L.warn : L.idle;
  if (!a.ph) { b.rect(0, 0, a.W, 1, bar); const pad = a.W >= 100 ? 3 : 1; let x = 0; for (const [, id, name, t] of PAGES) { const on = s.page == id, w = name.length + pad; if (on) b.rect(x, 0, w + (pad > 1 ? 0 : 1), 1, L.cream); b.text(x + (pad > 1 ? 2 : 1), 0, name, on ? L.dark : tone(t), on || t ? 1 : 0); a.hit(x, 0, w, 1, () => a.go(id)); x += w; } if (a.W >= 110) b.right(a.W - 2, 0, 'harbor  01:14', L.idle); return; }
  const y = a.H - 3, main = MAIN.includes(s.page) && !s.menu; b.rect(0, y, a.W, 3, bar); let x = 0;
  const put = (name, w, on, t, f) => { if (on) b.rect(x, y, w, 3, L.cream); b.text(x + (w - name.length >> 1), y + 1, name, on ? L.dark : tone(t), 1); a.hit(x, y, w, 3, f); x += w; };
  for (const id of MAIN) { const p = PAGES.find(p => p[1] == id); put(p[2], p[2].length + 2, !s.menu && s.page == id, p[3], () => a.go(id)); }
  const here = PAGES.find(p => p[1] == s.page), n = REST().filter(p => p[3]).length; put(s.menu ? '✕ Close' : main ? `≡ Menu ${n}` : '≡ ' + here[2], a.W - x, s.menu || !main, 1, () => a.menu());
}
// Overview's lower half: who was behind it, and what happened today.
function whoGrid(a, b, y, o, L, head, cell, m0 = 0) {
  const ph = a.ph, w = ph ? a.W - 2 * m0 : (a.W - 4 - 2 * m0) / 3 | 0; let low = y;
  o.who.forEach((t, i) => { const x = m0 + (ph ? 0 : i * (w + 2)); let Y = (ph ? low : y) + 1; head(b, x, Y++, w, t.title + (o.live ? '' : ' at ' + o.when), t); t.rows.slice(0, ph ? 4 : 5).forEach((r, j) => { a.row(b, r, x, Y, w, 1, on => cell(b, r, x, Y, w, on, j)); Y++; }); low = Y; });
  if (a.st.q) return low; y = low + 1; head(b, m0, y++, a.W - 2 * m0, 'Today'); const m = ph ? 8 : 4, W = (ph ? a.W : a.W / 2) - m0;
  EVENTS.slice().reverse().forEach((e, i) => { const x = i < m ? m0 : a.W / 2, Y = y + i % m, on = !o.live && Math.abs(e.t - o.t) < 3; if (on) b.rect(x, Y, W, 1, L.btn); b.text(x + 2, Y, e.at, on ? L.ink : L.soft); b.text(x + 9, Y, fit(e.say, W - 10), [on ? L.ink : L.idle, L.warn, L.pale][e.tone], on ? 1 : 0); a.hit(x, Y, W, 1, () => a.travel(e.t)); }); return y + m;
}
