// A terminal screen: cells with a character, two colours and bold. Block
// characters are painted as shapes, the way terminals do, so they meet cleanly.
const G1 = Float32Array.from({ length: 256 }, (_, i) => (i / 255) ** 2.2), G2 = Uint8Array.from({ length: 4097 }, (_, i) => Math.round((i / 4096) ** (1 / 2.2) * 255));
const hx = s => [1, 3, 5].map(i => parseInt(s.slice(i, i + 2), 16));
const mix = (a, b, t) => t <= 0 ? a : t >= 1 ? b : [0, 1, 2].map(i => G2[(G1[a[i]] * (1 - t) + G1[b[i]] * t) * 4096 | 0]);
const clamp = (v, a = 0, b = 1) => Math.max(a, Math.min(b, v));
const ramp = (...c) => { c = c.map(hx); const l = Array.from({ length: 101 }, (_, i) => { const t = Math.min(.9999, i / 100) * (c.length - 1), k = t | 0; return mix(c[k], c[k + 1], t - k); }); return t => l[Math.round(clamp(t) * 100)]; };
const WHITE = [255, 255, 255], BLACK = [0, 0, 0];
const DIGITS = { 0: '####.##.##.####', 1: '##..#..#..#.###', 2: '###..#####..###', 3: '###..####..####', 4: '#.##.####..#..#', 5: '####..###..####', 6: '####..####.####', 7: '###..#..#..#..#', 8: '####.#####.####', 9: '####.####..####', '.': '....#', $: '.#.##.###.##.#.' };
const fit = (s, w) => w < 1 ? '' : s.length <= w ? s : s.slice(0, w - 1).trimEnd() + '…';
const wrap = (s, w) => { const o = []; let l = ''; for (const p of s.split(' ')) { if (l && l.length + 1 + p.length > w) { o.push(l); l = ''; } l += (l ? ' ' : '') + p; } if (l) o.push(l); return o; };
const JUNK = { r: ' ', f: BLACK, b: BLACK, k: 0 };
class Screen {
  constructor(w, h, bg) { this.w = w; this.h = h; this.c = Array.from({ length: w * h }, () => ({ r: ' ', f: bg, b: bg, k: 0 })); }
  at(x, y) { return x < 0 || y < 0 || x >= this.w || y >= this.h ? { ...JUNK } : this.c[y * this.w + x]; }
  rect(x, y, w, h, f) { for (let j = 0; j < h; j++) for (let i = 0; i < w; i++) { const c = this.at(x + i, y + j), k = typeof f == 'function' ? f(i, j) : f; c.r = ' '; c.f = c.b = k; c.k = 0; } }
  text(x, y, s, f, k = 0) {
    s = String(s); for (let i = 0; i < s.length; i++) { const c = this.at(x + i, y); if (c.r == '▀' || c.r == '▄') c.b = mix(c.f, c.b, .5); else if ('▁▂▃▅▆▇█'.includes(c.r)) c.b = mix(c.b, c.f, c.r == '█' ? 1 : .4); c.r = s[i]; c.f = typeof f == 'function' ? f(i / Math.max(1, s.length - 1)) : f; c.k = k; } return x + s.length;
  }
  right(x, y, s, f, k) { this.text(x - String(s).length, y, s, f, k); }
  // A filled chart: edges to an eighth of a cell, two shades inside each.
  area(x, y, w, h, v, col) {
    for (let i = 0; i < w; i++) { const top = clamp(v[i]) * h * 8; for (let r = 0; r < h; r++) { const base = (h - 1 - r) * 8, fill = top - base; if (fill < .5) continue; const c = this.at(x + i, y + r), g = c.b, q = p => col(p / h / 8, top / h / 8, g, i); if (fill >= 8) { c.r = '▀'; c.f = q(base + 6); c.b = q(base + 2); } else { c.r = ' ▁▂▃▄▅▆▇█'[Math.max(1, Math.round(fill))]; c.f = q(base + fill / 2); } c.k = 0; } }
  }
  big(x, y, s, f) { for (const ch of s) { const g = DIGITS[ch]; if (!g) continue; const n = g.length / 5; for (let i = 0; i < n; i++) for (let r = 0; r < 3; r++) { const u = g[r * 2 * n + i] == '#', d = g[(r * 2 + 1) * n + i] == '#', c = this.at(x + i, y + r); if (u || d) { c.r = u && d ? '█' : u ? '▀' : '▄'; c.f = f; c.k = 0; } } x += n + 1; } return x; }
  copy(src, from, y, h) { for (let j = 0; j < h; j++) for (let i = 0; i < this.w; i++) Object.assign(this.at(i, y + j), src.at(i, from + j)); }
  words() { let o = ''; this.c.forEach((c, i) => { o += /[▀▄▁▂▃▅▆▇█▰▱╱]/.test(c.r) ? ' ' : c.r; if ((i + 1) % this.w == 0) o += '\n'; }); return o.replace(/ +\n/g, '\n').replace(/\n{2,}/g, '\n'); }
  paint(cv, cw) {
    const r = Math.min(3, Math.max(1, devicePixelRatio || 1)), ch = Math.round(cw * 2.08), c = cv.getContext('2d', { alpha: false }), W = Math.round(this.w * cw * r), H = Math.round(this.h * ch * r), px = v => Math.round(v * r);
    if (cv.width != W || cv.height != H) { cv.width = W; cv.height = H; cv.style.width = this.w * cw + 'px'; cv.style.height = this.h * ch + 'px'; }
    cv.cw = cw; cv.ch = ch; c.textBaseline = 'middle'; c.textAlign = 'center';
    const f0 = `400 ${cw / .6 * r}px "JetBrains Mono",ui-monospace,Menlo,Consolas,monospace`, f1 = f0.replace('400', '700'), rgb = a => `rgb(${a[0]},${a[1]},${a[2]})`;
    for (let y = 0, n = 0; y < this.h; y++) { const y0 = px(y * ch), y1 = px((y + 1) * ch), hh = y1 - y0; for (let x = 0; x < this.w; x++, n++) {
      const k = this.c[n], s = k.r, x0 = px(x * cw), x1 = px((x + 1) * cw), ww = x1 - x0; c.fillStyle = rgb(k.b); c.fillRect(x0, y0, ww, hh); if (s == ' ') continue;
      c.fillStyle = c.strokeStyle = rgb(k.f); const e = '▁▂▃▄▅▆▇█'.indexOf(s), lw = Math.max(1, Math.round(cw * .12 * r));
      if (s == '▀') c.fillRect(x0, y0, ww, Math.round(hh / 2));
      else if (e >= 0) { const q = Math.round(hh * (e + 1) / 8); c.fillRect(x0, y1 - q, ww, q); }
      else if (s == '╱') { c.lineWidth = lw; c.beginPath(); c.moveTo(x0, y1); c.lineTo(x1, y0); c.stroke(); }
      else if (s == '▰') { const a = y0 + hh * .36, b = y0 + hh * .66, t = ww * .28; c.beginPath(); c.moveTo(x0 + t, a); c.lineTo(x1, a); c.lineTo(x1 - t, b); c.lineTo(x0, b); c.fill(); }
      else if (s == '●') { c.beginPath(); c.arc(x0 + ww / 2, y0 + hh / 2, ww * .42, 0, 7); c.fill(); }
      else { c.font = k.k ? f1 : f0; c.fillText(s, x0 + ww / 2, y0 + hh * .53); }
    } }
  }
}
