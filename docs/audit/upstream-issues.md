# Open upstream framework issues

Each issue names the Flame code that exists only because of the upstream gap.
When the upstream release lands, delete that code and run the named check.
Within each framework, issues are ordered by how much Flame code the change
removes. Flame does not patch Scope or rewrite its output; the fix belongs
upstream.

## Scope

### Model calls carry no effect identity or prepared context

`chat.Model.Call(ctx, request)` tells the model adapter nothing about the
Effect it settles. Runtime wraps the dispatcher to put the `EffectRequest` into
the context and reads it back in the model adapter
([attribution](../../runtime/internal/adapter/run/execution/attribution.go)).
`PrepareContext` can return only messages, so the compaction boundary, token
estimate and cleaned request travel in a side store, `requestMaterial`, which
Runtime persists next to every tree head as `PreparedRequests`
([request material](../../runtime/internal/adapter/run/execution/request_material.go),
[store](../../runtime/internal/adapter/run/execution/durability.go)). The model
adapter then ignores the request Scope passes and sends the one from that store
([model adapter](../../runtime/internal/adapter/run/execution/model.go)).

Scope should hand interaction model calls an invocation value with the Effect
ID, program and sequence, and let `PrepareContext` return an opaque host
payload with its messages. Scope commits that payload with the preparation
settlement and passes it to the dispatch. Then the log alone owns the prepared
request. Delete the context key, `requestMaterial` and the `PreparedRequests`
column, and rerun the compaction and restart recovery bootstrap tests.

### Applied steer inputs are not reported

Scope does not say which admitted Signals a model call applied. Runtime tags
each steer message with its Signal ID in `flame.execution.steer` metadata,
scans the outgoing request for the tags, records those inputs as applied, and
strips the tags before the provider sees them. It also keeps `pendingInputs`,
a mirror of the mailbox
([control](../../runtime/internal/adapter/run/execution/control.go)).

The model-call intent should list the Signal IDs whose payloads it applied.
Then the tags, the stripping and the mirror go away. Recheck the steer and
resume-while-waiting bootstrap tests.

### Safe Tools settle unclassified errors as Unknown

`tool.EffectSafe` declares that a call requests no mutation, but
`settleToolCall` ignores the Effect: any error without a `tool.Failure` in its
chain settles the call as Unknown, and Runtime must then lose the Run. Built-in
Tools and plugins therefore wrap their errors at 57 sites with
[`DefiniteToolFailure`](../../sdk/go/plugin/tool_failure.go) or
[`withDefiniteOutcome`](../../runtime/internal/adapter/toolset/bounded_read.go).

The reverse also happens. `ClassifyFailure` searches the whole chain, so a host
fault that wraps a plugin's `Failure` would reach the model as the Tool's own
result. [`hostFailure`](../../runtime/internal/adapter/run/execution/host_failure.go)
flattens host errors to strings to hide it.

Scope should settle an unclassified error from a Safe Tool as a definite
failure, and classify only the error the Tool itself returns. Then remove the
wrappers from Safe Tools and `hostFailure`, and recheck a failing read, a
failing installed read-only Tool and an MCP transport fault.

### A Tool failure has two output channels

A Tool returns `(Result, error)`. On failure Scope settles from
`Failure.Output` and ignores `Result.Output`, so the Tool projection writes the
model output into both
([Tool adapter](../../runtime/internal/adapter/run/execution/tool.go)). One
outcome value with its output and disposition would leave nothing to keep in
sync.

### Recovery cannot be validated without activating a writer

Runtime must know whether a checkpointed log restores against the current
program before it commits to recovery. Scope keeps `restore` private, so
[`validateRecovery`](../../runtime/internal/adapter/run/execution/recovery_validation.go)
builds a throwaway Runtime over a fake Store whose `Append` returns a sentinel
error when `Recover` tries to write the activation record. `Recover` also wraps
cancellation as `ErrInvalidLog`, so Runtime checks for cancellation first.

Scope should publish a read-only restore check, such as
`run.Restorable(ctx, program, log) error`, and report cancellation as
cancellation. Delete the probe Store and rerun cold and accepted recovery.

### Inspection omits facts hosts need

`TreeInspection` lists pending Effects and Waits only. About fifteen Runtime
functions therefore walk `Log.Entries` and switch on record types: the intent
and program of an Effect, the last Unknown settlement of each Effect, the
model response of a call sequence, the model call that proposed a Tool call, a
Signal's admission, and child starts and exits
([terminals](../../runtime/internal/adapter/run/execution/durable_terminals.go),
[tree](../../runtime/internal/adapter/run/execution/tree.go),
[rejected feedback](../../runtime/internal/adapter/run/execution/rejected_feedback.go),
[children](../../runtime/internal/adapter/run/execution/child_projection.go)).
Three pre-scans, `hasWaitDeclaration`, `hasDelegateExit` and
`hasUnknownSettlement`, exist only to avoid `Log.Inspect`, which replays the
tree, and
[`executionLogCache`](../../runtime/internal/adapter/run/execution/log_cache.go)
caches its result.

`interaction.HistoryProjection` has the same cost. It walks the complete Run
log for every `SettledResults`, `ToolTranscript` and `DelegateAttributions`
read. Runtime reads settled results after each tool settlement, so one long Run
does work quadratic in its log length. A CPU profile of the long-run compaction
tests (2026-12-10) spent 8.5% of samples in these walks.

Scope should extend inspection and history projection incrementally from the
last projected entry. Inspection should also carry these facts: per-process
program, retained Unknown Effects with their intents, model settlements by
sequence, and admitted Signals. Then the log folds, pre-scans and cache can be
deleted. Re-profile
`TestRuntimeCompactsDuringOneLongRunBeforeTheNextMainModelCall` afterwards.

### Tool concurrency is classified before argument rewriting

Scope classifies a call's concurrency key from its original arguments, but a
lifecycle hook may rewrite them afterwards. Runtime keeps only key-free
classifications (`keyFreeConcurrency` in the
[Tool adapter](../../runtime/internal/adapter/run/execution/tool.go)). Scope
also requires a ToolSet Revision exactly when some Tool declares a concurrency
policy, a rule Runtime reproduces by scanning the Tools
([Tool group](../../runtime/internal/adapter/run/execution/tool_group.go)).

Scope should classify the admitted invocation and either derive the Revision
or always require it.

### Deferred disclosures outlive their Tools

Scope treats every `search_tools` disclosure in a transcript as current. A
Tool removed since an earlier Run would leave the session unable to start
another, so `RebindDisclosures` rewrites every inherited disclosure against
the current deferred Tools
([manifest](../../runtime/internal/adapter/toolset/manifest.go)). Scope should
resolve disclosures against the current ToolSet and ignore names it no longer
offers.

### File tools do not report the paths they mutate

Only `ApplyPatchTool` implements `MutationPaths`. For `edit`, Runtime parses
`{"path"}` out of the raw arguments
([mutation paths](../../runtime/internal/adapter/toolset/mutation_paths.go)).
To learn which writes were acknowledged, it wraps `fs.LocalExecutor` and passes
the paths back through the context
([mutation recording](../../runtime/internal/adapter/toolset/mutation_recording.go)).

Every mutating `fs` Tool should declare its paths, and its response should
report the acknowledged paths. Then the argument parsing, the wrapper and the
context recorder go away.

### MCP calls cannot carry per-call metadata

`ToolDiscoveryConfig.RequestMeta` receives only the context and invocation.
Runtime uses a per-source pointer as a context key to pass each call's `_meta`
from the authorized executable to that callback
([MCP tools](../../runtime/internal/adapter/integration/mcp/tools.go)). The
invocation should carry request metadata.

### MCP tool titles

Installed Tools declare an MCP `title`, such as deliverables' "Create a
document", but Scope drops it on both sides. `tool.Definition` has no title,
so a Go server's `RegisterTools` cannot publish one, and `DiscoverTools`
keeps only the name, description, schemas and annotations of a remote Tool.
The transcript therefore labels a plugin call by its model name, such as
`deliverables_create`.

Scope should carry the MCP title in `tool.Definition` and through discovery.
Then Runtime can record it with the Tool reference and the transcript can show
it. Do not list a server's Tools a second time to recover the title.

### Chat codecs ignore strict decoding and declare no schema

`chat.Request`, `Message` and `Response` implement v1 `UnmarshalJSON`. They
never see json v2 options such as `RejectUnknownMembers`, and they silently
drop fields they do not know. They also declare no JSON Schema model.

Flame compensates in two places. [`scopewire`](../../sdk/go/scopewire/codec.go)
generates mirror structs from these types by reflection and decodes every value
twice, once strictly and once natively, so they can cross Frame contracts. The
[artifact importer](../../runtime/internal/delivery/artifact_decode.go)
re-encodes each message and compares canonical JSON to detect dropped fields.

Scope should implement `UnmarshalJSONFrom` honoring the caller's options and
declare the schema models of its own wire types. Then `scopewire`, its
generator and the canonical comparison can be deleted.

### Text-encoded types need a schema hook

`jsonschema` treats every `encoding.TextMarshaler` as an unknown custom
encoding, so each identifier type in Flame declares
`JSONSchemaModel() any { return "" }` or a pattern model, for example the
[Memory item ID](../../plugins/memory/internal/agentmemory/identity.go).
Text always encodes as a JSON string. Derive `type: string` for text codecs and
apply `JSONSchemaPattern` and `JSONSchemaEnum` to them.

### Model tool schemas

Scope `jsonschema` derives each Go tool schema with the root type repeated
under `$defs` as an encoded `go_…` name, and every `int64` field adds an
`allOf` range overlay. Measured on the 18 direct built-in tools (2026-12-09),
these parts were 13,340 of 24,394 schema characters, about 56%. Every model
request carries them, and the encoded names give the model nothing to read.

Scope should emit the compact model schema: an inline root, `$defs` only for
shared or recursive types under readable names, and integer bounds as plain
`minimum`/`maximum`. Flame does not rewrite Scope schemas. Re-measure the
direct tool declarations after the Scope release that changes this.

### Tool schema compilation

`tool.Definition.Validate` compiles the tool's JSON Schema each time it runs,
and `chat.Request` validation and `tool.Definition` JSON encoding and decoding
each call it. A CPU profile of Runtime's long-run compaction tests (2026-12-10)
spent 6.7% of samples in `tool.Definition.compile`, all of it recompiling
schemas that had not changed.

Scope should compile a definition's schema once, when the definition is
constructed or decoded, and reuse it. Re-profile
`TestRuntimeCompactsDuringOneLongRunBeforeTheNextMainModelCall` after the
Scope release that changes this.

### File and skill tool errors

Flame writes the descriptions of Scope's `read`, `edit`, `apply_patch`,
`list_skills`, `load_skill` and `read_skill_resource`, and of the parameters
whose Scope text misleads the model, in the
[toolset adapter](../../runtime/internal/adapter/toolset/scope_descriptions.go).
The web plugin declares its own `web_search` and `web_request` inputs for the
same reason. Errors still come from Scope v0.68.0 and start with package
prefixes, such as
`fs.edit: fs: mutation rejected without changes: old_string not found in README.md`
or `skills: skill not found: file does not exist`, ahead of the reason the
model needs.

The agent's own refusals have the same shape. Calling a deferred tool before
loading it returns `tool batch was not executed: tool "load_skill" is not
available`, without saying that `search_tools` loads it, and an invalid
argument returns the validator's trace, such as `jsonschema: instance
validation failed: jsonschema validation failed with
'urn:scope:json-schema#' - at '/result_id': 'nope' does not match pattern
'^[A-Z2-7]+$'`.

Scope should return tool errors that lead with the reason and, for an unloaded
tool, name the loader. Recheck a rejected `edit`, a missing skill, an unloaded
tool and an invalid argument after that Scope release, and drop the Flame
descriptions the new Scope copy makes unnecessary.

### Tools have no typed entry point

To run Scope's HTTP request Tool from a Frame method, the web plugin fabricates
a `chat.ToolCall`, prepares an invocation from it and decodes
`Output.Details`
([web requests](../../plugins/web/backend/http.go)). A Tool used outside a
model call should be callable with its typed input and output.

### The catalog spells unknown limits as zero

`catalog.Model.Limits` uses zero for an unknown context window or token limit,
and [`publishedTokenLimit`](../../runtime/internal/adapter/integration/model/token_limits.go)
translates it back. Optional fields would state the absence directly.

## Frame

### Plugin processes need a second wire protocol over MCP

A Flame plugin process serves model-facing MCP Tools and Frame methods on one
channel. `framemcp` binds only standard Tools, text resources and prompts, and
leaves application methods to a custom `process.Protocol`. Flame therefore keeps
its own protocol on top of the MCP session. It defines describe, validate,
setup, activate, invoke and receipt methods, stream grants, and host callbacks
through loopback HTTP listeners with bearer credentials. The protocol is written
twice, in [Go](../../sdk/go/plugin/mcp) (about 3,300 lines) and in
[TypeScript](../../sdk/typescript/backend/src/mcp) (about 1,550 lines).
`ProtocolJSON` projects constants and test vectors between them.

Frame's process wire already has preparation, activation, calls in either
direction, chunked streams and command IDs in both SDKs. Frame should carry
that protocol on the MCP session it already admits, so one process serves MCP
Tools and Frame exports, and reverse calls need no HTTP listener or
credential. Then most of both Flame packages and the callback listeners can be
deleted.

### A request must fit one process frame

A process call travels in one newline-delimited frame bounded by
`process.MaxFrameBytes()`. A long model context or an image can exceed it. So
before every provider request, Runtime encodes the complete chat request. It
then builds a throwaway JSON-RPC envelope with a dummy callback grant and a
`MinInt64` ID, and measures the result against the bound. It also mints a
`uuid.Max` invocation ID so the estimate matches the real call
([`ProcessRequestFrameBytes`](../../sdk/go/plugin/mcp/frame.go),
[provider calls](../../runtime/internal/adapter/integration/pluginservices/model_provider_calls.go)).
A request that does not fit is refused, and every request pays an extra full
encode.

Frame should chunk call inputs as it already chunks outputs, or at least own
the size check for its own encoding.

### Installation transitions take no per-call input

Frame calls the owner's installation projection with only the
`InstallationChange`. Flame passes three values through context keys:

- the admitted release declaration (`installationReleaseKey`);
- a precondition that must run in the same transaction
  (`installationPreparationKey`);
- the commit work (`installationCommitKey`).

They are set in
[installation lifecycle](../../runtime/internal/application/integration/plugins/installation_lifecycle.go)
and read in the
[persistence projection](../../runtime/internal/adapter/persistence/framework.go).

`Host.Install` and the other transitions should accept a typed argument that
the Host hands to the projection inside its transaction.

### Native definitions are identified by handle

Frame identifies a native setup callback by the `*framehost.Plugin` handle of
its original definition, including while an earlier installation drains. Flame
therefore keeps a digest-to-handle registry for the life of the Host
([framework definitions](../../runtime/internal/application/integration/plugins/framework_definitions.go)).
Frame should key native definitions by digest and accept repeated registration
of the same definition.

### Frame pins an untagged Scope jsonschema

Frame v0.12.0 requires `scope/jsonschema v0.0.0-20261203154604-003fc1227a3f`
and `go-sdk v1.9.1-scope.1`. Flame resolves `v0.68.0` and a later fork
revision, so Frame's schema tests ran against a different derivation than the
one Flame executes. Frame should require released Scope tags and be released
again when the schema derivation changes.

### Browser component mounting

Frame evaluates a component module from bytes as a data URL, so Flame decodes
base64 into a `Uint8Array` and Frame encodes it again
([component modules](../../apps/web/src/features/plugins/adapters/componentModules.ts)).
When a mount fails, Frame's separate React root removes the focused node before
it reports the failure, and Flame restores focus itself
([native mount](../../apps/web/src/features/plugins/adapters/NativeComponentMount.tsx)).
Frame should accept a Blob source and report a failure before unmounting.

## Dougong

### Contributions hide their key and contributor

A contribution view yields only values, and every contribution needs a key.
Flame wraps extension points and contributions to work around this:

- a keying policy per point, with minted keys for multi points;
- an envelope `{key, plugin, item}` that records the contributor;
- key normalization, lookup by key or owner, and a registry that rejects
  duplicate point IDs.

The wrappers are
[contracts](../../apps/web/src/extensions/contracts.ts),
[contribution scope](../../apps/web/src/extensions/contributionScope.ts) and
[selectors](../../apps/web/src/extensions/selectors/extensions.ts). The kernel
also deduplicates single points by key a second time and sorts by
`item.order`
([kernel](../../apps/web/src/extensions/kernel.ts)).

Dougong should expose each entry's key and contributing plugin, accept keyless
contributions, and let a point declare its key policy and order. The kernel's
module-level Host, publisher and per-point views would also shrink to a React
binding such as `useContributions(host, point)`.

## SSE

### No strict UTF-8 decoding

The reader follows the web standard and replaces malformed UTF-8 with U+FFFD.
Runtime JSON must stay exact, so the Go client wraps the response body in
`x/text`'s UTF-8 validator
([client](../../sdk/go/client/client_rpc.go)). The plugin host stream reader
does not, so a malformed byte becomes U+FFFD inside JSON without an error
([streams](../../sdk/go/plugin/mcp/stream.go)).

The reader should offer a strict mode that returns an error. Both paths then use
it, and the `x/text` wrapper goes away.

## ACP

### Prompt cancellation does not say why

The SDK cancels a prompt's context in the same way for `session/cancel` and for
a lost connection. The CLI agent wraps the transport and connection to learn
that the editor detached
([ACP agent](../../apps/cli/internal/delivery/acp/agent.go)). The cancellation
cause should distinguish the two.

### Cancel can overtake its prompt

A client may send `session/cancel` before the prompt has been written. The ACP
plugin wraps the connection's `Write`, decodes every outgoing `session/prompt`,
and opens cancellation only after it is written
([transport](../../plugins/acp/backend/transport.go)). The SDK should order a
concurrent cancel after its prompt.

## Oolong

### Completion does not own its candidate producer

Accepting a candidate closes the list, but the application must cancel its own
asynchronous lookup and reset its gate, or an older result reopens the accepted
token ([composer completion](../../apps/cli/internal/delivery/terminal/composer_completion.go)).
Completion should take a cancelable candidate source bound to the token it
completes.

### Modal stacks cannot pass a key through

A modal stack consumes every key, so the application special-cases the cancel
action before the modal sees it
([input](../../apps/cli/internal/delivery/terminal/input.go)). A modal should
declare the actions it passes through.

## MCP Go SDK fork

Scope, Frame and Flame use `Tangerg/go-sdk`, upstream
`modelcontextprotocol/go-sdk` with local patches. The latest decode submitted
elicitation content as an object, keep exact form values and numeric bounds,
and keep the received `CallToolResult` for clients. Earlier patches cover
metadata encoding, schema number precision, frame budgets and cancellation
across shutdown. Propose each remaining patch upstream, then return to the
released SDK.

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
