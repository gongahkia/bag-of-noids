import { open } from 'node:fs/promises';
import { constants } from 'node:fs';
import { basename, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { attachmentLimit } from '../app-host/src/attachment-limits.mjs';

function capturedURL(value) {
  const url = new URL(value);
  if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password ||
      value.length > 8192 || /[\x00-\x20\x7f]/.test(value)) throw new Error('Use a plain HTTP or HTTPS source URL.');
  return url.href;
}

async function snapshot(origin) {
  const response = await fetch(origin + '/api/events', { signal: AbortSignal.timeout(4000), redirect: 'error' });
  if (!response.ok || !response.body) throw new Error('Open Bag of Noids before capturing.');
  const stream = response.body.getReader(), decoder = new TextDecoder();
  let frame = '';
  try {
    while (!frame.includes('\n\n') && frame.length < 8 * 1024 * 1024) {
      const { done, value } = await stream.read();
      if (done) break;
      frame += decoder.decode(value, { stream: true });
    }
  } finally { await stream.cancel(); }
  if (!frame.startsWith('data: ') || !frame.includes('\n\n')) throw new Error('The active chat could not be confirmed.');
  const value = JSON.parse(frame.slice(6, frame.indexOf('\n\n')));
  if (value.connection !== 'connected' || value.switching || !value.context || value.state?.panel || value.state?.external) {
    throw new Error('Open the intended Bag of Noids chat before capturing.');
  }
  return value.context;
}

async function readCapture(stream, limit) {
  let size = 0;
  const chunks = [];
  for await (const chunk of stream) {
    size += chunk.length;
    if (size > limit) throw new Error('The capture exceeds the attachment size limit.');
    chunks.push(chunk);
  }
  if (!size) throw new Error('There is nothing to capture.');
  return Buffer.concat(chunks, size);
}

export async function capture({ origin = 'http://127.0.0.1:4317', mode, value, input = process.stdin, source }) {
  const endpoint = new URL(origin);
  if (endpoint.origin !== origin || endpoint.protocol !== 'http:' || endpoint.hostname !== '127.0.0.1' || !endpoint.port) {
    throw new Error('Use the exact 127.0.0.1 Bag of Noids HTTP origin.');
  }
  const context = await snapshot(origin);
  let name, bytes;
  switch (mode) {
    case 'url':
      name = 'captured-page.md';
      bytes = Buffer.from('Captured page URL: ' + capturedURL(value) + '\n');
      break;
    case 'text': {
      name = 'captured-selection.md';
      const header = Buffer.from(source ? 'Selection source URL: ' + capturedURL(source) + '\n\n' : 'Selection from another app\n\n');
      bytes = Buffer.concat([header, await readCapture(input, attachmentLimit(name) - header.length)]);
      break;
    }
    case 'file': {
      name = basename(value);
      const file = await open(value, constants.O_RDONLY | (constants.O_NONBLOCK || 0));
      try {
        if (!(await file.stat()).isFile()) throw new Error('Choose a regular file or screenshot.');
        bytes = await readCapture(file.createReadStream({ autoClose: false }), attachmentLimit(name));
      } finally { await file.close(); }
      break;
    }
    default:
      throw new Error('Use capture.mjs url URL, text [SOURCE_URL] < INPUT, or file PATH.');
  }
  const query = new URLSearchParams({ context, name, capture: '1' });
  const response = await fetch(origin + '/api/attachment?' + query, {
    method: 'POST', headers: { Origin: origin, 'Content-Type': 'application/octet-stream' },
    body: bytes, signal: AbortSignal.timeout(15000), redirect: 'error',
  });
  const result = await response.json();
  if (!response.ok) throw new Error(result.error || 'Bag of Noids could not attach this capture.');
  return result;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [mode, value, ...rest] = process.argv.slice(2);
  try {
    if (rest.length) throw new Error('Pass one URL or file at a time.');
    await capture({ origin: process.env.BAG_OF_NOIDS_CAPTURE_ORIGIN, mode, value, source: mode === 'text' ? value : undefined });
    console.log('Capture attached to the active Bag of Noids draft.');
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
