# Open upstream framework issues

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

## Upstream issues

### Scope

#### A preparation cannot settle the request the model receives

`ContextPreparer.PrepareContext` returns only the retained messages, and the
model call sends Scope's request built from them. Flame's request also carries
call-only context after those messages (session state, the deferred Tool
catalog and plugin-provided context) and the input transformations of model
input plugins. None of it belongs in the retained history, but recovery must
resend exactly what was sent.

Flame therefore keeps the sent request in a side store, `requestMaterial`, with
its token estimate and compaction boundary, and persists it next to every tree
head as `PreparedRequests`
([request material](../../runtime/internal/adapter/run/execution/request_material.go),
[context preparer](../../runtime/internal/adapter/run/execution/context_reducer.go)).
A dispatcher wrapper puts the `EffectRequest` into the context so the model
adapter can find that request, and the adapter ignores the one Scope passes
([attribution](../../runtime/internal/adapter/run/execution/attribution.go),
[model adapter](../../runtime/internal/adapter/run/execution/model.go)). The log
and the side store both own "what this call sent".

Retained context and the sent request differ in any agent that injects
per-call context, so this is not Flame policy. A preparation should settle both
the retained messages and the request the call sends, plus an opaque host
payload, and the model call should send the committed request. Then delete
`requestMaterial`, `PreparedRequests` and the context key, move the remaining
model-call bookkeeping into the dispatcher wrapper, and rerun the compaction and
restart recovery bootstrap tests.

#### Model call intents hide the steering they applied

Scope records which steer Signals a model call applied, as
`applied_steer_signal_ids` in the committed model-call payload, but
`interaction.ModelCallIntent` exposes only the sequence and request. Flame
therefore tags each steer message with its Signal ID in `flame.execution.steer`
metadata, scans the outgoing request for the tags, and strips them before the
provider sees them
([control](../../runtime/internal/adapter/run/execution/control.go)). The tags
are also why the model adapter cannot send Scope's request unchanged.

Expose the applied Signal IDs on `ModelCallIntent`. Then delete the tags,
`captureAppliedInputs` and `withoutExecutionMetadata`, and recheck the steer and
resume-while-waiting bootstrap tests.

#### Log projections replay the whole history and omit owned facts

`interaction.HistoryProjection` walks the complete Run log for every
`SettledResults`, `ToolTranscript` and `DelegateAttributions` read, and
`Log.Inspect` replays the tree from its base each time. Runtime reads settled
results after each Tool settlement, so a long Run costs time quadratic in its
log. A CPU profile of the long-run compaction tests (2026-12-10) spent 8.5% of
samples in these walks. Runtime avoids `Inspect` with three pre-scans,
`hasWaitDeclaration`, `hasDelegateExit` and `hasUnknownSettlement`, and caches
it in [`executionLogCache`](../../runtime/internal/adapter/run/execution/log_cache.go).

Some facts Scope decides are also missing from its projections, so Runtime
re-derives them from raw records:

- which model call, and which part of its response, proposed a Tool call
  (`toolProposalSource` in
  [attribution](../../runtime/internal/adapter/run/execution/attribution.go));
- the Unknown Effects a finished process leaves, with their intents and
  programs (`retainedUnknownEffects` in
  [terminals](../../runtime/internal/adapter/run/execution/durable_terminals.go)).

Flame's own read models also fold `Log.Entries`, for example child publication
and rejected feedback. That is ordinary projection of a public log and stays.

Scope should extend inspection and history projection incrementally from the
last projected entry, carry a Tool invocation's proposing call, and report the
unresolved Effects of a terminated process. Then delete the pre-scans, the cache
and the two folds, and re-profile
`TestRuntimeCompactsDuringOneLongRunBeforeTheNextMainModelCall`.

#### Recovery cannot be checked without activating a writer

Before it offers to resume a waiting Run, Runtime must know whether the
checkpointed log restores against the current program. Activating a writer to
find out would fence the current one. Scope keeps `restore` private, so
[`validateRecovery`](../../runtime/internal/adapter/run/execution/recovery_validation.go)
builds a throwaway Runtime over a fake Store whose `Append` returns a sentinel
error when `Recover` writes the activation record. `Recover` also wraps
cancellation as `ErrInvalidLog`, so Runtime checks for cancellation first.

Scope should publish a read-only check, such as
`run.Restorable(ctx, program, log) error`, and report cancellation as
cancellation. Delete the probe Store and rerun cold and accepted recovery.

#### Chat codecs ignore json v2 options and declare no schema

`chat.Request`, `Message` and `Response` implement only v1 `UnmarshalJSON`, so
they never see options such as `RejectUnknownMembers` and silently drop unknown
fields. Their custom codecs also stop `jsonschema` from deriving a schema, and
they declare none. Both are Scope's own wire types failing Scope's own schema
and decoding rules.

[`scopewire`](../../sdk/go/scopewire/codec.go) generates mirror structs and
decodes every value twice, once strictly and once natively, so these types can
cross Frame contracts. The
[artifact importer](../../runtime/internal/delivery/artifact_decode.go)
re-encodes each message and compares canonical JSON to detect dropped fields.

Scope should implement `UnmarshalJSONFrom` honoring the caller's options and
declare the schema models of its wire types. Then delete `scopewire`, its
generator and the canonical comparison.

#### Text-encoded types need a schema hook

`jsonschema` treats every `encoding.TextMarshaler` as an unknown custom
encoding, so each identifier type in Flame declares
`JSONSchemaModel() any { return "" }` or a pattern model, for example the
[Memory item ID](../../plugins/memory/internal/agentmemory/identity.go). Text
always encodes as a JSON string. Derive `type: string` for text codecs and apply
`JSONSchemaPattern` and `JSONSchemaEnum` to them.

#### Built-in Tools hide expected failures from the model

The framework rule is sound: `tool.Binding` settles an unclassified error from
a Safe Tool as a definite failure, with the output `tool "read" failed`, so a
raw error never reaches the model by accident. Scope's own `read`, `grep` and
`glob` Tools, however, return expected failures such as a missing file
unclassified, so the model sees only that generic text. Flame wraps these Tools
and the skill Tools in `withDefiniteOutcome` to restore the reason
([bounded read](../../runtime/internal/adapter/toolset/bounded_read.go)).

Errors Scope does classify start with package prefixes ahead of the reason,
such as
`fs.edit: fs: mutation rejected without changes: old_string not found in README.md`
or `skills: skill not found: file does not exist`. The agent's own refusals have
the same shape. Calling a deferred Tool before loading it returns
`tool batch was not executed: tool "load_skill" is not available` without
naming `search_tools`, and an invalid argument returns the validator's trace,
such as `jsonschema: instance validation failed: jsonschema validation failed
with 'urn:scope:json-schema#' - at '/result_id': 'nope' does not match pattern
'^[A-Z2-7]+$'`.

Scope's Tools should classify their expected failures with output that leads
with the reason, and the agent's refusals should name the loader or the
offending field. Then delete `withDefiniteOutcome`, and recheck a missing file,
a rejected `edit`, a missing skill, an unloaded Tool and an invalid argument.
Flame's rewritten Tool descriptions in
[scope_descriptions.go](../../runtime/internal/adapter/toolset/scope_descriptions.go)
are product copy and stay unless Scope's text makes them redundant.

#### Model tool schemas

Scope `jsonschema` derives each Go Tool schema with the root type repeated under
`$defs` as an encoded `go_…` name, and every `int64` field adds an `allOf`
range overlay. Measured on the 18 direct built-in Tools (2026-12-09), these
parts were 13,340 of 24,394 schema characters, about 56%. Every model request
carries them, and the encoded names give the model nothing to read.

Scope should emit the compact model schema: an inline root, `$defs` only for
shared or recursive types under readable names, and integer bounds as plain
`minimum`/`maximum`. Re-measure the direct Tool declarations after that
release.

#### Tool schema compilation

`tool.Definition.Validate` compiles the Tool's JSON Schema each time it runs,
and `chat.Request` validation and `tool.Definition` JSON encoding and decoding
each call it. A CPU profile of the long-run compaction tests (2026-12-10) spent
6.7% of samples in `tool.Definition.compile`, all of it recompiling unchanged
schemas. Scope should compile a definition's schema once, when the definition is
constructed or decoded. Re-profile
`TestRuntimeCompactsDuringOneLongRunBeforeTheNextMainModelCall` afterwards.

#### MCP tool titles

Installed Tools declare an MCP `title`, such as deliverables' "Create a
document", but Scope drops it on both sides. `tool.Definition` has no title, so
a Go server's `RegisterTools` cannot publish one, and `DiscoverTools` keeps only
the name, description, schemas and annotations of a remote Tool. The transcript
therefore labels a plugin call by its model name, such as
`deliverables_create`. Scope should carry the title in `tool.Definition` and
through discovery; Runtime can then record it with the Tool reference. Do not
list a server's Tools a second time to recover it.

#### Edit does not declare its mutation paths

`fs.ApplyPatchTool` exposes `MutationPaths` for hosts that lock or watch files;
`EditTool` does not, and the interface is not exported. Runtime declares
`FileMutationReporter` itself and parses `{"path"}` out of `edit` arguments
([mutation paths](../../runtime/internal/adapter/toolset/mutation_paths.go)).
Every mutating `fs` Tool should implement one exported interface. Then delete
the argument parsing. Recording acknowledged writes by decorating
`fs.LocalExecutor`
([mutation recording](../../runtime/internal/adapter/toolset/mutation_recording.go))
uses the executor's intended extension point and stays.

#### The HTTP client does not say whether it sent a request

`httpreq.Client.Do` is the typed entry point behind the `http_request` Tool,
but it marks requests refused before sending with an unexported
`admissionError`. Only the Tool can turn that into a definite outcome. The web
plugin therefore fabricates a `chat.ToolCall`, prepares an invocation and
decodes `Output.Details` to serve a typed Frame method
([web requests](../../plugins/web/backend/http.go)). `Client.Do` should report
"not sent" with an exported error. Then the plugin calls the client directly.

### Frame

#### Call inputs cannot exceed one frame

The process wire bounds every frame to 1 MiB (`maxFrameBytes` in `wire.json`),
and only results stream. A long model context or one image exceeds that. The MCP
transport Flame uses has the same bound. So before every provider request,
Runtime encodes the complete chat request, wraps it in a throwaway JSON-RPC
envelope with a dummy callback grant and a `MinInt64` ID, and measures it, to
refuse an oversized call as not executed
([`ProcessRequestFrameBytes`](../../sdk/go/plugin/mcp/frame.go),
[provider calls](../../runtime/internal/adapter/integration/pluginservices/model_provider_calls.go)).
Every request pays an extra full encode, and long contexts cannot reach a
provider plugin at all.

Frame should stream call inputs as it streams results. Until then, the sending
side should refuse an oversized call as not dispatched, so callers need not
re-encode to measure.

#### Installation transitions cannot join the owner's transaction

Frame calls the owner's installation projection with only the
`InstallationChange`. Flame must store the admitted release declaration, check a
precondition and run its own writes in that same transaction, so it passes three
values through context keys (`installationReleaseKey`,
`installationPreparationKey`, `installationCommitKey`), set in
[installation lifecycle](../../runtime/internal/application/integration/plugins/installation_lifecycle.go)
and read in the
[persistence projection](../../runtime/internal/adapter/persistence/framework.go).
Any owner that persists its own state with an installation has this need.
`Host.Install` and the other transitions should accept an owner value that the
Host hands to the projection inside its transaction.

#### Frame pins an untagged Scope jsonschema

Frame v0.12.0 requires `scope/jsonschema v0.0.0-20261203154604-003fc1227a3f`
and `go-sdk v1.9.1-scope.1`. Flame resolves `v0.68.0` and a later fork
revision, so Frame's schema tests ran against a different derivation than the
one Flame executes. Frame should require released Scope tags and be released
again when the schema derivation changes.

#### A failed component mount drops focus

When a native component mount fails, Frame's separate React root removes the
focused node before it reports the failure, and Flame restores focus itself
([native mount](../../apps/web/src/features/plugins/adapters/NativeComponentMount.tsx)).
Frame should report the failure before it unmounts.

### Dougong

#### Contribution entries hide their installation and key

Dougong identifies each contribution by its installation and key, but exposes
the pair only as an escaped `installation/key` string. Flame repeats both in
every value as an envelope `{key, plugin, item}`
([contracts](../../apps/web/src/extensions/contracts.ts),
[contribution scope](../../apps/web/src/extensions/contributionScope.ts)).
Contribution views should yield each entry's installation and key as fields.
Then the envelope shrinks to the item.

A React binding, such as `useContributions(host, point)`, would also replace
the module-level Host and view cache in the
[kernel](../../apps/web/src/extensions/kernel.ts). That glue is ordinary, so the
binding is a convenience rather than a defect.

### ACP

#### Prompt cancellation does not say why

The agent side cancels a prompt's context the same way for `session/cancel` and
for a lost connection. The CLI agent therefore runs each turn on its own
context and wraps the transport to learn when the editor detached
([ACP agent](../../apps/cli/internal/delivery/acp/agent.go)). The SDK should
cancel with a cause that distinguishes the two; the wrapper and the detached
turn context then go away.

#### A blocking Prompt cannot report that its turn started

`ClientSession.Cancel` already waits until an in-flight prompt is on the wire.
But `Prompt` blocks until the turn ends, so a client cancelling concurrently
cannot tell whether the SDK has registered the turn yet; an early cancel finds
none and the prompt then runs uncancelled. The ACP plugin wraps the connection's
`Write`, decodes every outgoing `session/prompt`, and releases cancellation only
after it is written
([transport](../../plugins/acp/backend/transport.go),
[turns](../../plugins/acp/backend/turns.go)). The SDK should let a caller start
a prompt and observe that it was sent, for example with a prompt handle.

### MCP Go SDK fork

Scope, Frame and Flame use `Tangerg/go-sdk`, upstream
`modelcontextprotocol/go-sdk` with local patches. The latest decode submitted
elicitation content as an object, keep exact form values and numeric bounds,
and keep the received `CallToolResult` for clients. Earlier patches cover
metadata encoding, schema number precision, frame budgets and cancellation
across shutdown. Propose each remaining patch upstream, then return to the
released SDK.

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
other MCP hosts, and after Frame can stream call inputs, since the process wire
has the same 1 MiB bound.

### Steer delivery re-verifies Scope's duplicate contract

`DeliverSignals` returns false with a nil error only when every Signal was
already admitted with the same payload, and `ErrSignalConflict` otherwise.
`deliverSteer` still folds the committed log with `exactSignalAdmission` before
delivering and again after a duplicate
([steer admission](../../runtime/internal/adapter/run/execution/steer_admission.go)).
Rely on the result and delete both folds.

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
