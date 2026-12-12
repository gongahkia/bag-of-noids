export function eligibleSite(raw, port) {
  let site;
  try { site = new URL(raw); } catch { return; }
  if (site.username || site.password || site.hostname.endsWith('.')) return;
  const loopback = ['localhost', '127.0.0.1', '[::1]'].includes(site.hostname);
  if (loopback && Number(site.port) === port) return;
  if (site.protocol === 'https:' && (loopback || !site.port) || loopback && site.protocol === 'http:') return site.origin;
}

// Extension session rules exist only for explicitly selected tab IDs. Each
// tab stays on its starting site, even if another tab shares a second site.
export function rulesFor(tabs) {
  return [
    { id: 1, priority: 1, action: { type: 'block' }, condition: {
      tabIds: tabs.map(t => t.tabId), urlFilter: '*', resourceTypes: chromeResourceTypes(),
    } },
    ...tabs.map(({ tabId, url }, index) => ({
      id: index + 2, priority: 2, action: { type: 'allow' },
      condition: { tabIds: [tabId], regexFilter: '^' + url.replace(/[.*+?^$()|[\]\\]/g, '\\$&') + '/', resourceTypes: chromeResourceTypes() },
    })),
  ];
}

function chromeResourceTypes() {
  // Omitting the list would skip main_frame on Chromium.
  return ['main_frame', 'sub_frame', 'stylesheet', 'script', 'image', 'font', 'object',
    'xmlhttprequest', 'ping', 'csp_report', 'media', 'websocket', 'webtransport', 'webbundle', 'other'];
}

export function pairCode(input) {
  const parts = /^(\d{1,5})-([a-zA-Z0-9_-]{43})$/.exec(String(input).trim());
  if (parts && +parts[1] > 0 && +parts[1] <= 65535) return { port: +parts[1], code: parts[2] };
}
