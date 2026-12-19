// Prints a frame of the reference drawings in a truecolor terminal.
//   node render.mjs <blocks|ribbon|horizon> <page> [WxH] [keys…] [--plain]
// page: over cpu mem net disk svc logs sec ai set. Keys are pressed in turn:
// up down left right enter esc [ ] / or a letter, and "menu" for a phone's menu.
//   node render.mjs blocks svc 120x40
//   node render.mjs ribbon svc 120x40 m        (the question before an action)
//   node render.mjs horizon cpu 46x44 [ [ [    (a phone, three events back)
import fs from 'node:fs'; import vm from 'node:vm';
const dir = import.meta.dirname, args = process.argv.slice(2), plain = args.includes('--plain'), [look = 'blocks', page = 'over', ...rest] = args.filter(a => a != '--plain');
const size = /^\d+x\d+$/.test(rest[0] || '') ? rest.shift() : '120x40', [w, h] = size.split('x').map(Number);
vm.runInThisContext(['cells', 'server', 'shared', 'blocks', 'ribbon', 'horizon', 'app'].map(f => fs.readFileSync(`${dir}/${f}.js`, 'utf8')).join('\n') + '\nObject.assign(globalThis,{Terminal,PAGES});');
const i = ['blocks', 'ribbon', 'horizon'].indexOf(look), p = PAGES.find(p => p[1] == page);
if (i < 0 || !p) { console.error('node render.mjs <blocks|ribbon|horizon> <' + PAGES.map(p => p[1]).join('|') + '> [WxH] [keys…] [--plain]'); process.exit(2); }
const t = new Terminal(w, h); t.st.look = i; t.draw(); t.key(p[0]); t.draw();
for (const k of rest) { k == 'menu' ? t.menu() : t.key(k); t.draw(); }
let out = ''; for (let y = 0; y < h; y++) { for (let x = 0; x < w; x++) { const c = t.b.c[y * w + x]; out += plain ? c.r : `\x1b[0${c.k ? ';1' : ''};38;2;${c.f.join(';')};48;2;${c.b.join(';')}m${c.r}`; } out += plain ? '\n' : '\x1b[0m\n'; } process.stdout.write(out);
