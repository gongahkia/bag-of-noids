import { brandCatalog, icon } from '/vendor/icons-entry.mjs';

const catalog = new Map(brandCatalog.map(brand => [brand.id, brand]));
export function providerBrand(provider) {
  return brandCatalog.find(brand => brand.providers.includes(provider))?.id || '';
}
export function specialistBrand(specialist) {
  return brandCatalog.find(brand => brand.specialists.includes(specialist))?.id || '';
}
export function brandLabel(id) { return catalog.get(id)?.label || ''; }
// "acp" is Noids' route to coding agents over the Agent Client Protocol; people
// know them as agents, not by the protocol name.
// Two connections to one company differ by how they connect, not by name.
const variants = { '-responses': 'Responses API', '-cli': 'command line' };
export function providerLabel(provider) {
  const base = brandLabel(providerBrand(provider)) || (provider === 'acp' ? 'Agents' : provider);
  const variant = Object.entries(variants).find(([suffix]) => String(provider).endsWith(suffix) && base !== provider)?.[1];
  return variant ? base + ' · ' + variant : base;
}
export function providerFallbackIcon(provider) { return provider === 'acp' ? 'bot' : 'cpu'; }
// Models reached through an agent CLI ("acp", model "opencode/big-pickle",
// label "OpenCode · big-pickle") show as their agent: its logo and name on the
// provider line, the model alone as the title, like every other provider.
const agentBrands = { opencode: 'opencode', gemini: 'gemini', qwen: 'qwen', copilot: 'github-copilot', vibe: 'mistral' };
export function modelSource(model) {
  if (model?.provider === 'acp') {
    const agent = String(model.model || '').split('/')[0];
    const [name, ...rest] = String(model.label || '').split(' · ');
    return { brand: agentBrands[agent] || '', provider: rest.length ? name : (name || agent), title: rest.length ? rest.join(' · ') : String(model.model || '').split('/').slice(1).join('/') || name || agent, fallback: 'bot' };
  }
  return { brand: providerBrand(model?.provider), provider: providerLabel(model?.provider), title: model?.label || model?.model || '', fallback: providerFallbackIcon(model?.provider) };
}
// Only catalog identities can select local files; display names never select logos.
export function brandIcon(id, fallback = 'cpu') {
  const mark = document.createElement('span'); mark.className = 'brand-mark';
  setBrandIcon(mark, id, fallback);
  return mark;
}
export function setBrandIcon(node, id, fallback = 'cpu') {
  const brand = catalog.get(id), key = (brand?.id || '') + ':' + fallback;
  if (node.dataset.brandKey === key) return;
  node.dataset.brandKey = key;
  node.dataset.brand = brand?.id || '';
  if (!brand) { node.replaceChildren(icon(fallback)); return; }
  const image = document.createElement('img');
  image.className = 'brand-logo'; image.src = '/brands/' + brand.file;
  image.alt = ''; image.width = 16; image.height = 16; image.setAttribute('aria-hidden', 'true');
  image.addEventListener('error', () => { if (image.parentNode === node) node.replaceChildren(icon(fallback)); }, { once: true });
  node.replaceChildren(image);
}
