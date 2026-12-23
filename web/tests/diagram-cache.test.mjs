import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { JSDOM } from "jsdom";
import { fileURLToPath } from "node:url";

// The chat is rebuilt on every change. A diagram must be drawn once and
// reused, and Mermaid's measuring drafts must never land in the visible page.
const dom = new JSDOM("", { url: "http://127.0.0.1:4317/" });
globalThis.window = dom.window;
globalThis.document = dom.window.document;
globalThis.location = dom.window.location;
globalThis.renders = [];
const { outputFiles } = await build({
  stdin: { contents: 'export { prose } from "./public/text.mjs";', resolveDir: fileURLToPath(new URL("..", import.meta.url)) },
  bundle: true, write: false, format: "esm", platform: "browser",
  plugins: [{ name: "stubs", setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/render-deps\.mjs$/ }, () => ({ path: fileURLToPath(new URL("../render-deps.mjs", import.meta.url)) }));
    builder.onResolve({ filter: /^\/vendor\/icons-entry\.mjs$/ }, () => ({ path: fileURLToPath(new URL("../icons-entry.mjs", import.meta.url)) }));
    builder.onResolve({ filter: /^\/vendor\/math-entry\.mjs$/ }, () => ({ path: fileURLToPath(new URL("../math-entry.mjs", import.meta.url)) }));
    builder.onResolve({ filter: /^\/vendor\/mermaid-entry\.mjs$/ }, () => ({ path: "mermaid-stub", namespace: "stub" }));
    builder.onLoad({ filter: /.*/, namespace: "stub" }, () => ({ contents: `export default {
      initialize() {},
      async render(id, source, container) {
        const draft = document.createElement("div"); draft.id = "d" + id;
        (container ?? document.body).append(draft);
        globalThis.renders.push({ id, source, inBody: draft.parentElement === document.body,
          hidden: draft.closest(".diagram-stage")?.style.visibility === "hidden" });
        await new Promise(resolve => setTimeout(resolve, 5));
        draft.remove();
        return { svg: '<svg xmlns="http://www.w3.org/2000/svg"><text>' + source.length + '</text></svg>' };
      },
    };` }));
  } }],
});
const { prose } = await import("data:text/javascript;base64," + Buffer.from(outputFiles[0].contents).toString("base64"));
// Long enough for nothing more to happen, however busy the computer is: the
// page has to stay unchanged for a while, not just 30 ms to pass.
const settle = async () => {
  for (let quiet = 0, last; quiet < 5;) {
    await new Promise(resolve => setTimeout(resolve, 20));
    const now = globalThis.renders.length + document.body.innerHTML;
    const drawing = document.querySelector('body > [id^="ddiagram-"]');
    quiet = now === last && !drawing && globalThis.renders.length ? quiet + 1 : 0;
    last = now;
  }
};

test("a diagram is drawn once off-screen and reused when the chat is rebuilt", async () => {
  const markdown = "```mermaid\nflowchart LR\n  A --> B\n```";
  const first = prose(markdown);
  const again = prose(markdown);
  await settle();
  assert.equal(globalThis.renders.length, 1, "two copies of one diagram share one drawing");
  assert.equal(globalThis.renders[0].inBody, false);
  assert.equal(globalThis.renders[0].hidden, true);
  for (const result of [first, again]) assert.ok(result.querySelector('[aria-label="Mermaid diagram"] svg'));

  const rebuilt = prose(markdown);
  assert.ok(rebuilt.querySelector('[aria-label="Mermaid diagram"] svg'), "a rebuild shows the kept drawing at once");
  assert.doesNotMatch(rebuilt.textContent, /Rendering diagram/);
  await settle();
  assert.equal(globalThis.renders.length, 1);
  assert.equal(document.querySelectorAll('body > [id^="ddiagram-"]').length, 0);
});

test("a different diagram is drawn on its own", async () => {
  prose("```mermaid\nflowchart LR\n  C --> D\n```");
  await settle();
  assert.equal(globalThis.renders.length, 2);
  assert.match(globalThis.renders[1].source, /C --> D/);
});
