# Flame Runtime

Build the Host, runner, backend SDK and plugins with the Frame and Scope versions
selected in [the Runtime manifest](go.mod). A release contains one `manifest.json`
and its artifacts. Binding identities use Frame's canonical document, and Scope
logs derive Effect intents from their Steps. Finish accepted work with its original executable and preserve
the old data directory; start the upgraded application with a fresh development
directory. Frame 0.9 rejects the 0.8.1 SQLite schema. Drain the original sessions, settle outstanding receipts, and rebuild and approve plugin archives with the matching Host, runner and SDK before reopening. There is no automatic state migration or old-protocol adapter. Host
restoration reads its original Authority under maintenance admission and confirms
its own projection, while Flame supplies exact retained plugin definitions and
restores its own business bindings.

Delivery selects an operation problem's registered kind explicitly. Diagnostic
causes cannot reclassify an output defect as a caller error; cancellation stays
observable beside the original public failure for in-process callers.

A Run observer can stop independently of the executing Run. The Go binding
preserves the cancellation cause for Run and Runtime observations. When a
subscriber falls behind the retained authoritative events, its stream reports
`replay_unavailable` so the caller can attach again from a coherent snapshot.
The shared Go `runevent.Kind` catalogue supplies Run event reliability. The
Runtime journal, replay cursor projection, preview suppression and generated
client bindings all consume that classification.

Core `2026-12-05.1` serves browser Realms through the Frame 0.9 control protocol.
Rebuild Web clients and component archives against the matching SDK.
Managed backend MCP frames admit up to 1 MiB including the newline terminator.

Core `2026-11-29.2` accepts Run replay cursors on `runs.subscribe`.
Core `2026-12-02` returns the original acknowledgement of a keyed `runs.start`
or `runs.resume` redelivery as an HTTP JSON document. The Go bindings return
that acknowledgement with a nil event iterator. An initial opening attaches
an observation. Subscribe with the acknowledged Run and Segment identities
to open a new observation.
If the accepted Segment is recovering, subscription waits for its journal
within the caller's lifetime. A Segment that finishes or changes before its
journal becomes available returns the corresponding Run state.
Go callers pass `protocol.CommandOptions` to start and resume. Rebuild Protocol
clients and installed consumers together for the new version.

A configured Web distribution must include its current build policy. The shared
`local-runtime/webassets` delivery verifies registered artifact bytes, applies
nonce-based script CSP and main-document embedding denial, and keeps HTML
`no-store` with unconditional fresh 200 responses. Only build-proven fingerprint
URLs receive immutable caching; unversioned public resources remain updateable.
Protocol responses retain their own no-store policy.

Local HTTP requests in token-free mode must use the loopback listener authority. Browser origins must be the listener origin or an explicitly allowed UI origin. OAuth token forms may follow redirects only within the original issuer endpoint origin. If a system browser cannot open, configure its launcher and start a new sign-in attempt.

HTTP RPC scalar metadata occurs at most once. Repeated credentials, content type,
method hints, command identities and replay cursors are refused before dispatch;
transport order cannot select an authority from competing values.
Core `2026-11-27.3` carries HTTP error correlation on the `Request-Id` response
header. Both Go peers use the shared `protocol.HTTPProblem` diagnostic body,
which supplies the generated TypeScript projection.
Core `2026-11-27.7` requires caller-chosen idempotency keys to contain 1–255
visible ASCII characters without spaces. Dispatch and receipt lookup accept
the same exact key. A present empty HTTP key or namespace is invalid. Omit
both headers for commands that allow unkeyed dispatch.
Core `2026-11-27.8` accepts `expectedDecision` on `approval.forgetRule`. Runtime
checks the committed rule's decision in the same transaction that records the
acknowledgement. The MCP auto-approval switch uses it to withdraw the allow
decision it displayed.
Core `2026-11-27.10` binds Goal commands to the observed incarnation. A new
Goal requires an empty session slot. A replacement must name the existing
incarnation in `replaceIncarnationId`. Update, stop, resume and clear use the
incarnation from the Goal read or start receipt. Usage changes within that
incarnation do not make a command stale.
Core `2026-11-27.11` lets `projects.list` read the entire catalog when
`archived` is omitted. A supplied boolean selects that archive state, and a
continuation cursor belongs to the selected filter.
Core `2026-11-27.12` uses the connector's observed revision when editing or
deleting a user MCP server. The connector commits against that same revision,
so another edit or re-creation under the name cannot redirect the command.
Protocol admission checks enum values throughout each request, including plugin
server and skill configuration maps, before creating a command receipt. A caller
can correct an invalid enum and retry with the original key.
Plugin configuration also admits the spelling of input IDs, MCP server names,
and skill names before reserving a command receipt. The selected release owns
whether a well-formed name exists in that installation.
Protocol rules use the members in the received JSON document or the document
produced by Go's JSON encoder. A Run start admits one Session target. An omitted
Session export format selects JSON, and an explicitly empty format is invalid.
Core `2026-11-27.4` also distinguishes a supplied request protocol version from
omission. A supplied version must equal the Runtime's version. HTTP requests
that omit the member use the current Runtime protocol.

Run accounting retains unreported model identities until the first reported usage. Missing cache partitions yield an unknown price when the catalog could charge different amounts. SQLite stores model subtotals when attribution is available and derives their aggregate on read. An unattributed report stores its total alone. Start this build with a fresh development directory and retain the previous one for the corresponding Runtime.

Read-only Git status, diff and file listing compare the workspace against an isolated metadata view. It retains the original HEAD, index (including linked worktrees and split indexes), object store, path attributes and ignore rules. Repository hooks, external clean filters, lazy remote fetches and recursive submodule worktree scans cannot run as part of a query. Changed submodule commits remain visible. Set the process temporary directory outside the worktree so inspection cannot enumerate its own metadata.
Git opens split-index companions only in the private view because opening one
also refreshes its expiration timestamp.

Git LFS comparison checks working bytes against the indexed pointer's size and
SHA-256. Metadata-only differences disappear, and changed assets appear as binary.
Structured diffs retain the path and line counts of a patch containing non-UTF-8
bytes. The file shows an encoding notice in the text preview, and a raw text read
reports that encoding error.

Workspace filename suggestions use the optional `nameQuery` of `workspace.files.list`. The Runtime ranks the complete admitted file set before paging. Exact paths precede basename and path subsequences. The glob matcher compiles each bounded pattern once per listing.
Listing a selected directory uses that directory's Git repository and presents
paths relative to the workspace. Ignore queries use literal directory entry
names and Git's NUL-delimited pathname protocol.

Session reads, workspace catalog grouping and Session filters use the stored
workspace reference. Filesystem inspection refreshes its availability and
repository root. Resolving a new workspace selection canonicalizes its path.
Run opening, Tool approval and restart recovery use the Session's exact workspace.
Trailing spaces in a directory name also belong to its identity when loading
instructions. Recovery retains the Session's Project and isolation setting.

Task worktrees live under the Runtime data directory. Each `task-worktrees/<id>`
checkout has a sibling catalog file identified by the same task ID. Create a task
from a local Git branch or a commit, then open an ordinary Session with the
resulting workspace.
An optional setup command runs in place with the restricted macOS sandbox and
retains its exit status and bounded output. Admission binds the original key to
the resolved commit, destination and setup command. The writer publishes a
catalog entry once the registration and setup have settled. Other tasks stay
available during setup, and the same repository can prepare another task.
The main checkout is independent of task setup and edits.
Explicit request cancellation stops setup while keeping the registration and
recording the interruption. After a forced exit of the serving Runtime, the
writer completes the admitted creation and retains the result under its original key.
Registration uses the shared Git repository. The selected checkout remains the
handoff destination. Handoff previews bind tracked and untracked
changes to the original checkout's branch and HEAD. Accepting a current preview
stages its changes in that clean destination. The writer verifies the approved
branch and commit and holds Git's reference locks through staging. A switch to
another branch at the same commit requires a fresh preview. The preview and
receipt carry the exact patch that Git applies. Text patches must be valid UTF-8.
Git's binary patches retain arbitrary file bytes. Use the `diff` attribute in `.gitattributes`
to mark files that Git should treat as binary. The release writer checks the
owned registration against its original base in a Git reference transaction.
It holds the HEAD lock and any attached branch lock through Git's non-forced
removal, even if the checkout directory is missing. Git refuses non-ignored
untracked files even when a repository's status preferences hide them.
Release retires the catalog file and leaves unrelated files beside the checkout
in place. Release is blocked if a Session's saved workspace path lies inside the
checkout or resolves to a directory inside it.
A worktree moved with Git appears unavailable. Move it back to the managed path
or remove its registration in Git before releasing the task. A checkout without
a matching Git custody stamp appears unavailable and stays on disk.

Starting with protocol 2026-11-28.4, creating, applying and releasing a task
worktree require a caller-retained idempotency key. Go callers supply it in the
call metadata and direct HTTP callers send the `Idempotency-Key` header.
The TypeScript SDK supplies and retains the key through its command journal.
If preflight is canceled, the caller can retry with the same key. Once Runtime
admits the Git write, it settles the receipt under that key even when the
caller disconnects. Reusing the original request and key returns the receipt.
The current Git capability gates first execution. The same store can replay a
recorded response after Runtime restarts without Git.
The worktree writer companion owns admitted creation, handoff and release
through the native Git command and publication of the original receipt. It retains
its workspace lease across serving-process exit. A replacement Runtime joins
those writes before admitting workspace activity and consumes each completed
receipt through its original key. Loss of the writer itself can leave an
admitted operation unconfirmed.

Protocol 2026-11-28.9 requires a caller-retained idempotency key for
`sessions.fork`. Confirming an independent worktree fork binds the key to the
approved checkout recipe and copied Session history before Git registers a
worktree. The worktree writer records its own result, and Runtime consumes
that result in the SQLite transaction that publishes the child Session and
its original receipt. Before admitting requests, a replacement Runtime
publishes completed writes and, when Git is available, starts admitted
commands whose writers never began. A writer admission without a receipt
keeps the command pending. Replaying the key uses the admitted snapshot
even if the source changes. Completed receipts remain available without Git.
Use a fresh Runtime data directory for development checkouts whose old fork
catalog entries still contain the former approval and checkout digests.

The [Background work plugin](../plugins/project-background/README.md) displays
recent accepted background Runs and links to their original Sessions from
Project Home. A schedule or file watcher can capture a Project ID when
configured. Claimed events freeze their source version and keep their original
Run command identity across retries. Project settings pause new admissions and
set simultaneous and UTC daily Run limits. Waiting Runs occupy an active slot
until terminal settlement. An accepted Run counts for the day even if its
Session is retired. The GitHub review view opens the original work by
repository, number and optional revision. The GitHub contribution owns saved
Project review references, follow settings, decisions and publication receipts.
Use a fresh Runtime data directory after removing review references from the
Project policy schema. Re-enter any saved references in the installed GitHub view.

Core `2026-11-30.1` accepts named events from authenticated background
backends. Runtime records the backend's installation and release with each
accepted Run. Event identity is scoped to the installation and survives
release replacement. A trigger can restrict a new Run to an explicit workspace,
local read/search and approved additional tools, an exact model, and direct
child Runs when negotiated. Rebuild Runtime, protocol clients and trigger
packages together. The original Run store and checkpoints require the original
build. Use a fresh Runtime data directory for the new schema.

Protocol `2026-11-30.2` projects installed `afterRun` contributions and
`composerStatus` components. After a root Run completes, Runtime reads its committed work
and dispatches original commands to the enabled [maintainers](../plugins/README.md#completed-run-maintenance).
The selected Memory and Skills releases declare participation. Install and
select their current releases and rebuild Runtime protocol consumers together.

Protocol `2026-11-30.3` projects installed terminal views that read registered
Runtime queries. Rebuild Protocol clients and use the current Providers, MCP,
Hooks and Skills packages for their terminal lists.

Protocol `2026-12-01.3` admits the installed `goalEditor` component for a Goal's
original workflow author. Rebuild the graphical Host and component packages
with component runtime profile 17.

Protocol `2026-12-01.4` adds native terminal actions to installed terminal
views. Rebuild Runtime protocol clients and install and select the current
Feedback and Trajectory releases to enable their terminal commands. Feedback
captures the exact source and Session transfers keep local file interaction in
the terminal. Session persistence and annotation receipts use the existing
Runtime commands.

The optional [Code Mode plugin](../plugins/code-mode/README.md) evaluates
JavaScript for `run_script`. Runtime captures the selected engine with each Run
and owns the per-call grant to admitted read-only Tools, command cancellation
and the Run's record. Select the installed `code-mode` provider to offer this Tool.

Core `2026-11-26.2` classifies `tools.invoke` as a query. Its direct `read`,
`glob` and `grep` tools observe the current workspace on every call. Go callers
use `CallOptions` and TypeScript callers can use `queryJSON`. Rebuild Runtime and
clients together.

Core `2026-10-30.2` admits client-scoped `clientEffect` components. Rebuild the
graphical Host and public component SDK together, then select the current
Trajectory package bytes to receive its installed export commands. Effects have
no view navigation metadata; installation and resource admission remain Runtime-owned.

Core `2026-10-30.1` exposes installed locale metadata and `plugins.readLocale`.
Rebuild Go, TypeScript, CLI and Desktop consumers together. Locale catalogs are
bounded static JSON resources of the exact selected, enabled release, independent
of executable components. Workbench translation packages are independently
installable; existing installations do not gain them through a compatibility
registration. Language preference and English fallback remain client-owned.

Core `2026-10-29.1` removes the built-in HTTP Tool and its `online` configuration.
The installed Web package owns HTTP execution, network grants and original request
receipts. Configure its `http-allowed-hosts` input explicitly; no former environment
overlay or built-in Tool identity is accepted. Rebuild protocol consumers and select
the new Web release together. Retain the old data directory and finish unresolved
work with its original executable; the new Web command schema requires fresh data.

Flame Runtime is the local product backend for Flame. It owns durable agent semantics and exposes the same behavior through an in-process Go binding and the Runtime Protocol.

Atomic Session/Run openings admit an omitted workspace and use the same default
workspace projection as ordinary Session creation. An explicitly supplied empty
workspace remains invalid. Acceptance lookup retains the original omission and
request identity; retries do not resolve a different default into that request.

An opening conflict identifies the Session's active root Run so clients can
target the operation that holds Session admission.

Installed model Tool dispatch commits its immutable caller/source alongside the
original pre-call observation. `installed_tool_callers` retains only logical
caller, installed Tool, release and source authority, independently of transient
checkpoints and deleted Session/Run material. Background restoration checks that
exact evidence against the authenticated current Actor; it cannot invent another
caller, borrow a replacement release or resurrect a completed execution member.
Published commands retain their existing routing owner. Neither record contains
a plugin business result. The additional private routing schema requires a fresh
Runtime data directory; incompatible directories are refused without conversion
and must be retained separately.

Run and Session scopes carry their own model publication authority. Post-segment
maintenance enters the finishing Session's scope. A selected session-title provider proposes the name through a bounded
utility model grant. Title generation keeps the triggering caller's provenance
and records its usage against that Session.
The originating Run reserves title maintenance before releasing its Session
admission. A committed Session restore or deletion revokes the reservation
even if a later import reuses its ID. A committed history rollback revokes it
when the originating Run is removed. An explicit title takes precedence over a
generated title.

A keyed rollback commits its reply and any history cut in one transaction. Its
receipt retains the original dropped Runs and opening inputs so a retry can
restore the same draft after a Runtime restart. A file restore reserves its
original key with the workspace intent before checkout. That intent holds the
Session and working tree until the receipt commits, and recovery completes the
same rollback before admitting later changes. This schema requires a fresh
Runtime data directory. Retain earlier data separately.

Session forks capture conversation history and the recorded Run Plan boundaries
in one read snapshot. Each copied root Run retains its original Plan content and
author under its new identity. Later forks and rollbacks in the branch can use
those boundaries after the source Session is deleted. A recorded empty Plan
clears the branch's current Plan when rolling back to that Run.

A keyed Session edit, deletion or archive import commits its original reply
with the Session transaction. A retry can recover the same acknowledgement
after restart or a later edit. Resource retirement becomes enforceable after
the history change and acknowledgement commit. Admission holds the Session
while settling its current retirement and preserves the cleanup error if it
fails. A Goal pauses on that error and can resume once cleanup succeeds.

The plugin distribution includes a `preset.json` file beside its release
directories. Its `packages` object names the included directories and sets their
initial enablement. Its `providers` array chooses initial providers by package
identity and contribution from the enabled packages. Bootstrap derives selection
roles from the published declarations and validates the catalog before installation.
A distribution can declare an empty package object and an empty provider array.
Supply the preset when starting with a fresh data directory. User enablement
and provider selections persist across subsequent starts. The preset's optional
`instructions` supply the distribution persona. Runtime
captures the text and its digest as the first instruction source in new Runs,
before Project instructions and agent documents. Recovery uses the captured
instructions from the original Run.

A distribution preset must declare `workspaceTools`. The bundled `coding`
profile offers workspace reads, searches, edits, patch and the configured Shell
Tools. A `read-only` research distribution offers built-in workspace reads and
searches and can use installed research Tools under their existing policy. The
profile selects the default model-visible workspace Tools. Installation and
approval still decide authority for actual calls. New Runs use the selected
profile. Runtime restores accepted Runs with the choice captured at admission.
An initialized data directory can open without the distribution catalog; new
Runs then receive the `read-only` built-in workspace Tools. First initialization
still requires a preset.

The preset can select two trusted native adapters at Runtime startup. `shell`
names an absolute interpreter that accepts `-c`. The bundled distribution uses
`/bin/sh`. An omitted interpreter withdraws the Shell Tools. Runtime applies
confinement to the chosen interpreter and continues to own the process group,
Session association, retained output and stop or release operations. A waiting
Run retains its offered interpreter binding, including the executable digest.
Upgrade deployment executables with Runtime stopped.

`workspaceGit` selects an `executable` and a `writer`. The executable may be an
absolute path or a name resolved once on the Runtime machine. The writer is an
executable companion beside Runtime. File browsing and model search use the same
Git executable as status, diff, watches, checkpoints and the worktree writer.
Without this adapter, ordinary filesystem reads and searches remain available
and Git capability is unavailable. The writer receives the exact Git path
through its launch arguments and retains the original lease and receipt.
An admitted fork can start only with its captured Git and writer binding.
Runtime can consume the existing receipt when the Git workspace adapter is absent.

Rebuild Runtime and the worktree writer together. The fork journal schema
records the backend identity. For a development data directory created with
the earlier schema, finish pending worktree operations with the corresponding
build and open the new build with a fresh data directory.

Runtime is not another agent framework. Scope owns process execution, strategies, tools, and provider libraries; Runtime adapts those capabilities to Flame's Session, Run, Goal, Plan, persistence, recovery, and protocol model.

Scope owns complete Tool failure classification. Runtime uses
`tool.ClassifyFailure` for dispatch and original-result recovery: independent
joined errors cannot establish a definite result. A plugin's classified Failure
retains its diagnostic cause inside that outcome instead of joining it as a
second outcome. Accepted human answers use Scope's public Signal constructor
for exact receipt reconciliation and the current wait's `ResponseSignal` for
fresh admission.

Canceling a dispatched model stream does not prove its remote outcome. If its
original final response is unavailable, the Run finishes as lost with its
unresolved Effect evidence. After clean terminal settlement, cancellation reports
`run_finished` instead of claiming a confirmed canceled Run. Goal stop still
pauses its own drive and preserves that Run's unknown consumption for an explicit
resume.

Set a positive `maxModelCalls` on `runs.start` to limit the model endpoint calls
attributed to that root and its delegated Runs. The original acceptance fixes the
limit, and continuation keeps the same budget. In-flight and unknown endpoint
attempts consume slots. An endpoint proved unexecuted releases its slot. An
admission that would exceed the limit is refused before contacting the provider.
A conversation that encounters the refusal ends with `model_call_limit`.
`runs.get` and Session exports include the root's captured limit. Reported usage
and prices still come from the original provider evidence.

Goal commands commit the workflow author's decision against its captured Goal
version before retiring the previous drive. A rejected or superseded decision
leaves the drive running. A replacement waits for the previous drive to finish
before admitting its first Run. The `Revise` workflow signal edits the captured
objective in one decision, including while the Goal is active.
Keyed Goal creation, revision, resumption and removal commit their replies with
the Goal decision. Drive changes and Goal notifications follow that commit.
Core `2026-11-26.1` makes `goals.stop` an acknowledgement. The pause and its
receipt commit together before retiring the drive. Query `goals.get` or the
Session snapshot for current usage, which is derived from the original Run's
terminal write. Rebuild Runtime and clients together. Finish pending commands
with their original build and retain that directory separately from fresh
development data.

A Goal-owned Run records its pending workflow decision in the same transaction
that parks or finishes the Run. A later boundary of the same Run replaces its
pending decision. After restart, the original author can pause the Goal for
a question that still awaits input or settle the Run's terminal outcome.

MCP catalog restoration finds retained bindings that share an exact Frame Unit
with the requested catalog plan. Under Frame admission it rechecks the original
binding's digest and its current business references. If the owners have settled, the
earlier catalog snapshot requires no restoration and cannot authorize original
execution. Current catalog acquisition proceeds through its ordinary plan;
storage failures and unavailable original sources remain explicit failures.
The original acquisition context and Frame Host lifetime own cancellation.
An SDK cleanup cancellation marker cannot end either live owner or erase a
confirmed transport refusal. A backend description that contradicts the original
capability contract is a refusal of that binding. The acquisition records its
conclusion before the connection attempt adds retirement diagnostics. Frame
channel write closures are translated at the MCP transport boundary. Storage
failures and unconfirmed recovery or release evidence remain inconclusive.

Unknown catalog pricing preserves unknown cost, including an empty rate schedule
with reported zero usage. Model listings expose effective base-band cache rates:
an omitted catalog cache rate uses the input rate, while an explicit zero is free.
Scope owns cost calculation and threshold selection; historical settled costs
are not repriced. Pricing validation failures return through the endpoint boundary
while retaining the original generation, usage and unknown cost in the journal.
Scope's execution storage now retains its canonical append-only log and Flame's
prepared provider requests in one acknowledged head. The earlier snapshot shape
is incompatible. The existing BuildID boundary rejects incompatible checkpoints;
finish waiting work with its captured executable or use a fresh data directory.

Scope's public contracts own framework behavior. Tool discovery implements
`interaction.AdvertisingTool`; Tool wrappers explicitly preserve concurrency,
direct-result, input-validation and advertisement capabilities. Ordinary Tools
execute as Effects in their owning Interaction. Delegated tasks use
`workflow.Adapt` around an Interaction, with one product Run for the task and its
inner model loop. Restoration reads `interaction.HistoryProjection.DelegateAttributions` from the
complete log and uses the acknowledged tree's statuses.
Each resolved Tool group binds once per assembly. Nested delegate depths share
that immutable ToolSet. Deployment identities read the admitted contracts, so
later source-definition changes cannot rewrite an executing program's identity.
Each compiled Interaction owns one immutable history projection bound to that
program. Model and Tool sequence attribution comes from Scope's committed call
intent; request-preparation metadata is only checked against that sequence.
Settlement decoding receives the complete `run.EffectSettled` record so a
framework-recorded failure cannot disappear when its payload is absent.
Definite model failures settle through Scope without synthetic cancellation.
Model failures use `invocation.Failure` and `invocation.ClassifyFailure` for the complete
invocation. Nested failures cannot replace that classification, and known
generation remains available when later publication fails. Custom JSON codecs
describe their wire model with `JSONSchemaModel`.
Provider retry hints remain source evidence. Run failure policy decides whether
a hint applies to its classification, so authentication, rejection and internal
failures never acquire an invalid retry delay during translation.
The installed [model adapter](../plugins/providers/README.md) owns SDK clients,
provider profiles, native streaming, counting, embeddings and endpoint discovery.
Runtime captures its exact installation, original construction receipt and model
facts before staging a Run. Restart reopens that receipt without consulting current
credentials or provider selection. Request admission includes the full installed
process frame; compaction receives those same captured limits.

Endpoint model discovery in that backend calls the same Scope binding's `ListModels` API;
Scope owns authentication, HTTP admission and pagination, while Flame supplies
its resource budgets and product identity rules. Connection configuration contains
no model identity; chat and embedding construction receive the selected model,
while discovery needs only the connection. Perplexity uses its Responses
binding and endpoint-owned model catalog without a retired Sonar default.
Scope owns external wait acceptance and its checkpoint encoding. Finish earlier
waiting work with its matching executable and retain that data directory;
the existing exact BuildID admission boundary rejects incompatible checkpoints.

Managed Node entries use the same installed MCP activation as native backends.
The package owns only `managedBackends: [{id, runtime: "node", entry}]`; the
distribution owns the pinned companion, launch flags and execution environment
identity. Runtime resolves it beside the actual hosting executable and verifies
its selected bytes before evaluation. It never searches PATH, the workspace or
FLAME_HOME for Node. Missing or damaged companions fail the affected activation;
management, native and UI-only packages remain independently usable. Each entry
gets its own existing process, immutable release lease, frozen requirements and
call-scoped callbacks. There is no shared JavaScript supervisor or result store.

Build Runtime/CLI distributions with `make build-runtime` / `make build-cli` after
`make setup`. Ship the hosting executable with `frame-runner`,
`flame-worktree-writer`, and the companion
`runtimes` and `plugins` directories together.
Replace the complete distribution only while quiescent. Desktop attaches to a
Runtime and does not host backends; it does not ship an unused interpreter.
Core `2026-10-24.1` projects managed server declarations explicitly. Rebuild its
Go/TypeScript/CLI/Desktop consumers together. Backend protocol identity remains
owned by the compiled `frame.CapabilityProtocol` in `frame`. Usage Reports has a new private SQLite owner and
requires fresh installation data; retain the former installation/data separately.

Run accounting facts report every physically dispatched model call, including
unknown outcomes, original reported usage and captured per-call price. `Steps`
counts these calls; preparation failures without dispatch evidence do not count.
An adapter that proves the original request never executed withdraws the pending
endpoint observation and preserves the logical Model failure in the Run's history.
Installed model observers acknowledge the captured continuation's chunks and
completion. Runtime joins that continuation before settling the logical Model
call. A refusal before invoking the continuation establishes that no provider work
ran for that call.
An observer failure after provider completion preserves that response and its usage.
The Run reducer owns accumulation across calls and resumed
segments; terminal segment facts contain outcome, unresolved effects and duration.
Scope's committed model Effects supply call order. Waiting checkpoints restore
each surviving process's request calibration from its prepared input estimate and
the provider's reported prompt footprint. The Run retains its accumulated
consumption through compaction, waiting and resume. Unknown consumption cannot
become an exact priced total because a later response is known. Captured selected and
auxiliary calls now publish through the original execution member, with a persisted conversation/independent purpose. Independent outcomes
cannot write primary output or context. Both purposes retain unknown consumption
through live settlement and recovery, so known token counts survive while exact
total cost remains absent. Goal consumption derives from the same committed Run
metrics. Live settlement waits for nested streams to exit before reading physical
evidence, including observer failures, invalid chunks and consumer stops.
Existing settled historical totals are not recalculated on read or restart.
Each calling operation supplies its actual resource
limits; no universal Run/Goal cost ceiling is inferred from accounting totals. The journal now requires logical_purpose for logical
rows; old database shapes are refused unchanged by strict schema admission, without
a migration or an old-row reader. Public wire/export epochs are unchanged.

## Installed Tool proposals

Ordinary installed authors can contribute the published `ToolProposalContract`
through the existing ordered composition owner. Execution captures their exact
bindings and transitive dependencies before starting a Run. The original Tool
retains schema, approval and mutation authority: transformed arguments are
admitted before approval, executed unchanged and retained as canonical history.
Approval recovery consumes the saved final proposal without rerunning contributors.
See [`plugin/README.md`](../packages/go-sdk/plugin/README.md#tool-proposal-transformation) for authoring.

The private checkpoint now requires `tool_proposals`. Preserve earlier directories
and finish old waiting work with its original binary; no compatibility reader or
automatic conversion exists. Existing Core/backend wire versions and business
receipt formats are unchanged. Startup defers an original waiting probe while a
captured contributor's existing connection is still being admitted, without
waiting for its handshake or replaying work.
Later recovery reads that connection attempt's conclusion for the exact retained
binding. A proved original restoration failure loses the waiting tree; catalog
absence or another graph's failure supplies no such conclusion. Interrupted
activation waits, storage reads and unconfirmed process recovery retain their
causes without turning uncertainty into source loss.

Waiting recovery also preserves calls whose provider omitted usage. Run metrics
retain reported usage and unknown pricing; a later known report does not erase
its model breakdown or turn aggregate uncertainty into an exact price. Execution
restores its captured call counts without manufacturing reported-zero usage.

## Evidence retention

Physical model evidence has one journal owner. Run-linked rows follow the Run's
existing deletion lifetime, and their Session is the Run's Session by a composite
foreign key, so no reader re-checks the copy; Session-only rows cascade with that
Session. Unattached rows are retained without an automatic expiry. Failed Session
deletion rolls evidence removal back. Unknown consumption remains unknown after
restart and does not authorize another provider request. Pending plugin commands
retain their original activation/release until the existing command owner settles
them; there is no age-based permission to redispatch.

## Installed query streams

Core `2026-10-15.2` admits query and command streams through `plugins.stream`.
The contribution's exact method contract owns that distinction. A query has no
command idempotency key, route or private receipt; a command retains its original
route and receipt-only reconciliation. Core `2026-11-27.5` requires an
idempotency key for an installed plugin command before dispatch. The caller
retains that key to recover the original receipt. Go `BindPluginStreamingMethod` supports
both with `PluginCallOptions`, as does unary `CallPlugin`. Former Go stream
`CommandOptions` signatures are removed; typed/callback consumers migrate together.
The shared TS client and component SDK expose `queryStream` for reads and
retain `stream` for durable commands. Early consumer withdrawal cancels and joins
the original stream; missing final evidence never synthesizes completion.

Core `2026-11-27.6` carries a required `route` and the original `input` in
plugin calls, streams, and command lookups. The route owns installation, release,
contribution, callable contract, method, and target validation. A pending CLI
command records the same route shape and keeps the original input bytes.

## Never-dispatched command retirement

`plugins.retireCommand` and Go `RetirePluginCommand` use the original
`PluginCommandRequest` namespace and key. Commands records retirement under the
same Admission boundary as dispatch. For an identity that has yet to arrive, it
records retirement before a delayed request can bind a route. A prepared route
retains its original routing evidence permanently and releases its executable
dependencies. Repeated retirement is idempotent.
`plugins.getCommand`, unary calls and streams report `plugin_command_retired`
before invoking the backend. Dispatched work remains receipt-only even when
receipt evidence is unavailable.

The public TS pending-command handle exposes `retire()`, including after client
replacement. Plugin management offers the same operation without requiring the
original component or draft. Failed retirement preserves the client journal;
only a confirmed retirement or original result settles it. Retirement does not
authorize execution and does not renew an expired delivery deadline.

The host SQLite phase constraints changed. Retain previous data directories and
use a fresh directory; Runtime refuses the former schema without conversion.
Rebuild Go, TypeScript, CLI and Desktop consumers together. Backend business
receipts and the backend protocol are unchanged.

## Feature JSON source

Core carries installed call input/output, stream chunk/final values, point values
and applicability attributes as JSON strings. Callable contracts in release,
requirement and resolved-binding projections are canonical JSON strings too.
These fields preserve the feature's numeric ranges and source lexemes; Core does
not turn them into JavaScript numbers. Former inline-object/number frames are
refused. Rebuild Go/CLI/TS consumers and ordinary component artifacts together.
Backend protocol and private command/receipt formats are unchanged.

The shared TS client exports `parseJSON`, `stringifyJSON`, `ExactNumber` and the
generated feature `JSONNumber` projection. Safe canonical numbers stay ordinary
numbers, wide integer literals become `bigint`, and other exact literals retain
their source in `ExactNumber`. This includes decimal precision, exponent spelling
and `1.0`. No huge exponent is expanded. Encoding refuses unsafe JS integer values,
non-finite values, unsupported objects, duplicates and malformed Unicode instead
of silently changing them. Use `bigint` or `new ExactNumber("...")` when authoring
such values. `bindOperations` owns this encoding/decoding for typed components;
direct wire clients send JSON strings and decode their returned source explicitly.

The mutation journal uses the same codec for canonical request identity and binds
the original feature input source separately. Wire string encoding cannot change
the underlying intent identity. It persists neither authored input nor private
business results. Refusal, acknowledgement loss and original-route recovery keep
their existing owners; no former wire reader or replay path is retained.

Model selections publish the same closed `provider`, `model`, `reasoningEffort`
field set that their Go decoder admits. All three strings are required, including
empty strings for the default selection. Schedules contracts and typed CLI/TS
consumers are regenerated from that owner; arbitrary string maps are not accepted.

[`model`](../packages/go-sdk/model/README.md) owns that immutable public choice for Runtime and
independent authors. The model adapter's catalog admission applies the
model owner's captured effort and modality facts without a static vendor lookup
or model inference. An unreported reasoning default remains unknown. Schedules
retain exact choices; Runtime performs model admission when creating their Run. Former private selection/catalog implementations are removed. Moving
the schema owner changes generated reference identities; rebuild Schedules
contracts, typed consumers and component bytes together.

## Tool material

Built-in names, shell arguments and normalized transcript result values are
declared once in the SDK's `builtin` package. Domain references, executable
declarations, transcript presentation, schema generation and CLI presentation
consume those contracts. Scope retains filesystem and HTTP request ownership.
Patch receipts record the paths, operations and hunk counts acknowledged by
Scope's filesystem executor. Rebuild the generated consumers together when the
SDK result contract changes.

## Accepted interrupt answers

The SDK's `question.Contract` owns the public ordered answer rules. Domain
Questions compile that immutable contract from their field definitions; both
candidate admission and accepted-history validation use it. Delivery derives
field-kind membership and limits from the same owner. A nil outer answer slice
means no response was accepted. A nonnil outer slice includes one values slice
per field, and an empty inner slice explicitly skips that field. Choice values
retain their exact text, must be unique and free of surrounding whitespace, and
may contain at most one unadvertised custom value when allowed. Text answers
retain their content and require one nonblank value unless explicitly skipped.

Question and Approval executor answers use disjoint, strict payloads. A Question
contains only its ordered answers; an Approval contains its Domain verdict,
edited arguments, reason and remember scope. Edited arguments require an
approval, and a reason requires a denial. A contradictory response leaves the
interrupt open and the command key available for the corrected request.
Resume decides each Item replacement once and commits those replacements with
the Segment opening. First delivery and restart project answers from the same
settled Item values. Accepted
continuation storage retains the routing. The former mixed `approved`/`answers`
payload is refused. Finish old waiting work with its original executable and retain that
original directory; the existing exact BuildID boundary governs checkpoint reuse.

Additional Resume input has a committed transcript Item before activation.
Several accepted inputs can accumulate while delegated Runs wait for more
answers. The checkpoint preserves their order until the root model can use
them, and the model boundary appends the batch to Conversation.

## Data directory ownership

One Runtime exclusively owns a physical data directory from before initialization
through execution drain and store close. A second Open, including
through a directory alias, fails immediately. Close may time out while shutdown
continues; the directory remains leased until all owned resources have closed.
Clients share this Runtime through its protocol. Embedded hosts must explicitly
select their directory. Moving or replacing a live data root is unsupported and
fails directory validation. Startup removes abandoned unpublished release staging;
ordinary reclamation preserves live candidates.

Inside that lifetime, the admission Gate owns Session writers and physical
working-tree reservations. The shared Session mutation coordinator owns Goal
drive lifetimes; recovery reads that registry under the same command lock.
Ordered recovery has one process-local sweep slot. Internal Session, working-tree,
Goal and recovery lock files are no longer created or consulted; old empty lock
files carry no product state and may remain on disk. No stored product data changes.
The unused `advisorylock.TryFile` and `TrySharedFile` APIs are removed. Plugin
backend processes continue to own their directories through `AcquireDirectory`.

Stop the original binary before this breaking cut. Retain its directory separately
and complete unresolved work using that binary; an older process does not honor
the new lifetime lease. Opening does not migrate or discard unknown commands.

## First-party initialization

Root `make build-runtime` produces `out/runtime/<platform>/flame-runtime`, its
sibling `frame-runner` and `flame-worktree-writer`, the `plugins/` distribution and the pinned
`runtimes/node/<os>-<arch>/` companion. Run that executable in the foreground.
The embedded Go binding requires the same companions beside its actual hosting
executable. `localruntime` owns this layout, with no PATH, working-directory or
checkout fallback.

On a fresh `flame-frame.db`, Runtime admits and enables the distributed catalog
through Frame Host installation admission, prepares the private backend directories
and records the configured default providers before marking initialization
complete. Delivery is exposed only after initialization succeeds. Each original
installation is durable; interrupted initialization resumes those same identities
and rejects a changed distribution instead of creating replacement installations.

Initialization runs once per database. Restart never reinstalls an uninstalled
package, reenables a disabled one or selects updated bytes.
Users manage subsequent releases through the existing installation commands.
Clearing the database starts a new initialization. The initialization record is an
intentional pre-release schema break; incompatible databases are refused without
migration. Use a fresh data directory when upgrading.

## Public surfaces

- `runtime.Runtime` is the concrete in-process binding; `runtimeclient.Client` from `packages/go-sdk/client` attaches
  over HTTP/SSE. Both enter one Delivery Endpoint for validation, capabilities,
  command identity, invocation lifetime, Application calls and error/event projection.
- `protocol` owns binding-neutral requests, responses, events and validation.
  [`contract/API_REFERENCE.md`](contract/API_REFERENCE.md) and the generated
  manifest, OpenRPC and schema are projections of the operation catalog.
- [Frame](https://github.com/Tangerg/frame) owns the Host, process driver and runner,
  Browser executions, Uses, lifetimes and release storage. `frame` owns
  neutral method/schema identity. Flame's `plugin/contract` owns product capability
  and value-point composition; `plugin/mcp` owns the MCP business binding and its
  generated Go/TypeScript wire vocabulary.
- [`plugin`](../packages/go-sdk/plugin/README.md) owns Flame model roles, Tool
  helpers, captured product collaborators and the Tool receipt contract.
  `packages/go-sdk/extension` owns only Flame invocation origin and scope policy.
- `localruntime` owns the executable/companion-package layout and credential handoff.
  The Runtime process and clients consume that layout without checkout discovery.

`sessions.list` accepts a case-sensitive `idPrefix` alongside the catalog's text,
workspace and project filters. A continuation cursor belongs to the full set of
filters. The CLI sends the typed prefix before the Runtime pages the results.

Installed operations enter `CallPlugin`/`StreamPlugin`, Protocol
`plugins.call`/`plugins.stream`, or CLI `plugins call --request ...`. Typed Go
bindings validate the complete consumer contract. The shared TypeScript client
uses the same query and mutation owners. Input/output and stream values retain
feature JSON source as described above. A query has no command identity; a
mutation retains its exact installation, release, contribution, contract, method,
input, target, origin and parent. Changed meaning conflicts with the original key.

The backend commits its business transition and private receipt atomically.
Runtime retains original dispatch/activation evidence, never a competing business
result. After dispatch admission, original-command recovery queries that receipt;
missing evidence remains unknown and cannot authorize another mutation. Partial
stream output is observation, not a final receipt. Core Run acceptance remains
with Runtime independently of a plugin's acknowledgement or availability.

Memory and Schedules are ordinary selected contributions. Workspace clients,
Tools and components consume their published operations; terminal clients read
and change them through the packages' declared terminal views. Private Memory items,
ledger, watermark and curation belong to Memory; definitions, cursors and captured
pending work belong to Schedules. Core has no feature business facade or private
feature store. Memory publishes its read capacity and owns its maintenance budget.
Generic `plugins.dataChanged` invalidates reads without carrying business results
or settling a command. `plugins.changed` describes installation lifecycle.

Terminal view admission derives required bindings, form kinds and choice
intersections from every local reference sibling and `allOf` conjunct in the
callable schema. Finite enum choices use the compiled schema predicates,
including constants, string constraints, negation and conditionals. List rows
require an array shape. Frame owns schema admission and reference traversal
limits; terminal hints remain read-only projections.
Static bindings and literal form defaults must satisfy the bound property's
schema at installation admission; numeric values retain their exact literals.
Input forms can choose a non-null alternative. List output and its row records
require object shapes, rows require an array and a present paging cursor requires
a string. Optional object paths retain their absent-value semantics.

Knowledge base is another ordinary backend with its own document revisions,
chunk/vector index and private import receipts. Typed operations and MCP search
share retrieval; context v3 supplies the captured model use and original user input
separately from host trailers and provenance-attributed hook/recall parts, and returns
role-free reference data. Embedding v2
returns the actual vector space with its vectors. See
[`Knowledge base`](../plugins/knowledgebase/README.md) and the public
[`SDK contracts`](../packages/go-sdk/plugin/README.md) for use and coordinated rebuild requirements.

## Selection, composition and host callbacks

Enablement and selection are independent. `plugins.listProviders` and
`plugins.selectProvider` inspect/change the explicit role owner; an unavailable
selected provider never chooses another candidate. Composition operations retain
an explicit outer-to-inner order. `plugins.setComposition` commits that order
and the original acknowledgement in one transaction. A retry within the advertised
replay retention returns the recorded order. `plugins.listCompositions` reports
the current choice. Frozen execution and setup dependencies keep exact
contribution/export/contract, source authority and transitive release facts.
Changing a choice affects subsequent captures. A missing selected member refuses
its whole composition, including a previously bound optional dependency.

The published selection, context, input, observation and Tool proposal contracts
use the existing backend binding. Selection fixes the route before provider
construction. Context and input policies prepare the actual model-visible request;
media, byte/output and token admission see that final request. Authored conversation
and retry identity remain original. Transparent observers receive one unchanged
call-bound `next` and preserve canonical response/chunk evidence. Tool proposals
may transform arguments while execution retains Tool identity, schema and approval.
See the [public authoring contracts](../packages/go-sdk/plugin/README.md).

`pluginmcp.Callbacks` from `github.com/Tangerg/flame/packages/go-sdk/plugin/mcp` owns one lifecycle-bound loopback link. Bootstrap publishes
canonical RPC once before backends can receive its reference. Nested operations
inherit captured caller/actor authority and cancellation; each HTTP request owns
its own transport metadata. Closing or replacing a session revokes its references,
cancels admitted calls, joins them and then retires the transport. Runtime's
selected-model collaborators share this link; Memory supplies its own private
budget rather than changing the common callback contract.

`plugins.resolvePoint` resolves consumer-owned schemas and applicability without
activating code. Consumers choose explicit value order and interpret their own
point semantics. Installation/release/value bindings are immutable projections;
point resolution does not invent another composition or business-state owner.

## Components and resources

Packages publish ordinary prebuilt ESM exports using the public
[`@flame/component-sdk`](../packages/component-sdk/README.md) and shared UI modules. Components
may be content-only or bind a same-release callable contribution. Workspace,
Session, action, file and Tool-result placements use one component/resource path.
The first-party catalog and independent Reviews author use this same entrance.
The Go Frame Host approves exact Browser plans and Uses; the Browser executor owns
the actual JavaScript objects and cleanup within that approved realm. Components
borrow their original Use, including exact parent/child bindings. Release evidence
returns to the Go Host before execution protection is removed. Private workbench
registrations do not select another provider or create another public authority.

`plugins.readResource` returns one asset of an exact enabled release's component.
Each read rechecks the enabled release, component and package integrity through
canonical Delivery. The browser evaluates the captured bytes as a data module, so
an evaluated component holds no Runtime resource. The workbench's shared module
graph supplies React, the SDK and UI; replacement of evaluated code requires a
fresh window generation. Source/native compilation alone does not
verify rendered interaction.

File renderers receive a frozen accepted file read. Tool-result renderers receive
settled historical projections and no invocation authority. Current renderers may
inspect historical results without evaluating historical producer code. Loading,
withdrawal and ambiguity retain generic inspection and existing source access.
See [Web component ownership](../apps/web/ARCHITECTURE.md).

The extension protocol's `extension.ResultShape` owns result-selector membership.
`resultShape` selectors carry `shape`; `toolName` and `fileExtension` carry `name`.
Generated wire and client value unions preserve that distinction. Web owns an
exhaustive recognition adapter for each shape, including matching priority.
Rebuild declarations and clients together and use a fresh pre-release Runtime
data directory when stored releases contain the former result-shape `name` field.
Those declarations are rejected without conversion.

## Run commands and strict request identity

Public Start, Resume and Steer require caller-retained idempotency keys. Preserve
the exact request, capability metadata and discovered store namespace before
sending it. Runtime owns one atomic acceptance with the Run/Segment opening or
Steer input; redelivery reads it before current execution preparation.
`runs.getAcceptance` is a read, not permission to repeat an unknown operation. Core `2026-11-27.13` returns the
original acceptance and retained or retired disposition. `runs.get` reads the
current Run, and the Session snapshot supplies the retained input and the exact
committed User Item when it has entered the transcript.
Retired material retains its original references and cannot be recreated by import.

A Steer receipt identifies its accepted User Item before application.
`steerInputs` keeps accepted original inputs while their material remains; only
that committed Item proves application at the next model boundary. Shared-client
journals preserve request/metadata/item identity across restart. Incompatible
journal and private checkpoint shapes are refused and preserved, without conversion.

RPC parameters and metadata use exact schema names. Duplicate or unknown members,
invalid Unicode, trailing values and explicit null in typed fields are refused.
Go authored JSON uses `protocol.DecodeRequest`; TypeScript uses generated request
validation before reserving command identity. Opaque feature JSON keeps its own
numeric source and null semantics. Rebuild affected clients, contracts and component
artifacts together when public shapes change.

## Portable plugins

`plugins.getCommand` reads an original dispatched command's admitted request by
its retained key and Runtime store namespace. It performs no backend I/O and
stores no business outcome. The existing command owner retains contract, input,
installation/release, target and dispatch evidence even after observation.
Recreated clients can verify that projection against their unresolved journal
identity before querying the original receipt. A missing or merely prepared route
does not authorize execution, and a changed namespace cannot expose another store.
Managed callers retain their actor scope and captured dependency authority.
The public Go binding and generated wire artifacts expose this same query.

The TS client journal includes immutable method/routing metadata without copying
authored plugin input or private results. Its former format is refused and kept
unchanged; finish pending work with its original client before using a fresh
profile for this pre-release journal cut. No automatic data conversion or cleanup
interprets uncertainty as permission to replay.

Current selection rows store contribution_id independently of server identity.
Original command routes retain that ID, named export and complete capability
contract alongside immutable provider/server/input evidence. Former host tables
without these bindings are refused by exact-schema admission without conversion.

Runtime composes Frame Host for installation admission, exact bindings, execution
protection and lifetime management. Flame owns the interpretation of its plugin
metadata, user configuration, provider choices and product contribution policy.
The complete operation schemas and error categories are generated in
[the API reference](contract/API_REFERENCE.md); `plugins` is an advertised
Runtime capability.

Install from an absolute directory or ZIP path on the Runtime machine. Each
release must contain Frame's `manifest.json` and exactly its listed artifacts. The neutral manifest supplies the sole immutable release
identity. `plugin.json` remains Flame product metadata using Agent Plugins 1.0.
Its `io.github.tangerg.flame` namespace names one local declaration document with
`plugincontract.Protocol`, independently of `frame.CapabilityProtocol` used by
callable contracts. Raw legacy source trees without the neutral manifest are
refused.

`frame/distribution` owns deterministic archive creation, path and entry safety,
byte quotas, artifact digests, immutable content and read leases. The composition
root creates one content Store with the Host's shared Admission. Its held physical
directory identity and exclusive ownership protect all operations; closing the
Store seals new work and joins its operations and leases. Slow file verification
and physical cleanup occur outside the admission gate. The Flame adapter neither
computes a second release digest nor maintains an integrity cache or execution
copy of that content.

The author command `runtime/cmd/pluginpack` calls the same
`plugins.ProjectFrameworkDeclaration` used during admission. It interprets Flame
metadata, adds the actual compiled module graph or selected executable artifact,
and builds the neutral manifest and lock. Admission verifies the complete
projection against that manifest. Hidden Units, changed imports, substituted
runtime identities or a different contract cannot be introduced through a
second metadata document. Inert content packages need no executable Unit.

Installation and staging commit the verified Flame declaration, reference and
acknowledgement together. The immutable release catalog retains that accepted
product interpretation. Within each Host, installations of the same release share
the original native point-value definition. Startup restores those definitions
from the retained releases before resuming plugin operations.
An installation selects or stages the original neutral release digest; catalog
presence is not proof that its bytes remain available. Current resource reads
and activation acquire the content through the original Store. A candidate keeps
its content lease from materialization through installation admission or refusal,
so concurrent reclamation cannot remove a release awaiting that decision.
Refusal closes the candidate's lease and offers its exact digest to the content
store for retirement. Existing installation references and other live leases
continue to protect the shared bytes.

Flame declarations own inputs, contributions, presentation themes, points,
point values and components. Product diagnostics retain their typed code and
component reference without granting availability. Invalid paths, mandatory
release files, archives or manifest projections are refused before installation;
filesystem and storage failures keep their original causes. Package bytes are
public content. Credentials reach a backend through declared secret inputs,
not static package environment values.

Installed process entries are packaged native executables or declared managed
Node entries. Native variants identify their OS, architecture and original
executable digest; managed entries retain the distribution's exact pinned Node
version and digest. Ambient commands and installed HTTP backends are refused.
Independently configured ordinary MCP connections retain their own transports.
The package adapter reserves `PLUGIN_ROOT` and `PLUGIN_DATA`, validates declared
inputs and projects launch paths onto the original leased content.

`frame/sdk/go/managed` persists the original start attempt and binding before asking
`frame-runner` to create a process. The original runner owns process creation,
fencing and wait evidence. The content lease survives handshake failure,
retirement and lost communication until that original execution is proved to
have ended. A new runner's empty ledger is not exit evidence. Installed native
code is trusted local code; this process profile does not establish an OS sandbox.

A new installation starts disabled. `plugins.install` commits its identity and
selected release with the original acknowledgement. Configure its required inputs,
then enable it. Disablement withdraws new use without discarding the selected release or
standing Tool decisions. Configuration changes, release selection and uninstall
respect the original business and execution protection under the shared
Admission. Exact old bindings remain the authority for retained work; a current
provider selection cannot replace them.

Point-value resolution and installed MCP activation join withdrawn native instances
before acquiring a successor. Frame's original instance owns the release proof;
canceling a caller ends its wait without releasing that instance.

Advisory leases own their release attempt and settled cleanup result. Non-blocking
contention returns no lease and no error; descriptor or handle cleanup failures remain
errors and cannot be mistaken for contention. Owned Unix directory descriptors are closed
once after attempting unlock, with both failures retained. Borrowed-file unlocks and
Windows mutex releases remain retryable while their resource permits it. Repeated
release calls return the settled result without more OS calls. Data-directory ownership
delegates release to its lease rather than maintaining a second release state.

The registry resolves each server by its origin, realizing an installation
server only as far as the read requires (desired definition, dispatch authority, or launch)
and never its siblings. Ordinary tool dispatch reads admitted declarations and
current installation authority for the called server alone. Resource and Skill reads use the exact release
lease and verify the selected artifact through Frame's held directory authority.
`${PLUGIN_DATA}` is a private per-installation directory retained through updates
and uninstall; it is never collected automatically. Content remains retained
while an installation selects or stages it, a content lease is live, or business
or execution evidence requires it. Reclamation reads those current owners under
the shared Admission before retiring unretained bytes. Reclamation and Frame's
installation admission query durable release references. MCP recovery reads the
original bindings for pending work. After replacing a stage,
selecting a release or uninstalling, Runtime offers the exact digests whose
installation references the transaction released. Startup sweeps bytes left by
abandoned preparations or references that retired during the previous lifetime.
The immutable Flame metadata catalog remains available for history after content reclamation; its
presence never proves executable availability.

Execution dependency projection follows the actual frozen MCP setup bindings,
including transitively bound optional collaborators. It does not resolve current
provider choices to reconstruct a previous activation. Manifest Tools, model
captures and unresolved installed commands retain the resulting canonical release
set; a declared bound provider that is unavailable is an error, not optional absence.
Activation identity includes the actual ordered contribution/export/contract edges
and source authority of every bound entry. Same-release contribution or order
changes refuse fresh dispatch too; reconnecting the exact same graph preserves its
identity. Tool and model deployment identities include this proof for restoration.
Known command receipt lookup remains with its original business owner and does not require replaying collaborators.
Command observation releases its dependencies without erasing the original route.

Fresh command input is validated against the concrete export's contract before
persisting a binding or dispatching. Schema rejection projects as `invalid_params`
and leaves that identity available. Original-route lookup stays first on
reconciliation; it never revalidates an accepted command against a replacement
provider. Storage, reply validation and other post-dispatch failures still retain
execution uncertainty rather than becoming caller-input refusals.

`plugin_commands.binding_json` retains the captured route with its activation and
release evidence. A retirement recorded before binding has only the command
identity and retired phase.
Former Runtime databases are refused before writes; retain them separately and use
a fresh Runtime data directory. Private plugin databases are unchanged. Existing
waiting executions must finish under their original binary: model dependencies also
participate in deployment identity, and no continuation migration is provided.

Restoration resolves the selected and staged definitions from the admitted catalog
before constructing an installation. The aggregate enforces the same input, header,
component, required-value and staged-package rules used by its transitions. Unknown
bindings, invalid header or authentication values, enabled backends without required
inputs and a staged release from another package fail installation reads. Valid records
keep their format; invalid records fail reads without automatic conversion or repair.

Staging never switches running code. An already selected digest cannot be staged
again. `plugins.stage` commits the candidate and its `installationId` and `digest`
receipt together. Selecting a distinct staged release requires execution to be quiescent.
`plugins.select` consumes only the exact candidate still staged at commit, together
with the selection receipt. Use `plugins.list` to inspect the current selected and
staged releases. Manual selection pins the installation and preserves desired
enablement.

`plugins.setReleaseTracking` accepts the installed ID, observed digest and HTTPS
catalog to authorize automatic updates. Omitting the catalog pins the current
release. Runtime checks the trusted catalog on opt-in, startup and periodically.
It considers newer stable versions in the selected major for its platform and
verifies the exact archive checksum, Frame digest, package name and version.
An automatic selection commits through the same Frame installation transition
after checking the original authorization and release at commit. A manual staged
candidate pauses following. Busy installations and candidates requiring missing
configuration remain on the selected release.

A candidate whose retained configuration lacks inputs required by an enabled
installation is refused before any selection or configuration changes. When new
credentials are required, disable the installation before selecting the candidate.
Configure and enable the new release explicitly.
It retains what the candidate declares unchanged: input values whose input keeps its
server, target, key and secrecy, and disabled servers and Skills that are still declared.
An installed process secret follows its executable recipient: the original
release digest and server name. A release change drops those secret inputs and
requires explicit configuration again. Ordinary user-configured HTTP sources
retain their separate endpoint-bound OAuth authority; they are not installed
package process variants. Configuration commands require
the exact selected `digest` alongside `installationId`; a release switch rejects an
older configuration as `plugin_stale` before changing inputs or component enablement.
The configuration decision and its `installationId` and `digest` receipt commit
together. When the proposed configuration already holds, the receipt confirms it
inside an installation transaction. Configuration requires a digest and a client
built against the current protocol. Runtime derives quiescence
from the canonical union of owner-provided dependency projections: the installation ID and
release digest set of every owned executable manifest, the direct resource references
of each pending execution checkpoint, and the original Frame Units retained by
checkpoints and unresolved commands. Each captured binding is stored once by digest
with its exact Unit references. Checkpoints retain a set of binding digests in their
own transaction. Live Resume and subtree cancellation compare the complete checkpoint,
including its retained bindings and resources. Installation admission queries releases
for the addressed installation.
Activation retains an immutable Frame graph in memory. Its release dependencies
and canonical encoding are derived when the graph is admitted, and recovery
decodes the stored original before constructing the same value. This schema
requires a fresh Runtime data directory.
Installation changes, including the capacity check of a new install, and the
publication of an assembled execution and command binding/dispatch share one short serialization point. Run
assembly, model resolution and package reads happen outside it, so a pending change
never waits for, or holds back, an assembling Run. The MCP catalog is a source observation, not a
Use grant. Frame seals superseded admission when the installation change commits;
every subsequent execution must borrow an exact approved Use, so a stale catalog
observation cannot authorize superseded code. Original admitted Uses retain
their own dependency protection. Process retirement, launch and handshake happen
outside the shared gate. The installation owner reports
whether its durable change affected selected execution capabilities; staging and
unchanged configuration do not. Quiescence controls existing executions,
while every committed execution change, including disable, invalidates
unpublished assemblies of that installation. A withdrawal failure after the durable
write preserves this invalidation; a rejected write cannot originate one.
Plugin read invalidations likewise follow the durable write, outside admission
and before realization. Withdrawal failure cannot suppress a committed change's notices.
Skill proposal invalidations follow the durable review queue change.

`plugins.setEnablement` commits the desired enablement and its acknowledgement in
the same installation transaction. Retrying the original command returns its
recorded `installationId` and `enabled` values, including after a later decision
changes the installation. A Frame confirmation failure after commit preserves
the decision and requires Frame recovery. Use `plugins.list` for current
enablement and observed backend availability.

Installation withdrawal reads the configured external connector selection through
the original mutation context. Directory reads cannot change that selection or its
impact on a later installation change. An unreadable selection withdraws potentially
affected external connections and retains the read failure; independent installation
sources still reconcile. No query-populated selection cache participates in lifecycle
decisions.

Installed commands durably bind identity, method, admitted raw input and
original installation/release/server before network dispatch. The host records
prepared, dispatch-admitted and observed evidence, never a business result. A
dispatch admission is not proof that the backend received or committed the call.
After admission, retries query the original backend's private receipt without
resending the mutation. Missing, malformed or unavailable evidence remains unknown
and holds the release. A valid original success or business refusal releases the
hold; immutable routing remains retained so the same identity cannot adopt a new
provider after update or uninstall. History is not evicted or capped by an arbitrary
lifetime command count. The public `frame/value.JSON` normalizes object order
without rounding numbers or replacing original request evidence with decoded DTOs.
The host and private stores persist this input; fingerprints are derived projections.
The public `plugin/contract` package admits Flame value-point scope,
applicability, optional absence and composition ordering, using Frame to validate
the supplied schemas. Namespace declarations
publish `points` and `pointValues` using local contract files. Installation admits
these without starting code. `ResolvePluginPoint` and `plugins point` return
immutable installation/release/value bindings through the ordinary Delivery
Endpoint; `ResolvePointValues[T]` checks the consumer's typed schema before
decoding them. Explicit order belongs to the consumer's composition owner.
This value projection does not execute decorators or persist scoped composition.
The public component SDK can realize these exact value bindings as independent
component exports (`placement: "export"`). Its consumer-owned point schema names
a same-release component and props; Runtime continues to own applicability,
membership and order. The graphical host owns rendering and captured lifetimes,
including explicit collection, selection and decoration. See the
[composition example](../examples/plugins/composition/README.md). Export placement
adds no backend or persisted business owner and requires the current host.
Core `2026-10-16.2` requires the current component composition host and SDK.
Rebuild Go/CLI/TypeScript/Desktop consumers together; older protocol metadata is
refused. This change does not convert storage or pending command identities.
The Reviews analyzer example interprets a value as a same-release callable
contribution and invokes it through its declared optional capability dependency.

The same `frame` owner admits callable metadata, schemas and canonical
identity without importing MCP or Runtime internals. `packages/go-sdk/plugin/mcp`, Flame's product
contracts and `frame/contractgen` consume those admitted values. Installation domain
code can validate a contract without activating a backend. Flame's `extension`
package retains only its product origin and scope vocabulary.
The Frame integration requires rebuilt contracts and a fresh host database. It
provides no compatibility wire reader or state conversion. Private backend owners
continue to admit their own exact schema and receipt contract.

An assembly overtaken by such a change to one of its dependencies is refused as `plugin_changed` on
`runs.start` and `runs.resume`: nothing was started and no interrupt was consumed, so the
person may send the same request again. Clients present it as retryable and never retry
it on their own. Disablement withdraws dispatch authority immediately; an already
started effect can still finish or remain uncertain. Tool wrappers recheck current source
authority, their exact realized connection configuration and the currency of the session
that admitted them before dispatch. Rotating credentials rejects old
executables even before asynchronous reconciliation starts, and a frozen executable whose
session was refused or replaced by a reconnect is rejected as "source connection is no
longer current" instead of failing on the closed transport.
Permission fingerprints bind the admitted code of one server (`release digest + server
name`), so every release change makes standing rules for its tools stale; credential
rotation, disablement and sibling enablement do not erase them.
The rule-list projection observes each referenced MCP source once per request; tool
decisions and dispatch still read the current owner independently.
Permission fingerprints read desired source definitions independently of executable
availability. Missing or changed package bytes cannot hide standing rules; dispatch
still refuses those bytes through its separate admission guarantee.
Rule inspection returns display fields and computed staleness; durable authority
fingerprints and storage scope keys remain with the policy owner.
OAuth credentials are bound to the fingerprint of the OAuth target that requested them:
its MCP identity and credential recipient (for a user server its endpoint and headers; for
an installation server the recipient above). A recipient change makes them stop matching
without any invalidation step; they are removed with their MCP source.
Requests using the same grant share one bounded refresh. A canceled request can leave
independently while the grant saves the issuer's rotation before making it available.
An expired grant without a refresh token requires a new sign-in.
Cold restart preserves exact dependency
checks and command replay identities. Installation commands commit desired state before connection realization.
Every installation read and command result carries `realization`, observed from its live
owners on each read and never stored: `{type: "releaseUnavailable"}` when the selected
release bytes fail verification, otherwise `{type: "available", unavailableBackends?}`
naming declared servers whose backend directory cannot be realized now. A backend whose
preparation failed therefore stays visible in every later `plugins.list` until repaired,
not only in the command that attempted it. Each connection's own outcome is the MCP
supervisor's status (below). An installation inspection also carries
`presentation`, the Runtime's closed decision whether the selected release's declarative
presentation contributions (themes) are shown now: `admitted` exactly when the
installation is active and its release is available, otherwise `withheld`. Clients
present admitted themes only and never rebuild that decision from `state` or
`realization`. Uninstall requires
the same quiescence as a release switch and returns `plugin_in_use` while an active or
waiting execution or unresolved command depends on the installation; disablement remains available to withdraw its
authority while in use. `plugins.uninstall` commits its acknowledgement in the
transaction that removes the installation. Connection withdrawal uses the exact
release removed by that transaction. Frame retains the installed execution resources
and their original proofs until retirement completes. The MCP Pool withdraws its
session observation as part of that retirement.
Post-commit package preparation and reconciliation survive request cancellation
and follow the Runtime's cancellation root. A reconciliation that cannot
start settles each still-enabled source as `mcp_configuration_failed` at the connection
status owner; a removed source stays absent. The delivery endpoint
joins these calls before closing their dependencies; shutdown does not undo the
committed installation state. When shutdown preempts the post-commit realization read,
the command reports that cause even though its durable change stands.
Connection attempts own credential restoration as well as dialing. Reconfiguration
withdraws the old session and tool snapshot before restoration; restoration failure
settles the source as failed. A failed MCP server status names its closed failure
category as an inline problem type without prose: `mcp_configuration_failed` (the source refused the connection
or stored credentials could not be restored), `mcp_dial_failed` (transport, process or
handshake), `mcp_tool_discovery_failed` and `mcp_authorization_failed`. The connection
owner records the category at the failed transition, including startup admission; the
cause itself stays in traces and logs because it can carry paths, endpoints or
credentials. A connection to a disabled server, or to any server of a disabled
installation, is refused with the MCP `ErrServerDisabled` category. A refusal is a live
transition, not only a command error: when configuration, reconnect or authorization
cannot obtain an admitted configuration, a removed or disabled source is detached and any
other refusal settles as `mcp_configuration_failed`, and either way the previous session
stops serving tools. A connection dispatch or an installation reconciliation that cannot read its source owner
settles the same way, so the failure reaches status readers instead of only the log.
The connection owner admits configuration, authorization and refusal under the same lock
that advances live state. A command canceled before admission changes no session, tools,
credentials or status; a superseded launch cannot withdraw its replacement connection.
Supersession cancels obsolete work; shutdown cancels and joins every admitted attempt.
For an ordinary user-configured stdio server, the original process wait determines
exit even when the status is nonzero. An installed backend instead requires the
original Frame runner's execution proof; closing its MCP session alone proves no
process exit. Unconfirmed retirement retains its resources and remains visible
to the shutdown owner.
Canceling a wait for session retirement leaves unreported close failures with Connections
until shutdown captures them. MCP shutdown owns one terminal generation: all callers
that observe completion receive its retained result, including later calls after a
failed retirement. Canceling a waiter preserves its cancellation category and cause
without changing the cleanup generation. An already observable completion retains
precedence over that waiter's cancellation.
OAuth target fingerprints encode the owner's exact fields and header bytes through the
shared framed hash, independently of JSON serialization. Credentials recorded with the
former JSON hash require a new OAuth authorization; no dual fingerprint reader is retained.

Installed `mcp.json` declares packaged stdio executables; managed Node entries
use the Flame declaration. The current Frame process profile refuses installed
HTTP entries. Ordinary user-configured MCP sources continue to support stdio and
Streamable HTTP through their existing connection, exposure, approval and OAuth
owners.
An MCP server's identity is its origin plus the name that origin chose:
`mcpserver.ID{Origin: User | Installation(id), Name}`. Names are unique only within an
origin, so a user server and an installation server may share one. The same structured
identity is the storage key (an `mcp_sources` row with `origin`, `installation_id` and
`name`), the source half of every MCP `tool.Ref`, and the single wire shape
`MCPServerID{origin: {type, installationId?}, name}` used by `MCPServer.id`, every
server-addressed request, `ToolRef.server`, tool listings, exposure, OAuth attempts and
`mcp.changed` events. No component joins the parts into one string or parses one back.
An installation record's `Source` also binds the admitted release digest, the tool
authority of that code and the recipient its credentials follow, so none of them can be
claimed by a user record or omitted from an installation record. Model-visible tool names still project from the local name
alone; equal projections from different origins are excluded symmetrically.
Their connection configuration is changed through installation operations. User MCP CRUD
refuses these sources. Invalid server declarations are diagnosed independently.

User MCP server membership and configuration belong exclusively to the durable resource
commands: `mcp.servers.create`, `mcp.servers.update` and `mcp.servers.delete` (or the
corresponding Go binding methods). Their acknowledgements confirm the directory write.
The server list supplies current configuration and live connection status, including after
replaying an older write. Runtime stages the exact Connector request and its launch
authorization before delivery. The Connector's original receipt settles the Runtime
acknowledgement and grant retirement together. Startup resolves retained directory
changes before realizing enabled connections. The Runtime store requires a fresh
development directory for this change. `FLAME_MCP_SERVERS` and `FLAME_MCP_<NAME>_TOKEN` no longer configure
or seed servers. Configure new servers and credentials through the existing CLI or
Desktop MCP controls, or the public Runtime binding. Previously persisted servers remain
ordinary user resources; deleting one stays effective across restart.

MCP sign-in creation acknowledges an immutable attempt ID. Read the attempt by
that ID for current status. Runtime records the selected Connector release, exact
start command, launch grant and recipient fingerprint before dispatch, then
commits the public receipt before opening the sign-in transport. The transport
checks the approved recipient before starting OAuth. Connection reconciliation
retains matching admissions, including an interactive sign-in that is still
starting. An explicit reconnect replaces the existing connection. A retry
recovers the original Connector receipt. In the same Runtime epoch, it observes
the accepted attempt before acknowledging the retry and opens the transport only
while that attempt is pending. A failed observation leaves the original command
recoverable with the same key. Runtime retains the original Connector installation
and release for status reads, including after a selection change.
The Connector owns the attempt status. Runtime records each observed transport
outcome before sending its completion command, then resolves that command
through the original receipt.
Startup delivers recorded outcomes before retiring interrupted attempts and
leaves earlier browser flows closed. For each interrupted start, the Connector
returns its original decision or retires the command in its original receipt.
A retired request can be followed by a fresh sign-in. Interactive OAuth is available for
user-configured Streamable HTTP sources without a static Authorization header.
Use a fresh development data directory for the revised authorization records.

Typed declarations reject explicit `null`, including nested arguments, environment values
and theme colors, instead of converting it to an implicit default. Invalid contribution
lists receive their own diagnostic and do not withdraw independent contributions.
MCP definition reads project durable source membership and configuration without inspecting
release bytes or backend directories. Plugin inspection observes release and backend
availability; the connection owner alone reports live connection outcomes and tool counts.
Unavailable resources therefore leave desired definitions intact, and independent healthy
sources remain usable. Desired descriptor projections never admit connections or dispatch.
Temporary execution unavailability does not remove standing
tool exposure choices. Exposure inspection and edits read durable source definitions;
reconnect and authorization reach the connection owner's launch integrity check, so a
repaired release can recover without replacing its installation.
Stdio is an explicitly trusted executable with the Runtime user's OS access, not an OS sandbox.
Only PATH, the reserved package paths, declared environment values and configured inputs
are inherited for installed executables. Ordinary user-configured HTTP sources
use their explicit credentials and the existing OAuth owner. Credentials must not
be embedded in package files or UI assets.
Package entries, relative commands, working directories and resource reads share one
portable path contract; Windows reserved names and ambiguous path segments are rejected
before filesystem preparation on every host.
Reserved device stems include superscript digit aliases from the
[Win32 naming rules](https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file).

Package Skills join the existing resolver. Explicit repository Skills override user Skills,
which override package Skills. Conflicting package names are excluded rather than chosen
by installation order. Discovery, loads and frozen Run dependencies use the same source
resolution. Discovery diagnoses explicit repository/user overrides and counts capacity per
selected source. Revoked or disabled package Skills become unavailable for document
and resource reads; existing execution metadata retains its admitted release identity.
Discovery distinguishes package name conflicts from unavailable release bytes or
withdrawn authority. An override diagnostic can accompany its available repository
or user Skill; independent installations do not share one Skill capacity budget.
Admission, discovery, detail and model loading share Scope's format and directory-name
binding. Parsing consumes exactly the verified bytes. Names must already be in Unicode
NFKC form, and the directory and frontmatter must have exactly the same name. Rename
noncanonical directories and update their frontmatter before rebuilding a package;
Runtime neither normalizes names nor keeps aliases for their former spelling.

Configuration changes use `valueChanges: { "input-id": { "type": "set", "value": "..." } }`
or an explicit `{ "type": "clear" }`. An optional empty value remains a configured
environment variable or header; clearing removes its binding. Inspection reports
`inputStates` for every declared input of the selected release: `{type: "unset"}`,
`{type: "value", value}` for a configured non-secret input, or `{type: "configured"}` for a
configured secret, including an empty one. Secret text is never copied into any
projection. Configuration is a delta: `serverChanges` and `skillChanges` map a declared
component name to `enable` or `disable`, and inputs and components a request does not
name keep their value or enablement. Required inputs cannot be cleared while their
backend is enabled. Each environment or header binding belongs either to static package
configuration or to one declared host input. Inputs cannot replace static values; HTTP
header binding identity is case-insensitive. Portable environment bindings also reject
case variants that would compete on Windows. Invalid inputs are diagnosed independently.

Themes must declare `scheme: "light"` or `"dark"` and use only the bounded color vocabulary.
The generated Go, JSON Schema, and TypeScript response checks project the domain's
color names and six-digit hexadecimal grammar before colors reach client rendering.
The appearance owner retains a rendered projection for first paint. Runtime scheme
selection reads the registered theme or system appearance, never the paint cache.
Removing, disabling or losing the release of an installation withdraws its selected theme
preference and the first-paint projection with it. Themes use the existing
Dougong Host and child lifetimes; client connection replacement retires the predecessor
before publishing its successor.

Ordinary components declare namespace-local prebuilt ESM and consume public operations
through their captured SDK context. The former contributes.views vocabulary is
unsupported; portable Skills/MCP and unrelated admitted contributions keep their own
failure boundaries. Package integrity and confined resource admission remain in force.

Session-scoped components may declare `sessionAction` placement. It admits ordinary
ESM and an optional callable contribution without a business operation enum. Clients
offer the local menu metadata and capture the accepted Session ID/revision/title when
opened. Trajectory owns its naming form and calls canonical `sessions.update`, using
existing Session revisions, durable command identity and recovery. The Core operation
continues independently of optional component availability after acceptance.

The [first-party trajectory package](../plugins/trajectory/package/plugin.json) exercises a theme,
a Skill, an ordinary Session trajectory component and the current Session rename action. The public page API requires no code
execution in Runtime. Desktop's [component lifecycle](../apps/desktop/README.md#installed-component-rendering)
owns rendering qualification; an unavailable renderer does not change installation state.
Package limits are 128 MiB total copied bytes, 4096 entries, 256 Skills and
128 installations. Skill documents and resources obey the existing 1 MiB Skill limits.
Component ESM resources obey the existing package bounds and immutable resource admission.

This is a breaking protocol/storage change. Rebuild all clients and generated contracts
together. Installation records reference immutable declarations by digest. Installation
IDs and release digests are typed values (`resourceid.InstallationID`,
`fingerprint.Digest`) parsed once at the delivery and storage boundaries; the 64-digit
lowercase SHA-256 spelling has one owner, shared by release digests and source authority
fingerprints. `mcp_sources` holds one row per server identity; the user descriptor
(`mcp_servers`), exposure, OAuth sessions and approval rules reference it by a cascading
foreign key, so deleting a user server or uninstalling a package removes every relation
about its servers. Approval rules store the tool kind, the source-local tool name and the
MCP source reference as columns rather than an encoded reference string; installation
records do not store server identities or declarations. Installation state is relational:
the installation row holds its source, selected and staged digests and its desired
`enabled` integer constrained to zero or one (a staged digest differs from the
selected one), and child tables hold input values and disabled
components, each removed with its installation by cascade. Open admits a data directory
that is empty or holds exactly the current tables, indexes and triggers; any other
directory, such as one with former MCP, installation, OAuth or checkpoint shapes, is
refused without modification, and no former shape is repaired in place. Pre-release
storage compatibility follows
[the repository data policy](../DEVELOPMENT.md#pre-release-data-policy). Completed historical Tool content remains generic and readable.

Stored current and historical Plans require a steps array; clearing a Plan records `[]`.
Empty text and JSON `null` are invalid Plans. Run usage and frozen capabilities use
empty text for absence; usage objects preserve reported zero, and capability objects
must declare at least one capability. Invalid stored values fail reads rather than
inventing empty state or reported usage. Valid records require no migration.

Publishing the new Runtime module and advancing CLI's released dependency is required
before an independent CLI release; workspace checks alone do not prove that release.
Installation Skill declarations expose names and descriptions. The package adapter
derives their fixed portable paths; release records and protocol declarations no
longer store another editable path beside the Skill identity. Rebuild generated
contract consumers and use a fresh pre-release data directory for this storage change.

## Open an in-process Runtime

```go
rt, err := runtime.Open(ctx, runtime.Config{
	DataDirectory:        dataDirectory,
	DefaultWorkspacePath: workspace,
})
if err != nil {
	return err
}
defer rt.Close()

session, err := rt.CreateSession(ctx, protocol.CreateSessionRequest{
	Workspace: &protocol.WorkspaceRef{Path: workspace},
}, protocol.CommandOptions{IdempotencyKey: requestID + ":session"})
if err != nil {
	return err
}
```

Hosts must close each Runtime they open. Go callers can inspect the public
sentinel and underlying causes with `errors.Is`. A successful operation returns
a nil `protocol.Failure`. Use `errors.AsType[protocol.Failure]` to read recovery
information from an error. HTTP responses carry the validated public problem data.

Repeated `Close` calls join or resume an incomplete shutdown. Once terminal
resource teardown finishes, every call returns its retained diagnostic without
repeating cleanup; a later call cannot turn a failed close into apparent success.
Shutdown closes request admission for both bindings before waiting. It cancels
accepted calls and component-owned work before joining delivery.
Dependencies close only after their calls and components have returned.
The HTTP drain closes sockets waiting for their first request headers and
interrupts pending request-body reads. The standalone process begins transport
drain after its Runtime close attempt.
If the caller's close wait expires while a Frame resource remains unconfirmed,
the error retains both the timeout and the original cleanup cause. Frame's
release proof still controls when storage, content and the directory lease close.
The Frame graph releases the owned Runner after its process instances and
durable process recovery settle. A disconnected browser can retain its original
execution protection while the independently released Runner exits.
Once Frame admits a local process creation, Runtime joins that original runner
request before cleanup. Host cancellation cannot discard its acknowledgement
and turn a normal shutdown into an unknown creation. Pre-dispatch cancellation
retains the runner's exact non-dispatch proof; transport failures remain failures.
Creation admission matches the runner's serial journal. Queued creations remain
cancelable before dispatch instead of filling its control queue during retirement.
Waiting cancellation retains its standard category and caller-supplied cause.
An already observable completion still owns its result; canceling a waiter
cannot change that result or cancel an admitted teardown generation. Keyed
admission checks the waiting caller before granting a reservation and releases
every earlier key if a multi-key admission cannot finish.
Foreground Session and Run admission checks the caller's lifetime under the
Gate lock before reserving resources. Startability waits reject an already
canceled caller even when a reservation just released. Durable Run reads
retain both their own failure and concurrent cancellation before permitting
a continuation. A waiting Goal re-reads the Session and its current workspace
on each admission release. Its next Start acquires its own admission. If
another Run takes the slot first, the Goal waits for another opportunity.
Startup and periodic recovery share one coordinator that serializes each sweep,
then reconciles Runs before Goals. It checks its lifetime before taking
ownership and before starting each phase, releases acquired ownership on every
exit, and retains a failed phase's cause alongside concurrent cancellation.
Cancellation stops unstarted phases; an already completed recovery retains its
committed result.
An accepted Resume or subtree cancellation fences its Run tree from abandoned
execution recovery. Startup uses ordinary Run admission, reads the retained
handoff under that admission, and stages the original deployment before restoring
the Segment. A handoff awaiting its source is retried while unrelated Sessions
are reconciled in the same recovery pass.
An inconclusive storage or dependency failure stops startup with the binding
retained. An incompatible deployment or head follows the existing Run-lost policy.
Unix directory leases consume their opened descriptor. Acquisition failure or
contention closes it immediately; an acquired lease owns both unlock and close,
retains their combined diagnostic, and never retries a retired descriptor.

An embedded process owner can call `Runtime.Shutdown(ctx)` to wait for Runtime
resource release. Canceling that context ends the caller's wait. Runtime keeps
ownership of the same cleanup operation until it finishes.
If startup fails, `Open` completes its rollback before returning the error.

## Attach without owning the Runtime

```go
client, err := runtimeclient.Connect(ctx, runtimeclient.RemoteConfig{
	Endpoint: "http://127.0.0.1:17171",
	Token:    token,
})
if err != nil {
	return err
}
defer client.Close()
```

`Client` uses the same typed methods and call options as `Runtime`. Its HTTP requests enter the serving Runtime's existing delivery endpoint. Closing it cancels its requests and subscriptions without shutting down the server or canceling accepted Runs. A connection failure never constructs an embedded Runtime. A caller that intends to cancel execution sends `CancelRun` explicitly.

Operation methods require a non-nil binding returned by `Open` or `Connect`. Their shared implementation no longer supports invoking an operation through a nil `*Runtime`; callers must handle constructor errors before use. `Close` remains nil-safe, and operations on a closed binding return `ErrClosed`.

`Endpoint` names a base URL, including any reverse-proxy prefix, without credentials, a query, or a fragment. Authorization travels in the bearer header. Workspace paths belong to the server's filesystem and operating system; the client does not clean them with its own platform's path rules. Client-local attachments must be read into command content before dispatch. Retries retain the original content, idempotency key, and durable namespace.

## Serve the browser application

The standalone Runtime can publish the built `apps/web/dist` directory on its own HTTP origin. Set `server.webDirectory` or `FLAME_SERVER_WEBDIRECTORY` to that directory's absolute path. Startup rejects a missing distribution instead of presenting a partially configured browser endpoint.

Static assets and application navigation are public. All Runtime calls still use the generated `/v2/rpc` endpoint and its existing bearer gate; static routing never replaces protocol or health routes. The asset server confines reads to the distribution, rejects hidden files and directory listings, and keeps application HTML revalidated on reload. No token is embedded in HTML or placed in a URL.

The browser starts at its own origin and accepts the Runtime token in the connection dialog. Desktop uses its native bootstrap. Both consume the same TypeScript client from `contract/typescript/client`; Wails capabilities belong only to the desktop platform adapter.

The shared TypeScript client owns strict response decoding for JSON-RPC, event streams, and HTTP sidecars. HTTP bytes must be valid UTF-8. Microsoft `jsonc-parser` visits decoded members and strings to reject duplicate members and unpaired Unicode surrogates before native `JSON.parse` constructs values; JavaScript number and object-member semantics remain unchanged. Malformed responses are `RpcProtocolError`, which preserves unknown mutation settlement without treating invalid wire data as a recoverable connection failure. Event-stream observations cancel unread bodies before releasing their readers, including when their sole consumer returns early.

## Errors and acknowledgement certainty

Operation failures separate the stable machine `type` from their human-readable `detail`; a bare category omits redundant detail. Clients render the type once and use structured field errors, capability requirements, and active-Run references when present. Go callers retain underlying causes without parsing the display text. Explicit and inferred failures pass the same wire validation before leaving the endpoint.

Remote Go calls report malformed protocol replies through `ErrInvalidResponse`, transient connection loss through `ErrDisconnected`, and uncertain command acceptance independently through `ErrAcknowledgementUnknown`. A malformed reply can leave acceptance unknown without being safe to retry automatically. Recovery must retain the exact original command parameters, idempotency key, and namespace; the client never silently resends a command or follows an HTTP redirect.

Cancellation failures returned by the Go binding also preserve `context.Canceled` or `context.DeadlineExceeded` for `errors.Is`. Request cancellation causes are local to that invocation; wire problems and persisted replay outcomes retain their protocol category and safe details.

The standalone Runtime, CLI and Desktop resolve `FLAME_HOME` through `localruntime` as
Flame's local product root. Only an empty value selects `~/.flame`; an explicit value
must be absolute and keeps significant whitespace. Runtime-owned state lives under
`$FLAME_HOME/runtime`. Desktop reads the local token only from that selected deployment;
a missing or invalid configured token never redirects it to the default directory.
Go consumers use `ProductRoot` followed by `DataDirectoryUnder`; the former
`DefaultDataDirectory` API has been removed. Existing data directories need no migration.

## Develop

```sh
go test ./...
go vet ./...
go build ./...
go generate ./...
```

Application checks use the root `go.work`; Runtime and its clients resolve local
sources together. The [development workflow](../DEVELOPMENT.md#verification) owns
verification requirements. The default suite is offline. Module rules live in
[Module instructions](#module-instructions) below; current boundaries live in
[`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).

The source map follows responsibility within each ring: Run execution and input
translation live in `internal/adapter/run`, model translation in
`internal/adapter/integration/model`, and Hook management in
`internal/application/integration/hooks`. Feedback decisions come from the selected provider. The annotation ledger records
the accepted bytes with their original installation, release, contribution and
command identity. These observations may outlive their referenced Session.

Lifecycle Hook configuration requires an explicit `hooks` array in every non-empty
JSON document. Use `{"hooks":[]}` for an empty set. Hook configuration and command
decisions reject explicit `null` at every depth; omit optional members instead.
Empty command stdout or `{}` still means allow; a present `decision` must name
`allow`, `deny` or `ask`. Unknown members, duplicate members,
invalid Unicode and trailing documents are refused by the JSON decoder.
Configuration admission retains simultaneous read, capacity, source-version,
cancellation and close failures. A failed inspection publishes no Hook set.
Command failure diagnostics retain process, cancellation, timeout and cleanup causes
alongside bounded stderr. Non-Unicode stderr becomes bounded escaped-byte text.
Broken commands remain observable non-blocking failures; exit 2 is an explicit deny.
Existing Hook producers must replace null fields with omission or valid typed values.

Waiting executor checkpoints require the exact executable BuildID. A rebuilt
binary can reject them after source-only changes, including directory moves.
Finish or cancel waiting executions before replacing their owning build. This
does not require a migration of completed history or alter the public protocol.

Run the built `flame-runtime` server in the foreground. It reports its bound
address after listening, including the assigned port when configured with port
zero. The first interrupt starts graceful shutdown and waits for the Runtime
to finish releasing its resources. A second interrupt exits immediately.
Wait for graceful shutdown before replacing the distribution. For isolated data, supply a new absolute
`FLAME_HOME` to that process. Building does not remove or convert existing data.
Data cleanup remains an explicit offline operation.

## Module instructions

Flame Runtime is the product backend and sole owner of durable agent semantics. It exposes one in-process Go binding and one Runtime Protocol for CLI, Desktop, and other hosts.

Read [`../AGENTS.md`](../AGENTS.md), [`../DEVELOPMENT.md`](../DEVELOPMENT.md), and the ordered Runtime baseline in [`doc/README.md`](docs/README.md) before changing this module.

- Runtime is a product backend. Scope owns Process, program, tree, provider, and effect execution contracts; Runtime adapts them to Flame product semantics.
- The module root owns the public in-process `Runtime` lifecycle and typed operation methods. `protocol` owns public request, response, event, error, version, and validation values. Do not define synonymous public models or a forwarding binding package.
- [Frame MCP](https://github.com/Tangerg/frame/blob/v0.9.0/sdk/go/mcp/README.md) bounds the managed transport. Flame's MCP SDK owns backend setup, callbacks and receipts. Frame owns immutable callable contracts. [`plugin`](../packages/go-sdk/plugin/README.md) supplies Flame model roles, logical Tool metadata and product receipt contracts. Memory, Schedules and independent Reviews consume those same public owners. Each backend retains its private business mutations and durable receipts; transport never turns an unrecognized failure into a definite business refusal.
- The Go binding and HTTP/JSON-RPC binding must enter the same delivery endpoint before capability admission, idempotency, invocation lifetime, Application use cases, and event or error projection.
- Domain packages own behavior-rich aggregates, value objects, invariants, and pure transitions. Aggregates validate construction, hide mutation, and expose legal domain operations; protocol, storage, configuration, provider, and projection values remain strict data. Application packages own cohesive use-case families and cross-aggregate ordering. Neither depends on protocol, storage, provider SDKs, or delivery types.
- Keep a Domain or Application package only when it protects a real aggregate vocabulary, invariant, or workflow lifecycle. Merge helper, identity, reference, and one-concept packages into their proven owner; do not replace them with one god package.
- Organize each large ring as `ring/context/package`. Context directories are non-package namespaces backed by multiple related packages; direct ring packages are limited to ring-wide mechanisms or aggregate packages that also name their context. Do not create facade parents, single-child namespaces, or deeper decorative nesting.
- Group external code by the system it translates: provider, MCP, SQLite, filesystem, Git, execution, LSP, or transport. Delete adapter-to-infra forwarding layers that own no policy or lifecycle.
- Bootstrap is the only concrete composition and shutdown owner. It constructs one delivery endpoint and one resource graph; do not maintain parallel Assembly, Host, Instance, Server, or optional-service lifecycles.
  Application and execution construction completes before startup reclaims retained content or reconciles abandoned ownership. Failed construction rolls back acquisitions and preserves retained product state.
- Interfaces belong to consuming Application or delivery code and contain only invoked operations. Keep a cohesive single implementation concrete.
- Run is the product execution center. Conversation, Transcript, WorkingContext, checkpoint, stream observation, durable Item, and recovery remain distinct facts with explicit owners.
- Provider/model selection is exact and durable. Provider SDK types, credentials, endpoints, request lowering, and provider-specific errors stay behind provider adapters. Optional provider capabilities use separate narrow consumer contracts; never inflate the ordinary chat client or approximate an unavailable capability in Runtime.
- Protocol operations express product behavior, not internal functions. Catalog metadata is machine truth; generated contracts and typed Go methods are checked projections of it.
- Public API, wire, storage, and generated-contract changes are replaced completely. Migrate all in-scope consumers and delete the former shape without aliases, fallback decoding, dual persistence, or compatibility packages.
- Prefer real single-Runtime end-to-end scenarios for Goal, Plan, steer, HITL, interruption, compaction, long context, long execution, provider failure, restart, and recovery. Test concurrency only where Runtime owns concurrent lifecycle; do not invent multi-client or multi-server scenarios without a product obligation.
- Decide compaction only at an imminent model call from that complete request's token footprint. Do not trigger it from protocol message counts or Run completion. Pre-release SQLite installs the current schema directly; do not add hand-maintained epochs or a migration graph without an explicit migration requirement.

## Model invocation history

`modelInvocations.list` reads recorded provider attempts for one exact Run, newest first, with an opaque cursor and a maximum page size of 100. Child Run reads require the subagent capability, just like `runs.get`. The Go binding exposes the same operation as `ListModelInvocations`.

The invocation journal owns call identity, Segment identity, observed state, and timestamps. These records survive Run completion and restart; deletion of their Run cascades to the records.

`started` has no settlement timestamp. `completed` means Runtime accepted the complete model response. `failed` records an observed failure at the model boundary, including an invalid response or interrupted stream; it does not imply that the provider performed no work. `unknown` means execution or recovery could not establish the outcome: its `settledAt` is when that uncertainty was recorded, not a provider completion time. Consumers must not infer a measured model duration or throughput from an unknown outcome.

Runtime accepts an installed model stream's ending delta when its assembled Scope
response matches the provider's durable receipt digest. A missing or conflicting
receipt after dispatch leaves the physical endpoint unknown and blocks Run
continuation from those deltas.

The timestamps come from Runtime's call lifecycle. `startedAt` is captured while reducing the start fact, before its durable commit and provider dispatch. Completion is captured after response validation and the stream projection barrier, before the completion commit. For completed and failed calls, their difference measures this Runtime lifecycle interval, including local work and waiting; it is not isolated provider latency. Neither lifecycle timestamp records the first output. Decode throughput cannot be reconstructed from this interval, token totals, or transcript timestamps.

The optional `firstOutputLatencyMillis` is measured with the monotonic clock at the streaming model boundary: from entering the provider stream to arrival of the first valid text, visible reasoning, refusal, media, or tool-call delta. It includes provider-client and network work, but excludes Run admission and the start commit. Metadata, usage, finish markers, citation attachments, and opaque reasoning state do not count. The measurement is committed with a completed or failed attempt; a stream that fails after producing output retains it. Nonstreaming calls, failures before output, unknown recovery outcomes, and historical attempts leave it absent. A measured zero is valid. It is not a token-generation rate or isolated model compute time.

The optional `usage` records provider-reported tokens for that call before Run aggregation. Missing usage means it was not reported or the attempt predates usage recording; an explicit zero remains zero. Prompt inspection is not present in this read. Aggregate Run accounting remains separate.

## Session trajectory

`sessions.trajectory` / `ListSessionTrajectory` reads one bounded page of durable
Run, logical model-invocation, physical model-endpoint, and transcript Item
observations for a Session. The default
and maximum page size is 100. `includeDescendants` defaults to false; requesting
true includes the complete Run tree and requires the subagent capability.

Entries reuse `RunRef`, `ModelInvocation`, `ModelEndpointInvocation`, and `Item`.
Session-associated endpoints without a Run remain included with either descendant
filter. Endpoint request/response JSON strings retain original numeric evidence;
logical calls and physical endpoints can describe the same consumption and must
not be added together. Session deletion removes its endpoint records atomically;
new calls cannot attach to a missing Session. Unattached calls are not included. Their discriminated source
and original identity identify the row; there is no additional trajectory journal
or execution state machine. Run records retain outcomes, unresolved effects,
accounting, and parent/root edges. Model records retain the exact call and Segment
identities and reported measurements. Items retain their content, tool arguments,
results, approval decision, and original timing. An Item without a recorded model
association must not be assigned to a model call by timestamp proximity. Fetch an
entry's owning Run through `runs.get` when that Run is outside the loaded page.

The order is newest occurrence first, followed by source kind and source identity
as deterministic tie breakers. Run admission, model start, and Item occurrence
supply the respective timestamps. This is an observation ordering, not a global
event sequence or proof of causality. Each entry contains its source record's
current state, so completion updates that entry without moving its page position.
Unknown model settlement remains an observation of uncertainty and supplies no
measured execution duration or inferred throughput.

A page's existence check, source selection, and record hydration share one SQLite
transaction. Its cursor is opaque and bound to the Session and descendant filter.
Pages remain bounded as history grows. Continuations do not freeze an entire
Session across subsequent writes; refresh the read after execution changes, and
use the idle Session evidence export when a coherent complete document is needed.
Completed observations survive restart for as long as their source records remain.

## Agent Memory authoring

Working-context composition addresses pinned project memory, relevance recall,
hooks and maintenance by the Session's durable `WorkspaceCWD`. The execution
`CWD` continues to own filesystem tools and Agent document discovery. Isolated
Runs therefore read the same project and user memory without copying it into
their disposable execution directories.

Agent Memory content edits transfer the item to active user authorship while preserving
its identity and creation time. Automatic curation cannot prune that correction. Pin-only
updates leave authorship and review state unchanged. Persistence stores the Item's complete
transition, including provenance and derived embedding invalidation.
Older automatic items contain no durable evidence of previous user edits, so they are
not reclassified by inference. Explicit review can retain an existing pending correction.

## Auxiliary model observation

Compaction and title generation emit an `auxiliary model` OpenTelemetry span through the existing Runtime exporter. Optional Memory and Skill learning backends call captured models through bounded callbacks; those model calls retain the original plugin invocation ancestry and ordinary model telemetry. `auxiliary.operation` identifies the caller's purpose. Auxiliary calls follow their caller's cancellation and deadline; the adapter adds no wall-clock timeout. Input and output envelopes remain bounded. The span covers selection resolution, the model request, and response acceptance; its duration is not isolated provider latency. The live resolver records the exact provider/model selection, and a valid response contributes its finish reason and reported token usage. Optional cache and reasoning counts remain absent when unreported, including the distinction between absence and an explicit zero. A valid but incomplete response retains its reported usage even though its text is rejected.

Failed attempts record the `resolve`, `call`, or `response` stage and distinguish cancellation from deadline expiry. These spans do not record prompt text, output text, or raw provider errors. They are diagnostic telemetry, not durable `modelInvocations.list` records or additional Run accounting. Telemetry retention depends on the configured exporter. Physical requests and known outcomes are separately recorded by the same endpoint observer used for Interaction, in the existing invocation journal. Session-associated records participate in trajectory/export and Session deletion; calls without that association are accessible by their original caller ancestry. Physical evidence includes auxiliary consumption in public usage summaries; Run-linked calls accrue through the existing Run accounting owner, while unattached evidence is retained without automatic expiry.

Auxiliary text generation uses Scope's `Client.Output` with its `Text` contract. Scope admits only naturally completed text and reasoning; refusals, media, and Tool calls cannot become summaries, memory, skill proposals, or titles by dropping their non-text parts. Runtime additionally rejects blank text and retains its resource limits and observation policy.

Title generation is nested under `run segment maintenance`, with `run.id`, `gen_ai.conversation.id`, `maintenance.operation`, and `run.parked` identifying its boundary. A parked Run can generate its initial Session title while waiting for user input; this span does not mean the Run has completed. Workspace checkpoints use the same span name and run only at a terminal boundary.

## Trajectory evidence export

`sessions.exportTrajectory` / `Runtime.ExportTrajectory` exports one JSON evaluation
document with `schemaVersion` (`protocol.SessionTrajectoryVersion`) and a collection timestamp. It includes the Session,
all root and child Runs, Items, retained conversation messages, offloaded Tool bodies,
current Plan, logical model attempts, Session-associated physical model endpoints,
Tool attempts, and matching source-attributed annotations. Child evidence
requires negotiated `childRuns`; the export never silently omits it. The existing
`sessions.export` / `sessions.import` portable artifact keeps its own version and
separate import contract.

Export holds the idle Session admission and reads every source in one SQLite
transaction. An active or waiting Run returns `session_busy`; finish or cancel it
before exporting. The complete stored input is limited to 64 MiB and 100,000 source
records before bodies are loaded, and the final JSON response is independently
limited to 64 MiB. Exceeding either bound returns `export_too_large`, with no partial
document. These bounds apply to evidence export, not ordinary trajectory pagination.

The export contains all currently retained evidence, not every historical state
transition or every provider request. Compaction can replace old conversation context;
retained Session-associated Scope requests and known responses are included in
`modelEndpoints`. Raw provider HTTP bodies, unattached calls, and auxiliary telemetry
spans are absent. Schema version 3 introduces this collection; rebuild Go/TS/Core
consumers together. Original JSON strings must not be decoded and re-encoded through
a lossy numeric representation.
Model and Tool journal records survive terminal Runs and Runtime restart until
their Run is deleted. Tool attempts preserve separate
Segments: `completed` means an observed definite result, `incomplete` includes
suspension for input, and `started` carries no known settlement. Neither these states
nor Run completion evaluates answer quality.

Feedback remains an independent append-only user signal. Matching any supplied
Session, retained Run, or retained Item reference includes the original observation;
references remain unverified and may identify records already removed. General
feedback without a matching reference is excluded. Export never manufactures a score
from execution status, reconstructs missing attempts, or fills absent usage with zero.
Each Run records its own process's usage. Tree totals include the root and every
descendant; combining those totals with the same per-call usage counts consumption
twice. Goal usage derives cost and steps from its terminal trees while counting only
their root Runs as Goal executions. The document carries these limitations
alongside its evidence so downstream evaluation can preserve the distinctions.

## Built-in Tool input policies

Built-in input schemas derive search budgets and Question limits from their
existing owners through Scope's per-type constraints. Closed argument vocabularies
derive from `LSPOperation`, Goal `Outcome` and Plan `Status`; their schema methods
project the same declarations used by runtime admission. Input-only requirements
remain on the input types.

Search pattern and path budgets count UTF-8 bytes. Their JSON Schema `maxLength`
projections count Unicode characters and express only a necessary bound; exact
byte validation still runs before filesystem access. Question headers count
Unicode characters in both the transcript owner and its schema projection.

## Background shell lifetime

Background commands keep their original Session, handle and output across client
disconnects while the serving Runtime stays alive. The original shell owner
keeps one temporary log. Each read supplies its byte offset and returns at most
256 KiB. Use the returned next offset for subsequent pages, and replay any page
by providing its original offset. This applies after exit, including the final
page. A stop request targets the original command. Read its observed exit before
releasing the handle and log. Session, workspace and Runtime teardown also
reclaim their processes and logs. Runtime restart makes the transient shell
handle unavailable. Observed Tool pages remain in the durable transcript.

Output admission is bounded to 8 MiB per command, 64 MiB across the Runtime's
retained logs and 256 retained handles. Capacity or disk failure stops the original
command and reports the failure together with the recorded prefix. Later bytes
never evict earlier diagnostics. Remaining pages stay readable under the same
handle, including when a waiting read is canceled.

Use `sessions.shells.list` to find handles in the owning Session and
`sessions.shells.read` to inspect the original log with base64 bytes, offsets and
the observed exit. `sessions.shells.stop` requests a stop. `sessions.shells.release`
requires a finished process and successful cleanup. All four operations scope
access to the original Session. For agent calls, use `read_shell_output`,
`stop_shell` and `release_shell`. A cleanup failure leaves the original handle
and recorded output available for inspection and teardown. Tool errors carry
already observed pages through Scope's `CallError` evidence.

Shell output uses Scope's `tools/content.Content`: `stdout` has `encoding`
(`utf8` or `base64`) and `data`. A page may end inside a UTF-8 character without
losing the original bytes. Background and paged foreground output retains its
`shell_id`; pages report `status`, `offset`, `next_offset` and
`has_more_output`. `output_dropped` reports an explicit recording failure, never
silent ring-buffer eviction. The transcript and clients preserve paging metadata
and render valid text directly or retain binary output losslessly.

## Execution lifecycle

Run status is derived from the stored active Segment and ending. This SQLite
shape requires a fresh development data directory. Retain the previous directory
and finish waiting Runs with their original executable.

Replay windows and subscriber queues reuse one publication charge for the full
Item snapshot, including accepted answers, rejected argument source, approval
edits and reasons. The journal adds its assigned cursor before fanout. An event
over the byte budget is evicted and disconnects a slow subscriber explicitly.

Tree-barrier preparation reduces every active member against speculative state.
Only the accepted atomic barrier transaction advances all live reducers, before
publishing any of its events. Refusal or cancellation retains the previously
committed model/tool starts so terminal settlement can close them completely.

A committed waiting Run has no active Segment. Its Run-tree owner retains the
join and admission through parked maintenance; cancellation during that boundary
returns `session_busy` and can be retried after the owner releases it. A live
Running Run must still match its exact active Segment.

Manual and cron firings pass only their captured Run request into the scheduled Run
entry point. That request owns instructions, model selection, title, workspace and stable
Session/Run identities; the launcher cannot author parallel overrides. An omitted workspace
uses the Runtime default, and an omitted model uses the prepared Session's default. Both
scheduled and ordinary starts share the same admission, staging and opening transaction.

Root and delegated Interactions use unlimited cumulative Scope step, Effect and
message quotas; lifetime child and process counts are also unlimited. Usage
remains metered. Completion, cancellation, model-reported blocking and actual
failures control lifecycle. Delegation depth, active-child and Tool concurrency,
pending mailbox capacity and operation-specific waits bound resource use.
Execution follows its owner's lifetime.

## Scope execution settlement

Runtime uses the released Scope modules pinned in `go.mod`. `interaction.Compile`
captures Tool and Delegate bindings in typed Programs; `workflow.Adapt` binds the
delegated task's inner Interaction to the same product Run. Scope owns Program
identity, process admission and restoration. Provider construction uses
Scope's `Chat`, `Messages`, `ChatCompletions`, or `Responses` entrypoint for the
selected API.

This upgrade changes Scope's Deployment and execution-tree snapshot schemas.
Complete or cancel waiting executions with their owning build before upgrading.
Older checkpoints are rejected under the existing build-identity and strict
snapshot rules. Completed product history requires no migration.

Scope propagates submitted root and subtree cancellation through its execution
tree. Flame binds its owner lifetime explicitly and joins `Runtime.Close` before
releasing provider and Tool resources. A late cancellation or owner deadline
cannot replace an already settled failure. Provider diagnostics enrich only the
model failure acknowledged by Scope.

A validated complete model response and its reported usage publish under the release-owned lifetime, including the Delta barrier. Execution cancellation cannot discard that observed response or rewrite Scope's terminal outcome. Failed streams cross the same barrier and commit their validated text and visible reasoning as `incomplete` transcript Items tied to the failed model invocation. Preview loss cannot truncate this retained prefix. Partial Tool calls, opaque reasoning state, and incomplete responses never enter canonical model continuation. Both completion and failure close the preview boundary before terminal publication.

Completed model Items come from the committed response. Segment closure retains
any remaining visible previews as `incomplete`, including when a failed model
settlement could not be saved. Retained previews keep their original Item IDs.

Model-call completion is the sole live source of Run accounting progress. The same
acknowledged fact atomically commits the model invocation, response Items, Run metrics
and conversation; its progress event projects that write-set. There is no independent
usage event that can advance consumption without an identified model call. Final
process accounting retains observed consumption through termination and resume.

Executor interruption uses one validated `TreeInterrupted` control payload. It captures
the checkpoint and external-input bindings for an atomic tree barrier. Individual Run
interruption is only an internal projection of that barrier; executor sources cannot
emit a separate per-Run interrupt event.

Repeated identical Tool results are allowed, including polling. Tool authorization and lifecycle-hook approvals remain enforced.

Canceling a delegated Run submits cancellation to that child. If its in-flight
attempt has no definite result, Scope exits the child while that Effect stays
Unknown. Flame projects loss for the affected product members and preserves the
original Effect evidence; it cannot supply a normal delegate result or retry the
attempt. Cancellation before dispatch and a
known result that arrives during draining remain distinct cases.

Known Tool and Delegate results are extracted through Scope's
`interaction.HistoryProjection.SettledResults` at the Store's `Append` boundary. Locally rejected
proposals that emitted no Effect are published from the exact feedback in Scope's
next context-preparation request. Runtime atomically commits the authoritative
execution log, product Items, invocation journal and content-bound result
receipts. Each receipt retains its exact model-visible Tool results, including
ordered content, metadata and structured details. Settled calls retain their
original round indexes while other calls remain unresolved. The conversation
receives one ordered Tool message when the round completes. Live termination,
cancellation of a parked Run and boot recovery share the same conversation
closure: acknowledged results retain their exact output, and only unresolved
calls receive an unavailable-result marker. The reducer keeps no separate
conversation ledger.

Result receipts bind to the durable source message's unique sequence identity before the complete Tool message is appended. Reused provider call IDs in another round cannot adopt prior results. Compaction, rollback, and history replacement invalidate removed message references while retaining immutable publication identities for deduplication. A Run whose unresolved Tool calls lack exact receipt evidence fails terminal reconstruction explicitly; its acknowledged work is never silently rewritten as failure feedback.

Scope's `Batch.Admit` owns writer-epoch fencing, monotonically increasing log
positions and exact append retries. SQLite compares the previous writer and head
digest and commits the new log with its product receipts. Recovery advances the
writer epoch through `Activated` without resetting log positions. Effect identity
retains the original process, step and index across writer changes. A historical
commit cannot succeed merely because tree content repeats. Known results are
checked against durable receipts before retired presentation metadata is read.
Command acceptance commits with its original `SignalAdmitted` batch; later
activation does not republish it. Ambiguous COMMIT responses are reconciled by
reading the tree and product receipts, without rerunning Tools. Observed
settlement writes remain owned by the executor's release lifetime. Storage
latency has no separate elapsed-time failure threshold: release cancels pending
publication and joins execution workers and the Scope Runtime before revoking
resources.

Process-local fact and child-start receipts retain the pump's decision; observing a
receipt never consumes or changes that decision. Withdrawal of a queued child-start
request retains its original cause. After claim, waiting still joins the conclusive
decision even when the producer's context is canceled.

Recovery consumes the storage-owned complete and unique non-terminal Run
catalog. Domain construction and database constraints own individual records and
active-root uniqueness; Recovery owns tree topology, cross-Session consistency
and waiting-barrier coherence.

Runtime settles interrupted physical model calls before publishing callbacks
that can admit calls from the new process. If an abandoned logical attempt
predates physical endpoint admission, recovery settles the original attempt
as `unknown` and marks its Run `lost` in the same transaction. The missing
endpoint remains absent. The Session can then admit a new Run.

Recovery probes only validate persisted state; they never activate a writer. Waiting checkpoints retain product bindings, while the committed execution-tree head is authoritative for restoration. A checkpoint holds no copy of the root Run's model selection, capabilities, or Goal incarnation, nor of the Session's workspace or isolation; restoration reads each from its owner. This integration requires the current Scope snapshots and the current execution-tree schema. Older waiting snapshots and databases are not converted or replayed. Schema installation rejects the former execution-tree table without modifying existing data; use a fresh data directory and retain the old one separately.

Plain executor errors, lost responses, cancellation, and host failures do not prove a business outcome. They remain unknown and cannot produce normal model feedback. A concrete executor may return an explicit Scope Tool failure with its known output, including partial success; validation and authorization owners may reject calls they have not executed. Runtime's generic Tool observer never converts arbitrary errors into known failures. Approval-subject validation translates only a definite local argument refusal into a known failure, retaining effective arguments and result metadata through the same durable settlement path. Hook and authorization rewrites are validated before executable entry; arbitrary hook or authorization-store errors remain host failures. Product cancellation closes abandoned Items without inventing Tool results.

A direct Tool completion ends the Run after its ordered results commit. It adds no assistant answer and makes no further model call; a delegated direct completion supplies those same results to its parent.

Tool concurrency declarations describe the effective executable boundary. Wrappers that can change arguments through hooks, authorization, or approval continuation declare exclusive execution, because an inner resource key computed from the original arguments is no longer safe. Immutable invocation paths preserve the inner declaration; Scope remains the scheduler.

Scope owns model-visible output through `interaction.Output`, including direct
Tool results. Runtime adapts task input and commits assistant content and
accounting before returning the observed response to Scope. Process termination
closes the product Segment without another message event, reply cache or
confirmation handshake. Runtime never reconstructs Delegate output from UI text
or independently formats Delegate diagnostics. The product checkpoint retains
captured call attribution and original receipt authority. Result presentation
becomes durable with the Scope settlement and its Item. Publication receipts
identify the exact model result across later cuts.
Completed Delegate siblings keep their original receipts and accounting while
surviving members wait and resume.

Rejected calls retain their original input as `argumentsText`; parsed `arguments` remains an empty object. Transcript storage, history artifacts, CLI, and Desktop preserve this distinction, including malformed JSON. Run aborts persist the first causal diagnostic.

The persisted execution format changes with this contract. Waiting executions
from an older build must be completed before upgrade or rejected under the
existing build identity rule; no dual-schema reader is provided. SQLite stores
Scope's public Log beside Flame's captured provider inputs and product bindings.
Waiting continuations restore their acknowledged barrier. Accepted continuations
finish delivering answers and releasing paused Processes from the recorded
Scope head. The first new Effect prepared by a surviving Process ends that
recovery path, because the Effect might already have reached its external owner.

Canceling a waiting child commits the original consumed tree binding, the child
outcome, any surviving continuation Segments, and the keyed command receipt
together. Recovery joins the original Scope cancellation and releases the
surviving members on the committed Segments. Scope's log confirms the original
Exit and any Resume controls. If a survivor has already begun new work, ordinary
Run recovery owns that work even if retiring the cancellation binding was
interrupted. This schema requires a fresh Runtime data directory. Retain earlier
data separately.

Running executions qualify for receipt recovery only when every unresolved Tool
has its original captured source and invocation evidence; recovery queries the
original receipt without repeating the uncertain call. Other unfinished work
retains `RunLost`.
A lost Run carries its closed loss reason, including an unavailable workspace,
another build, unrestorable state, changed configuration or unresolved external
effects. The probe's finer reason and cause stay in the trace.

SQLite commits an offloaded Tool body with its transcript Item and the Scope
result publication. The body belongs to that Item in the same Session, and
deleting the Item deletes the body. An acknowledged checkpoint can resume using
the published reference in Scope's log.

Offload references distinguish plain text replacements from model-only text.
The transcript owns that distinction: structured results retain their original
value while the model receives bounded text previews and byte-range retrieval
instructions. Media and text blocks with citations or opaque metadata retain
their original semantics; they are not flattened into an unreconstructable text
blob. All reads, forks and exports preserve the same reference. Markdown export
hydrates plain text before invoking the renderer and leaves structured results
intact. Session artifact version 33 carries the captured model call limit and
its terminal failure. Use a fresh development data directory and rebuild
consumers against the current Runtime Protocol.

Unknown-effect observations retain the Effect IDs and the first available local failure diagnostic. The RunLost record preserves these details while keeping the outcome unknown; diagnostic text is never evidence that an external operation succeeded or failed.

Portable Session artifacts preserve unresolved effects on every terminal outcome, including canceled and timed-out Runs. The artifact retains the exact source process and Effect identities, cause, reason, detail, and any observed Tool result details through export and import. These are read-only historical evidence: imported Runs have no active Segment, open interrupt, or execution checkpoint, and the identities do not authorize resume or retry. Import accepts only the current artifact version; earlier development artifacts are rejected rather than treated as complete evidence.

Unknown-effect termination closes every unfinished member in Run-tree postorder, retaining the same evidence on each lost Run. Completed members keep their outcomes. Each terminal commit settles open model attempts as unknown and abandons unfinished Tool Items without inventing model-visible results; the executor is released only after the terminal publication sequence.

## Workspace observations

Workspace file content has one read operation, `workspace.files.read`. A preview
requests a window starting at line 1 and consumes the same byte budget, source
validation and truncation result as any other read. Reads return complete
normalized source lines with their actual inclusive `startLine` and `endLine`,
including for an unbounded request. `fromEnd` retains the suffix of the requested
range in source order, allowing a previous page to remain adjacent at the byte
cap. The default response budget remains 1 MiB, explicit budgets clamp at 8 MiB,
individual lines are limited to 8 MiB and source files to 64 MiB. A line that
cannot fit the requested budget is omitted whole; an empty retained window has
no served coordinates. Rebuild SDK and protocol consumers together. Consumers
that previously accepted a partial last line must now use the returned complete
window, raise their explicit budget within the existing cap, or report that the
line cannot fit.

`runtime.subscribe` accepts exact workspace-relative `watches[].paths`; `"."` names the workspace directory. Omitted paths request only Git HEAD/index observation. Explicit paths observe ordinary external writes, atomic replacements, removal, and recreation in Git and non-Git workspaces. A directory target observes its immediate entry names and metadata; it does not recursively watch children or follow their symlinks. An opened file needs its own target to observe content changes.

Discovery publishes the subscription's total path budget, per-directory entry budget, and file hashing budget. Content up to that byte budget is hashed; larger files remain observable through size and modification metadata. Exceeding directory or registration bounds fails explicitly. Background content-observation failures, including those of the Hooks and Skills observations behind `hooks.changed` and `skills.changed`, end the subscription, and Git sampling failures retry with bounded backoff before ending it. Clients reopen the stream and revalidate their reads; this is an invalidation channel, not a durable filesystem log or atomic snapshot. Notifications retain workspace, watch, and path scope; overflow can widen them.

Subscription termination joins both observations before publishing its terminal
failure. Initialization, observation and cleanup failures retain their original
causes. Cancellation and sequence exhaustion share the same cached release result;
neither can turn failed cleanup into a successful stream end. Cleanup diagnostics
remain visible in the Runtime log when a consumer has already stopped reading.

Directory registrations follow the filesystem backend's current watch set.
The admitted directory sample also supplies its direct entry dependencies, so
in-place entry metadata updates remain observable after creation, replacement
and recreation. Sampling does not enter child directories or read their files;
symlink metadata belongs to the link entry rather than its target.
Automatic retirement and explicit removal may overlap; an already absent
registration completes removal. Other registration failures remain explicit
observation failures. Skill file observations cover the active and archived
personal library and each subscribed workspace's authored Skills. Both external
edits and Runtime publications reach the catalog through the same filesystem
observation.

## Workspace search outcomes

`grep` and `glob` select either one regular file or a directory's file corpus. Selection, physical containment, ignore rules, and resource limits belong to the workspace catalog. Selecting a file never searches its siblings. Glob patterns match paths relative to a selected directory, or the basename of a selected file; returned paths remain workspace-relative. Git selection treats path names literally, including glob metacharacters.
Read and search errors retain their original admission categories and causes,
including the offending line number. Cancellation retains its standard category
and the caller's cause. Search excludes a binary or unpageable text file only
when its actual input did not fail; buffered text cannot conceal a pending read
failure. Read, version verification, capacity and close failures survive together,
and no matches enter the result until the file passes that complete admission.

Grep normally stops at a verified file boundary once its result budget is met.
`scanAll` (`scan_all` on the model Tool, `--scan-all` in the CLI) requests further
scanning within the same resource limits. Exhausting the 512 MiB aggregate source
budget returns explicit partial coverage. `total` counts observed matches;
`complete` derives from scanned, skipped and remaining files. Binary, oversized
or unpageable files are reported as skipped. The CLI and Tool result presentation
show partial totals as lower bounds. Ordinary read, version, cancellation and
close failures remain errors rather than becoming successful partial results.

Filesystem tool manifests require an explicit absolute workspace and share one pinned directory authority with Scope. Tool paths are absolute or workspace-relative; home shorthand (`~` or `~/...`) is rejected rather than consulting ambient process state. Read stamps, mutation protection, edits, and patches continue to address that directory after a rename or pathname replacement. Path-based search and installed code intelligence require the original named workspace; detached searches fail explicitly, and unavailable formatting or LSP diagnostics are reported with the successful mutation. Multi-file patches are not transactions: their failed results and mutation metadata retain Scope's acknowledged partial effects.

The selected `flame.code-intelligence.v1` provider receives source snapshots up to
2 MiB and returns version-bound transformations and diagnostic reports. Runtime
borrows one exact activation across baseline capture, formatting and diagnostics,
checks source identity before applying results, and commits through Scope's
filesystem executor. The installed Code intelligence package owns formatter
selection, language servers and process cleanup. Missing optional formatters are
unsupported; other failures remain explicit alongside the acknowledged edit.
The former built-in `lsp` Tool identity and `lsp.servers` configuration are removed.
Move server settings to the package's `lsp-servers` installation input and rebuild
all protocol consumers. See [`plugins/codeintel`](../plugins/codeintel/README.md).

LSP diagnostics succeed only after observing the synchronized document version,
including an explicitly empty analysis. Missing or stale pushes report pending
with their observed version, and older pushes cannot replace newer diagnostics.
Workspace symbol searches retain every failed language alongside successful
symbols; partial results are explicitly marked incomplete.
One connection slot per workspace/server owns startup, the live connection and
retirement before replacement. A later query replaces a disconnected server
after joining its resources, without replaying the failed operation. Concurrent
queries share that replacement; shutdown cancels and joins the entire slot.

Formatting admits complete output up to the existing 8 MiB file bound. An external
formatter owns its process group through cleanup, including after a successful root
exit. Its failure retains process, capacity, cleanup and cancellation evidence;
formatting diagnostics never replace an acknowledged file mutation. An absent
optional formatter is skipped; other executable lookup failures remain explicit.

Only the model's successful stable `read` creates read evidence. An admitted
`edit` or `apply_patch` consumes its targets' evidence before execution, even
when the outcome is unresolved. Read an existing file again before another
mutation; successful writes and formatting no longer grant fresh read evidence.
The guard performs no post-write filesystem observation, so cancellation after
an acknowledged write cannot erase that result. This changes only process-local
Tool policy and requires no protocol or persisted-data migration.

Filesystem admission retains the evidence that the mutable Tool has not been
called. Path preparation and fingerprint failures become known failed calls;
protected-path and read-evidence policy refusals retain their rejected category.
Every pre-dispatch stage uses the same failure projection and preserves owner
cancellation. Errors returned after mutable dispatch retain their original
classification, including partial effects and unknown acknowledgements.

Read and local search share the non-mutating Tool failure boundary. Unsuccessful queries, including invalid patterns and missing paths, become explicit failed Tool outcomes, so Scope commits their feedback before model continuation. Cancellation remains execution control. The generic Tool observer still preserves unknown external outcomes and host or publication failures.

Structured diff code rows always carry `code`, including `""` for a blank line; hunk rows omit it. The Go binding represents this presence with `DiffRow.Code *string`. Go consumers must migrate string construction and access; JSON consumers retain the existing required-string contract. Missing or null code remains invalid for code rows. No persisted-data migration is needed.

Workspace diff responses require `baseline`: `head` and `mergeBase` include the exact resolved commit; `emptyTree` identifies an unborn repository. The comparison uses that resolved object, even if a branch reference moves later. Worktree mode includes untracked files; base mode compares tracked working-tree contents against the merge base. When Git cannot resolve a base commit, base mode returns `invalid_params` with the detail `git could not find a base commit for this comparison`. Neither mode attributes all edits to an Agent or provides an atomic snapshot of concurrent filesystem edits. Update consumers together; no stored diff migration is needed.

## Workspace file rollback

File checkpoints require physically separate workspace and checkpoint-storage
trees, including through symlink aliases. Snapshot and restore reject either
tree containing the other with `checkpoint_unavailable`, before creating or
changing checkpoint state. With Runtime's standard `<DataDirectory>/checkpoints`
layout, the data directory itself and its ancestors cannot serve as checkpointed
workspaces: Runtime durability must not be archived as workspace material.

An existing checkpoint repository is never rebuilt from its current HEAD state:
retained Run boundaries belong to that repository even when HEAD has no commit.
Repository inspection and Git execution failures remain errors, preserving their
causes. Only an absent repository or target ref reports a missing checkpoint;
checkout failure retains the incomplete-restore classification for recovery.
One workspace checkpoint adapter owns snapshots, restoration and Session cleanup.
Restore projects storage refusals into application categories without replacing
their causes; snapshot cancellation retains the inspection error chain.

Protocol 2026-11-28.5 requires the caller's idempotency key for every
`sessions.rollback` restore scope. A workspace rollback records its file
restore intent and receipt reservation together. Recovery and receipt reads
use that original key. Current checkpoint capability gates a restore that
still needs to run. Replaying a recorded result only needs the original
request and store. Open a fresh Runtime data directory for the required
receipt reference in the workspace rollback schema.

Session deletion and history replacement commit their resource retirement in the
same SQLite transaction as the history mutation. An uncommitted command never
authorizes checkpoint destruction. After commit, Runtime removes the predecessor's
checkpoint and scratch namespaces, then clears that exact retirement. A cleanup
failure leaves the committed history result intact and retains the durable
responsibility; Session mutations and Run admission remain fenced until cleanup
completes. Startup finishes those responsibilities before workspace and Run
recovery, including when the retired Session row no longer exists.

Scratch copies use a managed per-Session container so recovery can reach copies
left by an abruptly terminated process. They remain ephemeral and are never
written back to the source workspace. The new committed-retirement table requires
a fresh Runtime data directory. Former database shapes are refused
without conversion; the former scratch layout has no compatibility reader. Retain
earlier data separately.

Git command observation retains simultaneous output-admission, process, cleanup
and cancellation failures. Output above 64 MiB is refused; cancellation does not
erase that capacity failure or its owner-supplied cause. Each invocation owns and
stops its process group, including after a normal root exit. Ordinary nonzero
exits remain observed data for Git's predicate and diff semantics.
Root exit is observed independently of pipe EOF. It starts group retirement and
a bounded output drain; the drain budget never limits a still-executing root.

Workspace file selection converts resource paths into literal Git pathspecs at
one adapter boundary, shared by file listings and every diff projection. The patch
parser consumes each hunk's declared left/right ranges before interpreting file
metadata, so header-like source lines retain their file identity and line counts.

Workspace diff reads have explicit rows, complete raw and visual projections.
One Git invocation emits raw records, numstat and the patch for a structured
read. Raw and numstat records supply file metadata. The unified patch parser
uses those file records to find the complete-file prefix and read hunk rows.
Concurrent filesystem edits can still affect what Git observes. Visual and rows
share the 5,000-file / 5,000-row budgets (hunks count as rows); explicit row limits
are positive and clamped to that maximum. Both return their actual budgets and
whole-file truncation. A type change keeps both Git patch fragments together
under one file and one budget decision. The 64 MiB capture bound covers all Git
output for the read. Complete raw refuses row limits and fails on byte overflow.
An oversized first file yields an empty visual patch and manifest with
`truncated: true`. Raw, rows and visual wire payloads are mutually exclusive and
all clients must migrate with the Runtime.
Worktree comparisons and handoffs include selected untracked paths in a private
Git index before comparing with the baseline. Patches and manifests follow
Git's comparison order. Git reads existing objects from the repository as an
alternate. Untracked directory entries such as embedded Git repositories are
rejected before comparison. `workspace.changes.list` reads names and line counts
from the same worktree comparison using Git's raw and numstat projections in a
single invocation. Before the first commit, both reads compare against the empty
tree.

Checkpoint predicates accept exit codes only from admitted Git command results.
A process failure carrying the same status remains a failed observation. Object
alternate admission preserves cancellation and I/O failures; only opening an
absent alternate file permits an empty seed.

The source Git repository selects tracked and non-ignored untracked paths under
the exact workspace, including parent/global ignores and `info/exclude`. Build
backstops exclude only untracked paths. Git interprets its own ordinary, linked
worktree and split indexes. The checkpoint index records the paths Git selected. Each
snapshot replaces the shadow index's admitted path set, bounded to 20,000 paths
and 512 MiB of file material, with the per-file limit below. Object borrowing is
storage reuse only. The `flame-source-workspace` metadata binds this ownership
contract; former checkpoint directories are refused without conversion. Retain
old data separately and use a fresh Runtime data directory after upgrading.

Working-tree admission compares physically resolved path ranges. A destructive
mutation excludes pending, live and maintenance Runs in either ancestor or
descendant workspaces, and excludes another overlapping mutation. Disjoint sibling
trees remain independent. Detached shells whose workspace ranges intersect the restore are joined before
checkout. The same path relation fences new and resumed Run admission against
retained mutation intents after restart; recovery refuses an inconsistent set of
overlapping retained intents instead of choosing an order that can erase work.

Every `sessions.rollback` request carries the latest root Run ID and workspace
path observed when preparing the rollback. An empty root ID describes an empty
history. Runtime checks that basis under Session admission before a new command
can change history or files. A keyed retry of a settled command reads its
original receipt even after later Runs or a workspace change.

`sessions.rollback` with `files` or `both` restores a Run's checkpoint for that
Session and workspace. Checkpoints archive admitted regular files and symlinks,
respect ignore rules for untracked paths, and exclude files larger than 2 MiB.
They do not represent every file in the workspace. Before restoration, Runtime
archives the currently admitted state and checks target paths against everything
left unarchived, including ignored files, oversized files, and blocking
directories. A conflict preserves the current files and history and reports
`checkpoint_conflict` after the request's recovery intent has been cleared.
Move conflicting material out of the target paths before issuing a new request.

`both` restores files before committing the history cut. Once checkout begins,
a failure can leave partial filesystem effects, so Runtime retains its durable
intent for recovery. If cleanup of a refusal's intent fails, the response remains
an internal failure with a pending recovery intent; it does not report a
definitive `checkpoint_conflict` or `checkpoint_unavailable`. Re-driving an
existing intent also retains it on refusal, since an earlier attempt may have
already changed files. Consumers must keep
the original command identity while its result is uncertain. Runtime serializes
its own writers and uses Git's protection against overwriting untracked and
ignored blockers. External filesystem writers do not share Runtime's guard;
the operation is not an atomic filesystem or filesystem-plus-history transaction.

## Reading session history

`sessions.snapshot` reads the Session, recent Items and open interrupts from
one Runtime checkpoint. Its optional `beforeItems` continues the older
transcript through `items.list` with Session scope and `order: "desc"`. The
snapshot's Items are chronological. An open interrupt or in-flight tool can
retain an older Item in the snapshot, so consumers join paged Items by identity.
Run metadata covers live execution, the Runs of those Items and their
ancestors, and the current root rollback boundary. Item pages include the
Run metadata needed for their contents. Use `runs.list` to browse the whole
Session's Run catalog.

Each user Item records whether its input opened the Run, resumed it, or
steered a running Segment. Rewind receipts restore the original opening input.
Session Artifact v34 carries the same origin through export, import, and fork.

`runs.subscribe` accepts a `snapshot` object to attach at a checkpoint and
observe events after it. Omit that object to observe Run events without a
snapshot, or to replay from a supplied event cursor. The snapshot, its Item
cursor, and the event head describe the same attachment.

`itemByteLimit` bounds the encoded Items in either a snapshot's recent
window or an `items.list` page. Session headers, Run metadata, open interrupts,
and protocol framing are separate from that window. A snapshot may return a
continuation before an Item too large for its recent window. If a page's first
Item cannot fit, the request fails explicitly so the caller can choose a larger
page budget.

## Steer admission

`runs.steer` and `Runtime.SteerRun` return `userItemId`, the identity reserved for that input. Success proves admission to the addressed active Segment, not model consumption. Only the matching committed user Item proves application at a model boundary. Clients reconcile by identity, including when the Item arrives before its receipt; identical text or attachments do not identify a command. A rejected steer must not silently become a new Run.

Steer admission and receipt lookup use the same actor-scoped command key. The pending input owns its Item identity and content. Checkpoints retain that input and its original command binding so recovery can derive the Scope Signal identity and the acceptance from the same facts.

The original namespace, key, request fingerprint, reserved Item identity and
immutable input commit with the Scope Signal admission head and execution
context. `runs.getAcceptance` reads that receipt without redelivery. A completed
user Item with origin `steer` proves application. While that Item is absent,
the Session snapshot carries the accepted receipt for a Run in its window in
`unappliedSteerInputs`.
Replaying a recorded command returns its original identity, including after its
Run finishes or its material is retired. Importing the same Run ID leaves a
retired receipt sealed.

Upgrade Runtime, Desktop and CLI together. User Items now require their saved
input origin. Use a fresh Runtime data directory and retain earlier data
separately. The SDK journal holds the original Start, Resume, Steer and task
worktree requests for retry.

## Command completion and configuration boundaries

Installed Schedule operations return the business owner's refusal through plugins.call; the former Core schedule_not_found/revision/workspace translations no longer exist. The publisher owns missing-item, stale-revision and workspace rules and atomically commits private receipts. Hook trust changes continue to declare workspace_unavailable when their directory cannot be resolved.

A successful start commits the Run, first Segment, and opening user Item. Resume commits the accepted interrupt responses and the new Segment opening. Neither promises a provider call has completed. Cancel is a settlement barrier: success proves a canceled Run; a natural completion that wins the race returns `run_finished`. Failed cancellation settlement remains an internal failure even when the Run is already terminal; native callers retain the cleanup cause, and clients read the actual Run outcome without treating the failed command as successful cancellation. Steer admission is described above. A missing receipt is an unknown command outcome, not permission to repeat it with a new identity.

Keyed root cancellation commits the exact terminal response and original executor
reference with the canceled Run. Canceling a parked root also consumes its open
interrupt in that transaction. A running root's confirmed Scope Exit commits
with the Run and, for cancellation, its receipt. The Run holds the original
request identity while Scope admits the control and while the terminal
transaction settles. A request timeout ends the caller's wait. The Run's
cancellation continues under its original key. The Run owner records a definitive
refusal even after the caller stops waiting. A refusal before cancellation
admission leaves the command key available. Steer and cancel return `session_busy`
while the active Segment is recovering. The caller can retry the original
command key once the Segment is live. A waiting child whose original
source is still connecting returns `plugin_unavailable`. The caller can retry
the same key when that source is ready. If an interrupt transaction has
already begun, cancellation joins it before choosing the live or parked Run.
The Segment owner retains the terminal write-set across temporary failures and
joins the Scope writer before acknowledging teardown.
The same key can finish cleanup and publish the original response after process
loss or a cleanup failure.

A Run's terminal transaction settles linked cancellation reservations as
`run_finished` and preserves the exact winning cancellation key and any staged
result. A Run that recovery marks lost after its Runtime stopped settles them
as unconfirmed; a live Run lost to an unresolved Effect or model call still
finished and settles them as `run_finished`.
A reservation that reaches storage after the Run finished records
`run_finished` before a control can be issued. A committed Scope Control records
admission, and a committed Exit proves termination.

The child start reservation stores its Run ID as the unique lookup key for its
admitted Scope member. Use a fresh Runtime data directory for this schema.

A live child cancellation retains the request through the Scope control
acknowledgement and the settlement of the original spawning Tool Item. The
confirmed child Exit identifies the request whose response commits with that
Item. A child cancellation that reaches an in-flight park joins the Segment
owner and continues against the committed waiting tree. Replaying the original
key returns the snapshots recorded by the cancellation transaction. Recovery
stages the surviving tree from its original deployment. A source still connecting
keeps that handoff eligible for a later sweep. A definitively missing deployment
retires the handoff so ordinary Run recovery can settle the surviving tree. The
canceled child and its original acknowledgement retain their committed outcome.

The TypeScript SDK's Start and Resume now return `RunOpeningResult`: the original
acknowledgement is `result`, and `observation` is a closed `stream`, `snapshot`,
or `retired` resource outcome. Consumers must migrate from the former mandatory
`events` field and supply negotiated idempotency capabilities or a mutation
journal. `createFlameClient` provides an in-memory journal when no durable storage
is supplied; Desktop supplies its persistent journal. Every attempt first reads
`runs.getAcceptance` using the original namespace, key and operation. A known
receipt settles the command without another mutation; failed lookup retains the
original identity, and `notRecorded` only permits dispatch while the original
replay admission still holds. Receipt reads remain possible after expiry or
store replacement. Neither reopening nor cold retry renews that age. Persisted
journal entries use the current shape described under Steer admission. The SDK
exposes `runs.recoverCommands()` to read the original receipts of pending Start,
Resume and Steer commands. Consumers acknowledge a recorded receipt after using
it. A receipt read leaves the journal available to other consumers of the
original command. Explicit `retry()` uses the frozen request. Query failure,
expiry or store replacement cannot mint a new key, retarget a Segment, or renew
the original deadline. Runtime snapshots retain any still-unapplied input.

Disabling or deleting a schedule stops future occurrence claims. An already claimed occurrence retains its accepted input and may still start after that change; its Run must be canceled separately when required. Editing a schedule does not rewrite an occurrence already claimed from an earlier revision.

Calendar cron expressions use UTC unless they declare `CRON_TZ`. Creation,
editing, and recurrence use that same rule regardless of the caller's local
timezone. An expression with no reachable occurrence is invalid.

Process-exit tests interrupt claim, business commit and receipt commit in a
temporary SQLite store. A completed receipt replays the original response.
A deferred command can recover from its staged record and the original owner's
evidence. A canceled Run retains its terminal decision, and a Skill review
retains the original provider's decision. An unresolved claim keeps its key and
store namespace until the owner can settle it. Keep that identity when retrying.

Graceful shutdown drains active work before closing the store. Staged settlements
remain available for retry after restart.

For an existing Session, omitting both provider and model uses that Session's stored selection. An explicit pair overrides it for the Run. Global defaults do not silently replace an existing Session's selection.

Process configuration decodes YAML, defaults, and environment overrides into one
typed snapshot. Invalid boolean and integer overrides reject startup, including
settings present only in the environment. List overrides use comma-separated
entries; the resolved configuration consumes the same values that were validated.

| Change                | Effective boundary                                                                                            |
| --------------------- | ------------------------------------------------------------------------------------------------------------- |
| Utility model         | Next utility invocation, including during an existing Run; an in-flight invocation retains its resolved model |
| Embedding model       | Subsequent semantic searches                                                                                  |
| MCP configuration     | Persisted first; enabled servers connect in the background, and resource status reports readiness             |
| Repository hook trust | Next Run opening; waiting resume is not a new Run                                                             |
| Skill archive/restore | Subsequent resolution; existing conversation context is not erased                                            |

An unset utility role uses the Runtime composition's default model selection. It does not follow each Run's explicit main-model override. Changing the utility role does not replace the main-model deployment of a live or waiting Run. Saving configuration is not a universal live-reload guarantee. Restart recovery validates the retained model and tool deployment; it does not silently reinterpret an existing execution using arbitrary current settings.

Keyed utility and embedding role changes save their original receipts with the
durable selection. Settings queries and new model resolutions read that same
committed selection. Change notices follow the commit.
Repository hook trust and MCP tool exposure use the same receipt boundary for
their local policy writes.
Provider endpoint constraints apply to the configuration about to be saved.
The resulting configuration and its masked acknowledgement commit together.

## Completed Run maintenance

The root Exit, terminal Run outcome, and pending maintenance plan commit
together. Runtime captures each eligible installation, release, and contribution
in that plan. Memory and Skill learning use a bounded projection of the
conversation at that commit. The settled Tool calls and Compaction Item stay
with the original Run and supply its maintenance measurements.

The live executor processes its plan before closing the Segment stream. After a
process exit, Runtime opens only outstanding plans and keeps their original
targets. A dispatched command is resolved through its original provider receipt.
A missing receipt remains unconfirmed. A withdrawn target or a maintainer
failure produces a diagnostic, and other pending contributors can proceed. Use
a fresh pre-release Runtime data directory for the maintenance schema.

## Automatic Skill learning

The selected `flame.skill-learning.v2` provider owns learning cadence, mining prompts, source precedence, proposal slots and human review decisions. Runtime grants access to one committed conversation, an admitted current Skill and the configured utility model. A revision binds the exact bytes supplied by that read.

A proposal revision identifies its original provider command. Explicit review resolves that retained command and its original release. The host checks the authorized target and file preimage and records the identity of the staged file before placing it. An approved revision replaces `SKILL.md` in the existing bundle. The proposal supplies the description and instructions, and the bundle supplies its other frontmatter and resources. Forks and restarts preserve the source Session and review identity. Revoking the original release prevents further publication from its queue. The provider independently advises on archival using the host's usage observations. See [the Skills package](../plugins/skills/README.md).

Protocol 2026-11-28.8 requires caller-retained idempotency keys for Skill
proposal approval and rejection. Runtime retains the resolved workspace and
exact proposal before dispatch. A recovered rejection reads its original
provider receipt. Approval recovery uses the original publication confirmation
when it exists. An unsettled confirmation retains the earlier publication permit
and resumes from the staged file's evidence.

## Discovered Skill inspection

`skills.discovered.list` returns a complete bounded `skills` catalog and `diagnostics`, replacing the former page shape. `skills.discovered.get` / `GetDiscoveredSkill` reads one named document on demand and returns its selected scope, source path, instructions, and SHA-256 revision of the exact document bytes. Upgrade consumers together; there is no legacy page adapter.

Discovery, inspection, and model loading share one source-selection rule and Scope's document format. Repository bundles own a colliding name even when malformed; they never expose the user copy as a fallback. Invalid or oversized selected documents appear as diagnostics alongside usable entries. Filesystem, confinement, capacity, and cancellation failures remain explicit query failures. Instructions retain the existing 1 MiB document bound and source directories retain their entry bounds. Inspection describes current authored content, not proof that it was loaded into an existing model conversation.
Document admission classifies a non-regular `SKILL.md` as an invalid selected bundle,
preserving its file-kind cause; oversized documents retain their size-admission cause.
Cleanup failures remain I/O failures rather than skippable document diagnostics.
Content observation derives the physical document and its parent watches from
the same admitted read, retaining the logical parent for link changes.
Direct writes, atomic replacement, deletion/recreation
and retargeting invalidate the same Skill source without watching unrelated
nested resources. Rejected external targets add no content dependency; directory
entry and document byte bounds remain the source limits.
Skill sources preserve both the standard cancellation category and any custom cause,
including for an empty catalog. Read failures remain identifiable when cancellation
occurs concurrently. Resource reads enforce their byte limit before returning a count,
so cancellation cannot expose an extra byte or conceal a simultaneous size failure.

Each execution resolves its callable Skill names, selected sources and installation
dependencies together. A later directory change cannot add a name, replace its source
or resolve an admitted package conflict inside that execution. Removing the selected
bundle fails its reads; a fresh execution adopts the current selection. Authored
documents can still be edited within their selected bundle. Package resource authority
retains its exact release dependency even when its document is unavailable or omitted
from discovery, and every resource read still checks current installation authority
and verified bytes. Discovery and inspection resolve a fresh selection for each query.
Package metadata lookup projects the selected release's admitted name and description
without loading instructions. Release admission validates that complete metadata with
Scope; document and resource reads separately enforce current authority and exact bytes.
No storage or protocol format changes are required.

Managed catalogs, proposal review, approval, and idle curation load verified document bytes through the same Scope format and directory-name binding used by discovery and package admission. Idle curation leaves invalid documents in place. Archive and restore serialize directory moves and usage changes under one library lease. An admitted move retains the identity of its source directory and the revision of its document. Runtime can finish the original command after a process exit by moving that source or recognizing the same directory at its destination. A replay returns the stored acknowledgement even after subsequent moves. A new move requires the Skill in the requested source location and a vacant destination. Malformed usage metadata stops recording and curation before they change files. Repair the retained metadata before retrying.

Protocol 2026-11-28.7 requires the caller's idempotency key for explicit Skill
archive and restore. While a move awaits its receipt, new library writes wait
for a retry of the original command or startup recovery. The move journal and
its receipt reservation share a transaction. Use a fresh Runtime data directory
for the required receipt reference.

Automatic user-library revision reads use the same bounded document source as
discovery and execution. Invalid or absent documents cannot enter revision
generation; oversized documents retain the Runtime admission category and cause.
Valid revisions remain mined proposals that require explicit approval.

Inspection distinguishes invalid names (`invalid_params`), absent skills (`skill_not_found`), and invalid or oversized selected documents (`skill_unavailable`). Archive and restore also report `skill_not_found` for absent entries. Consumers should refresh a missing resource and offer document correction for an unavailable resource; public errors exclude parser diagnostics and document contents. Proposal revision failures remain `revision_conflict` because the reviewed content must be fetched again before applying it.

## MCP OAuth credentials

Protocol 2026-11-28.6 requires caller-retained idempotency keys for creating,
updating and deleting user MCP servers and for starting an authorization attempt.
The connector owns its directory change and attempt. Runtime binds the caller's
key to the captured connector invocation and records its response under that
same key. Use a fresh Runtime data directory for the required receipt references.

Loopback callbacks reject malformed form encoding, invalid UTF-8 and repeated code,
state, error or issuer fields before consuming the pending authorization state.
The admitted issuer value reaches the SDK unchanged; issuer matching and token
exchange remain SDK-owned.

Stored sessions admit only the OAuth SDK's automatic, form-body or HTTP-header
client authentication modes. An unsupported stored mode fails restoration before
token refresh; it cannot silently become an unauthenticated token request.

MCP OAuth stores one admitted grant per source, bound to its credential recipient.
The candidate uses its issued token to prove the connection. Admission consumes
the latest exchange claim and replaces the stored grant in one transaction.
Refresh and issuer rejection update only their own issued binding.
A superseded exchange fails. Changing a user server's endpoint
or headers, or an installed server's recipient, produces a different binding
target. Descriptive metadata and Tool policy changes preserve the target.
Removing the source cascades to its credentials. Use a fresh development data
directory for the exchange claims and issued grants schema.

An explicit sign-in for the same recipient prepares a candidate transport while
the admitted connection continues serving. Successful handshake and Tool
discovery allow Runtime to publish the candidate and its grant together. The attempt's status is
available from `mcp.authorizationAttempts.get`. Runtime publishes `mcp.changed`
after the original Connector settles the outcome. A subscriber can then reread the
pending attempt by ID. Connection status describes
the serving session and reports a pending connection when no session is active.

## Integration probes

`models.list` treats endpoint discovery as authoritative, including an empty catalog. The endpoint adapter validates every advertised identity and collapses repeated identical model IDs; the public page contains each ID once in ascending order. Endpoint failures and malformed identities return a sanitized `provider_error`, rather than `invalid_params` or a successful fallback catalog. A duplicate returned by a custom model-lister implementation violates its unique-identity port contract; tests injecting such a result do not describe raw HTTP discovery. Local registry and catalog defects remain internal failures; cancellation preserves its context identity for Go callers. Bundled metadata may enrich a discovered model but cannot change its provider/model identity.

`providers.test` asks the provider adapter to verify the connection rather than generating a capped reply, which reasoning models refuse below their minimum output: the bundled adapter reads the provider's model listing where its binding has one and otherwise makes one ordinary default-model exchange.

Provider and MCP probes return a closed `outcome` without server-authored prose. `providers.test` reports `reachable`, `notConfigured`, `invalidCredentials`, `timedOut` or `failed`; `mcp.servers.test` reports `reachable`, `authorizationRequired`, `timedOut` or `failed`. Unknown integration failures are `failed`. Caller cancellation remains a call error. Clients render each outcome locally and reject any other value as a Runtime contract violation; they never branch on raw integration error strings.

## SQLite transaction lifetime

`frame/sqlite` owns generic schema admission and transactions used by Runtime
and plugin authors. `packages/go-sdk/plugin/sqlite` owns Flame private command admission
and atomic receipts. Their former private implementations and entrances are
removed; Core stores and both bundled backends use the same public mechanisms.
Host business tables remain in Runtime, and private business tables stay with their
plugins. Frame framework records and Runtime's original business references share
one `flame-frame.db` database, with WAL and FULL synchronous durability. This is a
breaking storage and plugin protocol cutover: use a fresh product root and rebuild
plugin releases. Historical state is retained separately, never converted on open.

Transaction context binds the exact Frame `*sqlite.Database` owner, so work for another
database cannot accidentally enter the first owner's write-set. `Connection` is valid
only inside that owner's transaction scope; independent reads use `Database.Read` or
`RunReadSnapshot`. Nested work for one database joins its transaction; an independent
transaction for that same active database is refused before connection acquisition.
Separate owners do not become a distributed transaction.
See [SQLite ownership](https://github.com/Tangerg/frame/blob/v0.9.0/sdk/go/sqlite/README.md) and
[private receipt ownership](../packages/go-sdk/plugin/sqlite/README.md).

The SQLite transaction boundary owns connection admission, commit and joined
rollback. Connection acquisition and statements retain the caller's context;
transaction lifetime is independent so cancellation cannot start a competing
background rollback or erase its settlement result. Nested write-sets join the
outer owner. Schema admission and workspace intents enter the same boundary with
their required independent transaction. Deferred rollback covers every exit,
including goroutine termination, and consumed transactions require no further
settlement.

Unstarted phases reject cancellation. Failed operations retain the original,
rollback and cancellation causes before returning their connection. Failed begin,
commit or rollback discards the connection because its reusable state is unproved.
An accepted commit remains successful after late cancellation. Successful rollback
rethrows the original panic; failed rollback rethrows an error retaining both the
panic and cleanup failure.

Installation lookup reports record presence separately from read failure, only
after its transaction settles. Missing referenced releases, cancellation and
cleanup failures cannot become an absent installation, withdrawn MCP source or
unavailable Skill. The installation command owner maps admitted absence to its
public not-found error. Storage and protocol formats are unchanged.

## Stored JSON integrity and snapshot cost

Stored JSON uses the standard library's single-pass strict decoder. Columns require exact field names, valid UTF-8, one complete value, and no duplicate or unknown members, including inside nested values. The persisted representation is unchanged; data written by Runtime needs no migration. Manually edited records with mismatched field casing or invalid UTF-8 are rejected as corrupt rather than normalized.

Transcript content decoding also retains conflicting variant fields. A text block
with media or an image block with text fails Domain restoration; readers never
discard those fields to make the record appear valid.

Archive-owned Session, Run, Item and offloaded-result times must fall within
the exact signed 64-bit Unix nanosecond range, inclusive:
`1677-09-21T00:12:43.145224192Z` through
`2262-04-11T23:47:16.854775807Z`. Their Domain owners reject times outside this
range before import can retire existing history resources. The Unix epoch is a
valid instant. Tool-result creation times now preserve nanoseconds on import
and export, using the `tool_result_blobs.created_at_ns` column. This storage
change refuses former data directories without modifying them. Use a fresh
directory, keep the former one separately, and export historical Sessions with
the build that can open it before importing their current artifacts. There is
no seconds-based reader or automatic conversion.

Goal, Plan and agent-memory timestamps enforce the same exact range at their
Domain owners. Pending handoffs, child-start reservations and invocation
journals reject unrepresentable timestamps before writing, so persistence
cannot acknowledge one instant and later reconstruct another.

Model and Tool invocation journals use SQL `NULL` for an attempt that has not
settled. A terminal attempt requires a settlement instant, and numeric `0`
preserves an observed settlement at the Unix epoch. The former sentinel-based
journal schema is also refused without conversion.

Schedules retain their Domain-owned millisecond precision. SQL `NULL` means no
accepted Run or a disabled cron cursor; numeric zero is a real Unix-epoch time.
Due scans and pending-occurrence pagination preserve zero and negative instants.
Schedule list cursors also use milliseconds, matching the Domain and storage
coordinate. Former nanosecond cursors are refused; restart pagination from its
first page after replacing the Runtime.
Occurrence identity binds the Schedule and due cursor; its indexed columns must
encode that same identity. Session favorite and isolation columns accept only
the exact boolean encoding, so decoding and catalog ordering cannot disagree.

Feedback observations preserve their creation nanoseconds in
`feedback_entries.created_at_ns`, within the same exact instant range above.
The former millisecond feedback column, Schedule sentinel columns, and schemas
without the current identity and boolean constraints require a fresh data
directory under the same retention policy; opening them never converts data.

`GOWORK=off go test ./internal/adapter/persistence -run '^$' -bench BenchmarkSessionMaterialSnapshot -benchmem` measures coherent SQLite material reads and application validation at increasing history sizes. It excludes protocol encoding and client rendering; evaluate those separately before changing snapshot completeness or the subscription fence.

## Scope integration

Runtime compiles typed `agent/run.Program` values with `interaction.Compile` and
`workflow.Adapt`. Scope owns each Effect's replay and capability policy; Runtime's
Segment gate delays dispatch without replacing that policy. Tool invocation
identity comes from Scope's explicit idempotency key and canonical Effect request,
and model attribution comes from the committed context-preparation reference.
Nested Scope paths remain exact in execution storage and product member identities;
Frame's bounded caller identities receive stable digests of their Effect parents.

The execution Store implements atomic `Batch.Admit`, fenced writer epochs,
monotonic log positions, exact append retries, complete history reads and
checkpoint-tail loads. Product results, child admissions and accepted input
receipts commit with the same log head. Scope's conformance suite exercises the
SQLite implementation. Prepared provider input is retained beside the log until
the corresponding model Effect settles; recovery does not repeat transformations,
retrieval or compaction to reconstruct an already prepared request.

Scope's `SettledResults` describes executed operations. Locally rejected Tool
proposals have no Effect identity; Runtime records the exact feedback supplied to
the next `ContextPreparer` before dispatching that provider request. Runtime never
promotes unconfirmed external output into a completed Tool result.

An admitted Runtime detaches work from its Start caller. Flame explicitly binds
its lifetime to the process owner and joins `Runtime.Close` before releasing Tool
and provider resources. Cancel and Kill do not settle unknown external outcomes:
Scope exits the terminated process while each Effect stays Unknown, and Flame
projects the Run as lost with that original Effect evidence. Completed physical model responses retain their
usage even if Scope later rejects an oversized settlement. Stream delta limits
and final response limits are separate Scope contracts.

An Interaction's final Output carries either a model response or direct Tool
results, without a second completion-source field. Workspace and waiting-tree
validation errors mark a
probe as nonresumable only when their cause is `ErrExecutorStateLost`. Storage,
cancellation, and other unexpected probe errors propagate to recovery instead of
being persisted as irreversible state loss. Malformed or incompatible checkpoints
and missing execution trees still explicitly report that they cannot be resumed.

Resume preflight reads the latest acknowledged paused tree, reconciles exact
wait targets and answer receipts, and validates frozen response and approval input
schemas. The input schemas are projections of the Scope Contracts bound to the
waiting Tool deployment; preflight never resolves models or Tools, assembles
resources, acquires a writer, attaches an observer, or delivers Signals. Remembered
rule subjects and source authority are prepared without writes and commit only in
the acceptance transaction.

After preflight, a cold Resume stages the original deployment before acceptance.
A connecting captured source returns a temporary unavailable error and leaves the
approval or question open for the same command. The staged deployment can attach an
observer and take the writer only through its admitted Segment. An in-memory
continuation binds its already retained deployment after the acceptance transaction.
The Run owner begins answer delivery under one activation gate and preserves the
command receipt through any later activation failure. Cancellation before activation
suppresses answer delivery. Steer and subtree cancellation wait for that activation
to resolve. Restart uses the same pure preflight and Run lifecycle.

An accepted Resume can survive a crash while its recipients are still at the
original paused handoff. The acceptance transaction retains the exact Run and
Segment references, answer targets, and optional additional-input Item reference.
Items own the accepted resolutions and input content. The retained execution
context carries frozen instructions/options, accounting, calibration, metadata,
pending input associations, frozen approval input schemas, and immutable Scope
progress anchors; it contains no second recoverable tree. Restoration reads only
the latest execution-tree head.

Recovery requires the original member set and Step/Effect progress, paused
recipients, and unconsumed exact answer receipts. It delivers only missing
answers under their original Signal identities, proves the complete receipt set,
then releases execution through the existing Run owner. Active execution follows
the selected recovery class described below; other active cuts retain the Run loss policy. Terminal Runs
are never revived. The binding survives local Resume intent until the next
committed waiting or terminal boundary retires it atomically. New waiting context
and accepted-continuation storage require a fresh pre-release data directory.

Installed MCP Tools have one captured cold recovery class: a single product
root and its ordinary Tool Effects. Before external dispatch, the
effective arguments, exact installation release and source authority, original
Process/Effect attribution, and complete execution context commit with the
canonical Tool Item. Active and waiting executions use the same context payload;
Scope's original JSON remains exclusively in the acknowledged tree head.

Startup acquires the original Session writer lease and reinstalls the original
Run and Segment pump before Scope restoration. It joins only the captured source's
already admitted connection attempt. Recovery reads the optional public `ToolReceiptMethod` query at the original
backend, matching logical identity, remote Tool name and admitted input digest.
The backend alone projects its private receipt through the original Tool codec;
Core imports no business record or private feature method for this read. The
Schedules producer retains creation evidence across edits and deletion. Original
output or a known failed Tool outcome enters Scope through typed settlement and
explicit Unknown resolution. Queries never call the Tool or rerun hooks. An
unsupported query retains Unknown; it never falls back to another provider.

The internal checkpoint field is now `receipt`, replacing the provisional
Schedule-specific `create` field. Strict decoding refuses the former shape; no
legacy reader or converter remains. Private backend receipt formats are unchanged.

The query deadline bounds only evidence collection. Publication uses the existing
Run owner lifetime, atomically committing the Scope cut, product context, result
receipt, and original Item. A known committed Scope settlement is adopted without
another query. The original Segment's committed Items restore its allocation
sequence and Tool attempt times. Absence, conflict, malformed results, and unavailable
evidence retain Unknown and the bounded unresolved-outcome policy. Corrupt local
context or inconclusive local reads stop startup without converting that failure
into Run loss. Unsupported active trees and pending later model calls remain outside
this recovery class. Build and exact Deployment compatibility still fence restoration.

## Scope provider transport

Runtime consumes the released Scope modules pinned in `go.mod`. Provider `Call` and `Stream` use Scope's canonical streaming transport; complete calls aggregate that same validated stream. Runtime does not retain a unary provider fallback. MCP sessions use `github.com/Tangerg/go-sdk`, the same SDK as Scope MCP, so structured results preserve large integers, decimal values, and explicit empty objects through transport and Tool publication.

MCP descriptors retain `mcpserver.Server` from persistence through connection and
dispatch. The domain owns transport, endpoint, process, header and handshake
invariants; the connection configuration adds only live OAuth state. Tool authority
fingerprints and connection comparisons derive from that descriptor rather than
separately stored copies. Environment maps become process entries only at `exec.Cmd`:
an absent environment inherits the parent, and an explicitly empty one stays empty.
Storage preserves that distinction; a previously written absent environment remains
absent, while an explicit empty map no longer silently inherits parent credentials.
Malformed persisted HTTP endpoints fail reads without automatic repair; valid records
and the public protocol keep their format.

For ordinary user-configured sources, the MCP connection supervisor admits every
attempt before configuration, execution resource or credential I/O. Admission withdraws the previous session and tools and
publishes connecting from that same owner. Startup, reconnect and authorization
share this lifecycle; supersession and shutdown cancel and join preparation as well
as dialing. The application sequences admitted configuration and connection changes.
Identity-only invalidations lead clients to read the current state from its owner.
A keyed reconnect commits its acknowledgement before the connection supervisor
withdraws the previous session. The supervisor publishes the new transport
outcome under the Runtime lifetime.
Canceled connection and authorization admission, configuration reads and retirement
waits retain both the standard cancellation category and the owner's cause, alongside
concurrent I/O failures. Preparation shares the completion join rule; canceling its
waiter cannot cancel retirement or discard its eventual diagnostic.
Connections owns operation eligibility for both the caller and the pool lifetime.
Startup, reconnect, authorization and refusal read that same rule. Each admitted
attempt links preparation I/O to the pool lifetime and releases its callback when
it settles. A stopped pool cannot start configuration or credential reads, and
concurrent read failures retain both cancellation categories and owner causes.
The supervisor checks the dial lifetime under its publication
lock; an expired authorization cannot publish a verified session. An already published
session retains its successful result if the caller later cancels.
Remote termination of an ordinary MCP session withdraws that exact session and
its tools through the same connection outcome owner. The failure retains the
terminal evidence, and a late predecessor exit cannot withdraw a replacement.
Retirement still runs once. Shutdown seals the pool and starts Frame Host teardown
before joining the session termination observers. Frame releases installed
transports after settling their consumers. No failed RPC is replayed.
The handshake owns its temporary callback, timer and untransferred session lifetime.
Admission rejects an expired request or stopped session owner before connection I/O.
Failures retain transport diagnostics, the handshake's timeout or cancellation and
the session owner's cancellation cause before cleanup cancels temporary contexts.
Only the returned release handle transfers the live lifetime to its session owner;
failure and panic keep cleanup with the handshake. Cleanup never reclassifies an
ordinary transport failure as caller cancellation.
Runtime construction validates source declarations and admits their connection attempts
without waiting for configuration I/O, handshakes or tool discovery. Every source
connects independently under the Runtime lifetime. Plugin management stays available
while a source is connecting; disable cancels its attempt and shutdown joins it.
A construction caller's cancellation after admission cannot retire accepted attempts.
Selected provider calls join only their source's admitted connection attempt
before borrowing its original activation. A caller's deadline ends that wait
without canceling shared startup. Missing, disabled or failed sources remain
unavailable, and a release change cannot redirect the call to another activation.
Retiring a model handle fences new calls and drains the admitted calls. Runtime
retains the captured activation and original close invocation until the provider
confirms retirement. Retrying settlement addresses that same close command.
Managed MCP catalogs retain only the original instance, session and binding
observation. Discovery holds a short Frame Use and releases it before publication.
Every Tool, callback and installed command borrows its exact approved Use;
callback preparation and transport work finish before that borrow closes. An idle
catalog cannot prevent release replacement or uninstall. Withdrawal requests
retirement from Frame, which retains and joins the actual process resource; Pool
shutdown does not claim process exit. Waiting Run restoration obtains original
executable schemas and bindings independently of the current catalog and never
publishes restored providers as a new selection.

Each checkpoint's `toolGroups` captures MCP references, original user MCP
authorities, Skill discovery and installed workflow Tool offers separately for
the root and delegated groups. A connection may publish between those resolutions.
Recovery resolves the original user sources before assembling the Deployment,
then gives each group its captured Tools and offers. Provider selections and MCP
exposure edits affect future Run captures. Recovered Tools require ordinary
transport and approval checks.

The MCP Pool reads the connector's admitted directory and the matching live
connection's tool catalog. An unchanged source awaiting a verified catalog
keeps its original approval or accepted Segment pending. A withdrawn or changed
definition, or a verified catalog that omits a captured Tool, establishes a
configuration loss. Inconclusive directory errors propagate to the recovery
coordinator with the original execution retained.
Finish waiting work from earlier checkpoint formats with its original binary.
Plugin realization describes current release and backend availability separately.
Server listing and startup enumerate desired definitions without realizing plugin resources;
these reads cannot overwrite the state of an admitted connection.
Unmapped connection or authorization states fail their read or projection with
an internal error; they never fabricate a server failure or panic during delivery.

Provider-reported token usage, durable conversation history, and model/Tool/execution telemetry are Scope contracts rather than Runtime restatements: `chat.Usage` survives whole to the protocol, Frame commits the per-session message store, and Scope's OpenTelemetry middleware instruments the provider, Tool, and execution-tree boundaries.

Tool decorators preserve the source's explicit admission, concurrency, mutation,
advertising and MCP identity declarations. Discovery, exposure and approval read
those public consumer contracts directly; no wrapper traversal discovers new
authority. Invalid MCP identity declarations reject the catalog instead of
silently hiding entries or grouping them as built-ins.

`mcp.tools.list` reads the resolver's live MCP snapshot, the one each Run manifest freezes, and derives tool name conflicts from that same snapshot. Connections publish their current catalog when the resolver subscribes, then hand every changed tool set to that same sink inside the critical section that settles the connection. There is no separate startup catalog seed; connected Tool counts and the listing describe one state. Remote tool-change notifications invalidate the admitting catalog revision and schedule one coalescing discovery worker per ordinary session. Discovery and validation run outside the connection lock; only the same session and notification version can publish the complete replacement. A failed refresh withdraws that source and reports tool discovery failure without removing siblings. Listing never queries a separate live catalog. Invalid JSON Schemas, including unresolved references and oversized documents, now fail connection or probe admission through Scope rather than failing the next Run. Diagnostic and MCP schema projections preserve exact numeric literals and retain their existing protocol shape.

Each executable retains the catalog revision that admitted its frozen contract. A notification invalidates that revision before refresh I/O; subsequent dispatch through a captured prior catalog is refused rather than retargeted. Already admitted calls may finish. New Runs discover the newly published catalog. Retirement cancels discovery, and shutdown joins both discovery and termination observers. Description and future handshake-policy updates preserve an equivalent live connection; enablement and the domain connection identity decide when dialing is required.

## Portable Session transfer

The portable JSON artifact is bounded to 64 MiB. For a large JSON-RPC import,
send `X-Method: sessions.import` with the matching envelope method. First-party
HTTP clients set the method header automatically. The selected Markdown renderer receives a call-scoped range grant over the captured JSON, returns a verified stream and can be disabled independently. The ordinary request budget
remains 4 MiB, including space for metadata around a large artifact.

Creating or forking a Session with an idempotency key records its original
response in the same database transaction as the new Session and fork history.
A retry within the advertised retention period returns that frozen response.
External effects require their own owner's receipt or reconciliation.

## Complete AGENTS guidance

Repository instruction files must resolve within their repository root. User instruction aliases must resolve within the configured home. Run guidance includes the complete discovered AGENTS.md cascade in source order, with provenance markers. The rendered cascade, including its heading and separators, must fit the 32 KiB guidance budget. An over-budget cascade fails preparation with `prompt_source_too_large`; Runtime does not silently remove ancestor instructions to retain only the most specific files. Shorten the authored documents before retrying. Discovery describes the current documents; it does not prove that a previous Run loaded them.
Discovery and authored-file reads retain the standard cancellation category and
the caller's cause. Complete reads share one document-size rule with retained
cascade values. Input, admission, version and close failures remain identifiable
together; a partial read can establish size but never document text validity.

## Tool authority

Tool identity is a closed built-in or MCP source/tool reference.
Model names remain presentation labels. The closed set of built-in names is owned by the
SDK (`builtin.Name`); the built-in behavior catalog is keyed by that type and a
test holds it to exactly that set, so startup performs no comparison between them.
Web search and page retrieval belong to the Web plugin's MCP tools. The former
`builtIn` references `web_search` and `web_fetch` and their published Core result
schema are removed. Rebuild clients and use a fresh pre-release data directory;
old records with those references are rejected without aliases or conversion.
Runtime reserves built-in names and qualifies colliding remote labels with a digest
of the exact source reference. The visible and deferred catalogs share one naming
decision, and recovery retains the original candidate references. MCP transport
uses the server's own remote name. The user-facing catalog reports the published
name and the other sources sharing its short label.
Standing allow and deny decisions live only in approval rules and retain the
source authority fingerprint. Endpoint changes make existing rules stale;
credential rotation does not. MCP exposure is configured separately through
`mcp.tools.setExposure`; `approval.setRule` owns remembered decisions.
Keyed approval mode and rule changes commit their original replies with the
policy write. Subscribers observe changes only after that transaction commits.
A rule is keyed by scope, scope key, source reference, subject type, and subject value. A
source reference is a closed union: built-in name or MCP server identity
plus remote tool name; each variant's data is reachable only through that variant. Remembering the
same key replaces both its decision and source fingerprint. Equally specific
distinct patterns still resolve to deny when they conflict.

The winning saved denial applies to every ordinary Tool call, including read-only
Tools and calls that Balanced or Yolo mode would otherwise approve automatically.
A saved allowance skips a prompt but cannot override Plan mode's read-only
refusal. Rule lookup failures remain policy errors; automatic approval never
substitutes for an unavailable rule store.

Every pending Tool approval retains its source reference and authority fingerprint,
including one-off decisions that cannot be remembered. Restoration validates this
identity together with the call ID, model-visible name, and effective arguments;
missing identity is rejected rather than reconstructed from a label.

Remembering an approval derives an exact subject from the confirmed command or path,
including literal `*`, `?`, brackets, and backslashes. Tools without a finer subject
use an explicit `all` matcher. `approval.setRule` accepts a required typed subject:
`{type: "all"}`, `{type: "exact", value: "..."}`, or `{type: "glob", value: "..."}`.
Only an explicitly authored `glob` uses Go `path.Match` (`*` does not cross `/`).
Exact subjects outrank globs within the same scope. An
edited command or path cannot grant permission to the original command or path.
The frozen Scope input contract validates approved arguments before a rule is
saved. An invalid edit with a requested remembered rule rejects the complete
Resume; a one-shot invalid edit produces a failed Tool result. Denials
remain bound to the original invocation. Standing rules never replay argument edits.
If the source changes while approval is pending, requesting a remembered rule
rejects the complete Resume. A one-shot choice requires an explicit command.
The standing rule commits with the accepted answers and Segment opening; revival
does not recreate a rule that the user later changed or forgot. Other persistence
failures remain errors.

This contract intentionally breaks the former approval schema and protocol.
Use a fresh Runtime data directory when upgrading from an approval schema
without source identity or explicit subject types. Startup rejects those schemas
without modifying their data. There is no
legacy rule conversion. Update Runtime and every client together.

## Cache prefix and the request tail

A model request keeps its Run's frozen instructions (base prompt, pinned memory and
agent documents) ahead of authored conversation. Current Goal, Plan and installed
context data are measured request tails, so their changes do not rewrite that
instruction/conversation prefix. This ordering does not guarantee a provider cache
hit: provider serialization, tool advertisement, model selection and cache policy
still determine the reusable wire prefix. A newly opened Run captures current
instructions again. Memory recalled for a prompt is a text part framed
as `<flame-context kind="recalled-memory">` after the user-authored parts of that prompt.
The opening commits that exact annotated User message; a new recall never rewrites an
earlier message or adds an unpersisted conversation entry. It is not inherited by
delegated layers. The current Goal and Plan are not part of the context Scope
adopts: the context reducer reads them from their owners for every call and composes them,
with the deferred catalog below, into that call's tail (`session-goal`, `session-plan`,
`deferred-tools`). The reducer measures that tail in the compaction budget and hands the
same messages to the model boundary for exactly that invocation, which appends them after
the conversation. A Goal or Plan change therefore alters only the tail of the next call.
Installed context contributors also append role-free reference material at this tail,
with explicit untrusted-data framing and the original caller's model use. They cannot
insert System messages. Their data stays outside authored conversation and Scope's
retained working context; the complete dispatched request remains physical evidence.
The selected Memory provider prepares pinned and recalled material from one
visible snapshot. Runtime owns its placement, exact release provenance and the
final request capacity check. A failed Memory context read refuses preparation.
With no selected Memory provider the Run proceeds without that reference data.
Waiting checkpoints written by an earlier build carry the former context shape and are
not resumed, under the existing build-identity rule.

## Deferred tool catalog

A Run's tool declarations may open the provider prompt-cache prefix. The discovery
declaration itself is stable and does not enumerate the deferred catalog. Built-in,
Skill and MCP (user and installation origin)
tools withheld from the initial manifest form the Run's frozen deferred set, which the
Run's `search_tools` owns. Its declaration is static text; plugin activation, MCP
reconnects and catalog changes reach later Runs only through that set.

A refresh can confirm a captured user Tool again if the original connection,
declaration, and effective concurrency policy still match. The Run invokes the
original SDK executable so any Tool input continuation keeps its original
binding.

Each model request of a layer with deferred tools ends with one Runtime-owned User
message framed as `<flame-context kind="deferred-tools">`, the single framing Runtime
uses for the context it authors (recalled memory and retained shells use the same frame
with their own kind). Its directory is bounded to 4,096 bytes and lists complete
deferred model names in source-then-name order, without descriptions or schemas.
An explicit notice reports omitted entries; capability search and exact selection
still cover the complete frozen set. Exact selection admits at most 20 tools in one
call, matching the keyword promotion ceiling. It is a User message because providers hoist System messages
into the instruction block ahead of the conversation. The message is a per-request
projection appended at the model boundary after Scope fixes the context it adopts, so it
never enters the Interaction context, checkpoints, durable conversation history,
compaction's mutable candidate or the transcript. Compaction budgets count it. Restoring a waiting Run
rebuilds the same deferred set, which the deployment configuration digest already binds,
so the catalog is the same projection after restore or compaction. A layer with no
deferred tools has neither `search_tools` nor the catalog message.
Scope retains advertised tools and rebuilds their ordinary function definitions
in canonical name order. Loading another tool can therefore change the tools prefix;
Flame does not claim native provider tool-search or append-only wire ordering. That
framework capability must be implemented and released by Scope rather than shadowed
by a second advertisement owner in Runtime.

## Compaction evidence

Compaction summarizes the original foldable prefix. It does not replace tool arguments
or results with irretrievable previews before the summary. Long text is partitioned
without dropping bytes into bounded auxiliary requests, then their summaries are
combined; media remains explicitly marked in this text-only projection. Every final
request still passes the selected model's capacity admission. A failed chunk, failed
reduction or inadmissible final context leaves the original durable history unchanged.

Offloaded tool bodies retain a typed model projection of their existing blob identity
and reader. Compaction carries those handles in a separate retained-reference message,
independently of the summary model's prose, and retains them again on recompaction.
The reminder is User-role JSON retrieval data, not proof of blob existence or access.
Only the SDK-defined Runtime reader is accepted. External Tool success and failure
outputs lose the reserved metadata key before Runtime adds its own staged references;
ordinary message metadata is not a reference source. Imported opaque Tool results can
still contain matching retrieval data, so the reader remains responsible for checking
the owning Session, availability and authorization. The projection creates no second
blob owner.
For rich results, eligible text blocks share one existing text blob and carry exact
byte ranges in both previews and typed reference data. Compaction deduplicates the
same blob/range while retaining distinct ranges, so adjacent blocks remain separately
readable even when summaries omit their coordinates. Plain-text references cover the
explicit zero-offset full body. `ModelOnly` keeps the original structured transcript value while its
model-visible Content contains previews; parallel Details and media stay intact.
Blocks with citations or opaque metadata remain complete because their positional
semantics cannot be inferred. Such protected media/annotated content can still exceed
the selected model's budget and is refused by normal final admission.
The same projection applies to an acknowledged Scope `FailureKindFailed` output,
including an MCP `isError` response, while preserving its error flag and original
diagnostic. Rejection reasons remain complete. An unclassified error or `CallError`
with observed evidence still establishes no completed Tool result and is never
converted into model feedback by offloading. Failed blob staging retains the original
output and publishes no reference.

At debug log level, physical endpoint diagnostics derive separate system, tool,
message and option digests and request size from the captured Scope request. Input
contributors also report the first changed message index and whether instructions or
options changed. The records join existing physical evidence by caller/endpoint ID;
they contain no prompt text and do not create another billing ledger. These hashes
describe the Scope projection, not vendor wire bytes or a promised cache hit. Response
diagnostics retain the distinction between unreported usage, unreported cache fields
and explicitly reported zero. Vendor TTL/eviction and actual wire-prefix attribution
remain provider observations rather than conclusions inferred from equal hashes.

## Physical model evidence and accounting

`modelref` admits each physical endpoint observation as an immutable value.
At dispatch it captures the validated Scope request as JSON. Audits and recovery
read that document even if the provider or its caller later reuses the SDK request.
The captured provider response owns reported token counts for chat and embedding
calls. A completed logical call keeps its usage receipt. A logical call that
failed after the provider responded keeps the full response and reads its usage
from that response. Recovery uses the same evidence after checking Run ownership
and recovery bounds. The journal schema requires a fresh Runtime data directory
under the pre-release data policy.

The existing model invocation journal records each physical admission before
provider I/O with original caller, origin, parent, exact provider/model/request,
and captured Session/Run/Segment association where present. Logical conversation
observations and physical endpoint attempts remain distinct. A selected-model
child needs a separate call identity; raw ancestry cannot impersonate a Model or
Tool owner. Reusing an admitted physical identity cannot dispatch again.

Complete endpoint response, reported usage and captured per-call price survive an
outer observer failure. Unknown or missing consumption stays unknown, including
a valid provider that omits usage. Reported zero is distinct from absence. Partial
output is retained as incomplete evidence and never becomes a successful response
or executable Tool proposal. The provider request cannot be replayed from this
journal; it is not a provider receipt.

Run accounting consumes each original model-call fact once. Conversation calls
may update primary context calibration and output; independent calls contribute
consumption without modifying primary continuation or calibration. Live publication,
terminal settlement and boot recovery use this same classification and source
owner. Reconstruction verifies the complete retained source inside its existing
atomic Run/Goal transition. It preserves known usage alongside outer failure and
unknown prices alongside admitted work. Another restart cannot accrue it again.

Usage summaries scan retained physical source records, including auxiliary and
unattached work. Attempt state, token coverage and priced coverage distinguish
empty history, unreported usage and reported zero. Known token/cost subtotals do
not establish an exact total while any selected attempt is unknown. Provider,
served-model, UTC-day, origin and association buckets derive from those same
records; no aggregate cache or Run-based substitute advances them. Corruption,
invalid association or overflow refuses the whole report.

Primary and auxiliary calls capture selected routes, context/input/observer
bindings and their actual resource budgets. Independent installed authors use
`CallSelectedModel` or `StreamSelectedModel` with distinct identities and explicit
`ModelCallBudget`. Unary and lazy streaming share final request admission,
cancellation, join and held-dependency ownership. Scope's exact provider instance
decides whether streaming/counting capabilities exist. No unavailable capability
is fabricated, and an endpoint's accounting total does not invent a universal
Run/Goal budget. Evidence deletion follows the retention rules above.

Model stream failures are terminal outcomes. Captured call settlement and source
release finish before that outcome is delivered, preserving every original cause
in one error. Partial output carried with a failure is captured before its source
can reuse the delta. A consumer that stops or panics is never called again by
deferred cleanup.

## Installed lifecycle rules

The installed [Hooks backend](../plugins/hooks/README.md) owns configuration
sources and bounded command execution. Runtime passes its captured repository root
and trust decision before discovery, retains the exact source through each event
set, and owns final authorization, approval and argument admission. The selected provider matches
and folds the captured rules, retaining the event and its original shell receipts. Disabled
sources contribute no new rules; there is no direct Runtime shell fallback.
Existing installations explicitly select `flame.hooks.v1`; fresh catalogs select
the shipped backend. Command hooks accept `failurePolicy`: omitted means
`advisory`, while `required` rejects the pending action when the command times out,
fails or returns an invalid decision. Required policies apply only to
`PreToolUse`, `UserPromptSubmit` and `PreCompact`; post-effect observers cannot
undo completed work. Explicit deny and ask decisions retain their existing
semantics under either policy. The SDK owns the default and the permitted events;
clients display that resolved policy. Repository trust remains Runtime-owned.
The first admitted root Run in the Session's current history carries
`SessionStart` material. Refused openings leave that history empty, so the
next attempt still evaluates the rules. Restarting Runtime keeps the existing
admitted opening and its material.
An opening hook's denial ends preparation and exposes its reason through
`prompt_rejected` with stop recovery. A request for approval during opening also
refuses that opening. Tool approval is available through `PreToolUse`.
Commands use the installed process environment rather than inheriting ambient
Runtime variables.
