// The App window plugin's settings, drawn. The plugin only picks from these;
// every value here keeps text readable on white.
const ACCENTS = { Sage: '#5f6b58', Ocean: '#2f5f8a', Plum: '#7a4a7d', Clay: '#94502f', Ink: '#37352f' };
const SIZES = { Small: '15px', Normal: '', Large: '18px' }, WIDTHS = { Narrow: '36rem', Normal: '', Wide: '56rem' };

export function applyWindowLook(settings = {}, root = document.documentElement) {
  const chosen = settings || {};
  const set = (name, value) => value ? root.style.setProperty(name, value) : root.style.removeProperty(name);
  set('--accent', chosen.accent === 'Sage' ? '' : ACCENTS[chosen.accent]);
  set('font-size', SIZES[chosen.text_size]);
  set('--measure', WIDTHS[chosen.width]);
  root.toggleAttribute('data-still-send', chosen.send_motion === false);
  root.toggleAttribute('data-still-copy', chosen.copy_shine === false);
}
