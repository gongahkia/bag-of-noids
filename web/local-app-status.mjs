import { localAppURL } from './public/local-url.mjs';

// Linux socket listings may truncate the runtime's executable name to 15 bytes.
const infrastructure = new Set(['bag-of-noids-runtime', 'bag-of-noids-', 'ollama', 'llama-server']);
const isAppCandidate = server => !server.internal && !server.application && !infrastructure.has(server.process?.toLowerCase());

function permitsAncestor(value, target, ancestor) {
  const rules = value.toLowerCase().split(/\s+/);
  return rules.some(rule => {
    if (rule === '*') return true;
    if (rule === "'self'") return target.origin === ancestor.origin;
    if (/^https?:$/.test(rule)) return rule === ancestor.protocol;
    if (rule.startsWith("'") || !rule) return false;
    try {
      const anyPort = /:\*(?:\/|$)/.test(rule);
      const normalized = rule.replace(/:\*(?=\/|$)/, ':0').replace(/^\*:\/\//, ancestor.protocol + '//');
      const source = new URL(normalized.includes('://') ? normalized : target.protocol + '//' + normalized);
      const host = source.hostname;
      return source.protocol === ancestor.protocol &&
        (host === ancestor.hostname || host.startsWith('*.') && ancestor.hostname.endsWith(host.slice(1))) &&
        (anyPort || (source.port || (source.protocol === 'https:' ? '443' : '80')) === (ancestor.port || (ancestor.protocol === 'https:' ? '443' : '80')));
    } catch { return false; }
  });
}

export function embeddingBlocked(headers, targetURL, parentURL) {
  const target = new URL(targetURL), ancestor = new URL(parentURL);
  const policies = (headers.get('content-security-policy') || '').split(',');
  let ancestors = false;
  for (const policy of policies) {
    const directive = policy.split(';').map(part => part.trim()).find(part => /^frame-ancestors(?:\s|$)/i.test(part));
    if (!directive) continue;
    ancestors = true;
    if (!permitsAncestor(directive.replace(/^frame-ancestors\s*/i,''), target, ancestor)) return true;
  }
  // Enforced frame-ancestors takes precedence over X-Frame-Options.
  if (ancestors) return false;
  const options = headers.get('x-frame-options') || '';
  return /deny/i.test(options) || /sameorigin/i.test(options) && target.origin !== ancestor.origin;
}

async function checkPreview(url, parentURL, fetcher, signal, documentOnly = false) {
  try {
    const response = await fetcher(url,{method:'HEAD',redirect:'manual',credentials:'omit',referrerPolicy:'no-referrer',cache:'no-store',signal});
    if (response.status >= 300 && response.status < 400) return {state:'external',message:'This app redirects to another address. Open it in your browser to continue.'};
    if (embeddingBlocked(response.headers,url,parentURL)) return {state:'external',message:'This app blocks embedded previews. Open it in your browser to continue.'};
    if (!response.ok && (documentOnly || response.status !== 405)) return {state:'unavailable',message:`This app returned HTTP ${response.status} for this address. Try reloading, or open it in your browser.`};
    if (documentOnly) {
      const mediaType = response.headers.get('content-type')?.split(';', 1)[0].trim().toLowerCase();
      if (!['text/html', 'application/xhtml+xml'].includes(mediaType) || [204, 205].includes(response.status) ||
          /^\s*attachment\b/i.test(response.headers.get('content-disposition') || '')) {
        return {state:'external',message:'This address does not serve a previewable web page.'};
      }
    }
    return {state:'ready'};
  } catch {
    return {state:'unavailable',message:'This app is not responding. It may have stopped or still be starting. Try reloading the preview.'};
  }
}

export async function listLocalApps(parentURL, discover, fetcher = fetch) {
  const { servers, issue } = await discover({fresh:true});
  const candidates = new Map();
  for (const server of servers) {
    if (!isAppCandidate(server)) continue;
    const url = localAppURL(server.url, parentURL);
    if (url && !candidates.has(url)) candidates.set(url, { ...server, url });
  }
  const entries = [...candidates.values()], ready = new Set(), signal = AbortSignal.timeout(2000);
  let cursor = 0;
  await Promise.all(Array.from({ length: Math.min(4, entries.length) }, async () => {
    while (cursor < entries.length && !signal.aborted) {
      const server = entries[cursor++];
      if ((await checkPreview(server.url, parentURL, fetcher, signal, true)).state === 'ready') ready.add(server);
    }
  }));
  return { servers: entries.filter(server => ready.has(server)), ...(issue ? { issue } : {}) };
}

export async function localAppStatus(value, parentURL, discover, fetcher = fetch) {
  const url = typeof value === 'string' && value.length <= 8192 && localAppURL(value, parentURL);
  if (!url) throw new Error('Choose a Noids app on localhost.');
  const target = new URL(url);
  const port = Number(target.port || (target.protocol === 'https:' ? 443 : 80));
  const { servers } = await discover({fresh:true});
  if (!servers.some(server => server.port === port && isAppCandidate(server))) {
    return {state:'unavailable',message:'This app is no longer running under Noids. Start it through Noids, or open the address in your browser.'};
  }
  return checkPreview(url, parentURL, fetcher, AbortSignal.timeout(2000));
}
