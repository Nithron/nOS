// Builds the pictures of nOS's README as SVG, from the Nithron pixel face and
// the pixel icons (vendor/), in the manner of the studio's own READMEs.
//   node assets/readme/build.mjs   -> assets/readme/*.svg
// A README carries no CSS and no fonts, so everything in the pixel manner is a
// picture made here: the banner, section headers, plates of key and value
// lines. Each exists for the dark and the light page. Every word in them is in
// readme-data.json. Ink on the ground; the only hues are status colours.
import { readFileSync, writeFileSync } from 'node:fs';
import { inflateSync } from 'node:zlib';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const FONT = JSON.parse(readFileSync(join(here, 'vendor/nithron-pixel.json'), 'utf8'));
const ICONS = JSON.parse(readFileSync(join(here, 'vendor/icons.json'), 'utf8')).icons;
const DATA = JSON.parse(readFileSync(join(here, 'readme-data.json'), 'utf8'));
const WIDTH = 846; // a README column on GitHub: one unit is one pixel there
const ADVANCE = FONT.grid.advance;

const THEMES = {
  dark: { page: '#0c0d0f', plate: '#101113', bar: '#191b1e', hair: '#34373c', ink: '#eceef0', ink2: '#a9adb3', dim: '#84888e', ok: '#54dd7d', failed: '#ff413d' },
  light: { page: '#f6f7f8', plate: '#fbfbfc', bar: '#eaecef', hair: '#c2c5ca', ink: '#131517', ink2: '#4c5056', dim: '#62666c', ok: '#017b37', failed: '#d40c1a' },
};

const glyph = (c) => FONT.glyphs[FONT.same?.[c] ?? c] ?? FONT.notdef;
/** The runs of set pixels of a bitmap, as one path. */
const runs = (rows, x0, y0, s) => rows.map((row, y) => [...row.matchAll(/#+/g)].map((m) => `M${x0 + m.index * s} ${y0 + y * s}h${m[0].length * s}v${s}h-${m[0].length * s}z`).join('')).join('');
const text = (str, x, y, s, fill) => `<path fill="${fill}" d="${[...str].map((c, i) => runs(glyph(c), x + i * ADVANCE * s, y, s)).join('')}"/>`;
const textWidth = (str, s) => (str.length * ADVANCE - 1) * s;
const icon = (name, x, y, s, fill) => {
  if (!ICONS[name]) throw new Error('no icon named ' + name);
  return `<path fill="${fill}" d="${runs(ICONS[name].rows, x, y, s)}"/>`;
};
const rect = (x, y, w, h, fill) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" fill="${fill}"/>`;
const frame = (x, y, w, h, line) => rect(x, y, w, 2, line) + rect(x, y + h - 2, w, 2, line) + rect(x, y, 2, h, line) + rect(x + w - 2, y, 2, h, line);
const esc = (s) => s.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;');
const svg = (w, h, body, label, style = '') =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" shape-rendering="crispEdges" role="img" aria-label="${esc(label)}">${style ? '<style>' + style + '</style>' : ''}${body}</svg>\n`;

/** A window: a frame, a title bar with three squares and a name. */
const windowChrome = (t, w, h, title) =>
  rect(0, 0, w, h, t.plate) + rect(0, 0, w, 26, t.bar) + frame(0, 0, w, h, t.hair) + rect(0, 26, w, 2, t.hair)
  + [0, 1, 2].map((i) => rect(12 + i * 12, 10, 6, 6, t.dim)).join('')
  + text(title, Math.round((w - textWidth(title, 2)) / 4) * 2, 6, 2, t.ink2);

/** Lines typed one after another, then a blinking cursor after the last;
 * all still (and shown whole) under reduced motion. */
const typedLines = (t, lines, x, y, s, fill, delay) => {
  let body = ''; let css = ''; let at = delay;
  lines.forEach((str, i) => {
    const w = str.length * ADVANCE * s; const d = +(str.length * 0.045).toFixed(2); const ly = y + i * 11 * s;
    body += text(str, x, ly, s, fill) + `<rect class="cover${i}" x="${x}" y="${ly - s}" width="${w}" height="${11 * s}" fill="${t.plate}"/>`;
    css += `.cover${i}{transform-box:fill-box;transform-origin:right;animation:cover ${d}s steps(${str.length}) ${at.toFixed(2)}s both}`;
    if (i === lines.length - 1) {
      body += `<rect class="cursor" x="${x}" y="${ly}" width="${4 * s}" height="${7 * s}" fill="${t.ink}"/>`;
      css += `.cursor{animation:cursor ${d}s steps(${str.length}) ${at.toFixed(2)}s both,blink 1.1s steps(2) ${(at + d).toFixed(2)}s infinite}`
        + `@keyframes cursor{from{transform:translateX(0)}to{transform:translateX(${w}px)}}`;
    }
    at += d + 0.2;
  });
  css += '@keyframes cover{from{transform:scaleX(1)}to{transform:scaleX(0)}}@keyframes blink{50%{opacity:0}}'
    + '@media (prefers-reduced-motion:reduce){[class^=cover],.cursor{animation:none;display:none}}';
  return { body, css };
};

/** The banner: a terminal window with the name, typed lines and the facts
 * on the left, the still of the nOS page's film on the right, a status bar.
 * The narrow one (phones) leaves the still out, so nothing is scaled by a
 * fraction that would smear the pixel face. */
const hero = (t, o, theme, narrow) => {
  const still = narrow ? null : readPalettePNG(join(here, o.still[theme]));
  const W = narrow ? o.narrowWidth : WIDTH;
  const sy = 40;
  const typed = typedLines(t, o.typed, 26, 152, 2, t.ink, 0.6);
  const factsY = 152 + o.typed.length * 22 + 18;
  const h = still ? sy + still.h + 12 + 30 : factsY + o.lines.length * 22 + 14 + 30;
  const body = windowChrome(t, W, h, o.title)
    + text('$', 26, 46, 2, t.dim) + text(o.command, 50, 46, 2, t.ink2)
    + text(o.name, 26, 78, o.nameScale, t.ink)
    + typed.body
    + o.lines.map(([k, v], i) => text(k, 26, factsY + i * 22, 2, t.dim) + text(v, 26 + o.keyWidth * ADVANCE * 2, factsY + i * 22, 2, t.ink2)).join('')
    + (still ? picture(still, W - 26 - still.w, sy) : '')
    + rect(2, h - 28, W - 4, 26, t.bar) + rect(0, h - 30, W, 2, t.hair)
    + icon(o.icon, 14, h - 23, 1, t.ink2) + (narrow ? '' : text(o.status[0], 38, h - 22, 2, t.ink2)) // no room beside the address
    + text(o.status[1], W - 26 - textWidth(o.status[1], 2), h - 22, 2, t.ink2);
  return svg(W, h, body, narrow ? o.narrowLabel : o.label, typed.css);
};

/** A section header: a prompt, the words, a rule to the edge. */
const header = (t, words) => {
  const w = textWidth(words, 3);
  return svg(WIDTH, 40, text('>', 0, 8, 3, t.dim) + text(words, 30, 8, 3, t.ink) + rect(30 + w + 18, 18, WIDTH - (30 + w + 18), 2, t.hair), words);
};

/** A plate of key and value lines, as a terminal prints them. A value may
 * carry a status colour. The narrow one (phones) has its own, shorter rows. */
const plate = (t, p, narrow) => {
  const W = narrow ? p.narrowWidth : WIDTH; const rows = narrow ? p.narrowRows : p.rows;
  const h = 28 + 22 + rows.length * 22 + 26;
  const body = windowChrome(t, W, h, p.title) + text('$', 26, 44, 2, t.dim) + text(p.command, 50, 44, 2, t.ink2)
    + rows.map(([k, v, status], i) => text(k, 26, 72 + i * 22, 2, t.dim) + text(v, 26 + p.keyWidth * ADVANCE * 2, 72 + i * 22, 2, status ? t[status] : t.ink)).join('');
  const over = rows.find(([, v]) => 26 + (p.keyWidth + v.length) * ADVANCE * 2 > W - 26);
  if (over) throw new Error(`plate ${p.id}: "${over[1]}" runs past the edge`);
  return svg(W, h, body, p.label);
};

/**
 * A palette PNG (the still cut from nithron.com/labs/nithronos/'s film),
 * decoded: its width, height, palette and one index per pixel. Only what
 * the still uses: colour type 3, 1 to 8 bits, no interlace.
 */
const readPalettePNG = (file) => {
  const b = readFileSync(file);
  let pos = 8; let ihdr; let plte; const idat = [];
  while (pos < b.length) {
    const len = b.readUInt32BE(pos); const type = b.toString('ascii', pos + 4, pos + 8); const data = b.subarray(pos + 8, pos + 8 + len);
    if (type === 'IHDR') ihdr = { w: data.readUInt32BE(0), h: data.readUInt32BE(4), depth: data[8], colour: data[9], interlace: data[12] };
    else if (type === 'PLTE') plte = data;
    else if (type === 'IDAT') idat.push(data);
    pos += 12 + len;
  }
  if (!ihdr || ihdr.colour !== 3 || ihdr.interlace !== 0) throw new Error(file + ': not a plain palette PNG');
  const raw = inflateSync(Buffer.concat(idat));
  const stride = Math.ceil((ihdr.w * ihdr.depth) / 8); const px = new Uint8Array(ihdr.w * ihdr.h);
  let prev = new Uint8Array(stride);
  for (let y = 0; y < ihdr.h; y++) {
    const f = raw[y * (stride + 1)]; const line = Uint8Array.from(raw.subarray(y * (stride + 1) + 1, (y + 1) * (stride + 1)));
    for (let i = 0; i < stride; i++) {
      const a = i > 0 ? line[i - 1] : 0; const up = prev[i]; const c = i > 0 ? prev[i - 1] : 0;
      const pr = () => { const p0 = a + up - c; const pa = Math.abs(p0 - a); const pb = Math.abs(p0 - up); const pc = Math.abs(p0 - c); return pa <= pb && pa <= pc ? a : pb <= pc ? up : c; };
      line[i] = (line[i] + [0, a, up, (a + up) >> 1, f === 4 ? pr() : 0][f]) & 255;
    }
    for (let x = 0; x < ihdr.w; x++) {
      const bit = x * ihdr.depth; px[y * ihdr.w + x] = (line[bit >> 3] >> (8 - ihdr.depth - (bit & 7))) & ((1 << ihdr.depth) - 1);
    }
    prev = line;
  }
  const hex = (i) => '#' + [0, 1, 2].map((k) => plte[i * 3 + k].toString(16).padStart(2, '0')).join('');
  return { w: ihdr.w, h: ihdr.h, px, hex };
};

/** A picture as rects: its most common colour as one rect, then one path
 * per other colour, a run of a colour per row, runs that repeat on the
 * rows below merged into one taller rect. */
const picture = (img, x0, y0) => {
  const count = new Map();
  for (const v of img.px) count.set(v, (count.get(v) ?? 0) + 1);
  const ground = [...count].sort((p, q) => q[1] - p[1])[0][0];
  const open = new Map(); // "x,e,v" -> its first row
  const rects = [];
  const close = (key, y) => { const [x, e, v] = key.split(',').map(Number); rects.push([v, x, open.get(key), e - x, y - open.get(key)]); open.delete(key); };
  for (let y = 0; y <= img.h; y++) {
    const here = new Set();
    for (let x = 0; y < img.h && x < img.w;) {
      const v = img.px[y * img.w + x]; let e = x + 1;
      while (e < img.w && img.px[y * img.w + e] === v) e++;
      if (v !== ground) { const key = `${x},${e},${v}`; here.add(key); if (!open.has(key)) open.set(key, y); }
      x = e;
    }
    for (const key of [...open.keys()]) if (!here.has(key)) close(key, y);
  }
  // Each rect starts with a move relative to the last one's start (after
  // "z" the pen is back there), which keeps the numbers short.
  const paths = {};
  for (const r of rects.sort((p, q) => p[2] - q[2] || p[1] - q[1])) (paths[r[0]] ??= []).push(r);
  const d = (list) => {
    let px = x0; let py = y0;
    return 'M' + x0 + ' ' + y0 + list.map(([, x, y, w, h]) => { const s = `m${x0 + x - px} ${y0 + y - py}h${w}v${h}h-${w}z`; px = x0 + x; py = y0 + y; return s; }).join('');
  };
  return rect(x0, y0, img.w, img.h, img.hex(ground))
    + Object.entries(paths).map(([v, list]) => `<path fill="${img.hex(+v)}" d="${d(list)}"/>`).join('');
};

const slug = (s) => s.replace(/[^a-z0-9]+/gi, '-').toLowerCase().replace(/^-|-$/g, '');
const made = [];
const write = (name, content) => { writeFileSync(join(here, name), content); made.push(name); };
for (const [theme, t] of Object.entries(THEMES)) {
  write(`hero-${theme}.svg`, hero(t, DATA.hero, theme, false));
  write(`hero-narrow-${theme}.svg`, hero(t, DATA.hero, theme, true));
  for (const words of DATA.headers) write(`h-${slug(words)}-${theme}.svg`, header(t, words));
  for (const p of DATA.plates) {
    write(`plate-${p.id}-${theme}.svg`, plate(t, p, false));
    if (p.narrowRows) write(`plate-${p.id}-narrow-${theme}.svg`, plate(t, p, true));
  }
}
console.log(`${made.length} pictures written to ${here}`);
