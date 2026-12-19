// How it looks. Colour is the surface, and an area is always an amount.
const A = { over: 1, bg: hx('#191720'), ink: hx('#ffffff'), soft: hx('#a79fb8'), cream: hx('#f6e7c8'), dark: hx('#191720'), tan: hx('#5c5344'), panel: hx('#2a2634'), r0: hx('#24212d'), r1: hx('#1f1c27'), bad: hx('#f0563f'), warn: hx('#f0b54a'), pale: hx('#ffb3a5'), rust: hx('#5a2119'), btn: hx('#453e54'), idle: hx('#cfc7dd'), hue: { cpu: ['#1c3f94', '#2f6be0', '#86c5ff', '#1b2b55'], mem: ['#4a2a86', '#7b4fd0', '#d0b3ff', '#33215a'], net: ['#0c5752', '#149384', '#7ff0d4', '#123a3a'], io: ['#7a3217', '#c9602b', '#ffc08a', '#4b2417'], tok: ['#3f5a14', '#6f9a20', '#d3f07a', '#2b3a17'], seen: ['#3a3f52', '#667091', '#c9d2ea', '#2b2e3d'] } };
for (const k in A.hue) A.hue[k] = A.hue[k].map(hx);
const fill = (b, x, y, w, h, c) => { const [d, m, l] = A.hue[c.k]; b.area(x, y, w, h, along(c.s, w), (p, top) => mix(d, mix(m, l, Math.max(0, p - .25) * 1.1), .55 + .45 * p / Math.max(top, .01))); if (c.bad) b.area(x, y, w, h, along(c.bad, w), () => A.bad); };
const label = (b, x, y, n, h, c) => { const l = A.hue[c.k][2], k = h >= 8 ? 1 : 0, q = y + k + (h >= 7 ? 2 : 1); b.text(x + 2, y + k, fit(c.name, n - 3), l, 1); const [num, u] = split(c.val), e = b.big(x + 2, q, num, WHITE); b.text(e, q, fit(u, n - (e - x)), WHITE, 1); if (h >= 7) b.text(x + 2, y + k + 6, fit(c.sub, n - 2), l); };

const draw = {
  nav: (a, b) => navBar(a, b, A, A.panel),
  // Every other page, as a block of its own colour that already tells you how it is.
  menu(a, b) {
    const rest = REST(), top = 2, H = a.H - 3 - top, h = H / rest.length; a.n = 0; a.rows = []; b.text(2, 0, 'harbor', A.cream, 1); b.right(a.W - 2, 0, '01:14', A.soft);
    rest.forEach(([, id, name, t], i) => { const y = top + Math.round(i * h), z = top + Math.round((i + 1) * h), [k, v, say, s] = glance(id), on = i == a.st.msel; b.rect(0, y, a.W, z - y, k ? A.hue[k][0] : A.panel); if (k) fill(b, 0, y, a.W, z - y, { k, s: s.map(q => q * .8) }); if (on) b.rect(0, y, 1, z - y, A.cream); const m = y + (z - y - 2 >> 1); b.text(3, m, name, WHITE, 1); if (t) b.rect(2, m + 1, say.length + 2, 1, A.warn); b.text(3, m + 1, say, t ? A.dark : k ? A.hue[k][2] : A.idle, t ? 1 : 0); b.right(a.W - 2, m, v, WHITE, 1); a.hit(0, y, a.W, z - y, () => a.go(id)); });
  },
  tile(a, b, x, y, w, h, c, o, hrs) {
    w = Math.round(w); x = Math.round(x); const d = A.hue[c.k][0];
    if (c.bars) { const lw = Math.max(...c.bars.map(q => q[0].length)) + 3, vw = Math.max(...c.bars.map(q => q[2].length)) + 2, bw = w - lw - vw - 1; b.rect(x, y, w, h, mix(d, BLACK, .45)); const k = h >= 8 ? 1 : 0; b.text(x + 2, y + k, c.name, A.hue[c.k][2], 1); c.bars.forEach(([n, v, s], i) => { const Y = y + (h >= c.bars.length + 3 ? k + 2 : h - c.bars.length) + i; if (Y >= y + h) return; b.text(x + 2, Y, n, A.hue[c.k][2]); b.rect(x + lw, Y, bw, 1, d); if (v > 0) b.rect(x + lw, Y, Math.max(1, Math.round(bw * v)), 1, mix(A.hue[c.k][1], A.hue[c.k][2], Math.max(0, v - .4))); b.right(x + w - 2, Y, s, WHITE, 1); }); return; }
    const n = a.ph ? 18 : Math.min(20, w / 2 | 0); b.rect(x, y, n, h, mix(d, BLACK, .3)); b.rect(x + n, y, w - n, h, d); fill(b, x + n, y, w - n, h, c); needle(b, x + n, w - n, y, h, o.t); label(b, x, y, n, h, c); if (hrs) hours(b, x + n, w - n, y + h - 1, o.wk); a.time(b, x + n, y, w - n, h);
    if (o.page == 'over' && !c.inner) { const g = HOME[c.k]; b.right(x + n - 1, y + (h >= 8 ? 1 : 0), a.ph ? '›' : g[0], A.hue[c.k][2]); a.hit(x, y, n, h, () => a.go(g[1])); }
  },
  charts(a, b, y, o) {
    const c = o.charts, W = a.W; if (!c.length) return y;
    if (a.ph) { for (const k of c) { const h = k.bars ? k.bars.length + 3 : c.length > 2 ? 4 : 6; draw.tile(a, b, 0, y, W, h, k, o, c.length < 3 && k == c.findLast(q => !q.bars)); y += h; } return y; }
    if (c.length == 4) { const l = Math.round(W * .62), low = a.H < 32, h = low ? 5 : 10, g = low ? 5 : 7; draw.tile(a, b, 0, y, l, h, c[0], o, 1); draw.tile(a, b, l, y, W - l, h, c[1], o); draw.tile(a, b, 0, y + h, W / 2, g, c[2], o); draw.tile(a, b, W / 2, y + h, W / 2, g, c[3], o); return y + h + g; }
    const h = o.lines || a.H < 32 ? 7 : 10, l = c[1]?.bars ? Math.round(W * .62) : W / c.length; c.forEach((k, i) => draw.tile(a, b, i * l, y, i ? W - l : l, h, k, o, 1)); return y + h;
  },
  needs(a, b, y, o) {
    const ink = hx('#2b0905'), hot = hx('#ffd9cf'), W = a.W, ph = a.ph, q = ph ? 2 : 1; if (!o.needs?.length) return y; b.rect(0, y, W, o.needs.length * q + 2, A.bad); y++;
    for (const r of o.needs) { a.row(b, r, 0, y, W, q, on => { if (on) b.rect(0, y, W, q, ink); const f = on ? hot : ink; b.text(2, y, r.name, f, 1); b.text(ph ? 11 : 12, y, fit(r.say, W - 12), f, on ? 1 : 0); b.text(ph ? 11 : 42, y + q - 1, fit(r.more, W - 12), f); if (on && W > 90) b.right(W - 2, y, '⏎ open', hot, 1); }); y += q; } return y + 1;
  },
  who: (a, b, y, o) => whoGrid(a, b, y, o, A, (b, x, y, w, s) => b.text(x + 2, y, s, A.cream, 1), (b, r, x, y, w, on, j) => { const c = A.hue[r.a.k], nx = 12, W = w - nx - 1, f = r.a.v ? Math.max(1, Math.round(W * r.a.f)) : 0; b.rect(x, y, w, 1, on ? A.cream : j % 2 ? A.r1 : A.r0); b.text(x + 2, y, fit(r.name, nx - 3), on ? A.dark : r.tone == 2 ? A.pale : WHITE, 1); b.rect(x + nx, y, W, 1, on ? mix(A.cream, c[1], .25) : c[3]); b.rect(x + nx, y, f, 1, c[1]); b.text(x + nx + 1, y, r.a.l, on && f < r.a.l.length + 1 ? A.dark : WHITE, on); }),
  table(a, b, y, w, t) {
    const ph = a.ph, nx = ph ? clamp(Math.max(...t.rows.map(r => r.add ? 0 : r.name.length)) + 3, 14, 18) : w > 70 ? 22 : 18, left = w - nx - (ph ? 1 : 14), aw = ph ? left >> 1 : left * .6 | 0, bw = left - aw - 1, bx = nx + aw + 1, side = !ph && w < a.W; y++; b.text(2, y, t.title, A.cream, 1);
    if (t.cols && t.title.length < nx - 1) t.cols.forEach((c, i) => { if (i < 2 || !ph) b.text([nx, bx, bx + bw][i] + 1, y, c, A.soft); }); if (t.note && (!t.cols?.[2] && !ph || !t.cols)) b.right(w - 1, y, fit(t.note, t.cols ? 13 : w - t.title.length - 5), A.soft); y++;
    t.rows.forEach((r, i) => { const h = !side && a.isSel() && r.sub ? 2 : 1; a.row(b, r, 0, y, w, h, on => {
      const here = on && side && a.st.pop, sel = here ? mix(A.cream, A.bg, .45) : A.cream; b.rect(0, y, w, h, on ? sel : r.tone == 2 ? A.rust : i % 2 ? A.r1 : A.r0); const f = on ? A.dark : r.tone == 1 ? A.warn : WHITE; b.text(2, y, fit((r.add ? '+ ' : '') + r.name, r.add ? 30 : nx - 3), f, 1);
      for (const [k, X, W0] of [['a', nx, aw], ['b', bx, bw]]) { const v = r[k]; if (!v || (k == 'b' && r.over)) continue; const W = r.over ? aw + bw + 1 - (ph ? 0 : 0) : W0, c = A.hue[v.k], n = v.v ? Math.max(1, Math.round(W * v.f)) : 0; b.rect(X, y, W, 1, on ? mix(sel, c[1], .25) : c[3]); b.rect(X, y, n, 1, c[1]); b.text(X + 1, y, fit(v.l, W - 1), on && n < v.l.length + 1 ? A.dark : v.off ? A.pale : WHITE, on); }
      if (r.text != null) b.text(nx + 1, y, fit(r.text, w - nx - 2), on ? A.dark : r.tone == 3 ? hx('#f6d58a') : A.idle); else if (!ph) { const s = r.tag ? r.tag[0] : r.side; if (s) b.text(bx + bw + 1, y, fit(s, 13), on ? A.dark : r.tag ? (r.tag[1] == 2 ? A.pale : hx('#f6d58a')) : A.soft); }
      if (h == 2) b.text(2, y + 1, fit(r.sub, w - 4), A.tan); }); y += h; }); return y;
  },
  line(a, b, y, l, on, h) { const ph = a.ph; b.rect(0, y, a.W, h, on ? A.cream : l.l == 2 ? A.rust : A.bg); if (l.l == 1 && !on) b.rect(0, y, ph ? 14 : 21, h, hx('#4a3717')); b.text(1, y, clock(l.m, !ph), on ? A.tan : l.l == 2 ? hx('#f2a898') : A.soft); b.text(ph ? 7 : 11, y, fit(l.a, 7), on ? A.dark : l.l == 1 ? A.warn : l.l == 2 ? A.pale : A.idle, 1); return [ph ? 15 : 22, on ? A.dark : WHITE]; }
};
Object.assign(A, draw, { name: 'Blocks', title: (b, x, y, w, s) => b.text(x, y, s, A.cream, 1), strip: (b, x, y, w, h, tone) => b.rect(x, y, w, h, [A.cream, A.warn, A.bad, A.cream][tone || 0]), stripInk: A.dark, side: A.panel,
  detail(a, b, x, y, w, end, cs, o, keep) { const h = clamp((end - y - keep) / cs.length | 0, 4, 7); cs.forEach((c, i) => { draw.tile(a, b, x, y, w, h, { ...c, inner: 1 }, o, i == cs.length - 1); y += h; }); return y + 1; }, tall: n => n * 7 + 1 });
