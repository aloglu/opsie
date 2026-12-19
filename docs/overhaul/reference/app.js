// One terminal: its state, its keys and taps, and the frame around a page.
const MAIN = ['over', 'cpu', 'svc', 'logs'], LIST = 64; // a phone's own tabs; the list's width beside its details
const idOf = r => r.id || r.name, flat = o => o.needs ? [...o.needs, ...o.who.flatMap(t => t.rows)] : o.tables.flatMap(t => t.rows);
class Terminal {
  constructor(w, h) { this.W = w; this.H = h; this.st = { look: 0, page: 'over', sel: 0, t: NOW, tw: NOW, q: '', typing: false, src: '', err: false, pop: false, btn: 0, ask: -1, yes: 0, menu: false, msel: 0, toast: '', back: [], th: { cpu: 90, mem: 90, disk: 80, tok: 90 } }; this.draw(); }
  get L() { return LOOKS[this.st.look]; }
  get ph() { return this.W < 72; }
  get split() { return this.W >= 104 && !['over', 'logs'].includes(this.st.page); }
  get row_() { return this.rows[this.st.sel]; }
  hit(x, y, w, h, f, time) { this.hits.push({ x, y, w, h, f, time, body: this.body }); }
  time(b, x, y, w, h) { this.hit(x, y, w, h, null, 1); }
  isSel() { return this.n == this.st.sel; }
  row(b, r, x, y, w, h, paint) { const i = this.n++, on = i == this.st.sel; if (on) { this.selY = y; this.selH = h; this.selBody = this.body; } this.rows.push(r); this.hit(x, y, w, h, () => { const s = this.st; if (s.sel == i && !s.pop) this.open(); else { s.sel = i; s.pop = false; this.follow(); } }); paint(on); }

  // Going somewhere from an item remembers the way back; a tab starts afresh.
  go(p, id, from) {
    const s = this.st; if (from) s.back.push({ page: s.page, sel: s.sel, src: s.src, err: s.err, q: s.q, pop: s.pop, btn: s.btn }); else s.back = [];
    Object.assign(s, { page: p, sel: 0, q: '', typing: false, pop: false, btn: 0, ask: -1, menu: false, src: '', err: false, toast: '' });
    if (p == 'logs') this.seek(); else if (id) { s.sel = Math.max(0, flat(look(s)).findIndex(r => idOf(r) == id)); s.pop = true; }
  }
  logs(src) { this.go('logs', null, 1); this.st.src = src; this.seek(); }
  home() { const s = this.st, b = s.back.pop(); if (!b) return false; Object.assign(s, b, { ask: -1, typing: false }); return true; }
  menu() { const s = this.st, rest = REST(); s.menu = !s.menu; s.ask = -1; s.msel = Math.max(0, rest.findIndex(p => p[1] == s.page)); }
  close() { const s = this.st; s.pop = false; s.ask = -1; this.home(); }
  seek() { const s = this.st, l = look(s).lines; if (!l) return; const i = s.t == NOW ? -1 : l.findIndex(x => x.m >= s.t * 5 - 3); s.sel = Math.max(0, i < 0 ? l.length - 1 : i); }
  follow() { const s = this.st, l = this.o?.lines; if (s.page == 'logs' && l?.length) s.t = s.sel >= l.length - 1 ? NOW : Math.min(NOW - 1, l[s.sel].m / 5 | 0); }
  travel(t) { const s = this.st, r = s.pop && this.row_; s[WEEKLY(s.page) ? 'tw' : 't'] = Math.round(clamp(t, 0, NOW)); if (s.page == 'logs') this.seek(); else if (r) s.sel = Math.max(0, flat(look(s)).findIndex(q => idOf(q) == idOf(r))); }
  open() { const s = this.st, r = this.row_; if (!r) return; if (r.go) this.go(r.go[0], r.go[1], 1); else if (r.line) { if (APPS.some(a => a.name == r.line.a)) this.go('svc', r.line.a, 1); } else { s.pop = true; s.btn = 0; s.ask = -1; } }
  acts() { return [...(this.row_?.det?.acts || []), ...(this.st.pop || !this.split ? [['esc', this.st.back.length ? 'Back' : 'Close']] : [])]; }
  press(i) { const s = this.st, a = this.acts()[i], d = this.row_?.det; if (!a) return; s.btn = i; if (a[0] == 'esc') this.close(); else if (a[0] == 'l') this.logs(d.log); else if (a[0] == 'o') this.go('svc', d.log, 1); else if (a[0] == '-' || a[0] == '+') this.nudge(a[0]); else if (a[2]) { s.pop = true; s.ask = i; s.yes = 0; } else s.toast = a[1] + ': only a prototype, so nothing happened'; }
  nudge(k) { const i = this.row_?.adj, th = this.st.th; if (i) th[i] = clamp(th[i] + (k == '-' ? -5 : 5), 5, 100); }
  answer(y) { this.st.ask = -1; if (y) this.st.toast = 'Only a prototype, so nothing ran'; }
  key(k) {
    const s = this.st, lr = { left: -1, right: 1 }[k], ud = { up: -1, k: -1, down: 1, j: 1 }[k]; s.toast = '';
    if (s.menu) { const rest = REST(), pg = PAGES.find(p => p[0] == k); if (pg) this.go(pg[1]); else if (ud || lr) s.msel = clamp(s.msel + (ud || lr), 0, rest.length - 1); else if (k == 'enter') this.go(rest[s.msel][1]); else if (k == 'esc' || k == 'm' || k == 'q') s.menu = false; return; }
    if (s.typing) { if (k == 'enter' || ud && k.length > 1) s.typing = false; else if (k == 'esc') { s.typing = false; s.q = ''; } else if (k == 'backspace') s.q = s.q.slice(0, -1); else if (k == 'space') s.q += ' '; else if (k.length == 1) s.q += k; s.sel = 0; if (s.page == 'logs') this.seek(); return; }
    if (s.ask >= 0) { if (lr || ud || k == 'tab') s.yes = 1 - s.yes; else if (k == 'enter') this.answer(s.yes); else if (k == 'esc') s.ask = -1; return; }
    if (s.pop) { const i = this.acts().findIndex(a => a[0] == k); if (k == 'esc' || k == 'q') this.close(); else if (lr || k == 'tab' || ud) s.btn = clamp(s.btn + (lr || ud || 1), 0, this.acts().length - 1); else if (k == 'enter') this.press(s.btn); else if (i >= 0) this.press(i); else { const pg = PAGES.find(p => p[0] == k); if (pg) this.go(pg[1]); } return; }
    const pg = PAGES.find(p => p[0] == k); if (pg) return this.go(pg[1]);
    const wk = WEEKLY(s.page), t = wk ? s.tw : s.t, move = n => { s.sel = clamp(s.sel + n, 0, Math.max(0, this.rows.length - 1)); this.follow(); };
    if (ud) move(ud); else if (lr) { if (!TIMELESS(s.page)) this.travel(t + lr * 2); } else if (k == 'pgup' || k == 'b') move(-15); else if (k == 'pgdown' || k == 'f' || k == 'space') move(15); else if (k == 'g') move(-1e6); else if (k == 'G') move(1e6);
    else if (k == '[' || k == ']') { if (!wk && !TIMELESS(s.page)) { const e = k == '[' ? EVENTS.filter(e => e.t < t).at(-1) : EVENTS.find(e => e.t > t); this.travel(e ? e.t : k == ']' ? NOW : 0); } }
    else if (k == 'enter' || k == 'tab') this.open(); else if (k == '/') s.typing = true;
    else if (k == 'l' && s.page != 'logs') { const r = this.row_, log = r?.det?.log || (r?.go?.[0] == 'svc' ? r.go[1] : ''); if (log) this.logs(log); else s.toast = 'This has no log of its own'; }
    else if (s.page == 'logs' && (k == 'v' || k == 'o')) this.only(k == 'v' ? 'err' : 'opsie');
    else if (s.page == 'logs' && (k == 'e' || k == 'E')) { const l = this.o.lines, i = k == 'e' ? l.findIndex((x, i) => i > s.sel && x.l == 2) : l.findLastIndex((x, i) => i < s.sel && x.l == 2); if (i >= 0) { s.sel = i; this.follow(); } else s.toast = 'No more errors that way'; }
    else if (k == '+' || k == '=' || k == '-') this.nudge(k);
    else if (k == 'esc') { if (this.home()) return; if (s.q || s.src || s.err) { s.q = s.src = ''; s.err = false; if (s.page == 'logs') this.seek(); } else this.travel(NOW); }
    else { const i = (this.row_?.det?.acts || []).findIndex(a => a[0] == k); if (i >= 0) this.press(i); }
  }
  only(w) { const s = this.st; if (w == 'err') s.err = !s.err; else if (w == 'opsie') s.src = s.src == 'opsie' ? '' : 'opsie'; else { s.src = ''; s.err = false; s.q = ''; } this.seek(); }
  tap(x, y) { this.st.toast = ''; for (const h of [...this.hits].reverse()) if (x >= h.x && x < h.x + h.w && y >= h.y && y < h.y + h.h) { if (h.time) this.travel((x - h.x) / Math.max(1, h.w - 1) * NOW); else h.f(); return; } }
  wheel(d) { const s = this.st, w = s.sel; if (s.pop || s.menu) return false; s.sel = clamp(s.sel + d, 0, Math.max(0, this.rows.length - 1)); this.follow(); return w != s.sel; }

  draw() {
    const L = this.L, s = this.st, W = this.W, H = this.H, ph = this.ph, b = this.b = new Screen(W, H, L.bg), o = this.o = look(s), end = ph ? H - 3 : H - 1, split = this.split; Object.assign(this, { hits: [], rows: [], n: 0, body: false, selBody: false, selY: 0 });
    let y = ph ? 0 : 1; const pin = o.lines || !ph && H >= 32, top = (b, y) => L.top ? L.top(this, b, y, o) : L.charts(this, b, L.needs(this, b, y, o), o); if (pin) y = top(b, y);
    if (o.lines) { let x = 1; const chip = (n, on, f) => { if (on) b.rect(x, y, n.length + 2, 1, L.cream); b.text(x + 1, y, n, on ? L.dark : L.idle, on ? 1 : 0); this.hit(x, y, n.length + 2, 1, f); x += n.length + 2; }; b.rect(0, y, W, 1, L.panel); chip('All', !s.src && !s.err && !s.q, () => this.only()); if (s.src && s.src != 'opsie') chip(s.src, 1, () => { s.src = ''; this.seek(); }); chip('Errors', s.err, () => this.only('err')); chip('opsie’s own', s.src == 'opsie', () => this.only('opsie')); const q = s.typing || s.q ? '/ ' + s.q + (s.typing ? '▏' : '') : ph ? '/ filter' : s.t == NOW ? 'following' : 'at ' + o.when; b.right(W - 2, y, fit(q, W - x - 3), s.typing || s.q ? L.ink : L.soft, 1); this.hit(x, y, W - x, 1, () => { s.typing = true; }); y++; }
    else if (s.typing || s.q) { b.text(2, y, fit('/ ' + s.q + (s.typing ? '▏' : ''), W - 4), L.ink, 1); y++; }
    else if (!ph && (!o.live && !L.ownTime || o.note)) { const e = !o.wk && !o.live && EVENTS.find(e => Math.abs(e.t - o.t) < 4); let x = 2; if (!o.live) x = b.text(x, y, 'At ' + o.when, L.cream, 1) + 2; const n = !o.live ? e && [e.say, e.tone] : o.note; if (n) b.text(x, y, n[0], [L.soft, L.warn, L.pale][n[1]], o.live ? 1 : 0); if (!o.live) b.right(W - 2, y, 'esc back to now', L.soft); y++; }
    const room = end - y, v = new Screen(W, 150, L.bg); this.body = true; let h = 0, scroll = 0;
    if (o.lines) {
      const l = o.lines, from = clamp(s.sel - 45, 0, Math.max(0, l.length - 90)), mw = W - (ph ? 15 : 22) - 6; this.n = from;
      for (let i = from; i < Math.min(l.length, from + 90); i++) { const x = l[i], ls = i == s.sel ? wrap(x.s, mw) : [fit(x.s, mw + (x.n > 1 ? 0 : 4))]; this.row(v, { line: x }, 0, h, W, ls.length, on => { const [mx, f] = L.line(this, v, h, x, on, ls.length); ls.forEach((q, j) => v.text(mx, h + j, q, f)); if (x.n > 1) v.right(W - 2, h, '×' + x.n, f, 1); }); h += ls.length; }
      this.rows = l.map(line => ({ line })); scroll = clamp(this.selY - Math.round(room * .6), 0, Math.max(0, h - room));
    } else {
      if (!pin) h = top(v, h); if (o.who) h = L.who(this, v, h, o); else for (const t of o.tables) h = L.table(this, v, h, split ? LIST : W, t);
      if (this.selBody && s.sel) scroll = this.selY + this.selH + 2 > room ? this.selY + this.selH + 2 - room : 0; scroll = clamp(scroll, 0, Math.max(0, h - room));
    }
    if (!this.rows.length) v.text(2, 1, 'Nothing matches. esc clears it.', L.soft); s.sel = clamp(s.sel, 0, Math.max(0, this.rows.length - 1));
    b.copy(v, scroll, y, room); this.hits = this.hits.flatMap(q => { if (!q.body) return [q]; const a = Math.max(y, q.y - scroll + y), z = Math.min(end, q.y - scroll + y + q.h); return z > a ? [{ ...q, y: a, h: z - a }] : []; }); this.body = false;
    if (h > room) { const X = split ? LIST - 1 : W - 1, k = Math.max(1, room * room / h | 0), at = Math.round((room - k) * scroll / (h - room)); for (let j = 0; j < k; j++) { const c = b.at(X, y + at + j); c.b = mix(c.b, L.ink, .4); c.f = mix(c.f, L.ink, .4); } }
    if (split) this.side(b, LIST + 1, y, W - LIST - 1, end - y, o);
    if (!ph) this.hints(b, H - 1);
    if (s.pop && !split) this.popup(b, o);
    L.nav(this, b); if (s.ask >= 0) this.question(b);
    if (s.menu) { this.hits = []; b.rect(0, 0, W, H, L.bg); L.menu(this, b); L.nav(this, b); }
    if (s.toast) { const ty = ph ? H - 4 : H - 1; b.rect(0, ty, W, 1, L.cream); b.text(2, ty, fit(s.toast, W - 3), L.dark, 1); }
    return b;
  }
  hints(b, y) { const L = this.L, s = this.st, p = s.page; let x = 2; const lg = this.row_?.det?.log || this.row_?.go?.[0] == 'svc', h = s.typing ? ['⏎ keep', 'esc clear'] : s.ask >= 0 ? ['←→ choose', '⏎ answer', 'esc back'] : s.pop ? ['←→ choose', '⏎ press', s.back.length ? 'esc back to ' + PAGES.find(q => q[1] == s.back.at(-1).page)[2] : 'esc close'] : ['↑↓ select', ...(TIMELESS(p) ? [] : ['←→ move in time']), ...(TIMELESS(p) || WEEKLY(p) ? [] : ['[ ] events']), '⏎ open', ...(p == 'logs' ? ['v errors', 'e E next and last error', 'o opsie’s own'] : lg ? ['l logs'] : []), '/ filter', ...(s.back.length ? ['esc back to ' + PAGES.find(q => q[1] == s.back.at(-1).page)[2]] : [])]; for (const q of h) { const k = q.startsWith('[ ]') ? '[ ]' : q.startsWith('e E') ? 'e E' : q.split(' ')[0]; if (x + q.length > this.W - 2) break; b.text(x, y, k, L.ink, 1); x = b.text(x + k.length + 1, y, q.slice(k.length + 1), L.soft) + 3; } }
  button(b, x, y, w, k, n, on, warn, f) { const L = this.L, h = this.ph ? 3 : 1, c = on ? L.dark : L.ink; b.rect(x, y, w, h, on ? warn ? L.warn : L.cream : L.btn); if (this.ph) b.text(x + (w - n.length >> 1), y + 1, n, c, 1); else { let X = x + 1; if (k) X = b.text(X, y, k, on ? c : L.soft, 1) + 1; b.text(X, y, n, c, 1); } this.hit(x, y, w, h, f); }
  // Buttons in as many rows as they need: where each goes, and how many rows.
  plan(w) { const ac = this.acts(); if (this.ph) { const h = w - 1 >> 1; return [ac.map((a, i) => [i % 2 * (h + 1), (i >> 1) * 4, i == ac.length - 1 && i % 2 == 0 ? w : h]), Math.ceil(ac.length / 2) * 4 - 1]; } let x = 0, y = 0; const at = ac.map(([k, n]) => { const q = k.length + n.length + 3; if (x && x + q > w) { x = 0; y += 2; } const r = [x, y, q]; x += q + 1; return r; }); return [at, ac.length ? y + 1 : 0]; }
  buttons(b, x, y, w) { const [at] = this.plan(w), s = this.st; this.acts().forEach(([k, n], i) => { const [X, Y, q] = at[i]; this.button(b, x + X, y + Y, q, k, fit(n, this.ph ? q : 40), s.pop && i == s.btn, 0, () => this.press(i)); }); }
  // What an item's details hold, the same wherever they're shown.
  inside(b, x, y, w, end, d, o) {
    const L = this.L, cs = d.charts ? d.charts(o.t) : [], facts = d.facts || [], col = w < 70, about = d.about ? wrap(d.about, w) : []; for (const l of about) if (y < end) b.text(x, y++, l, L.ink); if (about.length) y++;
    if (cs.length) y = L.detail(this, b, x, y, w, end, cs, o, (col ? facts.length : 1) + (d.log && !d.quiet ? 4 : 0) + 2);
    let X = x; for (const [k, v] of facts) { if (y >= end) break; if (col) { b.text(x, y, k, L.soft); b.text(x + 16, y++, fit(v, w - 16), L.ink); } else if (X + k.length + v.length < x + w) { X = b.text(X, y, k, L.soft) + 1; X = b.text(X, y, v, L.ink, 1) + 4; } } if (!col && facts.length) y++;
    if (d.log && !d.quiet && end - y > 2) { y++; const l = LOG.filter(q => about_(q, d.log) && q.m <= o.t * 5 + (o.live ? 5 : 1)).slice(-Math.min(8, end - y - 1)); if (l.length) { L.title(b, x, y++, w, o.live ? 'It last wrote' : 'It wrote by ' + o.when); for (const q of l) { const f = [L.ink, L.warn, L.pale][q.l], n = q.n > 1 ? ' ×' + q.n : ''; b.text(x, y, clock(q.m), L.soft); b.text(x + 6, y, fit(q.s, w - 6 - n.length), f); if (n) b.right(x + w, y, n, f, 1); y++; } } }
  }
  side(b, x, y, w, h, o) { const L = this.L, r = this.row_, d = r?.det; b.rect(x, y, w, h, L.side); if (!d) { if (r?.go) b.text(x + 2, y + 1, '⏎ goes to ' + PAGES.find(p => p[1] == r.go[0])[2], L.soft); return; } const iw = w - 4; L.strip(b, x, y, w, 1, d.tone); const X = b.text(x + 2, y, d.title, L.stripInk, 1); b.text(X + 2, y, fit(d.state, w - d.title.length - 6), L.stripInk); const bh = this.plan(iw)[1]; this.inside(b, x + 2, y + 2, iw, y + h - bh - 2, d, o); this.buttons(b, x + 2, y + h - bh - 1, iw); }
  dim(b) { const L = this.L; for (const c of b.c) { c.f = mix(c.f, L.bg, .72); c.b = mix(c.b, L.bg, .72); } this.hits = []; }
  popup(b, o) {
    const L = this.L, d = this.row_?.det; if (!d) return; const W = this.W, H = this.H, ph = this.ph, w = ph ? W : Math.min(92, W - 4), iw = w - (ph ? 4 : 6), bh = this.plan(iw)[1], cs = d.charts ? d.charts(o.t).length : 0, full = ph ? H - 3 : H - 2, about = d.about ? wrap(d.about, iw).length + 1 : 0, h = ph ? full : Math.min(full - 1, 5 + about + (cs ? L.tall(cs) : 0) + (d.facts?.length ? iw < 70 ? d.facts.length : 1 : 0) + (d.log ? 7 : 0) + bh), x = W - w >> 1, y = ph ? 0 : 1 + (full - h >> 1);
    if (!ph) { this.dim(b); this.hit(0, 0, W, H, () => this.close()); } else this.hits = []; b.rect(x, y, w, h, ph ? L.bg : L.panel); this.hit(x, y, w, h, () => {}); L.strip(b, x, y, w, ph ? 4 : 1, d.tone); const ix = x + (ph ? 2 : 3), X = b.text(ix, y + (ph ? 1 : 0), d.title, L.stripInk, 1); if (ph) b.text(ix, y + 2, fit(d.state, w - 8), L.stripInk); else b.text(X + 2, y, fit(d.state, w - d.title.length - 14), L.stripInk); b.right(x + w - 2, y + (ph ? 1 : 0), ph ? '✕' : 'esc ✕', L.stripInk, 1); this.hit(x + w - 7, y, 7, ph ? 4 : 1, () => this.close());
    this.inside(b, ix, y + (ph ? 5 : 2), iw, y + h - bh - (ph ? 2 : 2), d, o); this.buttons(b, ix, y + h - bh - 1, iw);
  }
  // Anything that changes the server asks here: a popup, or a page on a phone.
  question(b) {
    const L = this.L, s = this.st, a = this.acts()[s.ask], d = this.row_.det, W = this.W, H = this.H, ph = this.ph, w = ph ? W : 60, iw = w - (ph ? 4 : 6), q = wrap(a[2], iw), h = ph ? H : q.length + 6, x = W - w >> 1, y = ph ? 0 : H - h >> 1, no = () => this.answer(0), ix = x + (ph ? 2 : 3); if (ph) this.hits = []; else { this.dim(b); this.hit(0, 0, W, H, no); } b.rect(x, y, w, h, ph ? L.bg : L.panel); if (!ph) b.rect(x, y, w, h, L.panel); this.hit(x, y, w, h, () => {}); b.rect(x, y, w, ph ? 3 : 1, L.warn);
    b.text(ix, y + (ph ? 1 : 0), fit(a[1] == d.title ? a[1] + '?' : `${d.title}: ${a[1][0].toLowerCase() + a[1].slice(1)}?`, iw), L.dark, 1); q.forEach((l, i) => b.text(ix, y + (ph ? 5 : 2) + i, l, L.ink)); const by = y + h - (ph ? 4 : 2); if (ph) { const n = iw - 1 >> 1; this.button(b, ix, by, n, '', 'Cancel', !s.yes, 0, no); this.button(b, ix + n + 1, by, n, '', fit(a[1], n - 2), s.yes, 1, () => this.answer(1)); } else { this.button(b, ix, by, 8, '', 'Cancel', !s.yes, 0, no); this.button(b, ix + 9, by, a[1].length + 2, '', a[1], s.yes, 1, () => this.answer(1)); }
  }
}
const LOOKS = [A, R, H];
const about_ = (l, n) => n == 'opsie' ? l.a == n : about(l, n);
