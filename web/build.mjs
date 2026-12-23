import mathjaxPackage from "mathjax-full/package.json" with { type: "json" };
import { build } from "esbuild";
import { fileURLToPath } from "node:url";

export function buildBrowserDependencies() {
  return build({
    absWorkingDir: fileURLToPath(new URL(".", import.meta.url)),
    entryPoints: ["render-deps.mjs", "mermaid-entry.mjs", "math-entry.mjs", "icons-entry.mjs", "composer-entry.mjs"],
    outdir: ".build", define: { PACKAGE_VERSION: JSON.stringify(mathjaxPackage.version) },
    bundle: true, splitting: true, format: "esm",
    outExtension: { ".js": ".mjs" }, minify: true, target: "es2022",
    logLevel: "warning",
  });
}

// The browser extension may run only its own files, so the side panel gets
// its own copy of the noid (browser-extension/vendor/noid.js, not kept in
// git). `make build` writes it; `node web/build.mjs extension` does too.
export function buildExtensionNoid() {
  return build({
    absWorkingDir: fileURLToPath(new URL(".", import.meta.url)),
    entryPoints: ["noid-entry.mjs"], outfile: "../browser-extension/vendor/noid.js",
    bundle: true, format: "esm", minify: true, target: "es2022", logLevel: "warning",
  });
}

if (process.argv[1] === fileURLToPath(import.meta.url) && process.argv[2] === "extension") await buildExtensionNoid();
