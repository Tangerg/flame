# Upstream framework issues

Scope, Frame, Dougong, SSE, ACP and Oolong are neutral libraries; Flame is one
application built on them. A Flame workaround points to an upstream defect only
when the missing piece is a fact the library already owns, a capability every
consumer of that contract needs, or a contract the library breaks. Policy that
depends on Flame's product stays in Flame even when it costs code: what the
model sees, how plugins override each other, which keys bypass a modal, how
history crosses Runs.

Each upstream issue names the Flame code that exists only because of it. When
the upstream release lands, delete that code and run the named check. Flame does
not patch Scope or rewrite its output. Integration code that is Flame's to fix,
and integration code that looks like a workaround but is application policy, are
listed after the upstream issues so they are not raised again.

## Resolved upstream

The 2026-12-10 releases close every upstream issue this audit raised: Scope
v0.69.0, Frame v0.13.0, Dougong v0.19.0, ACP v0.6.0 and the `Tangerg/go-sdk`
fork v1.9.1-scope.2. Breaking changes replaced the faulty contracts; no
compatibility path remains.

### Deleted from Flame

- **Prepared requests.** `PrepareContext` now returns `PreparedContext`: the
  retained messages, the request the call sends and an opaque annotation that
  `ModelCallIntent` exposes with the applied steer Signal IDs. The model adapter
  sends the committed request and reads the token estimate and compaction
  boundary from the annotation. `requestMaterial`, the `prepared_requests`
  columns, the steer metadata tags, `captureAppliedInputs` and
  `withoutExecutionMetadata` are gone. The dispatcher still passes its
  `EffectRequest` to the model adapter, because a Scope model is not told which
  Effect it serves and the adapter attributes the physical call.
- **Recovery probe.** `Runtime.Restorable` checks a checkpointed tree without
  activating a writer; the throwaway Runtime and probe Store are gone.
- **Chat wire mirrors.** Scope's chat and Tool types decode with the caller's
  options and declare their schemas, and Frame's value profile admits floats,
  byte strings, `time.Time` and `jsonschema.Schema`. `scopewire`, its generator,
  the plugin codec bridges and the artifact importer's canonical comparison are
  gone. The earlier diagnosis blamed only Scope's codecs; Frame's refusal of
  floats, byte strings and custom codecs and Scope's nullable byte-slice schema
  were the other blockers.
- **Frame-fit measurement.** The process wire admits frames up to 64 MiB and the
  host chooses its budget; Flame grants the full profile. Frame refuses an
  outbound request above the budget before writing it, with an error wrapping
  `mcp.ErrNotSent`, and the session continues. Provider calls classify that
  refusal as not executed. `ProcessRequestFrameBytes` and the request-fit checks
  in provider calls, compaction and model selection are gone.
- **Installation context keys.** `InstallationConfig.Intent`, the intent
  arguments of `Uninstall`, `Enable`, `Disable` and `Replace`, and
  `InstallationChange.Intent` carry `plugins.InstallationIntent` into the owner
  projection's transaction.
- **ACP transport wrappers.** The CLI agent reads why a prompt's context ended
  from `context.Cause` and detaches from the Run instead of cancelling it only
  for `acp.ErrConnectionClosed`; the plugin marks a turn cancellable when `ClientSession.Prompt` returns its
  `PromptTurn`. Neither wraps its transport any more.
- **Mutation paths.** Scope's `write`, `edit` and `apply_patch` report their
  paths through `fs.MutationPathReporter`; the `path` argument fallback and
  Flame's copy of the interface are gone. Approval classification now finds the
  reporter through the Tool's decorators, and the read lock decodes its own
  request.
- **Web requests.** The web plugin calls `httpreq.Client.Do` and refuses only
  requests that match `httpreq.ErrNotSent`; any other failure stays unconfirmed.
  It returns `httpreq.Response` instead of a mirrored wire type.
- **Timestamps.** Contracts carry `time.Time`; `instant.Timestamp`, the
  skill-learning archive projection and the `format=date-time` tags are gone.
- **Codec projections.** Frame admits a text codec as a string without a
  declared model. `ServerName` no longer declares one, and the file-watch
  projections that restated `Capture`, `Header` and `Event` with string
  identifiers and the knowledge base's float codec are gone.
- **Definition copies.** `tool.Definition` holds compiled, immutable schemas, so
  the `Clone` loops and per-request recompilation are gone. Its root is inline
  and shared definitions carry readable names.

### Flame migration still owed

Upstream already provides each of these; Flame has not moved yet.

- Replace `executionLogCache` and the `hasWaitDeclaration`, `hasDelegateExit`
  and `hasUnknownSettlement` pre-scans with `run.Fold`, and
  `retainedUnknownEffects` with the reaped Unknown Effects Scope reports.
  Re-profile `TestRuntimeCompactsDuringOneLongRunBeforeTheNextMainModelCall`.
- Replace `toolProposalSource` with `HistoryProjection.ToolAttribution`. The cold
  recovery planner reads it before any program is compiled, so it needs the
  compiled projection first.
- Delete `withDefiniteOutcome` after rechecking a missing file, a rejected
  `edit`, a missing skill, an unloaded Tool and an invalid argument. Scope's
  `read`, `grep` and `glob` already classify their failures, but
  `withReadTracking` still returns plain errors (a path outside the root, a file
  that changed while it was read); classify those as definite first.
- Move the web extension kernel to Dougong 0.19 once it is on npm, and read
  `installation`, `key` and `value` from `RetainedContribution` instead of the
  `{key, plugin, item}` envelope
  ([contracts](../../apps/web/src/extensions/contracts.ts)).
- Record installed Tool titles from `tool.Definition.Title`.

## Still open upstream

### MCP Go SDK fork

Scope, Frame and Flame use `Tangerg/go-sdk`, upstream
`modelcontextprotocol/go-sdk` with local patches: elicitation content, exact form
values and numeric bounds, the received `CallToolResult`, metadata encoding,
schema number precision, frame budgets, cancellation across shutdown and the
exported `jsonrpc.ErrRejected`. The upstream project is third party; propose
each patch there, then return to the released SDK.

## Flame-side fixes

### First-party plugins run a second protocol over MCP

Frame keeps its MCP profiles to standard Tools, text resources and prompts, and
documents custom methods, callbacks, receipts and streams over MCP as
application policy. That boundary is right for a neutral framework. Flame chose
MCP as the process protocol for its own plugins and therefore rebuilt, on top of
MCP, what Frame's process wire already provides: describe, setup, activation,
calls in both directions and streamed results. It is written twice, in
[Go](../../sdk/go/plugin/mcp) (about 3,300 lines) and in
[TypeScript](../../sdk/typescript/backend/src/mcp) (about 1,550 lines), with
loopback HTTP callbacks, bearer credentials and `ProtocolJSON` parity.

Running first-party plugins on Frame's process wire, publishing their model
Tools as Frame exports that Runtime adapts to Scope Tools, and keeping MCP for
third-party servers would delete most of both packages. This migrates every
plugin. Decide it after checking that no first-party plugin must also serve
other MCP hosts. The process wire now admits the same 64 MiB frames as MCP.

### Tool failures write their output twice

When a Tool fails, the Tool adapter rebuilds the `tool.Failure` with the
projected output and also returns that output in `Result.Output`
([Tool adapter](../../runtime/internal/adapter/run/execution/tool.go)). Scope,
like any Go `(value, error)` API, ignores the value on error. Return a zero
`Result` with the Failure.

### The plugin stream accepts malformed UTF-8

The Go client wraps SSE bodies in `x/text`'s UTF-8 validator before the reader
([client](../../sdk/go/client/client_rpc.go)), because the SSE standard replaces
malformed bytes with U+FFFD. The plugin host stream reader does not
([streams](../../sdk/go/plugin/mcp/stream.go)), so a malformed byte becomes
U+FFFD inside JSON without an error. Validate both paths the same way.

## Application policy, not upstream issues

- **Failure classification in Flame's own Tools.** `DefiniteToolFailure` in
  shell, plan, memory and other Tools declares that a call failed before any
  effect. Only the Tool knows that, and Scope correctly requires it for non-Safe
  Tools.
- **`hostFailure`.** Host admission faults must stay Unknown. Scope finds a
  `tool.Failure` anywhere in the error chain, as `errors.As` would, so Flame's
  boundary flattens host errors
  ([host failure](../../runtime/internal/adapter/run/execution/host_failure.go)).
- **`RebindDisclosures`.** Flame carries a transcript into later Runs whose
  Tools may differ. The host that reuses history adapts it, using Scope's own
  discovery projection
  ([manifest](../../runtime/internal/adapter/toolset/manifest.go)).
- **`keyFreeConcurrency` and the ToolSet Revision.** Flame's lifecycle hooks
  rewrite arguments inside the Tool call, after Scope schedules it, so only
  key-free concurrency is safe. Scope rejects a Revision that identifies no
  policy by design
  ([Tool group](../../runtime/internal/adapter/run/execution/tool_group.go)).
- **MCP request metadata from the context.** Per-call metadata is
  request-scoped, the channel `RequestMetaFunc` documents
  ([MCP tools](../../runtime/internal/adapter/integration/mcp/tools.go)).
- **The native definition registry.** Go setup callbacks have no value identity,
  so Frame identifies a definition by handle; defining each release once is how
  a host meets that contract
  ([framework definitions](../../runtime/internal/application/integration/plugins/framework_definitions.go)).
- **Component modules as base64.** Flame's JSON resource wire carries module
  bytes as base64; Frame's byte input is neutral
  ([component modules](../../apps/web/src/features/plugins/adapters/componentModules.ts)).
- **Extension point keying, ordering and naming.** Single and multi points, key
  normalization, `order`, the override among plugins and unique point IDs are
  Flame's plugin policy
  ([selectors](../../apps/web/src/extensions/selectors/extensions.ts)).
- **Oolong completion and modal keys.** Oolong documents that the application
  supplies candidates and implements acceptance, so retiring its own lookup is
  the application's job
  ([composer completion](../../apps/cli/internal/delivery/terminal/composer_completion.go)).
  Letting the cancel action resolve a blocking interrupt above a modal is
  product key routing ([input](../../apps/cli/internal/delivery/terminal/input.go)).
- **SSE replacement characters.** The SSE standard requires them, and composing
  an `io.Reader` validator is the idiomatic way to be stricter.
- **Zero catalog limits.** Zero is never a real context window or token limit,
  so it is unambiguous; publishing optional fields is Flame's wire choice
  ([token limits](../../runtime/internal/adapter/integration/model/token_limits.go)).

### Focus after a failed component mount

React removes a failed tree before any callback in any root can run, so Frame
cannot report the failure first, and where focus goes next is the
application's choice. Flame keeps restoring focus in
[native mount](../../apps/web/src/features/plugins/adapters/NativeComponentMount.tsx).

## Third-party

### A2UI parser dependency

The locked `@a2ui/react` and `@a2ui/web_core` 0.17.0 packages still resolve
`zod@3.25.76`. A2UI needs to move its parser and React peer dependency to
a release covered by the fix for [GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5).

Retest the installed GenUI catalog and bounded document admission when that
dependency advances. Until then, Flame bounds input bytes, JSON nodes, and
depth at the [GenUI document boundary](../../plugins/genui/contracts/document.ts).

### TanStack Hotkeys recording guard

The [recording guard](https://github.com/TanStack/hotkeys/blob/main/packages/hotkeys/src/_recording-guard.ts)
keeps a captured key pending if WebKit drops its release. A new press of the
same shortcut can then be ignored after recording ends. The
[Web build](../../apps/web/vite.config.ts) clears that pending entry on a new
non-repeating keydown and preserves the guard for repeats.

Remove the transform when the selected release handles that press itself.
Verify in the packaged macOS app by recording Command+K, canceling its
reassignment, and immediately pressing Command+K to open session search.
