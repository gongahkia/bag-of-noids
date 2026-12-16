// Phone photos are often larger than the 4 MiB image limit, and iPhones save
// them as HEIC, which uploads do not accept. Before upload, a photo that is
// too large, too big in pixels, or in another format is redrawn as a JPEG of
// at most 2560 pixels on its long side, lowering quality until it fits.
// Screenshots and other small PNG, JPEG or WebP images pass through untouched.
const ACCEPTED = /^image\/(png|jpeg|webp)$/;
export const LIMIT = 4 * 1024 * 1024;
const TARGET = 3.5 * 1024 * 1024, EDGE = 2560;

export function needsResize(file, limit = LIMIT) {
  if (!file?.type?.startsWith('image/') || file.type === 'image/svg+xml' || file.type === 'image/gif') return false;
  return !ACCEPTED.test(file.type) || file.size > limit;
}

const jpegName = name => (String(name || 'Photo').replace(/\.[^.\/]{1,8}$/, '') || 'Photo') + '.jpg';

async function decode(file, doc) {
  if (globalThis.createImageBitmap) {
    try { return await createImageBitmap(file, { imageOrientation: 'from-image' }); } catch {}
  }
  // Fallback for browsers whose createImageBitmap cannot read the format.
  const url = URL.createObjectURL(file);
  try {
    const image = doc.createElement('img');
    image.decoding = 'async'; image.src = url;
    await image.decode();
    return image;
  } finally { URL.revokeObjectURL(url); }
}

// Returns a File ready to upload. Throws a readable error when the browser
// cannot read the photo.
export async function preparePhoto(file, { doc = globalThis.document, edge = EDGE, target = TARGET } = {}) {
  if (!needsResize(file)) return file;
  let source;
  try { source = await decode(file, doc); }
  catch { throw new Error(`“${file.name || 'This photo'}” could not be read. Save it as JPEG or PNG and try again.`); }
  const width = source.width || source.naturalWidth, height = source.height || source.naturalHeight;
  const scale = Math.min(1, edge / Math.max(width, height));
  const canvas = doc.createElement('canvas');
  canvas.width = Math.max(1, Math.round(width * scale)); canvas.height = Math.max(1, Math.round(height * scale));
  canvas.getContext('2d').drawImage(source, 0, 0, canvas.width, canvas.height);
  source.close?.();
  let blob;
  for (const quality of [0.86, 0.78, 0.68, 0.56]) {
    blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', quality));
    if (blob && blob.size <= target) break;
  }
  canvas.width = canvas.height = 0;
  if (!blob || blob.size > LIMIT) throw new Error(`“${file.name || 'This photo'}” is still over 4 MiB after shrinking. Crop it and try again.`);
  return new File([blob], jpegName(file.name), { type: 'image/jpeg', lastModified: file.lastModified || Date.now() });
}
