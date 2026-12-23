// A small animated GIF writer: one palette for all frames, looping forever.
// `frames` are RGBA pixels as a canvas gives them; `delay` is in hundredths of
// a second.
export function encodeGif(frames, width, height, delay) {
  // The palette is the 256 commonest colours, counted in steps of 8.
  const bin = (data, at) => (data[at] >> 3) << 10 | (data[at + 1] >> 3) << 5 | data[at + 2] >> 3;
  const counts = new Map();
  for (const data of frames) for (let at = 0; at < data.length; at += 4) { const key = bin(data, at); const seen = counts.get(key); if (seen) { seen[0]++; seen[1] += data[at]; seen[2] += data[at + 1]; seen[3] += data[at + 2]; } else counts.set(key, [1, data[at], data[at + 1], data[at + 2]]); }
  const palette = [...counts.values()].sort((a, b) => b[0] - a[0]).slice(0, 256).map(([total, ...sums]) => sums.map(sum => Math.round(sum / total)));
  const nearest = new Map([...counts.keys()].map(key => {
    const [, r, g, b] = counts.get(key), total = counts.get(key)[0];
    let best = 0, least = Infinity;
    palette.forEach((color, i) => { const away = (color[0] - r / total) ** 2 + (color[1] - g / total) ** 2 + (color[2] - b / total) ** 2; if (away < least) { least = away; best = i; } });
    return [key, best];
  }));
  const out = [], short = value => out.push(value & 255, value >> 8 & 255), ascii = text => { for (const letter of text) out.push(letter.charCodeAt(0)); };
  ascii('GIF89a'); short(width); short(height); out.push(0xf7, 0, 0);
  for (let i = 0; i < 256; i++) out.push(...(palette[i] || [0, 0, 0]));
  out.push(0x21, 0xff, 11); ascii('NETSCAPE2.0'); out.push(3, 1, 0, 0, 0);
  for (const data of frames) {
    out.push(0x21, 0xf9, 4, 0); short(delay); out.push(0, 0);
    out.push(0x2c); short(0); short(0); short(width); short(height); out.push(0, 8);
    const pixels = new Uint8Array(width * height);
    for (let i = 0; i < pixels.length; i++) pixels[i] = nearest.get(bin(data, i * 4));
    const bytes = compress(pixels);
    for (let at = 0; at < bytes.length; at += 255) { const block = bytes.slice(at, at + 255); out.push(block.length); for (const byte of block) out.push(byte); }
    out.push(0);
  }
  out.push(0x3b);
  return Uint8Array.from(out);
}
// GIF's variable-width LZW, for 8-bit pixels.
function compress(pixels) {
  const CLEAR = 256, END = 257, bytes = [];
  let codes = new Map(), next = 258, width = 9, buffer = 0, held = 0;
  const emit = code => { buffer |= code << held; held += width; while (held >= 8) { bytes.push(buffer & 255); buffer >>>= 8; held -= 8; } };
  emit(CLEAR);
  let prefix = pixels[0];
  for (let i = 1; i < pixels.length; i++) {
    const key = prefix << 8 | pixels[i], known = codes.get(key);
    if (known !== undefined) { prefix = known; continue; }
    emit(prefix); prefix = pixels[i];
    if (next < 4096) { codes.set(key, next); if (next++ === 1 << width) width++; }
    else { emit(CLEAR); codes = new Map(); next = 258; width = 9; }
  }
  emit(prefix); emit(END);
  if (held > 0) bytes.push(buffer & 255);
  return bytes;
}
