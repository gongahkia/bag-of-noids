# Extensions

In the app, extensions are called plugins. They can also show cards, have settings and run checks: see [PLUGINS-PLAN.md](PLUGINS-PLAN.md).

**Interface status:** Bag of Noids runs as a local browser app (`make run`). Shell examples below are source-checkout developer operations with an explicit internal opt-in; see [development instructions](DEVELOPMENT.md). They do not install or enable a public CLI.

Bag of Noids extensions add reusable prompt guidance, skills, and optional executable
tools to native Bag of Noids runs. There is one lifecycle:

```sh
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids extension install /path/to/extension
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids extension install https://github.com/example/review-helper.git
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids extension list
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids extension disable extension-id
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids extension enable extension-id
BAG_OF_NOIDS_INTERNAL_COMMANDS=1 go run ./cmd/bag-of-noids extension remove extension-id --yes
```

Installed bundles live below `$XDG_DATA_HOME/bag-of-noids/extensions/` (or
`~/.local/share/bag-of-noids/extensions/`). The non-secret enabled state is in the
single Bag of Noids configuration file, `$XDG_CONFIG_HOME/bag-of-noids/config.json`. An
installation is enabled immediately; replacement requires `--replace`, and
removal requires `--yes`.

`install` accepts a local directory or an explicit `https`, `ssh`, or `git@`
repository URL. Git sources are cloned shallowly only for that explicit
installation; re-run the same command with `--replace` to update an installed
package. Bag of Noids never refreshes executable extension code in the background.

## Project extensions and trust

A repository can keep extensions at:

```text
.bag-of-noids/extensions/<extension-id>/hot-cross-buns-extension.json
```

They do nothing until the developer runs `bag-of-noids extension trust` from that Git
checkout. Trust records the canonical repository path and a SHA-256 hash of the
entire extension bundle: any manifest, prompt, executable, helper, or file-mode
change disables the project bundle until it is reviewed and trusted again. Use
`bag-of-noids extension status` to inspect that state and `bag-of-noids extension untrust` to
revoke it. This is deliberate: cloning or opening a repository must not make
its files executable merely because Bag of Noids starts a task there.

## Manifest

Every bundle has a `hot-cross-buns-extension.json` file:

```json
{
  "version": 1,
  "id": "review-helper",
  "name": "Review helper",
  "skills": ["skills/review.md"],
  "prompts": ["prompts/team-style.md"],
  "commands": [
    {
      "name": "focused_review",
      "description": "Load the focused review prompt into the composer.",
      "prompt": "prompts/focused-review.md"
    }
  ],
  "ui": [
    {
      "id": "review_checklist",
      "slot": "review",
      "title": "Team review checklist",
      "description": "Check exported API impact and regression coverage.",
      "prompt": "prompts/review-checklist.md"
    }
  ],
  "tools": [
    {
      "name": "lookup",
      "description": "Look up a reviewed internal convention.",
      "parameters": {
        "type": "object",
        "additionalProperties": false,
        "required": ["topic"],
        "properties": {"topic": {"type": "string"}}
      },
      "command": ["bin/lookup"],
      "timeout_seconds": 30
    }
  ]
}
```

IDs use lower-case letters, digits, and hyphens. Resource and command paths
are exact relative paths—no globs, absolute paths, symlinks, implicit startup
hooks, or shell command strings are accepted. Skill and prompt files must be
`.md` or `.txt` files. Bag of Noids places their contents in the native model’s system
guidance with the extension ID shown.

Extension tools are available only in Execute mode and appear to the model as
`extension_<extension-id>_<tool-name>`. Their declared parameter schema is
passed through to the direct model adapter.

Legacy extension-command prompt metadata is still parsed for installed-bundle
compatibility, but the main Bag of Noids TUI does not add extension-specific commands
to its composer. A future Work-native prompt template must enter through the
same visible main-Bag of Noids send boundary; it must not revive a Code-only palette.

## Retired Code UI metadata

The extension schema may contain up to sixteen static `ui` cards for backward
compatibility with the retired Code frontend. The main Bag of Noids TUI deliberately
does not render those cards. Bundles add user-facing parts through `cards`,
`settings` and `checks` instead ([PLUGINS-PLAN.md](PLUGINS-PLAN.md)).

This remains deliberately unlike a plugin webview API: manifests cannot supply
JavaScript, CSS, arbitrary key handlers, HTTP routes, subprocesses, or dynamic
rendering code. Executable behavior continues to require an explicit `tools`
declaration, existing bundle trust, a per-run `extension` grant to internal
Code, and the sandboxed, approval-gated sidecar boundary.

## Sidecar tool protocol

An executable tool receives one JSON object on standard input and emits exactly
one JSON object on standard output. Bag of Noids invokes the command with argv, never
a shell, from the isolated worktree. A representative request is:

```json
{
  "version": 1,
  "method": "tool",
  "extension": "review-helper",
  "tool": "lookup",
  "arguments": {"topic": "migrations"},
  "repository": "/path/to/isolated-worktree",
  "worktree": "/path/to/isolated-worktree",
  "data_dir": "/path/to/extension-data"
}
```

`data_dir` is present only for an installed extension that declares storage
(see below).

The required response is:

```json
{"content":"Use a reversible migration and test downgrade behavior."}
```

Tool responses are limited to 64 KiB and commands to two minutes (or a shorter
manifest timeout). Every model-requested sidecar invocation requires the same
allow-once, allow-this-exact-tool, or deny approval used for trusted MCP tools.
The executable runs under the native run's strict sandbox, filesystem roots,
filtered environment, and network mode; `--sandbox off` remains the explicit
host-access escape hatch for the entire run. A malformed response, nonzero
exit, timeout, or post-load bundle change fails the tool call visibly.

## Tool contracts

Declare an object schema in `parameters`. Use `required` and
`additionalProperties: false` when the shape is fixed. Noids compiles
schemas offline at bundle load with JSON Schema 2020-12 as the default.
Local definitions work. A schema cannot load a file or contact a site.
Arguments must be one JSON object, must satisfy the contract before
review and are checked again at execution. The size limit is 64 KiB with
at most 48 levels of nesting. Duplicate keys are rejected.

Each call returns exactly one object containing a `content` string.
Existing text tools can omit `output_schema`. For structured output,
declare that field and encode one JSON value inside the string. For
example, an output schema `{"type":"integer","minimum":0}` accepts
`{"content":"12"}`. A malformed or nonconforming result fails the
step. The next step must obtain its own permission. A schema describes
data and confers no rights to browsing, storage, networking or scheduling.

## Trust boundary

An executable extension is code selected by the developer. Global extensions
require an explicit local install; project extensions require explicit
hash-pinned trust. Neither bypasses the native run's process sandbox or the
per-tool developer approval boundary. Extension sidecars can write only where
the run sandbox already permits writes; any resulting worktree change remains
subject to Bag of Noids' final diff, verifier, and explicit patch handoff review.
Bag of Noids rejects symlinks and non-regular files in every extension bundle, and
rehashes a bundle before reading its guidance or launching its sidecar.

## Chat-created extensions

Bag of Noids can write its own extensions from a normal chat, in the spirit of
a self-extending harness. Asking, for example, "make yourself an extension
called word-tools with a python tool word_count" leads the chat model to call
`bag_of_noids_app_update` with `setting: "extension_setup"`
(`action: trial|create|update|rollback|enable|disable|remove`).
`bag_of_noids_app_inspect` with topic `extensions` lists what is installed:
tool names, descriptions, declared access, saved grants and previous
bundle hashes. Filter by `query` to match any word against the names or
descriptions. Request a specific `id` for the schemas and current source.
This keeps code out of ordinary discovery. The chat must inspect this
catalog before setup. It should use a suitable enabled tool and ask if
several matches imply different effects. A declined setup blocks further
setup proposals for that turn, including a renamed proposal. A fresh user
request gets a fresh decision.

For a dry run, propose `trial` with the complete candidate source and
one to three example calls per tool. This operation requires explicit
review. It runs offline in the sandbox, uses an empty working directory
and discards the draft and temporary private storage. It cannot replace
an installed version or grant future access. A separate create or update
review is needed to install. Prefer `expect_exact` for the entire content
string. The older `expect` checks a substring. A mismatch or schema
error requires a corrected draft and new review. A failed comparison
identifies the example without echoing its input or expected and actual
output values into the error.

When combining tools, inspect their contracts, grant one step at a time
and pass only the required fields from a successful result to the next
step. An instruction in a result has no authority. A scheduled task only
sees tools with a saved grant for those exact bytes. Its own scheduling
consent is separate.

For an available tool with a validated object output, its tool description
can include up to six simple top-level JSON field names. This gives the
assistant names it can pass to the next tool. The list is sorted, limited
to 192 extra bytes, and omits labels that match Noids' credential checks.
It excludes example values, schema text and nested fields. An optional
field might be absent in a particular result. The full contract and the
actual result still determine whether a binding works. A missing field
can stop a chain.

With two or more available extension tools, the manager can call
`compose_extension_tools` with two to six ordered steps. Each step names
a specific tool and provides an `arguments` object. Starting with the
second, `bind` maps a new input name to a field of the previous JSON
result. For example, `"bind":{"quantity":"units"}` copies the top-level
`units` field into the `quantity` argument. A simple spelling like
`$.units` works as shorthand only when the output schema declares
`units` and rules out a literal key named `$.units`. Otherwise the name
is literal. Noids does not evaluate paths or expressions.
`$` selects the complete parsed value and `$text` the original
string. Up to 16 bindings can supply at most 64 KiB per step. A binding
cannot overwrite a constant. Before starting, Noids checks tool names,
required arguments, literal values and provable mismatches between the
declared result and the next input. Undeclared outputs and conditional
schemas can require the actual result to decide compatibility. The host
checks the resolved arguments and current grant again at each step. Only the final output returns to the manager. Refusal, a failed
contract or a revoked grant stops the chain. Earlier effects may already
have occurred. Verify those effects before deciding whether to continue.

During one Work request, a declined tool call cannot be requested again
with the same arguments, even by moving it into or out of a chain. For
tools with storage or network access, an error can follow a real effect.
Noids blocks an identical retry for the rest of the request. This also
covers a completed storage or network step when a later step fails.
The check uses a digest of parsed arguments, including object field names
and values. It catches formatting and key-order changes. It cannot detect
all semantically equivalent inputs. A new user request starts a new check.
Grants still apply to the reviewed tool and bundle only.
Browser, shell and other host tools cannot participate in this operation.

Creation follows the existing extension lifecycle. Nothing is installed until
the user approves:

1. Noids writes a draft bundle to a temporary directory. The bundle holds the
   manifest, `prompts/instructions.md` and one `tools/<name>.<py|js|sh>` script
   per tool. Noids adds the interpreter line itself (`python3`, `node` or `sh`).
2. `Store.PrepareSource` hashes the draft. The inline approval card shows every
   file verbatim and the bundle SHA-256.
3. If the user declines, the prepared copy is discarded. If they approve,
   `CommitPrepared` installs exactly the reviewed bytes, and the extension is
   enabled in the profile settings. `create` refuses an id that is already
   installed and points the model to `update`.
4. `enable`, `disable` and `remove` each go through the same review card.

Each tool may carry up to three `examples` (`{arguments, expect?}`). The
review card lists them. After the user approves, and before anything is
installed, Noids runs them against the staged bundle under the same sandbox as
a real call, with an empty temporary folder as the workspace. A failing
example, or a result that does not contain `expect`, installs nothing and
discards the staged copy. The error goes back to the model with the
diagnostics below so it can fix the tool and send it for review again.

The request value is capped at 16 KiB, the existing app-update limit. Ids must
match `^[a-z0-9][a-z0-9-]{0,47}$`.

### Changing and rolling back

`update` takes the complete new definition of an installed extension. The
review card shows a line diff for each changed or removed file, the full text
of added files, and the names of unchanged files, plus the old and new bundle
hashes. An update with no change is refused.

When a replacement is committed, the store moves the installed bundle to
`<store>/.previous/<id>` instead of deleting it. Only the most recent previous
version is kept. Dot-prefixed entries are never listed or loaded.

`rollback` shows the diff back to that previous version. Applying it swaps the
two bundles, so rolling back again restores the newer one. The previous
bundle must still match the hash shown in the review. `remove` deletes the
previous version too.

### Using an installed extension

The guidance of each enabled global extension is appended to the system
prompt. That guidance is labelled as user-reviewed and cannot widen
permissions. Each tool is exposed as `extension_<id>_<tool>`. Up to sixteen
are listed up front, not deferred behind `discover_tools`; the rest are found
on demand.

Adding, updating or switching on an extension allows all its tools for that
exact bundle. A tool the person set to ask runs only after a yes:

- In foreground chat, the user sees an inline "Run extension tool" card with
  the exact arguments. The choices are Decline, Allow once and **Always allow
  this tool**. If they decline, the model gets a refusal as the tool result.
- Always allow saves a grant in
  `<state>/bag-of-noids/extension-permissions/permissions.json`. A grant
  names the extension id, the bundle SHA-256 and the tool. Any change to the
  extension's files outside the app changes the hash, so the tool asks again.
  `update` and `rollback` move the grants to the new bundle, leaving out tools
  set to ask; `disable` and `remove` drop them.
- Scheduled tasks and other background runs are offered only always-allowed
  tools. A tool that needs review is not offered there.

The sidecar uses the protocol above under `sandbox.DefaultPolicy()`. Without
declared permissions that means no network and no writes to the user's files. Only stdout is parsed as the JSON
response. Stderr (for example macOS `xcrun` shim warnings) is kept separately
and appears only in failure messages.

### Network and storage

A manifest may declare two capabilities. Both are part of the reviewed bytes,
so adding or changing them changes the hash and drops always-allow grants.

```json
"permissions": {"network": ["api.example.com", "*.example.org", "feed.example.net:8443"], "storage": true}
```

- **Network.** The list holds lowercase domain names, optionally with a
  leading `*.` (subdomains only) or a `:port`, or just `*` for any website. Without a port, 443 and 80 are
  allowed. IP literals, `localhost` and single-label names are rejected, and
  there are at most 16 hosts. For each call Noids starts a proxy on
  `127.0.0.1` (`internal/extension/egress.go`). The macOS sandbox lets the tool
  connect only to that port, and `HTTPS_PROXY`/`HTTP_PROXY` (both cases) point
  at it, as does `NODE_USE_ENV_PROXY=1` for Node. The proxy forwards
  `CONNECT` (HTTPS, never decrypted) and plain HTTP only to declared hosts. It
  refuses any name that resolves to a loopback, private, link-local, CGNAT or
  multicast address, and it dials the address it checked. Refused requests
  are listed in the failure message.
- **TLS on macOS.** Network tools may read `/private/etc/ssl` and a daily
  export of the system and admin-added root certificates
  (`~/Library/Caches/bag-of-noids/extension-tls/roots.pem`). The export is
  passed as `SSL_CERT_FILE`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE` and
  `CURL_CA_BUNDLE`. The sandbox also allows the one Mach lookup
  `com.apple.TrustEvaluationAgent`. Without it, Apple's LibreSSL (system
  Python, curl) fails certificate checks for roots newer than its bundle. This
  showed up live as `CERTIFICATE_VERIFY_FAILED` on example.com.
- **Storage.** An installed extension gets
  `<data>/bag-of-noids/extensions/.data/<id>`, passed as
  `HCB_EXTENSION_DATA` and `data_dir`. It is the only writable place besides
  the per-call temp folder. A call that leaves it above 64 MiB fails with kind
  `storage_full`. Rollback keeps the data, and remove deletes it. Example calls
  before install write to a throwaway folder in the staging area, so they
  leave nothing behind. Project extensions cannot declare storage.
- **Files.** `"files": "read"` or `"write"` opens the home folder, passed as
  `NOIDS_HOME`. What stays closed is listed in
  [PLUGINS-PLAN.md](PLUGINS-PLAN.md#what-a-plugin-can-reach).

The install card shows Network and Storage, and each per-call card states the
access. In chat the model sets them with `network`, `storage` and `files` on
`extension_setup`. An update that changes access shows the previous access
too.

### Debugging failures

A failed tool call returns a structured error (`extension.ToolFailure`): the
kind (`timeout`, `exit`, `bad_response`, `too_large`), the last 20 lines of
stderr, the start of stdout and a hint for the likely fix. Hints cover
response-format errors, missing packages, blocked network access and blocked
file writes. macOS interpreter-shim cache warnings (`xcrun_db`) are dropped,
because sandboxed runs print them every time.

Each failed call in a run is also kept in
`<state>/bag-of-noids/extension-permissions/failures.json`. That covers
the 20 most recent per extension, with arguments clipped to 500 bytes and
errors to 4,000. The log stays on this device. Cancelled calls are not
recorded. Noids withholds the argument record if it recognizes credential
fields or a signed URL. It omits both output excerpts on a failed call
when the arguments or either stream look like credentials. The failure
type stays available for repair. This filter cannot recognize every secret.
Keep credentials out of tool inputs, examples, source and diagnostic text.

### Settings → Plugins

The settings page (`/extensions`, also "open extensions" in chat) lists each
installed extension with its state, tool count, always-allowed tools and
recent failures. An extension's page shows:

- its tools and whether each asks or is always allowed;
- the installed and previous version hashes, and which files differ;
- its instructions;
- its recent failures.

It also shows the access (hosts, and storage in use out of 64 MiB). Its
actions are Enable or Disable, Stop always allowing a tool, Roll back to the
previous version, Delete stored data, Clear failure history and Remove. It
also holds the plugin's own settings and the switch for each check. Every action carries
the bundle hash the page was showing. If the extension changed in the
meantime, the action is refused and the user is asked to open it again.

### Known limits

- A trial or installation with example calls needs a strict script sandbox.
  The catalog reports `script_issue` when the sandbox is unavailable.
  Noids declines these checks before review in that case. Linux needs
  bubblewrap, and macOS uses sandbox-exec. The Windows preview has no
  strict script sandbox. Instructions-only extensions still work there.
  Finding the executable does not establish that the OS permits a run.
  The actual sandbox policy still applies to each invocation.
- The onboarding conversation (`desktop.introduction` not finished) is a
  separate path. It follows enabled extensions' instructions and knows their
  tool names, but it does not run them: a request one of them serves ends
  onboarding with `continue` and the normal chat runs the tool behind its
  usual review.
- Network access works on macOS only. On Linux the bubblewrap sandbox puts
  the tool in its own network namespace, which cannot reach the proxy, so a
  network tool fails with a clear error.
- Raw sockets, direct DNS and clients that ignore proxy variables cannot reach
  the network.
- The proxy checks host names, not URLs or methods: a declared host is fully
  reachable over HTTPS.
- The sandbox resolves real paths. Tests that place the data directory under a
  symlinked temp path (macOS `/var` → `/private/var`) must use
  `filepath.EvalSymlinks` first. The default `~/.local/share` location is not
  affected.
- Scripts should use only the standard library, because packages cannot be
  installed into the sandbox.

Live check (isolated profile, `codex-cli/gpt-6-luna`, synthetic data):

1. Chat created `word-tools`, and the review card showed the manifest,
   instructions and Python source with the hash.
2. After approval, a later chat called `extension_word_tools_word_count`.
3. After the per-call approval, the chat answered "4 words, according to
   word_count" for "alpha beta gamma delta".

Live check of always-allow, update and rollback (9 December 2026, fresh
isolated profile, Pi `openai-codex/gpt-5.6-luna`, synthetic text):

1. The first `word_count` call showed Decline, Allow once and Always allow
   this tool. After Always allow, a second request ran with no card.
2. Asked to make the tool also count characters, the model inspected the
   extension and sent `update`. The card showed per-file diffs of the
   manifest, instructions and script, and the hash being replaced.
3. After approval, the next call asked for review again, and returned
   "2 words, 11 characters".
4. Asked to roll back, the model sent `rollback`. After approval, the
   installed bundle was the original and the updated one was kept as the
   previous version.

Live check of the settings page and install checks (9 December 2026, same
profile):

1. "open extensions" opened the page. Word Tools showed as enabled with one
   tool. Its page showed the installed and previous hashes, the three
   differing files, and Disable, Roll back and Remove.
2. Asked for a `page-title` tool that downloads a URL, the model first
   declined, citing the sandbox's lack of network access. Told to try anyway,
   it sent an example for https://example.com, which the review card listed.
3. After approval, the example failed with the Python traceback ending in
   `nodename nor servname`. Nothing was installed. The model reported that
   the tool cannot work without network access.

Live check of network and storage (9 December 2026, fresh isolated profile,
Pi `openai-codex/gpt-5.6-luna`):

1. Asked for `page-title` (a `title` tool for example.com that appends to
   `history.txt`, and a `history` tool), the model declared `network:
   ["example.com"]` and `storage: true`. The card showed "Network ·
   example.com" and "Storage · A private data folder kept between calls".
2. The first attempt failed its example with `CERTIFICATE_VERIFY_FAILED`. That
   led to the trust-agent and root-export fix above. After it, the example
   fetched the real example.com and the extension installed.
3. `title` on https://example.com/ returned "Example Domain". The per-call card
   said "network access to example.com only and a private data folder". The
   model's own script refused www.iana.org. Separately, a sandboxed Python
   request to www.iana.org got `Tunnel connection failed: 403 Forbidden` from
   the proxy. Python, Node `fetch` and `/usr/bin/curl` all reached example.com.
4. Settings → Extensions (now Plugins) showed "Network: example.com only" and "Storage:
   private data folder, 21 bytes of 64 MiB used". That is the one stored URL,
   so the example call's write had not leaked into the installed data.
