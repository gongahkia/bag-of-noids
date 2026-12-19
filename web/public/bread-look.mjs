// What the Hot Cross Buns bread looks like and how it feels, without any 3D
// code: the server, the page and the browser extension share these rules.
// The 3D drawing itself is in web/bread/bread-3d.mjs (and the extras it can
// wear in web/bread/extras.mjs).
//
// Every choice is [id, label, words]: `words` are what someone might type in
// "Describe your bread" to ask for it, besides its label.
export const KINDS = Object.freeze([
  ['loaf', 'Loaf', ['bread', 'tin loaf', 'sandwich loaf', 'emoji', 'classic', 'square']],
  ['bun', 'Hot cross bun', ['hot cross', 'cross', 'easter', 'round', 'roll']],
  ['toast', 'Toast', ['slice', 'toasted slice', 'sandwich', 'flat']],
  ['croissant', 'Croissant', ['french', 'crescent', 'pastry', 'flaky', 'moon']],
  ['baguette', 'Baguette', ['french stick', 'stick', 'long', 'paris', 'parisian']],
  ['brioche', 'Brioche', ['brioche à tête', 'top knot', 'knot', 'fancy']],
].map(Object.freeze));
export const TEXTURES = Object.freeze([
  ['soft', 'Soft', ['plain', 'smooth', 'fluffy', 'pillowy']],
  ['crusty', 'Crusty', ['rustic', 'crunchy', 'cracked', 'artisan', 'sourdough']],
  ['seeded', 'Seeded', ['seeds', 'sesame', 'poppy', 'grainy', 'multigrain']],
  ['glazed', 'Glazed', ['shiny', 'glossy', 'egg wash', 'sticky', 'honey']],
  ['floured', 'Floured', ['flour', 'dusted', 'powdered', 'dusty', 'rustic flour']],
].map(Object.freeze));
export const COLORS = Object.freeze([
  ['#e39a48', 'Golden', ['gold', 'classic', 'baked', 'warm']], ['#ecd3a2', 'Pale', ['light', 'blonde', 'underbaked', 'white bread']],
  ['#b06a2c', 'Toasted', ['brown', 'dark toast', 'well done']], ['#6b4426', 'Rye', ['dark', 'pumpernickel', 'wholemeal', 'whole wheat']],
  ['#9fbf73', 'Matcha', ['green', 'green tea']], ['#9b7cc4', 'Ube', ['purple', 'violet', 'lavender']],
  ['#e8a0a8', 'Strawberry', ['pink', 'berry', 'rose']], ['#3d3a38', 'Charcoal', ['black', 'burnt', 'goth', 'squid ink']],
].map(Object.freeze));

// What it can wear and carry, one of each. The builders are in extras.mjs.
export const EXTRAS = Object.freeze({
  hat: Object.freeze([
    ['none', 'None', ['no hat', 'bare']],
    ['beret', 'Beret', ['french', 'artist', 'painter']],
    ['chef', 'Chef’s hat', ['chef', 'toque', 'cook', 'baker', 'kitchen']],
    ['beanie', 'Beanie', ['woolly hat', 'toque', 'winter hat', 'knit hat', 'cosy', 'cozy']],
    ['cap', 'Cap', ['baseball cap', 'sporty', 'snapback', 'hat']],
    ['top-hat', 'Top hat', ['fancy', 'gentleman', 'formal', 'magician', 'posh']],
    ['crown', 'Crown', ['king', 'queen', 'royal', 'royalty', 'regal']],
    ['party', 'Party hat', ['party', 'birthday', 'celebrate', 'celebration', 'cone hat']],
    ['flowers', 'Flower crown', ['flower', 'flowers', 'floral', 'garden', 'spring', 'daisy']],
    ['bucket', 'Bucket hat', ['fishing', 'festival', 'summer hat', 'cool hat']],
    ['cowboy', 'Cowboy hat', ['cowboy', 'cowgirl', 'western', 'yeehaw', 'ranch']],
    ['headphones', 'Headphones', ['music', 'dj', 'listening', 'headset', 'gamer']],
    ['halo', 'Halo', ['angel', 'angelic', 'saint', 'good']],
    ['antenna', 'Antenna', ['alien', 'robot', 'antennae', 'bug', 'space']],
    ['bow', 'Bow', ['ribbon', 'hair bow', 'cute', 'bow on top']],
    ['wizard', 'Wizard hat', ['wizard', 'witch', 'magic', 'sorcerer', 'spooky']],
  ].map(Object.freeze)),
  eyewear: Object.freeze([
    ['none', 'None', ['no glasses']],
    ['glasses', 'Glasses', ['round glasses', 'spectacles', 'specs', 'nerd', 'professor', 'reading', 'smart']],
    ['sunglasses', 'Sunglasses', ['shades', 'cool', 'sunnies', 'beach']],
    ['monocle', 'Monocle', ['posh', 'detective', 'fancy eye']],
    ['star-glasses', 'Star glasses', ['star', 'stars', 'popstar', 'pop star', 'party glasses']],
    ['goggles', 'Goggles', ['swim', 'pilot', 'aviator', 'lab', 'scientist', 'ski']],
    ['eyepatch', 'Eye patch', ['pirate', 'patch', 'arr']],
  ].map(Object.freeze)),
  neck: Object.freeze([
    ['none', 'None', ['bare neck']],
    ['bow-tie', 'Bow tie', ['bowtie', 'dapper', 'formal', 'tux', 'tuxedo']],
    ['scarf', 'Scarf', ['winter', 'cosy', 'cozy', 'cold', 'woolly']],
    ['bandana', 'Bandana', ['kerchief', 'neckerchief', 'outlaw']],
    ['tie', 'Tie', ['necktie', 'office', 'business', 'work', 'boss']],
    ['medal', 'Medal', ['winner', 'champion', 'gold medal', 'olympic', 'award']],
    ['pearls', 'Pearls', ['pearl necklace', 'necklace', 'elegant', 'jewellery', 'jewelry']],
    ['lanyard', 'Lanyard', ['badge', 'id badge', 'conference', 'staff', 'pass']],
  ].map(Object.freeze)),
  held: Object.freeze([
    ['none', 'None', ['empty handed', 'nothing']],
    ['coffee', 'Coffee', ['coffee cup', 'cup', 'latte', 'tea', 'mug', 'caffeine', 'morning']],
    ['balloon', 'Balloon', ['balloon', 'party balloon', 'red balloon']],
    ['flag', 'Flag', ['banner', 'pennant']],
    ['spoon', 'Wooden spoon', ['spoon', 'cooking', 'stir', 'wooden spoon']],
    ['flower', 'Flower', ['rose', 'tulip', 'bouquet', 'gift']],
    ['umbrella', 'Umbrella', ['rain', 'rainy', 'brolly', 'parasol']],
    ['book', 'Book', ['reading', 'reader', 'study', 'student', 'bookworm', 'library']],
    ['wand', 'Wand', ['magic wand', 'star wand', 'fairy', 'magic']],
    ['whisk', 'Whisk', ['baking', 'baker', 'whisking']],
  ].map(Object.freeze)),
  feet: Object.freeze([
    ['none', 'None', ['bare feet', 'barefoot', 'sticks']],
    ['sneakers', 'Sneakers', ['trainers', 'running shoes', 'sporty', 'runner', 'shoes']],
    ['boots', 'Boots', ['rain boots', 'wellies', 'wellingtons', 'hiking']],
    ['socks', 'Socks', ['stripy socks', 'striped socks', 'cosy', 'cozy']],
    ['skates', 'Roller skates', ['roller', 'skates', 'skating', 'rollerblades']],
    ['flippers', 'Flippers', ['flipper', 'diver', 'diving', 'swim', 'snorkel', 'beach']],
    ['slippers', 'Slippers', ['bunny slippers', 'home', 'pyjamas', 'pajamas', 'lazy sunday']],
  ].map(Object.freeze)),
  eyes: Object.freeze([
    ['dots', 'Dots', ['dot eyes', 'simple', 'plain eyes']],
    ['shiny', 'Shiny', ['big eyes', 'sparkly eyes', 'round eyes', 'cute eyes', 'anime']],
    ['lashes', 'Lashes', ['eyelashes', 'lashes', 'pretty', 'glam']],
    ['sleepy', 'Sleepy', ['tired', 'half closed', 'lazy', 'chill', 'drowsy']],
    ['stars', 'Stars', ['starry eyes', 'star eyes', 'starstruck', 'excited']],
    ['beads', 'Beads', ['tiny eyes', 'small eyes', 'beady']],
    ['happy', 'Smiling eyes', ['happy eyes', 'closed happy', 'joyful', '^^']],
  ].map(Object.freeze)),
  mouth: Object.freeze([
    ['smile', 'Smile', ['smiling', 'friendly']],
    ['grin', 'Grin', ['big smile', 'grinning', 'cheerful', 'beaming']],
    ['cat', 'Cat mouth', [':3', 'cat', 'kitty', 'meow', 'cheeky']],
    ['tongue', 'Tongue out', ['tongue', 'silly', 'playful', 'blep', 'goofy']],
    ['small', 'Small o', ['surprised', 'oh', 'shy', 'small mouth']],
    ['flat', 'Flat', ['straight face', 'neutral', 'serious', 'deadpan', 'unimpressed']],
  ].map(Object.freeze)),
  cheeks: Object.freeze([
    ['none', 'None', ['no cheeks', 'no blush']],
    ['blush', 'Blush', ['blushing', 'rosy', 'shy', 'pink cheeks']],
    ['freckles', 'Freckles', ['freckled', 'spots', 'sunny']],
    ['seeds', 'Sesame freckles', ['sesame freckles', 'seed freckles']],
    ['hearts', 'Heart cheeks', ['hearts', 'heart', 'love', 'lovely', 'in love']],
  ].map(Object.freeze)),
  marks: Object.freeze([
    ['none', 'None', ['plain', 'clean']],
    ['bite', 'Bite', ['bitten', 'bite mark', 'nibbled', 'hungry', 'eaten']],
    ['sprinkles', 'Sprinkles', ['hundreds and thousands', 'rainbow', 'fairy bread', 'colourful', 'colorful']],
    ['sticker', 'Sticker', ['label', 'tag', 'star sticker']],
    ['butter', 'Butter', ['butter pat', 'buttered', 'buttery']],
    ['jam', 'Jam', ['jam smear', 'jelly', 'strawberry jam', 'jammy']],
  ].map(Object.freeze)),
});
// The extras in the order they are offered, with their headings.
export const EXTRA_SLOTS = Object.freeze([
  ['hat', 'Hat'], ['eyewear', 'Eyewear'], ['neck', 'Round the neck'], ['held', 'Holding'], ['feet', 'Feet'],
  ['eyes', 'Eyes'], ['mouth', 'Mouth'], ['cheeks', 'Cheeks'], ['marks', 'On the bread'],
]);
// Arms and legs: dark sticks unless chosen otherwise.
export const LIMB_COLORS = Object.freeze([
  ['#3b2a1e', 'Cocoa', ['dark', 'brown', 'chocolate']], ['#1f1f22', 'Ink', ['black']],
  ['#f4efe6', 'Icing', ['white', 'cream']], ['#c2413b', 'Cherry', ['red']], ['#3f6fb5', 'Blueberry', ['blue']],
].map(Object.freeze));
export const MOODS = Object.freeze(['idle', 'thinking', 'working', 'browsing', 'waiting', 'happy', 'sleeping', 'upset']);
export const MOOD_LABELS = Object.freeze({
  idle: 'Here', thinking: 'Thinking', working: 'Working on the laptop', browsing: 'Looking around the web',
  waiting: 'Waiting for you', happy: 'Done', sleeping: 'Asleep: the laptop is not reachable', upset: 'Something went wrong',
});
export const DEFAULT_LOOK = Object.freeze({
  kind: 'loaf', color: '#e39a48', texture: 'soft',
  hat: 'none', eyewear: 'none', neck: 'none', held: 'none', feet: 'none',
  eyes: 'dots', mouth: 'smile', cheeks: 'none', marks: 'none', limbs: '#3b2a1e',
  name: 'Hot Cross Buns',
});
// What the bread is called, shown under it: plain text, at most 24 characters.
export const NAME_LENGTH = 24;
export function normalName(name) {
  const text = typeof name === 'string' ? name.replace(/[\u0000-\u001f\u007f<>]/g, '').replace(/\s+/g, ' ').trim() : '';
  return [...text].slice(0, NAME_LENGTH).join('').trim() || DEFAULT_LOOK.name;
}

// Looks named for a quick start. "Describe your bread" sorts them by the
// words typed. Each is applied over the default look.
export const PRESETS = Object.freeze([
  ['classic', 'Classic', ['default', 'original', 'emoji', 'plain', 'simple'], {}],
  ['easter', 'Easter bun', ['easter', 'hot cross', 'spring', 'bunny'], { kind: 'bun', color: '#d9a05b', texture: 'glazed', hat: 'flowers', cheeks: 'blush' }],
  ['baker', 'Baker', ['chef', 'cook', 'kitchen', 'baking'], { texture: 'floured', hat: 'chef', neck: 'bow-tie', held: 'whisk', cheeks: 'blush' }],
  ['parisian', 'Parisian', ['french', 'paris', 'artist', 'fancy'], { kind: 'baguette', color: '#c98a45', texture: 'crusty', hat: 'beret', neck: 'scarf', eyes: 'lashes' }],
  ['professor', 'Professor', ['teacher', 'smart', 'nerd', 'study', 'school', 'academic'], { kind: 'loaf', color: '#b06a2c', texture: 'seeded', eyewear: 'glasses', neck: 'tie', held: 'book' }],
  ['morning', 'Morning toast', ['breakfast', 'coffee', 'sleepy', 'monday', 'early'], { kind: 'toast', color: '#d39a52', eyes: 'sleepy', held: 'coffee', feet: 'slippers', marks: 'butter' }],
  ['party', 'Party', ['birthday', 'celebrate', 'fun', 'celebration'], { kind: 'brioche', color: '#e8a0a8', texture: 'glazed', hat: 'party', held: 'balloon', eyes: 'stars', mouth: 'grin', marks: 'sprinkles' }],
  ['royal', 'Royal', ['king', 'queen', 'regal', 'posh', 'rich'], { kind: 'brioche', color: '#e3b25c', texture: 'glazed', hat: 'crown', eyewear: 'monocle', neck: 'pearls' }],
  ['cowpoke', 'Cowpoke', ['cowboy', 'western', 'ranch', 'wild west'], { kind: 'loaf', color: '#b06a2c', texture: 'crusty', hat: 'cowboy', neck: 'bandana', feet: 'boots', cheeks: 'freckles' }],
  ['sporty', 'Sporty', ['sport', 'runner', 'gym', 'fitness', 'active', 'athlete'], { kind: 'bun', color: '#d9a05b', hat: 'cap', feet: 'sneakers', neck: 'medal', mouth: 'grin' }],
  ['cool', 'Too cool', ['cool', 'chill', 'beach', 'summer', 'surf'], { kind: 'toast', color: '#e39a48', eyewear: 'sunglasses', hat: 'bucket', feet: 'flippers', mouth: 'flat' }],
  ['wizard', 'Wizard', ['magic', 'witch', 'spell', 'sorcerer', 'fantasy'], { kind: 'croissant', color: '#9b7cc4', texture: 'glazed', hat: 'wizard', held: 'wand', eyes: 'stars' }],
  ['dj', 'DJ', ['music', 'beats', 'party', 'gamer', 'headphones'], { kind: 'loaf', color: '#3d3a38', texture: 'seeded', hat: 'headphones', eyewear: 'star-glasses', feet: 'sneakers' }],
  ['pirate', 'Pirate', ['pirate', 'sailor', 'arr', 'sea', 'captain'], { kind: 'loaf', color: '#6b4426', texture: 'crusty', eyewear: 'eyepatch', neck: 'bandana', held: 'flag', marks: 'bite' }],
  ['angel', 'Angel', ['angel', 'sweet', 'kind', 'cute', 'innocent'], { kind: 'bun', color: '#ecd3a2', texture: 'floured', hat: 'halo', eyes: 'happy', cheeks: 'blush' }],
  ['alien', 'Space bread', ['alien', 'space', 'robot', 'sci-fi', 'scifi', 'future'], { kind: 'loaf', color: '#9fbf73', hat: 'antenna', eyewear: 'goggles', eyes: 'beads', mouth: 'small', limbs: '#1f1f22' }],
  ['rainy', 'Rainy day', ['rain', 'rainy', 'autumn', 'fall', 'cosy', 'cozy'], { kind: 'bun', color: '#b06a2c', hat: 'beanie', neck: 'scarf', held: 'umbrella', feet: 'boots' }],
  ['sweetheart', 'Sweetheart', ['love', 'valentine', 'romantic', 'heart', 'cute'], { kind: 'toast', color: '#e8a0a8', held: 'flower', cheeks: 'hearts', eyes: 'lashes', marks: 'jam', hat: 'bow' }],
  ['office', 'Office', ['work', 'business', 'meeting', 'boss', 'job', 'corporate'], { kind: 'loaf', color: '#d39a52', neck: 'lanyard', held: 'coffee', eyewear: 'glasses', mouth: 'flat' }],
  ['skater', 'Skater', ['skate', 'skating', 'roller', 'retro', 'disco'], { kind: 'croissant', color: '#e39a48', hat: 'cap', feet: 'skates', mouth: 'tongue' }],
].map(([id, label, words, look]) => Object.freeze([id, label, Object.freeze(words), Object.freeze(look)])));

const hex = /^#[0-9a-f]{6}$/i;
const pick = (list, value, fallback) => list.some(([id]) => id === value) ? value : fallback;
// Looks saved before the bread had extras kept one accessory.
const OLD_ACCESSORIES = { glasses: ['eyewear', 'glasses'], beret: ['hat', 'beret'], chef: ['hat', 'chef'], bow: ['neck', 'bow-tie'] };
export function normalLook(look) {
  const value = look && typeof look === 'object' ? look : {};
  const old = OLD_ACCESSORIES[value.accessory];
  const result = {
    kind: pick(KINDS, value.kind, DEFAULT_LOOK.kind),
    color: typeof value.color === 'string' && hex.test(value.color) ? value.color.toLowerCase() : DEFAULT_LOOK.color,
    texture: pick(TEXTURES, value.texture, DEFAULT_LOOK.texture),
  };
  for (const [slot] of EXTRA_SLOTS) {
    const wanted = value[slot] ?? (old?.[0] === slot ? old[1] : undefined);
    result[slot] = pick(EXTRAS[slot], wanted, DEFAULT_LOOK[slot]);
  }
  result.limbs = typeof value.limbs === 'string' && hex.test(value.limbs) ? value.limbs.toLowerCase() : DEFAULT_LOOK.limbs;
  result.name = normalName(value.name);
  return result;
}

// A short, stable name for how a look is drawn (for icon files). The
// bread's name is not drawn, so it is left out.
export function lookKey(look) {
  const { name, ...value } = normalLook(look), text = JSON.stringify(value);
  let hash = 2166136261;
  for (let i = 0; i < text.length; i++) hash = Math.imul(hash ^ text.charCodeAt(i), 16777619) >>> 0;
  return [value.kind, value.color.slice(1), value.texture, hash.toString(36)].join('-');
}

// ---------- describing the bread in words ----------

// Colours someone might name, besides the crust presets.
const COLOR_WORDS = {
  red: '#c2413b', orange: '#e0802f', yellow: '#e8c547', gold: '#e3b25c', green: '#6fa35a', mint: '#a6d9b8', teal: '#2f8f8a',
  blue: '#4f7fc4', 'sky blue': '#8cc4ec', navy: '#2d3e6b', purple: '#8b62b8', lilac: '#c4a6dc', pink: '#e8a0a8', 'hot pink': '#e0569a',
  peach: '#f2b38a', coral: '#ee8270', white: '#f4efe6', cream: '#f1e3c4', grey: '#8f8b88', gray: '#8f8b88', silver: '#bfc3c7',
  black: '#2b2a29', brown: '#8a5a32', chocolate: '#5b3a22', caramel: '#c27c3a', honey: '#e0a64a', rainbow: '#e39a48',
};
const tokens = text => ` ${String(text || '').toLowerCase().replace(/[’']/g, '').replace(/[^a-z0-9#:^ -]+/g, ' ').replace(/\s+/g, ' ').trim()} `;
const has = (haystack, phrase) => phrase && haystack.includes(` ${String(phrase).toLowerCase().replace(/[’']/g, '')} `);

// Reads what someone typed ("a sleepy croissant in a beret, holding coffee")
// and changes the look to match. Words for limbs ("blue arms") colour the
// sticks; a colour on its own colours the crust; "no hat" takes it off.
// Returns the new look and what was understood, for the page to say.
export function lookFromWords(text, current = DEFAULT_LOOK) {
  const look = { ...normalLook(current) }, understood = [], used = [];
  // "called Pip", "named Sir Loaf": the rest of that phrase is its name.
  const called = String(text || '').match(/\b(?:called|named|name is|name it)\s+["“']?([^,.;!?"”]{1,40})/i);
  if (called) {
    look.name = normalName(called[1]);
    understood.push('Name: ' + look.name);
    text = String(text).replace(called[0], ' ');
  }
  const words = tokens(text);
  if (!words.trim()) return { look: normalLook(look), understood };
  const choose = (field, list, label) => {
    // The longest matching phrase wins ("hot cross" over "cross").
    let best, length = 0, phrase;
    for (const [id, name, synonyms] of list) {
      for (const candidate of [name, ...(synonyms || []), id.replace(/-/g, ' ')]) {
        const value = String(candidate).toLowerCase().replace(/[’']/g, '');
        // A word already part of a longer phrase ("cool" in "cool hat") is not read again.
        if (used.some(phrase => phrase.length > value.length && has(` ${phrase} `, value))) continue;
        if (value.length > length && has(words, value)) { best = id; length = value.length; phrase = value; }
      }
    }
    if (phrase) used.push(phrase);
    if (best && best !== 'none') { look[field] = best; understood.push(`${label}: ${list.find(([id]) => id === best)[1]}`); }
    return best;
  };
  choose('kind', KINDS, 'Bread');
  choose('texture', TEXTURES, 'Texture');
  for (const [slot, heading] of EXTRA_SLOTS) {
    const list = EXTRAS[slot];
    if (list[0][0] === 'none' && (has(words, `no ${slot}`) || list[0][2].some(phrase => has(words, phrase)))) {
      look[slot] = 'none'; understood.push(`${heading}: none`); continue;
    }
    choose(slot, list, heading);
  }
  // Colours: "#336699", a crust name, or a colour word; one before arms,
  // legs, limbs or sticks colours those instead.
  const named = [...COLORS.map(([value, name, synonyms]) => [value, [name, ...synonyms]]), ...Object.entries(COLOR_WORDS).map(([name, value]) => [value, [name]])];
  const limbWord = /(arms|legs|limbs|sticks|hands|feet)/;
  const limbColour = words.match(new RegExp(`(#[0-9a-f]{6}|[a-z]+(?: [a-z]+)?) ${limbWord.source}`));
  const colourFor = phrase => {
    if (hex.test(phrase)) return phrase;
    let best, length = 0;
    for (const [value, names] of named) for (const name of names) if (name.length > length && has(` ${phrase} `, name)) { best = value; length = name.length; }
    return best;
  };
  if (limbColour) {
    const value = colourFor(limbColour[1]) || colourFor(limbColour[1].split(' ').at(-1));
    if (value) { look.limbs = value; understood.push('Arms and legs: ' + limbColour[1].split(' ').at(-1)); }
  }
  // Colours inside a phrase already used ("gold medal", "red balloon") are not the crust's.
  let crustText = limbColour ? words.replace(limbColour[0], ' ') : words;
  for (const phrase of used) crustText = crustText.replaceAll(` ${phrase} `, '  ');
  const code = crustText.match(/#[0-9a-f]{6}\b/);
  let crust = code?.[0], crustName = code?.[0], length = 0;
  if (!crust) for (const [value, names] of named) for (const name of names) {
    // Words that also name something else ("french", "classic") are not colours here.
    if (name.length > length && has(crustText, name) && !['classic', 'warm', 'light', 'dark', 'baked'].includes(name)) { crust = value; crustName = name; length = name.length; }
  }
  if (crust) { look.color = crust; understood.push('Colour: ' + crustName); }
  return { look: normalLook(look), understood };
}

// The presets best matching what was typed come first (all of them, in
// their own order, when nothing matches).
export function rankPresets(text) {
  const words = tokens(text);
  const score = ([id, label, synonyms, look]) => {
    let total = 0;
    for (const phrase of [label, id, ...synonyms]) if (has(words, String(phrase).toLowerCase())) total += 3;
    // Also count matches on what the preset wears.
    for (const [slot, value] of Object.entries(look)) {
      const list = slot === 'kind' ? KINDS : slot === 'texture' ? TEXTURES : EXTRAS[slot];
      const entry = list?.find(([choice]) => choice === value);
      if (entry && [entry[1], ...(entry[2] || [])].some(phrase => has(words, String(phrase).toLowerCase()))) total += 1;
    }
    return total;
  };
  return PRESETS.map((preset, index) => ({ preset, index, score: score(preset) }))
    .sort((a, b) => b.score - a.score || a.index - b.index)
    .map(({ preset, score }) => ({ id: preset[0], label: preset[1], look: normalLook({ ...DEFAULT_LOOK, ...preset[3] }), score }));
}

const browsingTool = /browser|web|fetch|search|url|page|tab/i;
// The bread's mood from what the app is doing. `finishedAt` is when work last
// stopped, so the bread can celebrate for a moment.
export function moodFor({ connected = true, running = false, working = false, waiting = false, failed = false, activity, finishedAt = 0, now = Date.now() } = {}) {
  if (!connected) return 'sleeping';
  if (waiting) return 'waiting';
  if (running || working) {
    const entries = activity?.entries || [];
    const tool = entries.findLast?.(entry => entry?.kind === 'tool' && ['running', 'waiting'].includes(entry.state));
    if (tool) return browsingTool.test(String(tool.tool || '')) ? 'browsing' : 'working';
    return entries.at?.(-1)?.kind === 'text' ? 'working' : 'thinking';
  }
  if (failed) return 'upset';
  if (finishedAt && now - finishedAt < 4000) return 'happy';
  return 'idle';
}

// A change to the bread asked for in the chat ("make my bread a croissant in
// a beret, called Pip"): the new look and what Hot Cross Buns says about it.
// `look` is left out when nothing in the words could be changed.
const WITH = {
  Texture: label => 'a ' + label.toLowerCase() + ' crust', Colour: label => 'a ' + label + ' crust',
  Hat: label => 'a ' + label.toLowerCase(), Eyewear: label => label.toLowerCase(), 'Round the neck': label => 'a ' + label.toLowerCase(),
  Feet: label => label.toLowerCase(), Eyes: label => label.toLowerCase().replace(/ eyes$/, '') + ' eyes', Mouth: label => 'a ' + label.toLowerCase(),
  Cheeks: label => label.toLowerCase(), 'On the bread': label => label.toLowerCase(), 'Arms and legs': label => label + ' arms and legs',
};
const NONE = { Hat: 'no hat', Eyewear: 'no eyewear', 'Round the neck': 'nothing round my neck', Holding: 'empty hands', Feet: 'bare feet', Cheeks: 'plain cheeks', 'On the bread': 'nothing on my crust' };
// "Take off its hat", "remove the glasses": that extra goes.
const TAKE_OFF = [['hat', /hats?|caps?/], ['eyewear', /glasses|sunglasses|eyewear|goggles|monocle|eye ?patch/], ['neck', /scarf|tie|bow tie|medal|necklace|pearls/],
  ['held', /whatever (?:it|you)(?:['’]s| is) holding|what (?:it|you)(?:['’]s| is) holding/], ['feet', /shoes|boots|sneakers|socks|skates|slippers|flippers/], ['cheeks', /blush|freckles/]];
const listed = parts => parts.length < 2 ? parts.join('') : parts.slice(0, -1).join(', ') + ' and ' + parts.at(-1);
export function breadChange(text, current = DEFAULT_LOOK) {
  const before = normalLook(current);
  // The words that only point at the bread are not part of the change.
  let said = String(text || '').replace(/\b(?:(?:my|the|your|our)\s+)?(?:bread|avatar|mascot|character|bun buddy|(?:little )?guy|buddy)(?:['’]s)?\b|\byourself\b|\byour look\b/gi, ' ');
  // "Call it Pip", "rename it to Pip", "name my bread Pip".
  said = said.replace(/^\s*(?:please\s+)?(?:re)?(?:name|call)\s+(?:it\s+)?(?:to\s+)?(?=\S)/i, ' called ')
    .replace(/\b(?:change|set|make)\s+(?:(?:your|its|the)\s+)?name\s+(?:to\s+)?(?=\S)/i, ' called ');
  const words = tokens(said);
  if (/\b(reset|back to (normal|default|the default)|default look|start over)\b/.test(words)) {
    return { look: { ...DEFAULT_LOOK, name: before.name }, reply: 'Done! I’m back to the plain 🍞 loaf.' };
  }
  // A named look ("like a pirate", "dress up as a wizard", "a party look").
  const best = rankPresets(said)[0], preset = () => ({ look: { ...best.look, name: before.name }, reply: 'Done! I’ve put on my ' + best.label + ' look.' });
  if (best?.score >= 3 && /\b(like|as|look|style|outfit|theme|dress(ed)? up)\b/.test(words)) return preset();
  for (const [slot, nouns] of TAKE_OFF) {
    said = said.replace(new RegExp(`\\b(?:take off|remove|lose|drop|without|get rid of)\\s+(?:(?:the|its|his|her|your|my|that|those)\\s+)?(?:${nouns.source})\\b`, 'gi'), ` no ${slot} `);
  }
  const { look, understood } = lookFromWords(said, before);
  if (!understood.length) {
    if (best?.score > 0) return preset();
    return { reply: 'I couldn’t tell what to change. Try something like “make my bread a croissant in a beret”, “give my bread sunglasses” or “call my bread Pip”.' };
  }
  const found = Object.fromEntries(understood.map(entry => entry.split(/: (.*)/s)));
  const extras = [];
  for (const [heading, label] of Object.entries(found)) {
    if (heading === 'Bread' || heading === 'Name' || (heading === 'Holding' && label !== 'none')) continue;
    extras.push(label === 'none' ? NONE[heading] || 'no ' + heading.toLowerCase() : (WITH[heading] || (value => value))(label));
  }
  let reply = found.Bread ? 'I’m now a ' + found.Bread.toLowerCase() : '';
  if (extras.length) reply += (reply ? ' with ' : 'I now have ') + listed(extras);
  if (found.Holding && found.Holding !== 'none') {
    const item = (/^[aeiou]/i.test(found.Holding) ? 'an ' : 'a ') + found.Holding.toLowerCase();
    reply += (reply ? ', holding ' : 'I’m now holding ') + item;
  }
  if (found.Name) reply += reply ? ', and my name is ' + found.Name : 'My name is now ' + found.Name;
  return { look, reply: 'Done! ' + reply + '.' };
}
