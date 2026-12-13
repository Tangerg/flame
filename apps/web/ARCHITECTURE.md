# Flame graphical client architecture

The same React application runs in a browser and a Wails WebView. Runtime owns
execution and durable product facts; the graphical client owns authoring,
navigation, projections, and presentation. Browser and Wails environments use the
same Runtime-owned TypeScript client.

Repository rules live in [`../../AGENTS.md`](../../AGENTS.md). The Runtime
contract lives in [`../../runtime/contract/`](../../runtime/contract/), including
its generated API reference. Visual rules remain in [`DESIGN.md`](DESIGN.md) and
[`DESKTOP_UI_POLISH.md`](DESKTOP_UI_POLISH.md). This document describes the
current ownership and dependency structure.

## Directory map

| Location                         | Responsibility                                                                                                                                |
| -------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| `src/main.tsx`, `src/App.tsx`    | Construct the client environment, mount React, and supply the selected plugins                                                                |
| `src/router.tsx`, `src/pages/`   | TanStack route wiring and the page shells it mounts                                                                                           |
| `src/app/`                       | Composition, product plugin selection, renderer startup and shutdown, protocol client identity                                                |
| `src/platform/`                  | Browser/Wails bootstrap and actual native capabilities                                                                                        |
| `src/extensions/host/`           | React integration with the plugin Host, installation readiness, disposal, slots, shortcuts, error boundaries                                  |
| `src/extensions/`                | Generic point registration, contribution lifetimes, host contracts and selectors                                                              |
| `src/features/`                  | Product feature owners and their plugin contributions                                                                                         |
| `../../packages/ui/`             | Shared UI package: first-batch controls, token declarations, document rules and appearance projection                                         |
| `src/ui/atoms/`                  | Product presentation composites consuming `@flame/ui`                                                                                         |
| `src/ui/agent/`                  | Presentation composites for the workbench and conversation                                                                                    |
| `src/lib/`                       | Shared technical mechanisms, including query caching, navigation contracts, publication identity, task lifetimes, highlighting, and telemetry |
| `src/foundation/`                | Consumer-neutral scalar contracts, including exact sequence values                                                                            |
| `src/styles/`                    | Product stylesheets and application palette defaults                                                                                          |
| `src/test/`, `lab/`              | Test setup and explicit visual-fixture composition                                                                                            |
| `../../sdk/typescript/client/` | Generated wire contract and reusable HTTP/SSE client                                                                                          |
| `../../packages/icons/`          | Original icon geometry, optical masters, SVG exports, and React components                                                                    |

There is no graphical-client copy of the protocol implementation and no global
client locator. `app/` constructs dependencies and passes them outward through
plugin factories; consumers never import the composition root.

`foundation/protocolValues.generated.ts` publishes the closed scalar vocabularies
shared by client read models. Runtime contract generation derives this limited
projection from the same Go enum and schema owners as the wire binding.
Composer owns editable drafts and submits ordered SDK `InputBlock` values.
The conversation view reads user input, agent content and item deltas from
the SDK. Its adapters translate failures for presentation and own the lifecycle
of Runtime operation handles. Tool calls retain the SDK's recorded source.
Only a built-in reference selects built-in actions, icons or standing surfaces.
An installed MCP renderer matches the captured installation, server and tool.
User servers and calls without a source keep the generic inspector.

The pure `@frame/sdk/json` entry supplies exact JSON data handling.

`src/ui/icons` owns the application's contributed-name mapping. Its names are
derived from that mapping, with every glyph supplied by `@flame/icons/react`.
`src/lib/fileKind` owns file classification. `src/ui/icons/fileIcon` selects the
file glyph used by the explorer, preview, and composer references.
The theme preference owner
publishes normalized UI font size through `lib/appearance`. `@flame/ui/icon-scale`
owns shared icon sizing. `lib/productIconScale` projects that scale into product
CSS and adds the fixed composer size. `@flame/icons` chooses its optical master
from those pixels. Composer glyphs use an explicit fixed size,
without overriding the meaning of a global size token.

## Product owners

| Feature                     | Owns                                                                                                                                    |
| --------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| `agent/`                    | Session and Run projections, streaming fold, input submission, interruption responses, recovery, and consumer-facing command/read ports |
| `composer/`                 | Drafts, local attachments, authoring history, explicit Run overrides, and submission intent                                             |
| Other `chat/` features      | Conversation rendering, tool previews, message actions, Goal/Plan presentation, search, and related contributions                       |
| `providers/`                | Provider/model catalog, exact model identity and navigation to an installed model settings entry                                        |
| `connection/`               | Endpoint configuration, capability negotiation, connection generation, server scope, and mutation-journal storage                       |
| `navigation/`               | Work Index projections and working-directory selection                                                                                  |
| `workspace/`                | Workspace materials, view navigation, file and review reads, conversation export, and subscription invalidation                         |
| `settings/` features        | Their own settings policies and presentation contributions                                                                              |
| `shell/workbench/`          | Product composition of chat, sidebar, settings, and dock surfaces                                                                       |
| Other `shell/` features     | Native chrome, notifications, native window/document presentation and overlays                                                          |
| `sidebar/`                  | Work Index rendering and actions                                                                                                        |
| `theme/`                    | Appearance preferences, theme publication, and document appearance                                                                      |
| `app/` and feature defaults | Product composition and owner-specific defaults                                                                                         |

Providers are consumed by Composer, schedules, and setup prompts as well as
Settings. They therefore own a direct feature directory and contribute their
configuration pane through the Settings extension point. Settings placement does
not own the provider catalog.

The notification feed projects user-started plugin installations while the
captured Runtime connection is active. A successful receipt opens the exact
installation in Settings. Runtime and the original command keep authority over
its settlement and recovery.

The workbench is product UI composition. The plugin platform remains in
`extensions/host` and `extensions`; product layout does not become a second kernel.

Installed components may consume their own Runtime point contracts through the
public SDK's captured `compose` operation. Independently installed packages export
components without host placements and contribute same-release references/data.
Runtime owns membership, applicability and order; the existing graphical package
adapter realizes exact bindings through the common module loader and render
lifetime. Composed descendants inherit captured resources, receive their own
identity/callable binding, and cancel/join on replacement. Window-owned ESM requires
reload after evaluated resource retirement or version/generation replacement;
retired exports cannot be reused. This introduces no parallel contribution store
or client business authority.
Composition observation follows captured context and child lifetimes, including
effect teardown and replay. Module acquisition is joined before a connection
generation retires; only ESM evaluation escapes that join. Evaluation admission
atomically captures its generation/release, and acquisition failures do not enter
the window's permanent evaluation cache.

Workspace views are organized by the material they present:

```text
workspace/
  application/        navigation, queries, curation, export, subscription policy
  adapters/           Runtime translations, local actions, and stores
  domain/             deterministic workspace rules and values
  public/             cross-feature commands, queries, and navigation vocabulary
  ui/
    files/            file workspace, tree, and content
    skills/           trusted document selection and Skill curation forms
    ViewHeader.tsx
    WorkspaceViewLayout.tsx
    viewStyles.ts
  views.ts            view contributions
  events.ts           workspace subscription installation
```

Trajectory analysis is an ordinary portable React component admitted from an exact
Runtime release. It consumes public Session/evidence operations and captured target
context. Workspace owns navigation and export commands; the generic loader owns
module/resources and lifetime rather than trajectory business data.

Small features keep cohesive files directly under their feature directory,
including `chat/context-usage`.
Coding prompts, selection quote, turn navigation and conversation search are
installed packages.
The Composer owns captured draft edits and serves marked reader selections to
installed selection actions. The transcript reader supplies the rendered message
order and owns positioning and reveal. Conversation search owns literal matches
and the highlights it creates within that reader.
Selecting a Session can precede its reader, installed catalog and Find command.
Only a confirmed empty Session rules out a transcript during startup.
While the shortcut is unclaimed, the visible conversation can focus a temporary
search field. After composition ends, only the admitted transcript search that
owns the effective shortcut can receive its text, selection and focus return.
Escape restores the opener. Blur and Session changes discard the field.
The installed custom theme editor stages proposed colors. The appearance store
owns contrast validation and the committed palette.
The Goal row retains status and recovery and mounts the editor contributed by
the Goal's captured author. The editor owns its draft and uses the existing Goal
command owner to change the captured incarnation.
`workspace/toolViewOpener.ts` is a single contribution; it needs no wrapper folder.
The same public import boundaries apply to flat features and larger features.

These UI groups share the existing Workspace owner. They do not each introduce a
new application, domain, adapter, or navigation stack. Memory's published client consumes its generated feature contract and public
Runtime client. Workspace adapters translate that client into their application
ports; Workspace's public surface exports application commands and queries.

Scheduling presentation and templates live in `plugins/schedules`. Its ordinary
component owns authoring forms, inspected revisions and original command handles,
and enters the backend's public operations. Templates only initialize new drafts.
The declared backend background contribution owns wake-ups, fair pending scans and
dispatch; Runtime owns Session/Run acceptance. Withdrawal stops new background
work and retires component observation; accepted Runs continue under Runtime.

Usage presentation lives in `plugins/usage`. The ordinary component reads public
Runtime accounting summaries for its chosen period and owns only local filters and
accepted snapshots. Runtime remains the sole accounting owner. Contribution
retirement cancels/joins reads; there is no read-only page bridge or second cache.

Diff presentation lives in `plugins/diff`. Runtime owns workspace/Git reads and
resource bounds. The captured component target determines the workspace and file;
local React state owns layout, filtering and folding. Workspace derives each destination from the declared placement, scope and material.
One material policy supplies default pane, group, icon, minimum width and search hint.
Only a workspace-scoped `files` destination can accompany a file preview. A Project
Home destination remains separate from client resources even when its component
lives for the client lifetime.

The installed component host captures the Files SDK capability from Workspace's
public directory query, change summary, navigation and local file action.
Workspace owns the complete worktree summary and its event-driven refresh.
The Diff component explicitly requests a summary refresh after a manual
worktree comparison. Components receive the original Runtime client. Workspace’s public
navigation module owns the Dock source marker used by Shell to identify where
an inspection should return.

Optional settings pages use installed `settingsPane` components in the Extensions
group. They share the ordinary component Use, error boundary and captured
command lifetime. Brand artwork, Hooks management, model configuration and MCP settings live in
`plugins/brand`, `plugins/hooks`, `plugins/providers` and `plugins/mcp`; Runtime
retains credentials, model roles, repository trust, MCP connections, OAuth attempts
and approval rules. Declared settings intents connect setup, Composer and the
tools shortcut to the exact installed entries. Missing or ambiguous entries route to plugin management.
Changing the display locale preserves each accepted operation's captured signal
and owner. A component source factory retains private drafts across mounts under
the actual contribution, native resource and Host lifetime. The factory constructs
without I/O; mounted contexts retain execution tracking and cancellation. The
Host retains this source explicitly rather than publishing a global presenter.

## Dependencies and public surfaces

A feature uses only the rings it needs. Pure values and transitions belong in
`domain`; use-case ordering and consumer ports belong in `application`; external
translation belongs in `adapters`; view-model construction belongs in
`presentation`; rendering belongs in `ui`. A small contribution can remain one
file. Directory names do not create an architectural obligation to add layers.

Within an owner, dependencies point inward. Domain does not import application,
adapters, rendering, stores, or host effects. Application consumes its own ports,
not concrete adapters. An adapter may depend on a Domain or Application
contract; it never reaches back into `app` to locate a client.

Cross-feature consumers use the owner's `public/` modules. Public modules expose
that owner's language and supported behavior; they do not rename another
owner's types or re-export adapter implementations. Shared SDK vocabulary is
imported directly from the SDK. Settings owns its public pane point and registration. Shared settings row/group presentation lives in `ui/settings`; each feature owns its preference controls and values.

Each direct `features` directory is an actual owner. Chat groups its conversation rendering submodules; Composer, Goal, notifications and command/navigation owners remain independent.
Shared conversation styling lives in `ui/agent/chatStyles.ts`, so the `chat`
namespace does not also act as an enclosing feature.

Agent Session commands receive their dependencies at composition. React hooks bind
those commands for mounted consumers. The session view selectors own both the
active-root running indicator and change notifications across mounted Sessions.

Static registration belongs beside the feature's plugin entry. A function that
only wraps an extension specification does not need an Application package.
Interfaces are shaped around real consumer needs. Neither a broad dependency
bag nor a parallel service locator is a substitute for explicit construction.

## Composition and connection lifetime

`main.tsx` chooses a `ClientHost` and constructs the mutation-journal storage before
`createRuntimeConnection(host, runtimeRequestMeta, storage)`. It creates the navigation,
Agent, Composer, Workspace, working-directory, Notifications, Theme, and InstalledPlugins
instances with their explicit collaborators. `createBuiltinPlugins` binds those same
instances into plugin commands; `App` supplies the resulting list to `PluginProvider`.
The Host installs the supplied contributions and starts their owners; it does not
choose Flame's built-ins or construct a second copy of their state.

`ClientRenderer` owns host initialization, initial window chrome, the window
watcher, the React root, and final connection disposal. Closing the window or
retiring the module during HMR uses that same teardown path. A renderer retired
while bootstrap is pending cannot later mount or publish its bootstrap result.
The startup-failure root follows this same lifetime: a late rejection cannot
replace a successor renderer, and the failure page is unmounted on teardown.

The concrete Runtime connection owns a cached client for the exact normalized
endpoint and token. Its mutation-journal storage is required at construction and
remains owned by that connection. Changing the target retires the previous client
before successor work is issued. Final disposal joins
all outstanding retirements and reports their failures. A disposed connection
cannot create new clients. The same process inspection verifies the durable
Runtime store namespace from discovery. Temporary connection loss retains the
verified namespace. Explicit target selection clears it until inspection
succeeds. A different namespace at the same address replaces the server scope.
When Session recovery or stream reattachment receives HTTP 401, the Runtime
connection owner presents the credential prompt and recovers the active Session
after the credential is accepted.

Plugins receive a required provider such as `runtimeClient: () => FlameClient`.
The provider resolves the current connection. A query captures that client once
for the whole operation, including pagination or a provider-to-model lookup, so
one logical read cannot cross endpoints halfway through.

A long-lived mutation owner captures a gateway for its own generation. On a
Runtime replacement, only the current installed owner may construct the
successor gateway. The old generation is retired with its original gateway;
late replies cannot publish into the successor's projection. Merely replacing a
task queue while retaining its old gateway is insufficient.

The gateway obtains the connection's client at command dispatch. The desktop
host can supply its credential after the gateway is installed.

React consumes the corresponding feature Provider; ordinary commands capture the
required access object at construction or receive it as an argument. There is no
module-global port installation, default feature instance, or application service
locator. Each owner creates its stores, persistence scope, task cohorts, subscriptions,
and generation publication together. Providers expose that instance rather than
creating another store. Settings panes only consume these dependencies.

Provider settings, MCP servers, Goal commands and composer mode, repository hook
trust, and message feedback follow this lifetime explicitly. Renderer composition
constructs their owners, plugins bind and retire Runtime generations, and renderer
shutdown disposes the owners. UI commands capture the admitted generation rather
than resolving a mutable current service when a deferred callback runs.

`PluginProvider` serializes kernel installations that share those renderer-owned
features. A successor waits for the predecessor's startup and retirement to join;
superseded queued installations never start. Failed retirement prevents successor
installation and remains visible through lifecycle failure reporting.

The Agent owns session/view state, command and usage generations, shared material,
opening retries, and interruption coordination. Composer owns draft persistence,
image staging, and focus/presentation leases. Workspace owns Dock persistence,
layout state, local effects, and conversation archive generations. Connection owns
negotiated capability/status projections, bootstrap leases, and retiring clients.
Notifications owns authorization requests, completion subscriptions, and notification
preferences. InstalledPlugins owns package operations, realization failure, component
modules, and its joined retirement queue.

`createTheme(document, window)` owns preferences, system appearance, font detection,
and a read-only appearance projection. Its plugin starts the document painter and
registers release; renderer shutdown disposes the actual Theme instance. Motion,
icons, and highlighting consume the same projection through Theme's Provider.

Image saving uses one narrow, stateless callback Context because attachment,
Markdown-image, and SVG renderers share a deep gallery consumer. The callback is
constructed at the application boundary; the Context only passes it through and
has no installation protocol, mutable service slot, or independent state. Error
classification and Task readout remain pure functions.

Installed components receive an explicit `saveFile` collaborator captured at the
composition root. The existing Browser/Native host owns file transfer and the
user-selected destination; Workspace text exports encode UTF-8 through that same
owner. Plugins supply exact bytes and keep their document, review and delivery
facts private. Browser download dispatch is `requested`; only a completed native
write is `saved`, and native cancellation is `canceled`. Component and Frame Use
lifetimes join accepted saves and refuse new saves after retirement. No file
ledger, artifact state or download implementation is added to the client.

Publication identity remains private to owners that need generation retirement.
A predecessor's late reply or cleanup cannot publish into, or withdraw, its successor.
Plugin cleanup and renderer teardown converge on the same idempotent disposers.

`PluginProvider` tracks each installation generation independently of the plugin
array identity. Removing and later reinstalling the same list must wait for the
new Host to become ready. It stops only the Host it started, including when
startup finishes after the installation has been retired.

The installed-plugin list is a read-only projection of the current Host's
diagnostics. Installing, removing, or rolling back a plugin changes the list
through Dougong alone; the client has no separate registration path for names.
Dougong's `SnapshotPublisher` owns notifications to React and query consumers,
including observer failure isolation and reentrant publication ordering.

Plugins transfer each acquired resource to `ctx.lifetime.use` or register its
release with `ctx.lifetime.defer` immediately. Dougong
owns rollback, reverse-order release, and failure aggregation; a plugin does not
collect a second disposer stack. Plugin subscriptions follow the Host during
renderer retirement and HMR. Only subscriptions created at module scope need a
separate module HMR hook.

Each package realization attempt owns its contributed views, themes, and event iterator
under one Dougong child lifetime. A failed attempt joins that lifetime before publishing
a retryable failure. Unconfirmed cleanup quarantines the Host; its diagnostics retain
the original failure and cleanup causes while the same lifetime retains unresolved
resources. Package operations withdraw when that generation is aborted, even if resource
release remains pending. The Runtime generation owns the observer task, allowing it to
join the contribution lifetime without waiting for itself. Retrying consumes only the
current failure; a consumed or retired failure cannot start another observer. Installed
plugin disposal joins contribution retirement and module closure once, retaining its
original failure rather than allowing a second disposal to report success.
The generation reads Runtime admission directly before reconciling its resources.
Only Settings queries publish their results to the catalog cache. A package change
invalidates those queries and triggers a separate reconciliation. Cancelling a query
cannot retire contributions, and an older reconciliation cannot overwrite a newer query.

Dougong identifies each contribution by its installation and key. Flame captures
the extension point's key policy and registration options, then passes the value
directly to Dougong. Updating a theme preserves its identity and precedence
without temporarily withdrawing it. The kernel uses `retainContributions` to
select the last contribution per key for single-valued points and all entries for
multi-valued points. Flame orders the selection by the values' `order` field.
Dougong releases the previous selection's leases when the view changes or closes.

Dougong's `SerialQueue` owns ordered execution. Client task cohorts partition
queues by product identity and fence retired generations, releasing pending
callers even when a remote operation ignores cancellation. Retirement cannot
start queued dependencies or publish a late result into a successor generation.
Only the latest registration for an identity can remove its queue when the caller leaves.

## Query ownership

React Query caching and `DATA_PROVIDER` lookup are shared mechanisms. Query keys,
read models, fetchers, Runtime translation, and registration belong to the
feature that understands the data:

- Agent registers Session and model-invocation reads.
- Workspace registers folders and files. Installed Memory and Skill components read their own generated publisher contracts through release-bound operations; drafts, pending command observation and accepted pages belong to those components. Workspace has no parallel business cache, mutation gateway or catalog page.
- Providers registers only the provider/model catalogs needed by basic composition.
- Installed Provider, MCP and Hook settings components read their own public Runtime projections; they have no compiled feature gateway or global presenter.

Each feature registers once and removes its contribution with its own plugin
installation. Defaults has no business-data registry or cross-feature mapper.
Components consume query hooks and read models rather than RPC envelopes.

The workbench reads the active Session by ID. The title, workspace and model
selection can load while the catalog is still reading its pages.

Agent usage query keys include the owning instance. Replacing a gateway or
retiring its Workspace observation only invalidates that instance's usage
queries, even when another renderer reads the same Session ID.

For each query key, Flame keeps cached data and pending reads only while the Host,
Dougong installation and provider value all remain the same. An installation taking
over a key starts fresh even if it shares the previous provider object. Changes to
other keys leave the existing reads intact.

A complete list uses the SDK's paging surface. A deliberately bounded preview
names its limit. Awaiting one page and discarding its continuation is not a
complete catalog.

## State and command ownership

Runtime alone advances durable Session, Run, Segment, Item, Goal, Plan,
Interrupt, and execution state. The Agent context folds Runtime events into a
view, and recovery replaces that view from a coherent durable snapshot. Those
are projections of one authority, not independent product transitions.

Goal presentation preserves the Runtime's stopping code and safe detail from the
same Session snapshot. Status wording and stopping explanations are derived from
that material; renderer state and connection failures cannot author a new reason.

Terminal Run presentation distinguishes the published local outcome from unresolved
external effects. Root and delegated narratives render the same read-only evidence;
observed output stays an exact document and never becomes a final ToolResult or an
instruction to resume the finished Run.

A Session notice shows a command refusal or a failed root Run without a
transcript row. A failure with a transcript row belongs beside its submitted
turn, where the provider detail stays available on demand. A local opening
supersedes the previous command notice when it starts. Run events only project
execution. Unknown acceptance recovers the original journaled command, and
message regeneration gets its input from the committed rollback result.

The client owns authoring facts: drafts, attachment preparation, queued intent,
and unresolved command identity. A draft reference keeps the label and model text
its producer wrote when the user added it; the Composer shows and removes it but
never rewrites it, and Runtime owns it once the message is sent. The verified
Runtime store scopes local drafts and persisted Session selection. Navigation
publishes the selected Session to the store's local recall. Remote paths describe
the Runtime machine. Browser file selections belong to the local draft.

One chat input delivery holds the captured Composer draft for its Session.
A settled acceptance consumes that draft. Unconfirmed delivery transfers
responsibility for the exact command to the journal. A refusal leaves the
draft editable, and settlement only clears the submitted revision.
Run opening commands retain their original Runtime client and journal
namespace. A Session view and a reconnecting event feed can retire their
observations while the opening still settles.
Agent Session and approval commands follow the selected Runtime target. A
reconnecting event feed refreshes usage reads while an in-flight Session
creation retains its acknowledgement and navigation intent.

The URL owns current navigation: active Session, main view, dock target, and
Settings pane. Stores retain tab sets, drafts, per-view state, and continuity.
Restored continuity can seed navigation; effects do not keep a second writable
copy of the same current-location value.

Workspace navigation resolves an ordinary open against the admitted view's
placement. It keeps the placement of an already presented view unless the user
explicitly moves it. Document readers and workspace inspection open beside an
owning Session when space permits. Runtime reports and diagnostics open in the
main pane by default and can also be opened from the Dock. Project tools open
in the main pane with their captured Project target. The Dock directory groups
available destinations independently of those defaults.

The Workbench owns the persistent window header above each full-width workspace
view. It derives identity and navigation from the admitted view specification and
keeps recovery actions outside the content's scrollport, loading state, and error
boundary. Pages own their content headers, filters, and actions; file identity
and metadata stay in the file content bar. AppShell derives whether a sidebar is
expanded, collapsed, or absent and reserves only the corresponding window controls.

Provider identity is the exact provider/model pair. An existing Session supplies
its own durable selection. An explicit user choice in Composer becomes a Run
override; incomplete catalog reads do not overwrite the Session's selection.
Composer sends its explicit provider/model pair and authored reasoning effort
directly from its preference owner. Catalog reads only supply labels and capability
availability. A missing model or retired effort remains the authored override;
only a new user selection initializes defaults from the chosen catalog entry.
A model or reasoning effort chosen in the Composer belongs to that Session's
in-memory preference. Chat and Goal submissions read the preference for their
target Session. Creating a Session also takes an unassigned model choice from
the same Composer scope, including when the draft text is empty.

Composer owns submission intent and accepts an injected send function. Agent
owns the send use case. Workbench consumers call Agent's public input surface
directly; Composer does not republish that same hook under another name.
The draft's `/goal` command determines Goal submission across view changes and
connection recovery. The Goal surface projects that command and manages pending
confirmation and submission for the captured Session.
Goal commands retain their original Runtime client through an event feed
reconnect. Their command scope advances when the selected Runtime target changes.

A mutation's prepared parameters, idempotency key, and Runtime namespace survive
an uncertain acknowledgement. A transport failure does not authorize creating a
new command identity. The reusable client owns strict journal encoding and
replay rules; the graphical application supplies its storage lifetime and renders
the outcome. A delayed result may settle its original command, but cannot
advance a retired view generation.

Connection generation replacement retires captured installed component sources
and contexts. A source retains original command promises through view closes;
source retirement clears its drafts and observations. MCP JSON import keeps one
accepted prefix and the original in-flight command. Reopening the same source
reconciles that command before continuing the remaining entries; a successor
source cannot inherit an old intent.

Cancellation projects the Runtime's committed canceled Run. A `run_finished`
refusal followed by a successful terminal read preserves the committed outcome;
other command failures remain visible even when a terminal Run is readable.
Terminal-query failures belong to synchronization and are reported separately.
Neither a Stop click nor a command failure authors a Run outcome. Full Session
reads restore the same terminal evidence when the interface is reopened.

The composer projects outstanding Steer commands by their journal key. The ACK or
original receipt binds the actual Item ID. The transcript can receive the committed
Item first and joins the two facts by that ID. Explicit retries preserve the
original input, key, namespace and Segment.

Runtime receipts and local delivery observations are separate facts. A late
inconclusive request cannot erase acceptance read from Runtime. Only the exact
committed User Item proves model-context application, even if ACK has not arrived.
Only a coherent terminal Session read proves non-application for an accepted
input with no such Item; a separate terminal Run observation cannot prove Item
absence. The snapshot projector owns that read-only proof, and command callbacks
cannot change it. Retired material remains unavailable. Session snapshots retain all current
Steer origins, including applied inputs, so live observation and reopening render
the same conclusion. Root and delegated messages share the same derived feedback.
Connection replacement retires command observers and retry actions while the SDK
preserves unresolved journal evidence; committed Items survive that retirement.
Desktop stores no independent input-application transition.

Start and Resume query `runs.getAcceptance` with their original namespace, key,
and operation before delivery. The journal reserves identity independently of
dispatch admission: replay expiry and a replaced Runtime store forbid a write,
but do not prevent a receipt read or renew the original deadline. A failed read
retains uncertainty; `notRecorded` never grants a fresh key. Journal records use
the current strict shape. Start, Resume and Steer persist their complete frozen
requests, including input images, model options, reviewed answers, edited arguments,
reasons and standing-policy choices. Other mutations retain identity without their
request body. These client records contain authored content and must use the existing
application storage lifetime. A definite receipt or refusal settles the record;
inconclusive reads, expiry and store replacement preserve it.

`runs.recoverCommands()` enumerates those original Run commands and reads their
receipts without dispatch. Its explicit retry uses the captured original request,
key, namespace and deadline. A new submission has its own key, even when its
input matches an earlier command. Session mounting renders unresolved opening submissions
with those original choices and blocks a fresh Start or Resume until the original
outcome is resolved. After a committed opening, Agent refreshes coherent Session
material and uses the existing subscription owner for its current Segment. Acceptance
never depends on observing that stream. The opening list and retry actions are
ephemeral SDK projections; Desktop adds no durable command ledger.

Incompatible journal records remain intact and fail admission.

## Runtime events and interruption

The shared client validates wire values and owns HTTP/SSE transport. Agent fold
routes the resulting events directly to its own projection handlers. Plugins
cannot register event reducers or replace the core Agent view. View models
preserve exact sequence and identity values; timestamps come from the event
that established a fact rather than the client clock.

An accepted start establishes the Runtime's Run, Segment, and opening user Item.
The returned Item identity reconciles optimistic input. Steer is reconciled by
its reserved Item identity; identical text is not command identity.

A waiting Run exposes durable interrupts. The client submits responses against
those exact identities; Runtime owns admission and continuation. Closing a
client releases its transport and projection resources. It does not stop the
Runtime or cancel accepted execution. Cancellation is an explicit command.

A tool Item has one transcript position. While its tree waits, the open
interrupt supplies the invocation and approval cause at that position. A
settled Item shows its recorded decision and effective arguments there. The
fold never reconstructs an approval request from a verdict.

An accepted resume settles local submission identity, then replaces its original
transport with the existing atomic Session snapshot and Run tail. Answers,
approval decisions, and pending interrupts come from that material and subsequent
Runtime events. Snapshot failure after acceptance remains a synchronization
failure; it cannot turn an accepted command into a new submission. A connection
failure in recovery or reattachment is reported to the Runtime connection owner,
which controls generation replacement and reconnection.

The SDK returns an opening receipt separately from its observation resource:
`stream` owns the original response stream, `snapshot` requires recovery through
Session material, and `retired` means the original material is unavailable.
Snapshot recovery follows the current Run and Segment from coherent material,
without rewriting the original opening references. A retired receipt settles
the local submission and refreshes Session material without attaching a Run
that reused its ID. Submitted response batches settle from opening results;
waiting-set withdrawal and projection generations cannot acknowledge them.

Workspace subscriptions publish invalidation, not a second filesystem database.
The Workspace owner manages subscription replacement and reconnect, then
revalidates the affected reads. A failed or retired stream cannot claim current
workspace state from a stale callback.

## Native and browser boundaries

`platform/clientHost.ts` selects the environment before bootstrap. The desktop
host validates native IPC replies. The browser host provides same-origin
bootstrap and browser downloads without importing Wails into the protocol SDK.

Only a connection matching the Runtime bootstrapped by Wails may use native
workspace Open, Reveal, or folder selection. These actions recheck current
locality when invoked. A connection replacement fences late picker results.
The relevant features consume narrow local-action, notification, window, and
image-save dependencies rather than a host bag.

The Go module under `apps/desktop` remains a small Wails host. Its actual
`DesktopHost` receiver methods own the method list; `internal/bridge` owns the pure
wire DTOs and their existing refinements. `cmd/bridgegen` reads the actual method AST,
uses Frame’s public schema/TypeScript renderer, and generates
`platform/desktop.generated.ts` plus the portable component SDK notification enum.
The host adapter validates those generated wire contracts. `make check-generated`
and `tooling/integration` detect generator drift without compiling Wails. Runtime
execution and persistence remain with Runtime.

## Design system and observability

Web atoms and Agent composites use controls from `@flame/ui`. Only that package
imports Base UI or React Aria Components. The source graph check enforces this
boundary across application, Lab and plugin code.
Shared UI does not fetch Runtime data or read plugin-owned state. StyleX and the
existing global stylesheets remain the styling mechanism; this ownership
refactor does not introduce another visual system.

Observability installs through an explicit product plugin. It owns telemetry
setup and cleanup, while shared telemetry mechanisms stay in `lib/observability`.
A telemetry session owns its SDK providers, global registrations and instruments.
Replacement waits for the previous session to close; an older teardown cannot
unbind a later provider. Metric identity includes instrumentation scope and
structured attributes, preserving distinct values without delimiter collisions.
Transport and execution instrumentation remain at their respective boundaries;
no per-token UI instrumentation is needed to express these lifetimes.

## Verification

Run the complete frontend gate from this directory:

```sh
npm run check
```

The gate includes typechecking, the published contract schemas, the Runtime HTTP
e2e suite, translation resources, generated artifacts, installed component
resources and a production bundle. The e2e suite builds an isolated Runtime and
uses local fake providers; it requires the repository's Go toolchain and no live
provider credentials. Product behavior is verified against that real Runtime, not
against in-memory feature fixtures.

Visual fixtures use `lab/scenarios/client.tsx` and pass the fixture explicitly to their
setup functions. Each fixture owns its plugins, memory-transport clients and cleanup. Native package verification follows the supported Wails target in
[`../Taskfile.yml`](../desktop/Taskfile.yml); a successful Web bundle does not establish a
macOS packaging result.

## Shared UI and portable appearance

`@flame/ui` owns shared control behavior and presentation. Desktop and ordinary
portable components consume its compiled components, stylesheet and actual shared
React/provider instances. Icons retain their independent authoring owner.
Appearance selection and preference persistence stay in `theme/`; components inherit
the workbench's current theme, typography and controls. No guest token channel,
read-only bootstrap or private appearance projection remains.

## Neutral Agent types

The Agent composition owns Run opening and resets its handles with the Runtime
generation. Every start receives the Session captured by its command binding.
Application and public views expose neutral input, interruption and Session/Run
facts. A mounted input retains its original opening handle. Restored pending
openings expose the key, receipt and renderable request. The adapter retains
the actual SDK handle for that generation. Generated closed string enums such
as `ChangeStatus` are shared vocabulary. Runtime-client command handles remain in
adapters.

Settings pages compose theme, i18n, notification and chat controls through their
real public modules. Features independently contribute panes to Settings. Installed plugin component
lifetimes belong to `features/plugins` and survive Settings page unmounts.

## Owned consumer capabilities

The Agent adapter retains its runtime gateway, commands, session projection,
shared-material writers and interrupt coordinator. It publishes bound business
operations and read subscriptions through `AgentAccess`. Its instance-owned
React provider supplies the implementation context to Agent hooks; `useAgent`
returns only the consumer capabilities. Composition owns `start` and `dispose`.
Tests compose their mutable graphs in `src/test/agentFixture.tsx`; production has
no testing backdoor to its dependency aggregate.

Each extension host creates its own `Configuration` and `WindowTitle` service.
Configuration retains values by copy and publishes copied notifications; callers
cannot mutate the retained map or subscribers. Window title behavior owns its
private title, badge and activity state.

The file browser consumes the shared virtual tree and context menu. It selects
the target row and leaves menu event handling to `@flame/ui`.

## Client persistence encoding

Plugin storage keys encode the plugin namespace as a JSON tuple before appending
its opaque key. Hierarchical plugin names cannot alias another plugin's keys or
expand its `clear` authority. Mutation records require original request
metadata captured at admission. Retry and recovery keep that value.
