// Noids' bridge to the user's installed Pi. It makes single model requests
// through Pi's own model runtime (and so Pi's own logins) and returns the
// assistant message. It never executes a tool: tool calls go back to Noids,
// which runs them through its own permissions and approvals.
//
// Protocol: one JSON object per line on stdin and stdout.
//   {id, op:"models"}                    -> {id, models:[...]}
//   {id, op:"complete", provider, model, context, required?}
//                                        -> {id, message}
//   {id, op:"abort", target}             -> no reply; aborts request target
// Errors reply {id, error}. argv[2] is the Pi package's dist/index.js.
import { createInterface } from "node:readline";
import { pathToFileURL } from "node:url";

const send = value => process.stdout.write(JSON.stringify(value) + "\n");
const { ModelRuntime } = await import(pathToFileURL(process.argv[2]).href);
// create() restores Pi's cached catalogue; it does not refresh it remotely.
const runtime = await ModelRuntime.create({ signal: AbortSignal.timeout(30000) });
const running = new Map();

const localHost = url => {
  try {
    const host = new URL(url).hostname;
    return host === "localhost" || host === "127.0.0.1" || host === "::1" || host === "[::1]" || host.endsWith(".localhost");
  } catch {
    return false;
  }
};

function models() {
  // The snapshot reads local catalogue and credential state only.
  return runtime.getAvailableSnapshot().map(model => ({
    provider: model.provider,
    id: model.id,
    name: model.name || model.id,
    context_window: model.contextWindow || 0,
    max_tokens: model.maxTokens || 0,
    input: model.input || ["text"],
    local: localHost(model.baseUrl || ""),
  }));
}

async function complete(request) {
  const model = runtime.getModel(request.provider, request.model);
  if (!model) throw new Error("Pi does not offer this model");
  const controller = new AbortController();
  running.set(request.id, controller);
  try {
    const options = { signal: controller.signal };
    if (request.required && String(model.api || "").startsWith("openai")) options.toolChoice = "required";
    const message = await runtime.complete(model, request.context, options);
    if (message.stopReason === "error" || message.stopReason === "aborted") {
      throw new Error(String(message.errorMessage || "Pi model request failed").slice(0, 600));
    }
    return message;
  } finally {
    running.delete(request.id);
  }
}

const lines = createInterface({ input: process.stdin });
lines.on("line", line => {
  let request;
  try {
    request = JSON.parse(line);
  } catch {
    return;
  }
  if (request.op === "abort") {
    running.get(request.target)?.abort();
    return;
  }
  const work = request.op === "models" ? Promise.resolve({ models: models() })
    : request.op === "complete" ? complete(request).then(message => ({ message }))
    : Promise.reject(new Error("unknown bridge operation"));
  work.then(result => send({ id: request.id, ...result }), error => send({ id: request.id, error: String(error?.message || error).slice(0, 600) }));
});
lines.on("close", () => process.exit(0));
send({ ready: true });
