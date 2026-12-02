# Flame Runtime architecture

Flame Runtime is the product backend and authority for durable execution facts. Installed providers own their authored workflow decisions and feature semantics. Runtime captures their exact source and commits accepted decisions through the same semantic endpoint. Its center is the user-visible `Run`.

## Product model

Runtime owns Session, Run, Segment, Item, Interrupt, execution, persistence, recovery, provider/model selection, and compaction. Workflow providers decide Goal transitions and author Plan versions; Runtime validates and commits each captured decision against its original incarnation or version. Protocol objects, storage records, streams, and client caches encode or project those facts without advancing them independently.

The main aggregate relationships are:

- A Session owns the durable workspace and selection context for Runs, and its membership in at most one Project.
- A Project groups continuing work independently of any directory. It owns its name, instructions and archive state; each Run captures its Session's Project with the workspace when a Segment opens. See [Project ownership](../../docs/decisions/project-ownership.md).
- A Run owns one logical execution lifecycle.
- A Segment is one active interval of a Run; interruption and resume create another Segment without creating another logical Run.
- Items are durable observable history. Streaming deltas are replaceable previews.
- Goal and Plan envelopes retain their exact author, incarnation or version, and committed content. Their providers own workflow decisions; Runtime owns receipt, accounting, permission, and commit guarantees.

An aggregate validates its complete initial state, keeps mutable representation private, and exposes intention-revealing queries and legal transitions. Application code coordinates aggregates instead of reproducing their rules with switches over exported fields. Wire payloads, storage records, configuration values, provider messages, and read projections remain strict data because they translate facts rather than own them.

A Goal outcome report requires the immutable Goal incarnation that admitted its Run. Application validates that origin before loading or changing the current Goal; a superseded Run cannot complete its replacement.

## Dependency direction

| Ring        | Responsibility                                                                  |
| ----------- | ------------------------------------------------------------------------------- |
| Domain      | Aggregates, values, invariants, legal transitions, and pure policy              |
| Application | Use-case ordering, transactions, workflow lifetime, and consumer-owned ports    |
| Adapter     | Translation to Scope, providers, MCP, persistence, and other external systems   |
| Infra       | Filesystem, Git, process, LSP, telemetry, and other technical mechanisms        |
| Delivery    | Binding-neutral endpoint, dispatch, HTTP/SSE transport, and protocol projection |
| Bootstrap   | Concrete construction, ownership transfer, startup, recovery, and shutdown      |

Domain does not depend on Application or outer rings. Application depends on Domain and declares narrow interfaces for effects it consumes. Adapters and Infra satisfy those interfaces. Delivery invokes Application through one endpoint. Bootstrap is the only concrete composition root.

Vendor SDK types do not cross their provider adapter. Released Scope core values supply the shared model and Tool vocabulary. Runtime Protocol types do not enter Domain or Application. Persistence records are decoded into valid Domain values before use.

## Package organization

Packages follow the responsibility that changes, with a sparse `ring/context/package`
shape where a context has several peers. A namespace adds no facade or service
locator. Cohesive workflows keep responsibility-named files together; an operation
name alone does not justify a package.

The executable owns static Web serving and telemetry setup. Bootstrap owns the
physical data-directory lease and shutdown sequence. Workspace isolation remains
with the workspace adapter. Interrupt identity and decisions belong to `domain/run`;
Session-retained Tool result blobs belong to `domain/run/transcript`.

Run commit, checkpoint-build, executor-member and logical invocation identities
belong to `application/agent/runs`. A logical model or Tool invocation is distinct
from Scope's Effect identity. Physical provider-call identity belongs to
`domain/modelref`; Delivery owns its process instance identity. These Host-only
identities are not public SDK contracts.

`application/operation` owns replay admission, the durable replay-store port,
retention, namespace grammar and receipt settlement. Delivery projects wire
requests and replies through that owner. Endpoint construction requires a durable
store. A deferred command resumes from its persisted staged record and the
original workflow's evidence, including after Runtime restart.

`adapter/integration/model` owns bounded transcript and Tool-output rendering.
The public model package owns complete-request token estimation shared by real
model consumers; maintenance owns the resource budget of its own workflows.

Exported names in an internal package are cross-package contracts. Configuration
helpers, same-package factories and implementation interfaces stay private.
Required interface methods and serialized fields retain the names their contracts
require. Generated protocol node validation is private; all consumers enter
through `protocol.ValidateWireTree`.

| Owner                       | Package                                           | Boundary                                                                          |
| --------------------------- | ------------------------------------------------- | --------------------------------------------------------------------------------- |
| Product execution           | `application/agent/runs`                          | Admission, publication ordering, and durable Run transitions                      |
| Scope execution translation | `adapter/run/execution`                           | Deployment, tree observation, checkpoints, and execution resource lifetime        |
| Human-input translation     | `adapter/run/input`                               | Strict prompt, resolution, and continuation codecs against Scope's input contract |
| Model integration           | `adapter/integration/model`                       | Provider selection translation, capabilities, pricing, and auxiliary calls        |
| Lifecycle Hooks             | `application/integration/hooks`                   | Catalog inspection, repository trust changes, and event decisions                    |
| Feedback                    | `domain/annotation`, `application/agent/feedback` | Opaque provider-authored observations and their source-bound durable append       |
| Workspace observations      | `application/workspace`, `adapter/workspace`      | Resolved workspace scope and translation of filesystem and Git observations       |

Hook management consumes its own `Roots`, `Inspector`, and `TrustStore` ports.
Bootstrap supplies the existing workspace scope as the root resolver, so Hooks
share canonical workspace identity without depending on the Workspace use-case
implementation. Global hooks remain active independently of repository trust;
successful trust writes publish the Hook invalidation.

Feedback references to Sessions, Runs, and Items are optional historical context.
They do not make feedback part of a Session aggregate or its deletion lifecycle.
The feedback provider owns the observation's meaning. Runtime validates the
annotation envelope and appends its opaque content and exact source with the
command acknowledgement without loading or acquiring those aggregates.

The workspace VCS adapter translates Git results and failures directly from
`infra/git`. Checkpoint adapters remain separate because they own snapshot
eligibility, unavailable/conflict outcomes, and Session-scoped restore policy.
`adapter/persistence` owns Runtime product schema, SQL, strict storage codecs and
Application port translation in one database lifecycle. Public
`frame/sqlite` owns schema admission, connection access, transaction settlement,
borrowed executors and execution protection. Runtime supplies its own business
schema. Frame records and Runtime references commit in one `flame-frame.db`
database under the Host's original Admission. The adapter passes only Frame-issued
Reader/Executor capabilities through lexical operation contexts; all row scanning
and cursor closure finish before their owner's callback returns. Nested business
writes join that exact executor, reads cannot promote their context, and a retained
context cannot open another transaction. Host installation projection joins its
original executor. Plugin backends own their separate business databases and receipts.
Workspace mutation intents commit independently before filesystem changes and
retire independently after their effects; they never join an ambient business
transaction.

`adapter/integration/model` owns provider construction, capability preservation,
selection translation and evidence observation. `adapter/integration/mcp` owns
source authorization and a single private connection ledger behind `Pool`. It
constructs the complete pool and admits startup attempts before releasing any
configuration or handshake work. `delivery/http` passes fresh `protocol.CallMetadata`
for each HTTP request; dispatch obtains request metadata only from that envelope.

The dependency gate classifies every production Go package and local import.
Besides the rings, it distinguishes public protocol values, deterministic shared
values, technical mechanisms, local deployment files, generators, and test
support. Unknown packages or import targets fail the gate. Technical mechanisms
cannot acquire product dependencies; Domain may consume deterministic values
but not shared lifecycle or I/O mechanisms. Product runtime packages cannot
depend on generators or test support. Counterexamples exercise these rules, including
module-root imports and new packages, instead of freezing a file inventory.

Deterministic string fingerprints share one length-framed SHA-256 encoding.
Permission and approval owners select and order their own fields; release-tree,
file-content, and embedding-space hashes retain their distinct byte contracts.

## Execution boundary

Scope's Agent Framework is the only process, strategy, child-tree, tool-loop, and checkpoint execution engine. Runtime does not copy its scheduler or interpret private framework state.

Scope owns canonical model-response byte budgets and checks that a complete response can fit before provider dispatch. A rejected pre-call budget is a definite host failure with no model attempt or unknown external effect; exceeding the budget after dispatch retains the unknown outcome. Deferred Tool advertisements belong to the exact Tool invocation and close when it returns, including through Runtime's Tool adapters.

`adapter/run/execution` is the anti-corruption boundary. It maps Runtime commands and values to public Scope contracts, observes framework outcomes, and maps them back to Runtime facts. Application owns product admission, transaction ordering, cancellation intent, durable waiting state, and durable terminal publication. Scope owns execution cancellation and immutable termination; Runtime does not maintain a second dispatch cancellation tree or override a settled termination with later intent.

Unknown-effect reconciliation submits a stop through Scope's cancellation queue. It maps that stop to Lost only when Scope's immutable root termination attributes the cancellation to it. An earlier operator cancellation remains Canceled, and Scope's deadline priority remains intact. Every terminal outcome retains unresolved Effect identities and diagnostics, including those collected while in-flight siblings drain. Stopping an observation worker during terminal publication cannot originate a second terminal fact.

Application keeps the exact user cancellation note. The execution adapter encodes that note as a bounded Scope diagnostic under a distinct cancellation prefix for root, running-child, and waiting-child requests. User text cannot become an internal model-failure or unknown-effect stop reason, and a maximum-length Unicode note still fits Scope's diagnostic contract.

A model error remains an unknown external outcome in Scope. Its Dispatcher alone distinguishes definite settlements from errors requiring an unknown settlement; Runtime does not maintain a second external-dispatch state machine. Runtime retains diagnostics and gates dispatch on the active product Segment. After committing the failed-call fact, Runtime explicitly cancels that member and projects its provider failure only when Scope acknowledges that model-failure stop. Interrupted Effects retained in terminal snapshots are evidence, not resumable work. A failed authoritative projection after external execution still follows the unknown-effect recovery path. If Scope stops consuming a stream, a failed observation commit is retained as diagnostic evidence without yielding again.

Framework observations are wake-ups, not durable commits. Runtime reconciles authoritative framework state into an Application write set before publishing durable product facts. A completed durable Item or snapshot wins over a missing or duplicated preview event.

The live registry fences opening commits together with owner registration. A consumer that has read a durable Running Run waits for that handoff before resolving its stream or cancellation owner. Waiting-state cancellation does not join the opening fence: a competing resume must still be rejected through Session admission without waiting for its commit. Failed openings leave any existing owner untouched.

Running cancellation resolves the targeted Run and its root in one durable read. A targeted child gets its Scope member from its concluded start reservation, which owns that association across Segments. Scope applies cancellation to the selected subtree. Parked child cancellation reads the full Run tree, Pending and Items under Session admission, where the operation replaces that durable state as a unit.

A root cancellation that reaches a parked Run takes the same Session admission
as one that began while the Run was parked. That claim pins the Pending used
for terminal publication and executor release. When another command has already
terminated the Run, its durable outcome determines the response to the caller
and the refusal retained for the original request key.

Segment finalization hands observe-only Hooks to the Runtime task group. A
waiting Hook observes the committed park and a Stop Hook receives the Run's
committed terminal outcome. Notification delivery has its own completion path,
so it cannot delay the Run's cancellation or continuation. The workspace
checkpoint is captured before the Stop Hook can make its own changes.

The execution adapter owns Scope log observation in a separate task group.
After retirement, an observer follows a committed Scope terminal log to its
end. Retiring a tree that still has no Scope exit stops its observer, and
Runtime shutdown joins the observation group before closing persistence.

Cold stream recovery uses `runs.subscribe` with `snapshot: true`. The tree owner fences its durable commits and event publication while the Session use case reads material and the successor tail attaches. The reply contains both the snapshot and its tail head; a replay cursor is mutually exclusive with this mode. Ordinary replay retains the consumed cursor. Waiting for the fence revalidates the addressed Segment so a replacement cannot be paired with an old tail.

Usage accumulates across the execution tree for accounting. Each member retains its own terminal outcome.

`accounting.Usage` is an immutable reported value. Its constructor rejects a
total that disagrees with attributed model facts; accrual derives a new total
from new facts without changing the prior value. Storage and artifact decoders
enter through that constructor, and projections cannot write either accounting
representation. Metrics and progress consumers do not repeat its admission.

Physical dispatch evidence admits a call into Run accounting regardless of its
conversation or independent purpose. `Steps` counts these calls even when their
outcome is unknown; a preparation failure without dispatch contributes nothing.
The Run reducer preserves reported tokens but cannot publish an exact total price
after an unknown call. Recovery follows the same rule, committing logical
settlement, Run metrics and Goal consumption atomically. Purpose still controls
conversation content and primary context calibration.

A structurally valid Scope model response completes its invocation and commits reported usage even when it contains no portable message. It creates no assistant Item or conversation message. Scope Interaction owns the resulting `interaction.model.invalid_response` rejection; Runtime projects a failed Run with `provider_rejected`, retaining the completed call and its accounting instead of inventing an unknown outcome.

A human-input barrier begins with a Scope inspection that identifies externally addressed waits. Scope pauses the live tree in one commit against that inspection's head once steps, child starts, and Effect dispatch are at rest. Runtime publishes its parked Segment from that cut. Each Interrupt identifies the original Scope process and its process-local Wait key. Remembering a Tool approval follows that Interrupt to the captured Tool authority and schema. Scope admits answers and confirms exact redelivery after recovery. Runtime resumes paused members only after Scope has acknowledged every captured answer.

A parked Interaction holds new Effect dispatch until the next product Segment activates. Canceling a waiting child can wake its parent in Scope before that activation, so the execution adapter keeps the parent's Effect behind the same continuation boundary. Activation releases it before reconciling the parent Tool results and reducing model context. Scope cancellation unblocks the waiter through the dispatch context. Runtime release also opens the local wait boundary.

Delegates adapt only Runtime's task input to Scope Interaction. Their executions, checkpoints, and outputs remain Scope-owned. The parent receives the complete `interaction.Output`, preserving reasoning, refusal, media, metadata, and direct Tool results. Runtime commits each model response and its accounting before returning it to Scope; that single boundary owns assistant transcript content. Process termination closes the Segment without a second message projection or confirmation handshake. There is no Runtime reply envelope or in-memory reply cache.

The Session keeps the native assistant message alongside its transcript projection. Each cited text block carries Scope's source identity, title and quote through snapshots and Session export. Inline images retain their bytes. URI and provider media handles appear as labeled references and require no fetch. Other inline media show their MIME class and size; the original payload remains in the native message. Interrupted text, refusal and reasoning use the same admitted part order as a completed response.

Each Scope Deployment owns its static Tool and Delegate bindings through
`Definition.ChildDeployments`. The delegated-input adapter preserves those
bindings, and Scope includes them in Deployment identity and resolves them for
start and restoration. Runtime retains only the lookup needed to attribute
Delegate calls and Tool children to product Runs; it installs no separate
DeploymentResolver or child-binding digest. Tree capacity uses Scope's
`TreeLimits`. A root Run may capture a model call limit at admission. The
endpoint journal admits each attributed physical call against that limit in its
original write transaction. The count comes from the physical records for the
root and its descendants across all Segments.

Tool manifests, deferred visibility, hook presence, and result-offload policy enter the
Tool Deployment's configuration digest. Deferred authority is encoded as a canonical
set of source references, definitions and fingerprints; connection enumeration order
does not change it. Scope carries that exact child binding
into its parent's identity. Deployment configurations use Scope's canonical
Payload encoding, so JSON object order is immaterial and numeric literals remain
exact. Recovery probing and live restoration reconstruct
the same checkpoint-owned instructions, generation options and per-group MCP
Tool sets before Scope validates the tree. Root and delegated resolution may straddle
a connection publication, so their original sets remain separate. The resolver filters
before constructing discovery; new backend availability cannot expand captured authority
or mutate the current catalog. Probing never acquires a writer or changes the durable head.
Only confirmed incompatible state is classified as lost. Canceled validation,
inconclusive workspace inspection, writer activation failures, and unavailable
live inspection preserve their errors so recovery cannot discard a valid waiting Run.

A Delegate retains its admitted child across a human-input barrier. Each continuation opens fresh Segments, so the executor observation reopens the parent Tool attempt before forwarding child results. Application reuses the durable Tool Item identity; continuation does not admit another child or repeat its completed work.

The Delegate's Scope Descriptor is the sole input admission contract during registration, start, and restoration. Its generated schema measures summary length in characters and preserves instruction formatting. Runtime does not impose a second byte limit or trim rule after Scope accepts that input.

Scope's chat contract owns provider ToolCall and ToolResult validation. Runtime preserves their opaque correlation IDs exactly in model context, delegation lineage, and recovery. These values are distinct from Runtime's bounded executor Effect IDs; no product character grammar or length limit is imposed on provider call IDs.

Scope schedules the outer Tool contract. An argument-rewriting hook, authorizer, or approval path makes that contract exclusive; only immutable paths preserve an inner concurrency declaration.

Tool decorators expose their inner Tool through Scope's `Unwrap` contract. Scope binds the complete input validator before execution, including typed decoder constraints beyond JSON Schema. Search concurrency and discovery wrappers preserve this admission boundary: an undecodable argument produces a known rejection and model feedback, rather than entering the executable and leaving an unknown Effect. Runtime consumes arguments from Scope's admitted `Invocation`; the attributed `ToolCall` retains the original model proposal. The two need not have identical text because Scope normalizes blank arguments to an empty object before admission.

Scope's Binding freezes each Tool definition before Runtime applies safety policy. The observed Tool and deployment identity use that same frozen definition. Scope's ToolSet admits the visible and deferred execution catalog, including name collisions; direct diagnostic listing and invocation use Scope's Registry. Runtime owns safety classification and resource lifetime without a second Tool manifest validator.

MCP catalog validation, disabled-tool policy, discovery grouping, and automatic approval resolve the original source/tool pair through Scope's `tool.Capability`. The MCP boundary owns translation to the product identity; model-facing names never substitute for it. Ordinary decorators preserve identity, and Scope's outermost capability takes precedence. Missing or malformed MCP identities and invalid wrapping chains fail catalog resolution instead of silently removing tools or treating them as built-ins. A failed mutation-capability lookup or an unavailable workspace for declared mutation paths remains unknown, never evidence that the Tool mutates nothing.

MCP management reads, connected Tool counts, and execution publication derive from the same admitted Scope Tool snapshot. Listing never performs another remote discovery; reconnect replaces the snapshot for all three consumers. Management name conflicts and each new Run tool catalog read the committed exposure policy. Scope Binding compiles each schema before a connection or probe succeeds, and Scope Registry admits the prospective catalog across connected servers. Runtime retains remote identity, description, and catalog-capacity policy. Diagnostic and MCP metadata carry Scope ToolDefinition directly; Delivery alone projects schemas to protocol objects while preserving exact numeric literals. Runtime has no parallel schema value type or parser.

The external MCP connector owns directory acceptance. Runtime projects the accepted definition or removal before settling local grant retirement and release of the connector lease. A settlement error reaches the caller while the connector's committed definition governs tool exposure.

An admitted MCP Tool call receives Runtime's existing logical call identity in
request metadata under the compiled `pluginmcp.InvocationMetadataKey`, beside
origin, parent and concrete target. `packages/go-sdk/plugin/mcp` owns this Flame business transport;
Flame's `extension` package validates its product origin vocabulary. It is the same bounded
identity committed with the Tool attempt, derived from Scope attribution and
retained across approval and continuation; a provider's correlation ID is not a
business retry identity. The Scope MCP adapter forwards this per-call projection.
A backend may commit its own business transition and invocation receipt atomically,
as the [review example](../../examples/plugins/reviews/README.md) does. Runtime's
command replay, approval and execution journals keep their existing owners, and
backend business state never acquires a Runtime writer. This metadata conveys no
authentication or dispatch grant. Unexpected MCP failures keep their existing
unknown-effect semantics.

The product executor admits Interaction roots. Installed MCP Tools use the
existing Session-owned Run and Interrupt path. Ordinary React components consume
captured public context and invoke canonical Runtime or installed operations;
Session actions use the same component boundary and Session update owner.
Frame owns their admitted Browser executions and Uses. No HTML bridge or closed
action enum supplies a parallel dispatch path. Diagnostic `tools.invoke` keeps
its diagnostic contract and is not a plugin action entrance.

Tool search reports its fixed initial catalog and the names selected by that invocation. Its structured result owns the executed matches, including after argument rewriting; `interaction.AdvertisingTool` reads those names without repeating a search from the original model proposal. Scope validates the exact deferred bindings and commits cumulative Tool visibility only after successful execution. Neither a frozen description nor one search result can say which other Tools remain unloaded. The former context-bound advertisement callback is removed.

`run_script` runs a model-authored JavaScript program in the QuickJS machine of
`infra/script`, which reaches nothing but the host calls it is given. Its host is
the Tools the call declares from the same Run's frozen catalog, each of which must
declare Scope's safe effect; Runtime trusts that declaration from built-ins and
installed packages only. When a declared Tool's own calls would ask, the
`run_script` call asks once before it runs, and its approval admits those Tools'
prompts for that script. Each script call is admitted, hooked, authorized and
executed by the observed Tool of its target under a script call identity; a call
that a hook asks about, that the script was not approved for, or that needs input
is refused. The script's structured result records every real call and every
result the script received. See [Code Mode](../../docs/decisions/code-mode.md).

Scope's `ToolSetConfig.DecorateDispatcher` applies the product Segment gate to the full Tool child dispatch boundary. The same gate decorates model dispatch; per-Tool wrappers own only product approval, preparation, result projection and resource policy. Recovery uses the original ToolSet's `SettleToolResult` without replaying the dispatcher or its decorator.

Model boundaries preserve Scope's `chat.CallFailure` and use `chat.ClassifyFailure` for the complete invocation. A nested cause cannot establish non-execution for earlier work. An adapter uses `CallFailureNotExecuted` only while it still holds proof that the model was never called. Scope settles known failures directly; Runtime keeps physical consumption and product failure classification without replacing a known failure with host cancellation. Validated generation and usage survive later product publication failures. Unknown provider outcomes retain their uncertain execution semantics and the existing product stop policy. An initial commit failure retains Scope's `StartError` with its attempted root, incarnation, sequence and digest; these are reconciliation evidence, never an acknowledged head or permission to repeat execution.

Delegate restoration consumes `interaction.HistoryProjection.DelegateAttributions` for relationships and the same captured tree's statuses for liveness. An attribution can survive a child's completion. Scope's external wait owns its persisted answer acceptance contract; Runtime constructs answers through `PendingToolInput.ResponseSignal` and consumes the mailbox's admission receipt rather than maintaining a second wait validator.

Resolved Tool manifests own Scope's pinned filesystem directory authority. A successful resolution transfers that resource to the execution's deployment set; manifest copies share its lifetime. Failed assembly and recovery probes release every acquired manifest. Live execution retains them across waiting and continuation, and closes them only after Scope's Engine drains. Direct diagnostic calls and catalog reads own and close their short-lived manifests. Read-tool construction borrows a required executor and never opens an unowned fallback executor.

Scope derives its filesystem executor from the manifest's open `os.Root`. Read fingerprints, protected-directory inspection, native edits, patches, and formatting share that directory authority even after its pathname is replaced. Runtime uses its existing keyed locks to coordinate file policies across concurrent Runs; Scope retains execution-tree scheduling. Separate filesystem calls are not an atomic transaction against external writers. Git-backed search and LSP still require a named workspace: search rejects a detached or rebound pathname, and mutation diagnostics report unavailability instead of attributing another directory's results. External formatter configuration also requires the original named workspace.

Only a successful stable read establishes a Session's read evidence. Admitting an
edit or patch consumes that evidence for its resolved targets before dispatch,
including when the outcome is unresolved. A subsequent change to an existing
file requires another read. Neither a write acknowledgement, formatting nor a
post-write fingerprint can acknowledge unseen external contents. The guard does
no post-write I/O that could replace Scope's acknowledged result with an error.

Formatting uses Scope's bounded normalized read and exact-text edit, with host version checks around source observation and before applying the result. Scope owns replacement, parent handles, permissions, BOM, and line endings. The selected installed code-intelligence provider owns formatter selection, language servers and diagnostic comparison. Runtime supplies bounded versioned snapshots, borrows the same activation through the mutation and commits accepted transformations. Missing or stale analysis remains explicit without replacing an acknowledged edit. Mutation attribution consumes native executor acknowledgements: a successful edit reports its target, and a patch reports every acknowledged effect, including partial creation during a failed move. Prospective patch paths remain approval and locking inputs; they are never evidence of a completed mutation.

Scope owns Git patch parsing, supported operations, prospective endpoints, and execution acknowledgements. Runtime discovers `ApplyPatchTool.MutationPaths` through Scope capability traversal and uses those endpoints for approval, locking, and read-before-write policy. The query shares the executor’s parser and performs no I/O; Runtime resolves its paths under the shared directory authority. Only execution acknowledgements record actual mutations, including partial effects on failure.

Scope owns every capability Runtime consumes rather than restates: the chat and Tool contracts, the Agent Framework's execution and recovery helpers, the filesystem Tools and their directory authority, MCP discovery and admission, the Skill format and its overlay precedence, the model catalog's limits and pricing arithmetic, conversation history, and the GenAI telemetry conventions. Runtime keeps the product decisions around them — which providers it offers, which credentials it stores, what a Tool's safety class means, when to compact, what a Run is.

Nine Scope capabilities are deliberately unused, and the reason belongs here so it is not re-litigated. `history.WindowStore` bounds a read by message count while preserving whole turns; Runtime's request capacity is a token budget measured against the selected model's real limit, and substituting a count would decide compaction by a number that no provider agrees with. `core/tokenizer` cannot replace the provider's own count, which is already authoritative at the compaction threshold; the local estimate it would abstract is a preflight filter, and a BPE vocabulary is wrong for a provider that does not share it. `core/vectorstore` takes the query text and owns embedding, while Agent Memory caches vectors per item and must still rank when the embedder is absent. `chatclient.JSONSchema` structured output is an optional provider capability, so utility calls that must work on every configured model ask for Markdown and parse it. `fs.GrepTool` and `fs.GlobTool` require the complete `Grepper`/`Globber` contract — multiline, file types, context lines, output modes — over a backend that shells out to ripgrep, while Runtime's search answers from its own finite ignore-aware catalog with an exact total and no external binary. `tool.Guard` authorizes with a boolean, while a Runtime approval also rewrites the arguments the call will execute, asks a human, and remembers a scope — none of which a yes/no can carry; a refusal still produces Scope's `FailureKindRejected`, so the two agree on what a rejected call is. `interaction.DirectResultTool` ends a turn with a Tool's own result, and no Runtime Tool does: every result goes back to the model, including the ones that interrupt first. `chatclient.Template`, `StreamClient`, and its tool middleware describe a client that owns prompting, streaming, and the tool loop, all of which belong to the Agent Framework here. `mcp` prompt conversion, elicitation, and progress reporting are surfaces of an MCP server and of MCP features Runtime does not expose; it consumes remote Tools only. `fs.WriteTool` offers a whole-file write, which Runtime does not put in front of a model — `edit` and `apply_patch` state what they replace, and that is what makes an approval reviewable.

Runtime decodes and encodes with `encoding/json/v2`. Duplicate members, trailing values, and unknown members are refused by the decoder rather than by a Runtime pass, and two options carry rules the previous encoder applied implicitly: deterministic member order wherever bytes are hashed, compared, or persisted, and `omitzero` wherever a present-but-empty value is a fact rather than an absence. The tag rule that follows from those semantics is one line: a collection uses `omitempty`, which drops an empty list or map, and everything else uses `omitzero`, because v2's `omitempty` never drops a `false` or a zero number and would leave a tag claiming an omission it does not perform. Three boundaries keep `encoding/json` because only it can decode a JSON number into an `any` exactly; an architecture test holds that list.

Scope's `chat.Usage` is the provider's own per-call report, kept whole through the execution facts, the durable model-invocation journal, and the protocol: a breakdown the provider does not support stays absent rather than becoming a reported zero. Runtime folds it once into `accounting.Tokens`, its cumulative token counter, which keeps that one spelling and has no absent state. Cost rides beside the counts as an explicit optional, so an unavailable price stays distinct from a reported zero, and per-model calls are tracked in `accounting.ModelUsage`. Runtime keeps no second usage value and no second spelling of these counts.

Durable conversation history is a mutable, per-session Flame store keyed by `history.ConversationID`. Frame owns its transactions and commit uncertainty; Runtime owns compaction, retention, and rollback. Scope's append-only execution log is a separate store. `adapter/persistence` owns the single translation: a Session names exactly one conversation, and a batch whose commit the store could not observe reaches the use cases as an uncertain write rather than a definite rejection. The use-case port stays Session-keyed, so Application holds no external storage contract.

Scope derives its execution root from the allocated product Run in its Session. Startup can therefore address that Run's checkpoint directly, while the process-local executor reference routes observations and can change on restaging.

Crash recovery stages the deployment it verifies against the acknowledged tree. The segment adopts that executor and attaches its observer before Scope acquires the recovery writer. This keeps source verification and restoration on one captured deployment.

The private Tool receipt checkpoint uses Scope's typed Effect identity, which includes its process. The admitted Tool call supplies the source. The receipt evidence binds it to the original release and authority fingerprint, so recovery can check the specific deployment that dispatched the call.

Telemetry for model calls, Tool calls, and execution trees is Scope's. The provider instance is wrapped closest to the provider, so a span records the provider's own timing and failure before Runtime translates either; Tools are instrumented as the Run's manifest freezes, where the capability chain stays reachable through `Unwrap`; the execution tree's observer is an Engine event listener that also wraps the TreeCommitter, and it closes only after a successful Engine drain. A client-driven diagnostic Tool call is still a Tool call and is instrumented by the same middleware. Runtime configures the OpenTelemetry providers and adds no parallel span vocabulary: its own spans carry what Scope cannot see — which product operation asked, and what it spent — and never a second copy of a request, usage, or finish-reason fact.

Runtime validates native Tool output before transforming it for storage or presentation. Text offloading applies only when the blob reader can recover the complete text body; parallel structured details, citations, metadata, and media remain intact in Scope's output and the durable model result. Invalid external output retains Scope's unknown-effect semantics instead of becoming a successful text placeholder.

Tool continuation uses the executor's stable call identity. Edited approval arguments change the execution input while preserving that identity; a new call with the same name or arguments receives its own Item. One remaining-call index owns whether a suspended Item still needs to resume or settle.

A Question owns its completed prompt Item and answer schema. Its unfinished Tool suspends and resumes through the ordinary Tool continuation path; the prompt retains the handler's semantic input without copying its execution identity.

Human-input prompts, resolutions, and continuation state use Scope Payload's canonical encoding and strict typed decoding. Scope computes their digests. Runtime owns the approval and question meanings, validates their product constraints, and binds each resolution to the exact waiting prompt.

Frozen model instructions are compared as complete Scope Payload values. Message and part metadata, exact numeric literals, citations, and ordered content all participate; insignificant JSON object ordering and whitespace do not. Runtime does not maintain a partial message-field comparison alongside Scope's message contract.

Durable context comparison also uses Scope's complete canonical Payload values. Message and part metadata, nested Tool content, result metadata, exact numeric values, and every other Scope-owned field participate without a Runtime field inventory. Equivalent JSON object spellings do not cause a false context divergence; changed or missing metadata still prevents a rewrite. Adjacent Tool messages without message metadata may be grouped to compare individually committed results with Scope's completed round; metadata-bearing messages retain their boundaries.

A child's terminal projection precedes the waiting barrier even when an earlier sibling still needs input. Only parent Tool results wait for the model's declared call order. Completed children leave the product continuation set; the restored Scope tree retains their pending parent Tool results until that order can advance. Application supplies each waiting member's drained Tool identities so restoration does not reopen a parent result that was already committed.

Canceling the final waiting child also opens a continuation Segment. Its observer reopens only surviving parent Tool attempts. The executor supplies the exact model-visible cancellation result during preparation; Application commits that value with the canceled Items and resulting checkpoint before the tree can advance.

Continuation state retains only unfinished Tool identities. A canceled child's settled parent Item and model-context result remain in their durable owners; the executor retires that call when cancellation applies, so later continuations do not carry a separate result acknowledgment.

Accepting an approval settles its verdict; its Tool Item remains open until execution settles or the Run ends. Reported and synthesized terminal outcomes share the same Tool cleanup. Definite Runtime preparation failures and rejected argument edits use ordinary Tool settlement to commit their exact model-visible results before the executor advances. Input waits, cancellation, and uncertain effects retain their framework control semantics; restart and later Runs retain committed failures.

Runtime policy and pre-Tool hooks own their public refusal reasons. The execution adapter returns each refusal as Scope's explicit rejected Tool outcome; product failure metadata projects that same output. Refusal does not invoke the operation or its post-execution hooks. Policy callback errors are host failures, including errors containing another invocation's result; they cannot become public Tool feedback. Scope owns the generic outcome contract and does not interpret Plan mode, approval answers, or hook policy.

Filesystem path and read-before-write guards use that same rejected outcome. Protected paths, unread files, and stale reads produce error feedback and a denied Tool Item without invoking post-execution hooks or reporting unknown effects. The model may correct the call and continue.

Direct diagnostic calls enter Scope's frozen input contract before Runtime normalizes workspace paths. Scope admits the normalized invocation again before execution. Invalid field names, nulls, and numeric bounds cannot disappear during typed re-encoding; input rejection projects as `invalid_params` through both Runtime bindings.

Result publication callbacks first ask the Segment owner for a durable receipt, ordered with commits on its event stream. The receipt binds the Scope Effect and digest to the Session, Run, and active Segment. Only an unpublished batch needs pending product metadata and reducer mutation. Direct Tool completion uses these same committed results without synthesizing an assistant answer.

Unknown external effects fail closed. The selected first-party `create_schedule` class first investigates its exact backend command receipt through a read-only RPC. The backend owns the historical create result, Scope owns explicit Effect resolution, and the original Run pump owns canonical Item publication. Absence, conflict, malformed results, and unavailable evidence cannot authorize a new mutation or a definite failure settlement. Runtime stops remaining unresolved execution through Scope, then projects the immutable outcomes; it does not independently terminalize every Run as Lost. A canceled or timed-out Run can retain unresolved effects. Ordinary Tool processes contribute their evidence to the calling Run, while Delegates own theirs. Process and Effect identities, original termination cause, and bounded diagnostics commit atomically with the terminal Run and appear in both cold reads and terminal events. Already published Tool results retain their durable Items; unstarted effects are not reported as unknown. Scope's typed settled-results view preserves known results from interrupted rounds. The execution-tree head, incarnation-local sequence, commit identity ledger, and newly settled product facts commit in one transaction before Scope receives acknowledgement. Checkpoint identities bind writer and sequence; Effect boundary identities remain unique across writer activation. Reconciliation requires the exact current commit, not merely repeated snapshot content. Runtime failures remain distinct from logical process termination; Runtime drains external work before projecting retained uncertainty.

Root Await establishes the root outcome; Join establishes local subtree drainage. Reconciliation stays available during Join, followed by a final postorder sweep before Engine closure. Terminal projection waits for a durable receipt, including when background scanning is stopped. A held root outcome survives missing-child cleanup. Consumer rejection of a model stream does not request cancellation; the Dispatcher supplies the actual error and unresolved evidence.

Each parent Run admits at most four active delegated children, including pending reservations. The product admission pump owns this limit independently of Scope's mixed Tool/Delegate tree capacity. A child remains an invisible reservation until the Scope tree cut that publishes it commits atomically with its Runtime Run opening. Runtime owns the product admission time; Scope owns the Process execution time. A settled failed Delegate with no published child withdraws its reservation in that same tree transaction. A started child releases capacity only after its drained terminal commits. Delegates inherit generation options without root output framing or stop strings. Checkpoints retain those options, and deployment identities bind their effective policy across restoration.

Runtime uses Scope's unlimited cumulative quotas for Interaction model calls, process Steps/Effects/Signals, ordinary Tools, Delegates, and lifetime child/process counts. Depth, active-child concurrency, pending mailbox capacity, and operation-specific waits bound resource use. Model-call identities and pending result attribution retain Scope's uint64 sequences through checkpoint restoration.

## Persistence and recovery

SQLite stores current Application and Domain state, not live framework objects, goroutines, contexts, SDK clients, or transport connections. Aggregate decoding is strict: unknown fields, invalid states, truncated values, and trailing content are rejected.

A Run owns one lifecycle value. An active Run carries its Segment, a parked Run
can accept a continuation, and a finished Run carries its ending, finish time,
unresolved effects and conversation watermark. SQLite derives the status it uses
for queries and constraints from the stored Segment and outcome.

Checkpoint and waiting facts commit in the Application order required to recover the same logical Run. Terminalization and checkpoint cleanup preserve one durable winner. Recovery reconstructs from durable Runtime state and public framework checkpoints; it does not infer state from event delivery or client caches.

Startup recovery makes one decision per claimed Run tree. A preserved tree keeps
its checkpoint and interrupt. A lost tree carries its conversation closure,
Item replacements, and Run replacements in postorder. Persistence derives
cleanup from that root and commits the batch in one SQLite transaction. The same
committed tree supplies client invalidations.

Runtime decodes its execution-context envelope with the standard strict JSON decoder, rejecting duplicate and unknown members, including field-name aliases. Active and waiting cuts use one payload for frozen bindings, instructions, model options, accounting, calibration, input associations, and result presentation metadata. SQLite appends each original Scope batch once. The same transaction advances the writer and head, replaces the prepared model requests needed for recovery, and publishes the corresponding product facts. Scope assigns entry positions and validates the log. Readers fetch immutable batches through the captured head and resume after their last observed position. Cold recovery reconstructs the log from those batches.

The cold `create_schedule` class admits a single product root and its ordinary Tool processes under the original Session lease. The Run owner reinstalls the original Segment and reducer before writer activation or result publication. Effective Tool arguments and exact release/source attribution commit before external I/O. Subsequent tree cuts, context, and known product results share an atomic write. Restored reducers observe the original Segment's committed Item identities and operational Tool start times before continuing. They do not emit another opening, Tool attempt, or allocation for those facts. Existing terminal decisions, incompatible builds and bindings, and unsupported active execution remain outside this class.

Original-source availability is a recovery qualification, not a prerequisite for
closing a lost Core Run. A disabled or unavailable Schedule source leaves revival
ineligible so the existing ownership sweep can terminalize the Run and release its
Session. Private pending work and receipts remain with the backend; reenabling it
reconciles the original acceptance without opening another Run.

Authoritative executor receipts belong to the exact Segment observer consuming
them. Observation withdrawal ends an unacknowledged wait before shutdown joins
activation, including the initial Scope checkpoint. Execution cancellation alone
still preserves known facts while their observer remains live. Retiring an older
observer cannot detach a replacement Segment's observer.

Bootstrap owns a nonblocking physical data-directory lease until complete teardown.
Only one Runtime may open it; multiple clients use its protocol.
Within that lifetime, one admission Gate owns Session writers and physical working-tree reservations, SessionMutations owns Goal drive lifetimes, and one recovery coordinator serializes Run-then-Goal sweeps. Recovery checks those same live owners. No internal file-lease set or second liveness registry participates.

Data-directory acquisition distinguishes contention from operational failure. Working-tree identity resolution errors remain explicit and cannot become a lexical fallback. The authored-file adapters report the first failure in each outage through Runtime logging, including when the embedding host has not configured tracing, and retry without inventing a change notification. A successful resample resumes observation and permits a later outage to be reported again. Filesystem reconciliation reads the backend's current registrations so deleted and recreated directories regain their watches. Git observation retains its last successful HEAD/index snapshot across read failures. Failed samples retry with bounded exponential backoff without requiring another filesystem event; persistent failure or a terminated backend ends the subscription explicitly. Watcher event loss schedules a fresh semantic read. Workspace path observations reuse the bounded filesystem mechanism for exact files and directory entries, preserving the originating workspace in invalidations.

Background recovery reports the first consecutive sweep failure through the same logging channel and continues retrying. Schedule scanning and dispatch failures remain visible while durable pending occurrences retain their retry path. Schedule deletion removes future recurrence, while captured occurrences retain their execution ownership. Accepting an occurrence updates the Schedule display fact only while that Schedule still exists; a manual opening still requires its source Schedule. Each scanner pass admits at most 32 attempts, reserves at least half for newly due work, and advances a process-local seek cursor through pending occurrences; restart begins that scan again without changing durable execution identities. Due selection excludes Schedules with pending occurrences before applying its limit. SQL queries and domain restoration own the returned page guarantees; Application does not revalidate their identity, ordering, uniqueness, or closed values. Goal driver failures and rejected Run starts are logged with their Session and Goal incarnation identities; durable Goal pause reasons keep stable cause codes rather than diagnostic errors. These diagnostics do not require tracing configuration.

The active development contract has one current storage shape. SQLite installs that shape directly and does not maintain a schema-version or migration graph. A breaking schema change replaces the old shape completely; incompatible development state is reset explicitly unless the user authorizes a real migration requirement.

Executor restore compatibility belongs to the exact BuildID and framework Deployment references. Checkpoint payloads, policy, context sources, and Tool-input continuations encode the current shape without independent hand-maintained schema counters. Decoding still validates complete identities, capabilities, prompt digests, and structural relationships before restoring execution.

BuildID is the SHA-256 identity of the complete executable. Rebuilding after a
source or package move can therefore make an older waiting checkpoint
incompatible even when the public protocol and SQLite history shape are
unchanged. Complete or cancel waiting executions with their owning build before
upgrading; the replacement retains the existing rejection/recovery policy and
does not reinterpret old checkpoints. Completed history needs no migration for
package organization alone.

## Provider and integration boundaries

MCP configuration requires its durable registry, live connection ports, tool catalog, and shared tool policy at construction. An empty registry represents no configured servers; it does not remove any of these use cases or turn missing implementations into empty query results. Startup and background connection failures produce diagnostics with their server identity even when tracing is unconfigured. A failed startup connection or tool catalog leaves that server unavailable while independently configured servers remain usable.

The MCP domain descriptor owns connection validation, comparison and authority
fingerprints. Persistence, source realization and live connection configuration
retain that value; live configuration adds OAuth state without copying the descriptor
into another transport vocabulary or raw timeout representation. Relocated stdio
content uses the same process invariants, and environment encoding happens only at
the process boundary. The connection adapter owns fresh configuration admission and
launch-resource transfer, not a parallel descriptor or validator.
HTTP origin identity is a pure integration domain value. Redirect chain policy
belongs to its HTTP adapter and consumes that identity; domain validation never
depends on HTTP requests or clients. Parse failures preserve their syntax cause
without carrying a credential-bearing URL into diagnostics.

The MCP registry projects desired definitions from durable user servers and selected
installation declarations. Listing and startup use that projection without reading
plugin release bytes or backend directories. Plugin inspection owns resource availability
observations; the connection supervisor owns live lifecycle and published tools. Backend
loss or repair changes an observation or connection outcome, never registry membership.

Plugin package file inputs use the shared `packages/go-sdk/filesystem` boundary for
regular-file admission and identity across opening. Directory copies and release scans
encode metadata from the opened file and verify its version after consuming its bytes;
ZIP extraction verifies the archive's version before completing. The package adapter
owns archive entries, extracted-byte limits and release content identity. Resource reads
check the exact consumed bytes against the admitted content index, even with a cached
release proof. Cancellation and read or close failures prevent successful content delivery.
Staging owns the portable destination namespace in one tree, including implied parents.
Node kind, declaration status, spelling and entry count are decided together before a
destination is written. A file cannot become a parent or replace an implied directory;
one explicit directory declaration can promote its implied parent. The filesystem
enforces confined I/O without deciding which conflicting package entry wins.

Installation aggregates identify changes to selected execution capabilities; the
installation use case reports that fact only after the durable write. Execution
admission uses it to invalidate unpublished assemblies, independently of whether
existing dependencies require quiescence. Disable and revoke therefore withdraw new
admission even while a session holds the release. Staging, inactive approval and no-op
configuration originate no execution change. A failure after commit retains the change
evidence; a rejected transition or write cannot manufacture it.

Installation restoration requires the admitted selected and staged definitions.
The aggregate validates configuration and package bindings before it exists, using
the same rules as its transitions. SQLite resolves both catalog references in the
installation read transaction; it never treats a structurally valid row as proof of
an enabled installation. Invalid persisted state fails the read without rewriting it.

Provider identity is the exact provider/model pair plus model-owned options. Credential precedence, endpoints, SDK construction, request lowering, capability mapping, and provider-specific failures remain inside provider adapters. Product and delivery code do not infer a provider from a model name.

Auxiliary text generation has one live-role completion boundary. It validates the request envelope before resolving the provider and accepts only a natural stop with non-empty text. Truncated, filtered, refused, or otherwise incomplete output remains a failure; compaction and background curation never persist it as a completed artifact.

The ordinary chat contract owns complete and streaming calls. Complete-request token counting and other provider-specific capabilities remain separate narrow contracts discovered at the provider boundary. Runtime advertises only exact implemented behavior; it does not guess from a provider name, approximate unavailable behavior, or add optional methods to every client.

A provider declares whether its model identities come from the bundled catalog or its endpoint. Endpoint discovery is authoritative even when empty, and failures remain errors; missing required endpoint or credential configuration is a parameter error. Bundled metadata may enrich discovered identities without supplying replacement results. Catalog slice results transfer ownership to the caller.

MCP, LSP, Git, filesystem, execution, and other integrations are grouped by the external system they translate. A wrapper remains only when it owns policy, translation, confinement, authority, or resource lifecycle.

MCP OAuth persistence fences each authorization grant independently of the live connection catalog. An explicit sign-in issues a new grant against the current exact credential configuration. Refreshes and rejections carry that grant through their lifetime; storage compares it before changing credential material. Configuration invalidation removes the same grant, and callbacks from a superseded handler cannot mutate its replacement.

## Protocol and bindings

The Contract Registry is the method and policy source used by delivery and contract generation. Generated artifacts in `contract` are the machine truth for methods, schemas, capabilities, errors, unions, and transport endpoints. Discovery identity and capability-catalog constraints are declared there and enforced by the generated validators, so consumers do not maintain another schema.

Registry rules exclusively own capability requirements determined by request shape.
Handlers check requirements revealed by durable state, such as an existing Run's
child identity. Internal composition that needs request admission enters the same
Endpoint; calling a Handler directly assumes that admission has already occurred.

Plan, Goal and file-observation use cases are present in every complete Runtime. Memory and Schedule operations bind only to their enabled managed backend owner. Discovery advertises them directly; Session snapshots include the current Plan and any current Goal, and portable import restores Plan as part of the atomic Session write. Git availability remains a host fact, and repository observation failures remain errors at registration. Capability negotiation still governs optional client behavior and host-dependent integrations.

The module-root Go binding and HTTP/JSON-RPC binding enter the same delivery endpoint before:

1. request validation and capability admission;
2. idempotency and replay handling;
3. invocation lifecycle control;
4. Application execution;
5. response, error, and event projection.

That endpoint is the single authority for the wire contract. It validates every request's parameters and every response and event against the generated validators, so a consumer of either binding never has to recheck a shape Runtime already published. An invalid response or event becomes an internal error instead of reaching the caller.

A stream carries its own failure. An operation's event source reports a delivery-side defect as the stream's error rather than closing cleanly, so a consumer can distinguish a Run that stopped producing events from a Runtime that could not describe one. The JSON-RPC transport has no error frame, so it ends the stream at the first event it cannot publish and lets the client resume from its last event id; it never skips a frame and continues.

Per-call metadata rides HTTP headers rather than the JSON-RPC body. `Idempotency-Key` and `Idempotency-Namespace` carry the replay identity, `Last-Event-Id` carries the resume cursor a reconnecting client returns, `Authorization` carries the local-token gate, and W3C `traceparent`, `tracestate`, and `baggage` extend the caller's trace into the backend. Every response names its request and server through `Request-Id` and `X-Server`; a streaming response adds `X-Method`. The transport owns that request set in one place, because a header its handlers read but its CORS allowlist omits fails a browser client's preflight before any handler runs. The generated contract describes methods and shapes, so this envelope is the transport's own to state.

A failure the transport answers itself is not an operation's failure, and says so. It arrives as `application/problem+json` with an HTTP status and a `type` under `urn:flame:transport:`, naming one of `unsupported_media_type`, `request_too_large`, `invalid_request`, `unauthorized`, `response_encoding_failed`, or `internal_error`. Matching that namespace tells a client the request never reached an operation, or that its response never left, which is why the prefix exists even where a suffix shares a word with a Problem type: the two vocabularies are independent and neither renames the other.

The Go binding does not serialize through HTTP, but it does not bypass product semantics. Protocol changes publish one current shape without aliases, fallback decoding, dual methods, or dual events.

Public Go operation methods on an owned `Runtime` and an attached SDK `Client` are generated from the same Delivery registry. The local invocation enters Endpoint directly; the remote invocation translates the HTTP envelope, metadata, strict response decoding, and SSE lifetime. Neither path reconstructs admission, recovery, or execution policy. Remote close detaches only that client. Accepted execution remains owned by the serving Runtime.

Run-owned command acceptance requires caller-retained identity. Endpoint rejects
Start, Resume and Steer without an idempotency key before invoking their handlers.
Clients retain the exact request, original key and discovered store namespace before
dispatch. Internal Goal and automation admission keep their explicit origin facts.

`packages/runtime-client` is the TypeScript protocol consumer shared by Web and Desktop. It owns transport, exact wire values, immutable mutation requests and replay evidence; renderer stores and native host APIs remain with their clients. Each client owns its command journal and retires it explicitly. Creating another client does not revoke an unrelated client's authority.

The shared client captures immutable mutation parameters before dispatch. Its journal persists a salted request fingerprint and the original replay identity. Start, Resume and Steer additionally retain their complete frozen request and request metadata for original-command lookup and explicit retry after application restart; other mutations store no request body. Run command records include authored content, reviewed choices and original admission capabilities, using the client's existing storage lifetime. Current preferences cannot change a redelivered command's metadata. Receipt queries retain the current observation context. The SDK owns identity creation, authorization, and settlement. Recovery never reserves a replacement identity or restarts its age. The original expiry and the current retention applied to the original creation time both bound replay. Local authorization or storage failures preserve unresolved evidence; definitive settlement removes the record. Incompatible journal records remain intact and are refused without fallback decoding.

The HTTP host may serve a built Web distribution on its origin. `cmd/flame-runtime` supplies its confined static-asset handler; delivery owns routing and never opens filesystem paths. Static assets are independent of the protocol catalog and expose no product operations or credentials. The generated API routes retain their authentication and dispatch. Browser and CLI workspace references are opaque server paths; client-local files are separate input material.

## Composition and lifecycle

Bootstrap constructs one endpoint and one resource graph. One Instance lifecycle owns startup rollback and ordered shutdown: stop delivery, join accepted operations and workers, stop Application producers, drain maintenance, join execution, and release resources. A caller timeout never cancels cleanup; a settled component failure allows a later Close attempt. Construction has no separate builder lifecycle. Public `runtime.Runtime` owns that Bootstrap instance and rejects new work after closing begins.

Frame's initial Host close can observe exits with outstanding proofs. Runtime
retains cleanup failures and takes release status from the final Lifetime
outcome. The browser control endpoint stays open for the original proofs.

A required collaborator is required once, where the object is built. A constructor that refuses to return a partial object makes its methods total, so they do not re-check the receiver and invent an answer for a state composition cannot produce — an empty catalog, an unknown-server error, or a successful no-op for work that never happened. A feature the user has not configured is different: it is stored state with its own query, not a missing implementation.

Optional means the user disabled it, not that composition forgot it. A durable write-set names every store it writes to, because whether a delete, fork, rollback or commit is complete cannot depend on how it was assembled; a use case that reports a committed change names its observation and invalidation channels for the same reason. Tests that do not exercise a capability supply an inert collaborator, not an absent one.

A constructed value does not re-derive its own construction. Domain identities, selections and canonical representations keep their material private and admit it through one parser, so a later `Validate` asks only whether the value was constructed at all — which is what a write-set or read boundary can actually receive.

An aggregate whose constructors and transitions all end in its own check cannot exist while invalid, so that check is unexported and no reader calls it. `transcript.Item` and `run.Run` are the worked examples. Every `Item` constructor, `RestoreItem`, and every settle, fork and approval transition close on it. `Run` reaches the same place two ways: `Admit`, `Restore`, `finish` and `WithMessageMark` close on it, while `Resume`, `Suspend` and `AdvanceProgress` guard exactly the fields they touch and provably preserve the rest — a transition either re-proves the whole aggregate or narrows to what it changed, never neither. What such a type still cannot prevent is its zero value, which is writable wherever the type is visible; the one question a consumer may still ask is therefore whether an aggregate was attached at all, not whether it is legal.

A transition does not open by validating its own receiver. What entry owns is anything the caller just wrote: `schedule.Schedule` validates patched product fields when `Edit` derives the new cursor. That checks new input, not the receiver's construction.

An injected generator is required at construction, not re-checked at every call. Composition owns the identity source and the use case owns its namespace, so a composed generator cannot return an empty identity, and a generator that somehow did would be rejected by the aggregate that receives it with a better error than the call site could write.

A `Replacement` is a decided compare-and-set command, and persistence executes it rather than re-deciding it. Every one is built by a constructor that proves identity agreement and exact revision succession, so the store reads its expected version and state and writes; the schema's own key, foreign key and range constraints are what stop a malformed row, not a second pass over the same rule at the storage boundary.

Run replacement preserves immutable admission facts and cumulative accounting. Each chained transition is checked against its immediate predecessor; settled outcomes cannot be revised or reopened, while compaction can still rebase the history watermark. Item replacement admits only values its Domain transitions can produce: one accepted question answer, one approval verdict, and Tool settlement. Ordinary transcript appends use that same boundary when an Item already exists, including exact replay of an offloaded result's stored preview. Technical reconstruction does not authorize a live rewrite.

Run persistence compares a replacement's complete expected aggregate in the same transaction that writes its decided state. Segment identity and update time alone do not identify the source facts: progress may advance at the same timestamp. Event projections without an explicit expected aggregate must be a Domain-authorized transition from the currently stored Run; storage adds no alternate lifecycle or accounting rule. Resume persists the complete decided progress. Terminal EventCommits carry their Run as the sole source of outcome, without a separate outcome field.

Run decoding retains every stored lifecycle fact before Domain restoration. A running or waiting row cannot hide an outcome, failure, or finish time behind its coarse state; contradictory durable records fail the read, including recovery reads. The terminal Unix-epoch finish time remains distinct from an open row's absent finish time.

Archive-owned Session, Run, Item and offloaded-result instants must survive their durable nanosecond representation exactly. `instant.Validate` owns that range; aggregate construction and transitions enforce it before a restore can retire existing resources. Tool-result blobs store creation nanoseconds rather than truncated seconds. The renamed storage column makes former data directories incompatible, with no implicit conversion. Transcript content decoding retains text, media type and bytes together so the Domain's content union can reject contradictory fields instead of validating a cleaned projection.

Goal, Plan and agent-memory construction, reconstruction and transitions enforce the same exact range. Pending handoffs, child-start reservations and invocation journals apply that shared representation guarantee before storing their operational timestamps. No boundary converts an unrepresentable instant into a different valid one.

Model and Tool attempt journals encode an absent settlement with SQL NULL. A started attempt has no settlement; every terminal attempt has one ordered settlement instant, including the Unix epoch. The schema preserves this presence contract and readers decode it directly rather than treating a numeric instant as absence.

Schedule owns millisecond canonicalization and cursor presence. Storage uses nullable cursor columns, preserving the Unix epoch and negative instants in due scans, claims, recovery pagination and acceptance. An occurrence owns its Schedule/due identity; indexed columns are bound to its canonical encoding rather than independently editable identity facts. Session flags have one exact boolean storage encoding, shared by reads and catalog ordering. Feedback observations retain their Domain-owned creation nanoseconds and exact instant range through trajectory export.

Schedule list pagination encodes the same millisecond coordinate as its Domain and storage, including times outside the narrower Unix nanosecond range. Its query namespace rejects former nanosecond cursors instead of interpreting them as millisecond positions.

Resume passes the claim's complete committed Items to the reducer. Each open Tool retains that immutable Item through settlement or abandonment; it does not reconstruct identity, safety classification, or approval verdict from execution metadata. The executor's admitted attempt input is a separate observation that may differ after edits or hooks and becomes the Tool's effective input when settlement commits. Accepted question events derive from those same committed Items rather than a separately authored answer list.

Goal lifecycle and incarnation-local usage are read in one storage transaction. Usage remains a fold over terminal Runs; a read cannot combine an earlier Goal revision with accounting committed by a later transition.

The Schedules backend owns every definition revision transition. `Claim` derives
the next Schedule and its captured occurrence; the private SQLite transaction persists
both under the original revision and due cursor. Runtime opens Session/Run and records
its own acceptance receipt atomically against current installation authority. Backend
acceptance then settles the private pending entry and applies `AcceptRun` to a surviving
definition without moving its cron cursor. Replayed acceptance changes nothing, including
after Session or Schedule deletion. Manual preparation requires its source Schedule;
captured dispatch survives later deletion. Revision exhaustion rolls back private acceptance
and leaves the same pending identity available for reconciliation.

A value is validated where it enters the process, and read everywhere else. The boundaries that own that answer are the ones facing something untrusted: a use case turning caller input into a domain value, an adapter parsing a remote server's reply, and a store decoding its own persisted rows. An Application that re-checks identity, uniqueness or field agreement on the way back out of its own port is not defending the product — it is a second implementation of a rule the producer already owns, and it drifts. Uniqueness stated by a primary key, a lookup keyed by the identity it was asked for, and a projection whose contradictory states the producer clears at the transition are all facts to consume, not to reprove. A test that reaches this code through a fake port returning something the real one cannot produce is freezing the defense, not the contract.

Production construction consumes the complete storage bundle opened by persistence. Plan, Goal, permission, mutation recovery and role persistence are always wired; absent user configuration is stored state, not a missing implementation. Memory review, curation, ledger, watermark and search are owned by the optional Memory backend. Schedule definitions, claims, pending dispatch and acceptance are owned by the optional Schedules backend. Runtime owns the dispatch wake-up and atomically accepts Session/Run openings against current installation authority. Private backend command receipts and Runtime Run acceptance receipts record different facts. Memory search may use keyword ranking without an embedding provider. Narrow use-case tests supply their own collaborators without adding partial production configurations. Hook execution and management share one resolver built from the user home and durable trust store. A project with no hooks or revoked trust still has complete inspection and trust-management use cases.

The selected `flame.skill-learning.v2` provider owns Skill discovery choices, mining, proposal slots and original review decisions. Run checkpoints retain the source-selection command and activation. Runtime enumerates trusted roots and installed readers, captures exact commands, admits human review, and applies checked file publications. Provider withdrawal revokes its pending work. The authored library and its physical publication evidence remain with the filesystem owner.

The prompt-source adapter resolves Skill source precedence once per consumer.
An execution's callable names, source authority and installation dependencies derive
from that same immutable selection; metadata discovery cannot omit a dependency for
an otherwise callable package resource. Directory changes never retarget an existing
execution or reveal a shadowed source. Interactive reads resolve again; selected
authored documents remain editable, and installed resource reads retain live authority
and byte verification at the package boundary.

Every goroutine has one owner, stop condition, and join path. Request cancellation governs the request; accepted Run execution uses a Runtime-owned lifetime. Transport disconnect does not implicitly cancel durable execution.

The Run pump releases a terminal executor after consuming its committed observations. Runtime shutdown also releases retained executors, including parked ones. Executor release drains Scope and joins its projection workers before returning the captured Tool and model leases.

Language-server clients own their launched process group, including descendants left by a launcher. Initialization failure, natural launcher exit, and shutdown share one stop operation and join the process waiter. Inherited output pipes have a bounded close delay, so a descendant cannot indefinitely prevent resource reclamation.

Authoritative execution publication has no fixed wall-clock deadline. Admission follows its execution context; observed model and Tool outcomes survive execution cancellation until the product owner releases the executor. Release cancels outstanding publication waits when the Run pump stops consuming. Tree reconciliation and final effect inspection follow their owner lifetime. Best-effort lifecycle notifications, refetchable hints, and cleanup callers retain bounded waits. Auxiliary model resolution and generation follow their caller's context, including required compaction, without an adapter-imposed timeout.

The execution registry owns each Interaction session from assembly until release
succeeds. Publication adds a callable index; it does not acquire the resources.
Waiting-tree probes and failed restores use the same release path as live roots,
including killing and joining an unpublished restored Process before closing its
Engine. Cleanup failures retain the original error and remain owned for shutdown.
Closing admission also rejects publication; shutdown joins admitted assembly
before taking its resource snapshot. Delivery similarly retains each invocation
until its handler returns or transfers ownership to a stream, including panic exits.

A Goal drive retains its join handle until its goroutine completes, including when a lifecycle caller stops waiting. Commands and recovery share the Session mutation lock, so recovery cannot mistake an accepted Goal awaiting drive launch for abandoned execution. A successor joins the previous drive before taking its registry slot.

Detached shells remain Runtime-owned after the Tool call and Run that launched them. Changing a Session's workspace or isolation policy stops that Session's shells and retires its derived context and isolated copy before exposing the replacement. Session deletion and rollback stop the same owned processes; a destructive working-tree restore additionally stops shells below the shared workspace across every Session before touching files. History or file rollback discards the old isolated copy so removed effects cannot reappear in a later Run. Runtime shutdown stops shells before destroying the isolated directories they may still use.

The shell owner scopes individual handle lookup and stop to the calling Session. A shell ID carries no authority across Sessions; host teardown remains explicitly scoped by Session, workspace, or Runtime. Shell output bytes use Scope's content encoding through foreground completion and incremental reads, so binary bytes and incomplete UTF-8 sequences cannot turn an observed command result into an encoding failure.

Foreground Run and Session commands wait, with caller cancellation, while an in-process recovery probe holds their Session. Recovery is an internal consistency check, not a user-visible live execution conflict. Genuine live Run and destructive-mutation conflicts still reject admission. The Gate releases its reservation and publishes availability under the same mutex. Run admission, mutation admission and startability waits resolve aliases to the same physical working-tree identity, including a missing suffix needed during recovery.

Process-local authority follows the facts that justify it. Working-context construction requires the user home and the agent-memory, Goal, Plan, and hook readers; absent user content is an owner-provided empty result. Session cleanup requires the working-context, tool, and shell owners at construction. Segment effects require a context invalidator and clear derived Session authority only after confirming the compaction commit. Replacing, rolling back, or compacting effective model context clears that Session's read-before-write evidence. Restoring a working tree clears such evidence for every Session that observed paths below the shared workspace.

The distribution preset chooses the built-in workspace Tool offer for new Runs.
The root and delegated manifests capture that choice through the execution
checkpoint, alongside the original background restrictions and installed
Tool bindings. Restoration uses the captured offer. Runtime owns filesystem
authority, per-call approval and direct workspace inspection.

Context compaction is decided only at an imminent main-model call from that call's complete request footprint: instructions, durable and transient messages, Tools, model options, provider limits, and provider-native counting when available. Protocol message count and Run completion are not pressure signals. The Compactor computes an immutable proposal through a read-only port. After request preparation succeeds, the Application commits history replacement, exact Run-watermark replacements, and the Compaction Item through one acknowledged execution fact and one storage transaction. Events propagate that confirmed commit. Preparation failure writes nothing; subsequent provider or event-publication failure cannot erase the committed compaction.

The root Exit and successful Run terminal commit include the outstanding
maintenance targets and any conversation input those targets require. The live
executor processes that plan before closing the Segment stream. Startup processes
only plans left by the previous Runtime. The plan tracks pending contributions;
original command records and provider receipts own dispatch and outcome. A
committed Tool or Run outcome remains authoritative throughout maintenance.

The bounded summary transcript retains Tool call identities, names, arguments, and result error status alongside output. Summarization may reduce content but must not erase the operation that produced it or turn a failed operation into apparent success. Request budgeting uses the complete model request; auxiliary transcript rendering does not own a competing size estimate.

That boundary first commits completed Delegate results already present in the imminent request. Durable context comparison must observe those results even when background reconciliation has not run yet, including after canceling a waiting sibling and restoring the parent.

Required compaction resolves its current lifecycle Hook policy before calling the summary model or rewriting history. A configuration or trust-read failure stops compaction and preserves its cause. Hook command, observe-only lifecycle Hook, refetchable Tool projection, Skill usage recording, and post-Run maintenance failures produce diagnostics without requiring an active tracing span. The committed Tool result and Run outcome remain authoritative. Utility calls during model request preparation retain their active Segment binding.

Working-tree checkpoints are scoped by both Session and canonical workspace identity. A Session relocation may retain independent history for each workspace, but a Run checkpoint can only restore the exact workspace that produced it; the storage adapter verifies the complete persisted identity before any Git mutation.

Session import replaces history without importing working-tree boundaries. The
replacement commits a resource retirement in the same transaction, so the prior
checkpoints and isolated copy belong to a retired generation even when the archive
retains the same Run identities. Until every cleanup succeeds the retirement keeps
the Session fenced, and its next exclusive admission retries the cleanup. No file
restore can claim that an old boundary describes an imported Run.

Process-local notifications carry no product truth. They wake consumers, which reread durable projections.

## Internal value ownership

Synchronous calls borrow mutable inputs until return. A store or adapter that returns a newly decoded slice transfers it to the caller; retaining or asynchronously using mutable data requires an independent snapshot. Immutable Domain values share their private representation across containers and copy mutable inputs or projections only at their boundary. Validation protects external input and persistent decoding, rather than repeatedly reconstructing an already-valid value.

## Package shape

Large rings may use `ring/context/package` where a context contains several peer packages. Namespace directories contain no Go facade. Direct ring packages are reserved for ring-wide mechanisms or aggregates that also name their context.

Keep related behavior in responsibility-named files inside one package. Split a package only for a distinct aggregate vocabulary, workflow lifecycle, external translation, or reusable mechanism. Merge forwarding, identity-only, helper-only, and one-concept packages into the owner that gives them meaning.

## Verification

Tests protect observable protocol and binding behavior, Domain invariants, Application transaction ordering, strict persistence, recovery, execution lifecycle, and dependency direction. The primary lifecycle matrix covers Goal, Plan, steer, HITL, interruption and resume, compaction, long context, long execution, provider failure, restart, and recovery through one Runtime. Architecture tests prevent outer dependencies from leaking inward and keep public SDKs at their adapters; they do not freeze private filenames, fields, function inventories, or exact package counts. Multi-client, multi-server, and race scenarios need evidence that Runtime owns that concurrency.

Tool references belong to `domain/run/tool`. Concrete sources attach references
and authority fingerprints to executables; Scope's capability traversal retains
them through decorators. Execution freezes these facts in its tool deployment
configuration and binds restored approval prompts to the exact reference, model
name, arguments, and authority. Built-in interpretation dispatches only on
built-in references. MCP configuration owns endpoint authority, MCP exposure
owns visibility, and approval policy alone owns standing allow/deny decisions.
A source change makes rules stale by comparison with current authority; removal
also cascades its persisted MCP rules and exposure rows.
Exposure snapshots advance from acknowledged registry writes under the MCP
mutation lock. No post-commit registry read can leave a disabled or deleted
source exposed; a live-detachment failure still closes that exposure gate.

## Managed feature lifecycles

Memory and Schedules use the [first-party backend contracts](../../plugins/README.md).
Each installation's private database is separate from the Runtime database. Human
bindings and portable views are projections over that same backend; Scope Tool
calls retain installation-qualified identity. The host has no parallel semantic
implementation. Closing a view only retires its presentation.

Installation changes admit at most one enabled owner for each closed service kind.
Dispatch rechecks current enablement and the exact connection generation. Model
capabilities are local, bounded and invocation-scoped; their retirement cancels
and joins model work. Runtime never supplies its bearer or provider credentials.
Schedule dispatch records Run acceptance in the opening transaction, and later
source withdrawal cannot cancel that accepted Run. Pending captures remain private
and are redelivered with stable identities after reenable or restart.

Application builds use the repository workspace. First-party backend sources
live beside their declarations and UI in `plugins/<name>/backend`, inside the
`plugins` workspace module. Feature implementation packages stay under each
`plugins/<name>/internal` directory; external consumers use published contracts
and the installed executable. Runtime tests use generated consumer codecs rather
than private plugin implementations. The author
exporter repackages each plugin as one independent, separately versioned module with
content-addressed SDK source archives and vendored dependencies. Its build runs with
GOWORK=off and emits a precompiled installable ZIP.
Runtime installation never builds source or installs toolchains. The pre-release schema
policy refuses old stores; this boundary has no compatibility readers or migration
fallbacks.
