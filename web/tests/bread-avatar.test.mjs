import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { writeFile, mkdir } from 'node:fs/promises';
import { DEFAULT_LOOK, EXTRAS, EXTRA_SLOTS, PRESETS, KINDS, TEXTURES, breadChange, lookFromWords, moodFor, normalLook, rankPresets } from '../public/bread-look.mjs';
import { chatControl } from '../public/chat-controls.mjs';
import { avatarSettings, ICON_SIZES, lookKey, validIcon } from '../avatar-settings.mjs';

test('a look keeps only known kinds, textures, extras and plain colours', () => {
  assert.deepEqual(normalLook({ kind: 'toast', color: '#ABCDEF', texture: 'seeded', hat: 'crown', feet: 'boots', limbs: '#C2413B' }),
    { ...DEFAULT_LOOK, kind: 'toast', color: '#abcdef', texture: 'seeded', hat: 'crown', feet: 'boots', limbs: '#c2413b' });
  assert.deepEqual(normalLook({ kind: 'pizza', color: 'red; background:url(x)', texture: 1, hat: '<b>', eyes: 'lasers', limbs: 'blue' }), DEFAULT_LOOK);
  assert.deepEqual(normalLook(null), DEFAULT_LOOK);
  assert.deepEqual(normalLook('bun'), DEFAULT_LOOK);
  // A look saved with the old single accessory keeps it.
  assert.equal(normalLook({ kind: 'bun', accessory: 'glasses' }).eyewear, 'glasses');
  assert.equal(normalLook({ kind: 'bun', accessory: 'beret' }).hat, 'beret');
  assert.equal(normalLook({ kind: 'bun', accessory: 'bow' }).neck, 'bow-tie');
});

test('every choice has a label and presets only use known choices', () => {
  for (const [slot] of EXTRA_SLOTS) {
    assert.ok(EXTRAS[slot].length > 4, slot);
    assert.equal(EXTRAS[slot][0][0], DEFAULT_LOOK[slot], slot);
    for (const [id, label, words] of EXTRAS[slot]) assert.ok(/^[a-z-]+$/.test(id) && label && Array.isArray(words), `${slot}.${id}`);
  }
  for (const [id, , , look] of PRESETS) {
    for (const [field, value] of Object.entries(look)) assert.equal(normalLook({ ...DEFAULT_LOOK, ...look })[field], value, `${id}.${field}`);
  }
});

test('a bread can be described in words', () => {
  const { look, understood } = lookFromWords('a sleepy croissant in a beret, holding coffee');
  assert.deepEqual([look.kind, look.hat, look.held, look.eyes], ['croissant', 'beret', 'coffee', 'sleepy']);
  assert.ok(understood.includes('Bread: Croissant'));
  // Colours: a crust colour, a colour for the arms and legs, and colours
  // inside another phrase ("gold medal") left alone.
  const colours = lookFromWords('pink toast with blue arms and a gold medal').look;
  assert.deepEqual([colours.kind, colours.color, colours.neck, colours.limbs], ['toast', '#e8a0a8', 'medal', '#4f7fc4']);
  assert.equal(lookFromWords('#336699 baguette').look.color, '#336699');
  // Changes are made to the current look; "no hat" takes it off.
  const before = { ...DEFAULT_LOOK, kind: 'bun', hat: 'crown', eyewear: 'monocle' };
  const after = lookFromWords('no hat, sunglasses', before).look;
  assert.deepEqual([after.kind, after.hat, after.eyewear], ['bun', 'none', 'sunglasses']);
  // Nothing understood changes nothing.
  assert.deepEqual(lookFromWords('quantum flux', before), { look: normalLook(before), understood: [] });
});

test('presets are sorted by the words typed', () => {
  assert.equal(rankPresets('pirate')[0].id, 'pirate');
  assert.equal(rankPresets('a cowboy loaf')[0].id, 'cowpoke');
  assert.equal(rankPresets('')[0].id, 'classic');
  assert.equal(rankPresets('').length, PRESETS.length);
  for (const { look } of rankPresets('')) {
    assert.ok(KINDS.some(([id]) => id === look.kind) && TEXTURES.some(([id]) => id === look.texture));
  }
});

test('the bread’s mood follows what the app is doing', () => {
  const tool = (name, state = 'running') => ({ entries: [{ kind: 'tool', tool: name, state }] });
  assert.equal(moodFor({}), 'idle');
  assert.equal(moodFor({ connected: false, running: true }), 'sleeping');
  assert.equal(moodFor({ running: true, waiting: true }), 'waiting');
  assert.equal(moodFor({ running: true }), 'thinking');
  assert.equal(moodFor({ working: true, activity: { entries: [{ kind: 'reasoning' }] } }), 'thinking');
  assert.equal(moodFor({ running: true, activity: tool('shell') }), 'working');
  assert.equal(moodFor({ running: true, activity: tool('browser_navigate') }), 'browsing');
  assert.equal(moodFor({ running: true, activity: tool('web_search') }), 'browsing');
  assert.equal(moodFor({ running: true, activity: tool('shell', 'completed') }), 'thinking');
  assert.equal(moodFor({ running: true, activity: { entries: [{ kind: 'text', text: 'Hi' }] } }), 'working');
  assert.equal(moodFor({ failed: true }), 'upset');
  assert.equal(moodFor({ finishedAt: 1000, now: 3000 }), 'happy');
  assert.equal(moodFor({ finishedAt: 1000, now: 9000 }), 'idle');
});

test('the look is saved on the laptop and survives a restart', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'hcb-avatar-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const file = join(dir, 'app', 'avatar.json');
  const first = avatarSettings(file);
  await first.ready();
  assert.deepEqual(first.current(), DEFAULT_LOOK);
  const look = { ...DEFAULT_LOOK, kind: 'croissant', color: '#9b7cc4', texture: 'glazed', eyewear: 'glasses' };
  assert.deepEqual(await first.set({ kind: 'croissant', color: '#9B7CC4', texture: 'glazed', eyewear: 'glasses', extra: 'dropped' }), look);
  assert.deepEqual(JSON.parse(await readFile(file, 'utf8')), { version: 2, look, icon: { for: '', version: 0 } });
  const again = avatarSettings(file);
  await again.ready();
  assert.equal(again.current().kind, 'croissant');
});

test('a look saved before the redesign is kept, unless it was the old default', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'hcb-avatar-old-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const saved = async look => {
    await mkdir(dir, { recursive: true });
    await writeFile(join(dir, 'avatar.json'), JSON.stringify({ version: 1, look, icon: { for: '', version: 0 } }));
    const settings = avatarSettings(join(dir, 'avatar.json'));
    await settings.ready();
    return settings.current();
  };
  assert.deepEqual(await saved({ kind: 'bun', color: '#d9a05b', texture: 'soft', accessory: 'none' }), DEFAULT_LOOK);
  assert.deepEqual(await saved({ kind: 'toast', color: '#336699', texture: 'seeded', accessory: 'beret' }),
    { ...DEFAULT_LOOK, kind: 'toast', color: '#336699', texture: 'seeded', hat: 'beret' });
});

// A minimal valid PNG header of the given size (enough for the checks).
const png = size => { const bytes = Buffer.alloc(40); Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]).copy(bytes); bytes.writeUInt32BE(13, 8); bytes.write('IHDR', 12, 'latin1'); bytes.writeUInt32BE(size, 16); bytes.writeUInt32BE(size, 20); return bytes; };

test('only square PNGs of the expected size are kept as icons', () => {
  assert.equal(validIcon(png(192), 192), true);
  assert.equal(validIcon(png(192), 512), false);
  assert.equal(validIcon(Buffer.from('<svg>'), 32), false);
  assert.equal(validIcon(Buffer.concat([png(32), Buffer.alloc(600 * 1024)]), 32), false);
});

test('icons are kept for the current look and versioned for browsers', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'hcb-avatar-icons-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const settings = avatarSettings(join(dir, 'avatar.json'));
  await settings.ready();
  assert.deepEqual(settings.icon(), { current: false, want: lookKey(DEFAULT_LOOK), version: 0 });
  assert.match(lookKey(DEFAULT_LOOK), /^loaf-e39a48-soft-[0-9a-z]+$/);
  assert.equal(await settings.iconBytes(192), undefined);
  const images = Object.fromEntries(ICON_SIZES.map(size => [size, png(size).toString('base64')]));
  await assert.rejects(settings.setIcons(lookKey({ kind: 'toast' }), images), /changed/);
  await assert.rejects(settings.setIcons(lookKey(DEFAULT_LOOK), { ...images, 192: png(32).toString('base64') }), /not valid/);
  assert.deepEqual(await settings.setIcons(lookKey(DEFAULT_LOOK), images), { current: true, want: lookKey(DEFAULT_LOOK), version: 1 });
  assert.deepEqual(await settings.iconBytes(512), png(512));
  // A new look keeps the old icons until new ones are drawn.
  await settings.set({ kind: 'toast' });
  assert.deepEqual(settings.icon(), { current: false, want: lookKey({ kind: 'toast' }), version: 1 });
  // Any change of extra is a new look for the icons.
  assert.notEqual(lookKey({ kind: 'toast' }), lookKey({ kind: 'toast', hat: 'crown' }));
  assert.deepEqual(await settings.iconBytes(32), png(32));
  const again = avatarSettings(join(dir, 'avatar.json'));
  await again.ready();
  assert.equal(again.icon().version, 1);
});

test('the bread has a name: plain, short, given in words, not part of its icons', () => {
  assert.equal(normalLook({}).name, 'Hot Cross Buns');
  assert.equal(normalLook({ name: '  <b>Pip</b>\n the   bun ' }).name, 'bPip/b the bun');
  assert.equal(normalLook({ name: 'x'.repeat(40) }).name.length, 24);
  assert.equal(normalLook({ name: '   ' }).name, 'Hot Cross Buns');
  assert.equal(normalLook({ name: 7 }).name, 'Hot Cross Buns');
  const { look, understood } = lookFromWords('a croissant called Sir Crumbs, holding coffee');
  assert.equal(look.name, 'Sir Crumbs');
  assert.equal(look.kind, 'croissant');
  assert.equal(look.held, 'coffee');
  assert.ok(understood.includes('Name: Sir Crumbs'));
  assert.equal(lookKey({ ...DEFAULT_LOOK, name: 'Sir Crumbs' }), lookKey(DEFAULT_LOOK));
});

test('the bread can be changed by asking in the chat', () => {
  const before = { ...DEFAULT_LOOK, hat: 'beret', name: 'Pip' };
  const change = text => breadChange(text, before);
  let result = change('make my bread a croissant in a beret, called Sir Crumbs');
  assert.deepEqual([result.look.kind, result.look.hat, result.look.name], ['croissant', 'beret', 'Sir Crumbs']);
  assert.equal(result.reply, 'Done! I’m now a croissant with a beret, and my name is Sir Crumbs.');
  // "my bread" does not itself pick the loaf.
  result = change('give my bread sunglasses and blue arms');
  assert.deepEqual([result.look.kind, result.look.eyewear], ['loaf', 'sunglasses']);
  assert.notEqual(result.look.limbs, DEFAULT_LOOK.limbs);
  assert.equal(result.reply, 'Done! I now have sunglasses and blue arms and legs.');
  assert.equal(change('take off your hat').look.hat, 'none');
  assert.equal(change('call my bread Bob').look.name, 'Bob');
  assert.equal(change('rename my bread to Bob').look.name, 'Bob');
  assert.equal(change('change your name to Bob').look.name, 'Bob');
  // A named look, keeping the name; an extra that shares a word is still just the extra.
  result = change('dress my bread like a pirate');
  assert.deepEqual([result.look.eyewear, result.look.neck, result.look.name], ['eyepatch', 'bandana', 'Pip']);
  assert.equal(result.reply, 'Done! I’ve put on my Pirate look.');
  assert.deepEqual([change('give yourself a party hat').look.hat, change('give yourself a party hat').look.kind], ['party', 'loaf']);
  result = change('reset my bread');
  assert.deepEqual(result.look, { ...DEFAULT_LOOK, name: 'Pip' });
  // "Cool" is a sunglasses word, but in "a cool hat" it only picks the hat.
  result = change('give the crossaint a cool hat');
  assert.deepEqual([result.look.hat, result.look.eyewear], ['bucket', 'none']);
  assert.equal(change('give yourself a hat').look.hat, 'cap');
  result = change('i want my guy to be a loaf with sunglasses');
  assert.deepEqual([result.look.kind, result.look.eyewear], ['loaf', 'sunglasses']);
  result = change('make my bread fly');
  assert.equal(result.look, undefined);
  assert.match(result.reply, /couldn’t tell what to change/);
});

test('chat messages about the bread are handled as a bread change', () => {
  for (const text of ['Make my bread a croissant', 'put a party hat on my bread', 'take off your hat', 'Could you give yourself sunglasses?', 'call my bread Pip', 'Change your look to a pirate', 'please reset my bread', 'I want my bread to be pink', 'give the crossaint a cool hat', 'give the croissant sunglasses', 'make my loaf blue', 'i want my guy to be a loaf with sunglasses'])
    assert.deepEqual(chatControl(text)?.action, 'bread', text);
  for (const text of ['What can my bread wear?', 'Make a croissant recipe', 'tell me about bread', 'give me ideas for my avatar in Slack', 'make the croissant recipe vegan', 'give the toast more butter in this recipe'])
    assert.notEqual(chatControl(text)?.action, 'bread', text);
});
