// Builds dist/Bag of Noids.app: a Mac app to double-click, with its own Node,
// server, pages and Codex. Run `make app`. See docs/MAC-APP.md.
import { execFileSync } from 'node:child_process';
import { chmodSync, copyFileSync, cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { buildBrowserDependencies, buildExtensionNoid } from '../web/build.mjs';

if (process.platform !== 'darwin') throw new Error('The Mac app is built on a Mac.');
const root = fileURLToPath(new URL('../', import.meta.url)), app = join(root, 'dist', 'Bag of Noids.app');
const inside = join(app, 'Contents', 'Resources'), run = (file, args) => execFileSync(file, args, { cwd: root, encoding: 'utf8', maxBuffer: 1 << 26 });

// A Node that leans on Homebrew's libraries would not start on another Mac.
const node = realpathSync(process.execPath);
if (/\s\/(opt|usr\/local)\//.test(run('otool', ['-L', node]).split('\n').slice(1).join('\n'))) throw new Error('This Node needs files that other Macs do not have. Run this with a Node from nodejs.org, fnm or nvm.');
if (!existsSync(join(root, 'runtime', 'bag-of-noids-runtime'))) throw new Error('Run make build first.');

await Promise.all([buildBrowserDependencies(), buildExtensionNoid()]);
rmSync(app, { recursive: true, force: true });
mkdirSync(join(app, 'Contents', 'MacOS'), { recursive: true }); mkdirSync(inside, { recursive: true });
copyFileSync(node, join(inside, 'node')); chmodSync(join(inside, 'node'), 0o755);

// Only what git keeps, plus what was built from it. Never .env or state.
for (const file of run('git', ['ls-files', '-z', '--', 'web', 'app-host', 'browser-extension', 'internal/branding', 'LICENSE*']).split('\0')) {
  if (!file || /(^|\/)(tests|test)\/|\.go$/.test(file) || !existsSync(join(root, file))) continue;
  const to = join(inside, 'app', file); mkdirSync(dirname(to), { recursive: true }); copyFileSync(join(root, file), to);
}
for (const folder of ['web/.build', 'browser-extension/vendor', 'app-host/node_modules', 'web/node_modules/marked']) cpSync(join(root, folder), join(inside, 'app', folder), { recursive: true, verbatimSymlinks: true });
mkdirSync(join(inside, 'app', 'runtime'));
for (const name of ['bag-of-noids-runtime', 'NoidsNotifications.app', 'noids-apple-speech', 'noids-parakeet']) {
  const from = join(root, 'runtime', name);
  if (existsSync(from)) cpSync(from, join(inside, 'app', 'runtime', name), { recursive: true, verbatimSymlinks: true });
}

// The Codex installed on this Mac, for people who have none.
const codex = nativeCodex();
if (codex) { mkdirSync(join(inside, 'codex', 'bin'), { recursive: true }); copyFileSync(codex, join(inside, 'codex', 'bin', 'codex')); chmodSync(join(inside, 'codex', 'bin', 'codex'), 0o755); }
else console.warn('Codex is not installed here, so the app will not carry it. People will need their own.');
function nativeCodex() {
  let path; try { path = realpathSync(run('/usr/bin/which', ['codex']).trim()); } catch { return; }
  if (!path.endsWith('.js')) return path;
  const triple = { arm64: 'aarch64', x64: 'x86_64' }[process.arch] + '-apple-darwin', base = dirname(dirname(path));
  return [join(base, 'node_modules', '@openai', 'codex-darwin-' + process.arch), join(dirname(base), 'codex-darwin-' + process.arch), base]
    .map(folder => join(folder, 'vendor', triple, 'bin', 'codex')).find(file => existsSync(file));
}

writeFileSync(join(app, 'Contents', 'Info.plist'), readFileSync(join(root, 'native', 'mac-app', 'Info.plist')));
const icons = mkdtempSync(join(root, 'dist', '.icon-')), set = join(icons, 'AppIcon.iconset');
try {
  mkdirSync(set);
  for (const size of [16, 32, 128, 256, 512]) {
    run('sips', ['-z', size, size, 'web/public/icon-512.png', '--out', join(set, `icon_${size}x${size}.png`)].map(String));
    if (size < 512) run('sips', ['-z', size * 2, size * 2, 'web/public/icon-512.png', '--out', join(set, `icon_${size}x${size}@2x.png`)].map(String));
  }
  run('iconutil', ['-c', 'icns', set, '-o', join(inside, 'AppIcon.icns')]);
} finally { rmSync(icons, { recursive: true, force: true }); }
run('xcrun', ['swiftc', '-O', '-target', (process.arch === 'arm64' ? 'arm64' : 'x86_64') + '-apple-macosx13.0', 'native/mac-app/main.swift', '-o', join(app, 'Contents', 'MacOS', 'Bag of Noids')]);
// Signed for this Mac only. Giving it to others without a warning needs an
// Apple Developer ID: NOIDS_SIGN_IDENTITY="Developer ID Application: …".
run('codesign', ['--force', '--deep', '--sign', process.env.NOIDS_SIGN_IDENTITY || '-', app]);
console.log(app + ' · ' + run('du', ['-sh', app]).split('\t')[0].trim());
