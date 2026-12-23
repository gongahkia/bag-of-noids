import { isAbsolute } from 'node:path';

export function hostOptions(config) {
  if (config.scheduler !== undefined && typeof config.scheduler !== 'boolean') throw new Error('scheduler must be true or false.');
  if (config.phone === undefined) return config.scheduler ? { BAG_OF_NOIDS_COMPANION_RUN_SCHEDULER: '1' } : {};
  const { phone } = config;
  if (!config.scheduler || !config.origin || !phone || Array.isArray(phone) ||
      Object.keys(phone).some(key => !['topic', 'tokenFile'].includes(key)) ||
      typeof phone.tokenFile !== 'string' || !isAbsolute(phone.tokenFile) || /[\x00-\x1f\x7f]/.test(phone.tokenFile)) {
    throw new Error('Phone alerts need the companion scheduler, its HTTPS origin and an absolute private token file.');
  }
  const url = new URL(phone.topic);
  if (typeof phone.topic !== 'string' || url.protocol !== 'https:' || url.href !== phone.topic ||
      !/^\/[a-zA-Z0-9_-]{1,64}$/.test(url.pathname) || url.username || url.password || url.search || url.hash) {
    throw new Error('Choose an exact HTTPS ntfy topic.');
  }
  return { BAG_OF_NOIDS_COMPANION_RUN_SCHEDULER: '1', BAG_OF_NOIDS_NTFY_URL: phone.topic, BAG_OF_NOIDS_NTFY_TOKEN_FILE: phone.tokenFile };
}
