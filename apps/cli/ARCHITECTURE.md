# Flame CLI architecture

Flame CLI consumes the public HTTP Runtime binding. It provides one-shot Cobra commands and an interactive Oolong terminal client without creating a second product backend.

## Ownership

Runtime remains authoritative for Session, Run, Segment, Item, Goal, Plan, Interrupt, execution, provider selection, persistence, compaction, and recovery.

CLI owns only command and presentation concerns:

- process signals, streams, diagnostics, and exit status;
- typed CLI preferences and command input;
- terminal focus, selection, layout, navigation, overlays, and rendering;
- drafts, attachments, prompt history, queue intent, stash, and replay intent;
- projections used to present Runtime facts.

A Runtime event may update a preview, but completed Items and authoritative snapshots win after reconnect, gaps, and cold recovery.

Run observation retries classified transient transport failures until its caller cancels, with bounded backoff and no attempt quota. Subscription and rendering failures do not authorize a Run cancellation. Explicit user cancellation remains a separate Runtime command; permanent observation errors remain visible without manufacturing a product terminal. Mutation acknowledgement recovery queries Runtime with the original command namespace, key, and operation. Its replay retention fences command redelivery, while receipt lookup remains available after that deadline.

Ending terminal observation releases live presentation blocks while retaining the last Runtime Tool status and observed output. Only an authoritative Runtime Item updates a Tool outcome; a local observation error is displayed separately.

Ending the local start wait makes the terminal idle without creating a Run outcome. An unconfirmed start can still have been accepted; the durable outbox preserves its exact command and cancellation intent until Runtime confirms settlement.

Steer acknowledgement preserves Runtime's exact reserved User Item ID. Acceptance means the instruction is waiting to enter model context; only a completed User Item with that identity in the same Run proves application. Pending steer signals may survive an interruption and apply in a later Segment of that Run. After the Run finishes, a separate authoritative Session read settles missing Items as not applied; an unavailable read or unknown receipt remains unconfirmed. The terminal retains Item and final-read evidence when either arrives before the acknowledgement. Replayed receipts remain bound to their original Sessions. Acknowledged receipts are presentation state for the current terminal lifetime; after another restart, durable Items remain the available application evidence. These observations neither create a durable input inbox nor authorize submission to another Run.

One-shot execution reads the complete tree interruption from Conversation after the root Segment closes. Member interrupts alone do not authorize a resume; a stream lost before the root boundary must reconnect or recover the durable snapshot first.

Terminal interrupt reviews retain each pending Item's member Run identity while the resume command addresses the root. Before staging a decision, Conversation compares its reviewed interrupts with the complete authoritative waiting set. The durable workbench preserves the exact command, member identities, and answers across restart; recovery applies the same waiting-set check.

Cold recovery reads the Session window and root status. For a running root,
`runs.subscribe` with `snapshot: {}` returns the window and successor tail
from the same Runtime observation boundary. CLI installs the attached material
and event head before consuming the tail. Waiting and finished roots install
the current window directly. Explicit transcript and Run catalog reads request
their own history pages.

Conversation owns the accepted replay cursor and retains the Run and Segment identities active at the snapshot cut. It can then accept the completed Item for a transient preview that began before the cut, even when a new child starts while the original preview is still streaming.

## Dependency direction

The CLI uses four responsibility rings:

| Ring        | Responsibility                                       |
| ----------- | ---------------------------------------------------- |
| Domain      | Pure CLI-owned values and local aggregate invariants |
| Application | CLI workflows and consumer-owned ports               |
| Adapter     | Translation to Runtime and filesystem boundaries     |
| Delivery    | Cobra routing, terminal interaction, and rendering   |

Application depends on Domain. Adapters and Delivery depend inward on the consumer contracts they satisfy. Cobra and Viper remain in command delivery; Oolong rendering and interaction remain in terminal delivery. Oolong also owns key-sequence syntax and fuzzy-match ranking with its highlight offsets, which command delivery needs as well: `adapter/keybinding` and `adapter/filesystem/attachment` are their only translation points, so configuration validation, shell completion and the terminal agree. The concrete Runtime binding remains in `adapter/runtimebinding`; public Protocol values may cross consumer ports directly so CLI does not create synonymous DTOs.

The separate `localruntime` module owns the default local endpoint, product-root
resolution and local deployment handoff paths. Settings reads its default HTTP
origin. Process composition uses it to resolve `FLAME_HOME` before constructing
the binding and authoring store; the binding adapter derives Runtime's data
directory from that root. These are the only CLI consumers of that contract.

Domain contains no I/O interfaces and no `context.Context`. A narrow port is declared beside the Application or Delivery behavior that consumes it. Composition supplies the concrete implementation.

CLI Domain types are behavior-rich only for CLI-owned invariants. A draft, queue, replay intent, or selection owner validates its state and exposes legal transitions. Runtime snapshots, protocol values, render rows, and command inputs remain typed data; wrapping them in getters does not create a domain model.

Oolong's Editor owns completion tokens and atomic text elements. Completion
owns the pending request, dismissal and acceptance. A new query revokes the
previous result even for identical text. Terminal delivery owns the lookup and
the decision to insert a path, a reference or an attachment. Atomic element
identities retain their immutable values through edits and undo. The Dashboard
stores an Oolong editor snapshot per target within one edit session.
Only the projected message crosses the authoring boundary.

The foreground prompt and the dashboard's `/attach` command use the local
attachment resolver. Dashboard references and file inspection commands use
one ranked page of Runtime file names and insert only text. A target change
retires the lookup even if the new editor token is identical.

Oolong's Transcript owns selection, reading anchors, completed-prefix retention
and search across reflow. A stream document accepts the final source supplied
by the Runtime and rejects obsolete preparations when that source changes.
Flame maps Runtime identities to retained blocks, groups tool calls, marks
pending questions and tools complete, and decides when to follow the end.

## Runtime path

The CLI opens one HTTP/SSE connection to its selected Runtime. The default endpoint
is `http://127.0.0.1:17171`. Explicit targets use the supplied bearer credential.
The default local endpoint can use the token published by the installed Runtime.
Discovery binds the client to the serving store. Closing the client releases its
connection. The independent Runtime owns execution, its data lease and shutdown.

Availability and mutation certainty are separate observations. A lost connection may be reattached or retried with the retained command identity. A malformed acknowledgement is permanent for that connection but still cannot prove that its mutation was refused: durable outboxes retain the unknown intent without retrying malformed data. Authoritative Runtime problem responses remain definitive refusals. Closing and later recovering an explicitly canceled but unacknowledged opening reuses one exact cancellation identity and payload.

The remote terminal detaches on exit without canceling an observed or newly accepted Run. An explicit cancellation keeps its command identity and recovery obligations through terminal closure. A successful reply confirms cancellation. A `run_finished` reply settles the local stop request and the refreshed Session supplies the actual outcome. One-shot execution retains its separate process-interruption policy: cancel the Run that invocation started, release observations, and leave the shared Runtime alive.

`runtimebinding.Connection` owns binding lifecycle, capability negotiation, exact protocol translation, and safe error classification. It does not own product state. The adapter preserves exact provider/model identity and never stores credentials in CLI state, history, frames, errors, or logs.

The public Go SDK's `question` contract owns answer admission; Domain and terminal
editing consume it without importing Runtime implementation or originating an
accepted answer. The public Go SDK's `exactint` owns bounded counters; Frame's `jsonvalue` owns exact JSON values. Command adapters use the SDK's `capture.Writer` for bounded output and UTF-8 truncation. Filesystem adapters use `filesystem.DirectoryLease` for their own
partition lifetime; Domain and Application do not import that I/O capability. Settings may read the independent `packages/local-runtime`
deployment defaults; only process composition and the binding adapter use its
filesystem capabilities.

The Runtime delivery endpoint is the single authority for the wire contract: both bindings validate request parameters, responses, and events with the generated protocol validators before a result reaches the CLI. The adapter therefore does not revalidate a Runtime result, and CLI projections do not restate Runtime rules such as identity syntax, closed enums, conditional field presence, numeric bounds, or lifecycle field agreement. What the adapter still checks is what Runtime cannot answer for it: a present and complete response, that the response answers the exact request it made, and that a catalog page keeps its requested filter, order, cursor continuity, and identity uniqueness. CLI-authored input is validated before it is sent, and a CLI value object validates its own construction.

The rule covers the error path too: the Runtime validates a problem before projecting it and substitutes an internal failure when it cannot, so a malformed problem is not a shape the endpoint can emit. It applies to the value, not the package — a helper in Domain or Application that takes a Runtime result and runs a generated validator on it is the same restatement as a direct call in the adapter, and is where the last of them survived. What legitimately looks similar is a CLI projection validating itself: reconstructing a wire value out of the CLI's own shape asks whether the translation was faithful, which nothing upstream can answer.

A Tool block records the Runtime source kind and model-visible name. Only a built-in source selects the SDK's argument and result types and derives a presentation category. The CLI encodes arguments once for inspection and editing and retains Runtime's result JSON verbatim. Unknown fields remain available in the full reader.

Each Tool call occupies one row in a transcript entry. Adjacent resource operations in the same Run can share an entry. The entry alone owns expansion for all its rows. Collapsed entries hold labels and inline sections. Expansion builds their display blocks on demand. Selecting an entry does not materialize its full tool results. Only the open reader subscribes to changes and reads the current document from the entry. File previews use the recorded starting line and omit line numbers when a shortened excerpt skips lines.

Management, catalog, and workspace queries transfer fresh Runtime results to their consumer. The adapter does not clone them again. Synchronous calls borrow inputs; a component retaining mutable data acquires its own copy at that boundary, including immutable profiles and live event projections. Test bindings follow the same ownership contracts as Runtime.

The connection shares its immutable request metadata with synchronous binding calls. Runtime takes the snapshot retained by each operation or stream. The process owner snapshots configuration directories when it is constructed; Runtime copies them when resolving its configuration.

MCP management consumes Runtime server, tool, probe, and authorization values directly. Runtime also owns MCP error identities; the adapter applies the shared problem formatter without adding synonymous CLI errors. CLI retains form drafts and write intent and projects the server Runtime returns; the terminal formats tool schemas when building the displayed document. An editor takes ownership of its fresh server query result.

The connection retains its validated discovery response and uses the client capabilities sent in its own request metadata. Commands and terminal screens obtain operations, feature availability and replay limits from that connection. Runtime owns the wire constraints and feature-negotiation rule. CLI checks the surface it supports. The mutation application projects the negotiated replay limits and owns the live replay clock and admission policy; Domain owns the immutable capability and guard values. Readers receive owned protocol values. Command delivery renders `runtime info --json` under `discovery` and `clientCapabilities`, using the Runtime field names and limit representations directly.

The terminal model catalog aggregates Runtime's per-provider discovery results. A provider discovery failure remains visible beside successfully discovered models; the CLI never invents fallback models. Cancellation, Runtime closure, and invalid protocol responses abort the aggregate read.

## Commands

Each command tree is built by a factory. A command declares syntax and flags, converts input to a typed request, calls one CLI use case with `cmd.Context()`, and writes through Cobra streams. Runtime failures return through `RunE`; the process boundary chooses the exit status once.

Viper is only a configuration input. It resolves defaults, files, environment, and flags into typed CLI preferences before use-case execution. Business logic does not import Cobra or Viper.

## Terminal

The terminal package owns an explicit UI state tree and cohesive feature controllers. Rendering is a projection of state and terminal dimensions; it does not repair Runtime facts or start hidden workflows.

Oolong owns terminal mode, input decoding, cell measurement, editing, pointer
gestures, layered dialogs, focus restoration and picker navigation. Flame
chooses key bindings, actions, dialog content, attention signals and the
conditions for leaving or resuming a decision. The Dashboard and queue
resolve configured bindings in their own scopes. Their help reads the
effective bindings after any conflicts have been resolved. Only editing
actions reach the shared editor map. A binding for the main composer
cannot consume ordinary text in a Dashboard editor. Navigation and
newlines can repeat. Dispatch, cancellation and confirmation require
press events. The pending sequence belongs to Oolong's matcher.

Oolong binds completion to the editing position and checks list selections
against the written frame. Flame uses the same check for shortcuts that
target a row. Programmatic selection and explicit replies retain their own
identities. Oolong ranks command spellings and visible details, revokes
superseded picker requests and drops results after dismissal. The shell and
Dashboard position the completion panel above the allocated editor.
Flame supplies candidates, determines whether a complete command can run
and captures the file root when starting a lookup. Oolong scopes own
single-result task delivery.
Flame owns Run admission, Session changes, plugin revocation, stream
lifetimes and the settlement of acknowledged operations.

The terminal entry point acquires its Oolong host before asking process
composition for a Runtime binding. The same host supplies the screen and
stays open through application cleanup.

A structured edit presents its proposed content to the draft session before
publication. Flame projects a Message and verifies file identity, position
and count in the authoring domain. A refusal preserves text, attachments,
selection and undo history together. The editor assigns each occurrence
its own identity even when two occurrences carry the same value.

The queue drawer identifies rows by Session and queue entry. Oolong follows
that identity between snapshots, keeps it visible on resize and dispatches
actions against the presented row. Each edit starts a new editor. Discarding
it releases the Workbench hold without canceling the active Run.

Oolong renders Markdown, syntax highlighting, LaTeX and Mermaid. Each
completed message keeps its source while diagrams are prepared. Oolong's
image batch shares uploads for repeated keys and gives each occurrence a
placement. Flame replaces the matching embedded drawables in a new Markdown
snapshot. Retirement releases the batch and revokes late delivery. The
terminal transport stays open through cleanup. For inline files Flame sets a
limit of 33,554,432 pixels before Oolong decodes or transcodes the image.

When a snapshot replaces the transcript in the same Session and workspace,
the Run ID and block ID identify retained entries. A block's inline images
use their position within that block. The replacement inherits local
folding for retained content. Flame maps the old blocks to their replacements.
Oolong restores the reading position and search occurrence from one snapshot.
The reader associates sections by title, presentation kind and occurrence
within that group. The top of a directory stays at the top
when entries appear before the first one. Scrolling or selecting a search
result anchors the reader to the corresponding content. While following the end
from the composer, entering the transcript selects the latest reply. The
shell keeps the focus target mounted across refreshes so a modal can return
to it. An open tool reader reattaches to the retained entry and closes if
the entry disappears. Oolong resolves the scroll request against the next
frame. An ordinary refresh keeps the live editor, including its caret and
undo history. Session activation or rollback recovery can install a different
Workbench draft.

Leaving the first interrupt form for the transcript keeps the review and its
field values alive. Only the form can submit a decision. The queue drawer and
composer both use the waiting portion of the Workbench outbox. A dispatch
awaiting its Runtime receipt is excluded from that portion.

`/Users/tangerg/Desktop/grok-build` is the visual benchmark for information hierarchy, spacing, presentation density, stable streaming, and immediate interaction feedback. Flame keeps its own vocabulary, state ownership, and Oolong primitives. Compare deterministic renders at representative terminal dimensions so visual changes have reviewable evidence instead of subjective claims.

Long-lived terminal features own their cancellation and settlement locally. The application root coordinates them but does not mirror every feature field or become a general service bag.

The Session's stream operation lease determines whether the terminal is following
a Run. The follower releases that lease before publishing settlement or failure.
A Start acknowledgement supplies the exact cancellation target until the terminal
observes the Run. Retiring its Workbench entry does not retire the target.

The application root only composes the terminal: it builds the owners below, routes input, slash commands and Runtime change events to them, and owns the view tree (transcript, header, banner, status, prompt) and attention. Each owner holds its own state and reaches others only through the collaborators it is built with:

- `sessionLifecycle` owns which Session is presented and is the only writer of Session state: create, switch, fork, rename, relocate, import, roll back, refresh after Runtime changes, and install a projection with its draft. It asks the root to present a Session or transcript through `sessionRoot`.
- `runs` owns the observed Run and is the only writer of execution state: starts and queue dispatch into admission, stream following and recovery, cancellation, interrupt resume, outbox settlement and shutdown. Others read the conversation through `runs` queries. It reaches the lifecycle through `runSession` and the root through `runLink`.
- `promptComposer` owns the prompt being written: editor content with its attachments, draft autosave, history, stashes and external editing. `promptCompletion` offers commands and files for the token under the cursor. `steerDesk` owns steering and its receipts.
- `interruptPrompts` walks a waiting Run's approvals and questions and hands the outcome to `runs` through `interruptRun`. `queueEditor` edits the prompt queue and asks admission through `queueRun`.
- `sessionBrowser` is the Session center. `localExtensions` dispatches the commands declared by the local package host. Session operations track each invocation with its plugin so unloading one package can cancel its work.
- `screens` are the management surfaces, each owning one Runtime port and its state: run options (model choice, catalog, status), approval policy, workspace inspection, goals, model configuration, usage, feedback, MCP, Skills, hooks, diagnostic tools, agent documents, and installed plugins with their terminal views. A screen reaches the terminal only through `screenHost`; a screen whose port is absent is nil, which command availability reports.
- `taskRunner` applies background results on the loop under an operation lease. `readerSurface` owns the reader and the query behind its document. `pickerDialog` pairs a searchable picker with its modal; `confirmPrompt`, `contextEditing`, `liveSearch`, the timeline and the shortcut guide own their modals likewise. `keyRouter` owns key bindings and partial sequences.

An explicit Session change retires the previous background read before loading a
projection. Creation, fork, import and relocation preserve the Runtime
acknowledgement while opening the Session. A failed or canceled open leaves the
committed Session available through the Sessions center.

A definitive missing result retires background reads of the old Session and admits
one automatic replacement. The terminal keeps the old draft editable until the
person opens a Session. A subsequent open transfers the draft and retires the
deleted Session's remaining local state.

The Sessions center and Agent Dashboard filter the same catalog locally. Background reads
refresh the loaded page range while keeping the search and selected Session.
An explicit request for another page extends that range. A catalog change
observed during a read invalidates the whole requested range. The center keeps
the current selection visible until it can publish the refreshed pages together.
The dashboard reads one bounded Session snapshot for the selected row. Changing
selection retires the previous preview lease. The roster displays Runtime's
last root outcome for idle Sessions. Status and title filters run against
the loaded catalog without additional Session reads. An opening label lasts
only for the dashboard visit and never writes the Session title.

Attaching another Session may detach a running observation but leaves Runtime
execution intact.
Local opening, cancellation, queued input and interrupt obligations block that
transfer. The lifecycle checks again when the destination snapshot arrives.

Dashboard drafts stay in the terminal, keyed by reply Session or new-agent
workspace. Both editors represent files as atomic elements backed by local
attachment metadata. A target change saves the editor snapshot and replaces
the editor contents and undo history together. The dashboard registers a
scoped command catalog. Workspace reads capture the target directory, and
Session actions require the reply target to match the selected row. The
command palette and slash completion query that same catalog.

Each independent prompt enters the same Workbench FIFO
without consuming the Session editor's draft. An opening command carries
the chosen workspace and original Session and Run IDs together. The dashboard
can therefore recover an unconfirmed opening even before a catalog row exists.

Runtime resolves the source checkout, lists available task worktrees and
creates a detached checkout on explicit confirmation. An uncertain creation
keeps its original request and replay guard for retry in this terminal.
Selecting a checkout changes only the dispatch workspace. A late creation
result cannot redirect a different target or a newly edited draft.

Only the attached Session uses the live conversation and stream follower.
For each other queue submitted during this terminal lifetime the Session
browser owns a separate application lease. It reserves the queue head while
the same preparation used for foreground prompts captures files. A failed
read releases the reservation without admitting a partial command. The
browser releases the stream on Start
acknowledgement and settles the exact Workbench command. Runtime changes
trigger a fresh Session read before the next queued turn. A definitive busy
refusal returns the head to the queue for a backed-off read. An uncertain
outcome keeps its replay identity. Attaching takes over a waiting queue only
after any in-flight Start has settled. Closing the dashboard leaves these
operations active until the terminal exits.

The dashboard opens the same interrupt forms for an unattached agent. The
form captures its Session, root Run and member interrupts before the first
answer. Submission reads a fresh Session snapshot, validates the entire
review against that root, and stages a durable Resume before delivery.
Closing a background review leaves the decisions with Runtime. A parked
review in the attached conversation returns to its original form.

Voice input owns one modal and an application operation lease. A same-session
refresh preserves the draft and its capture. Closing the modal cancels the
process group. Session retirement or an incoming decision closes the modal.
Only the final successful result can edit the captured editor revision.
The macOS child hosts the system recognition callbacks and microphone lifetime
away from the terminal event loop. External programs are selected explicitly
by the launching environment and run without a shell.

Configured product actions replace Oolong's default bindings for those actions.
Input routing and help read the resulting maps; configured sequence order
determines which shortcut help presents first. Oolong supplies defaults only for
unconfigured editor actions.

The terminal requires a Workbench factory and owns the returned Store until
shutdown. Process composition supplies the same lazy SQLite factory to terminal
startup and command-side Session fork and deletion. Help and completion-script
generation operate without acquiring a Workbench lease.

Optional terminal state is asked about once, where the choice is made. A dialog, a draft writer or a pane that has not been opened is absent from the application state, and the code that reads it says so; the type itself assumes it exists rather than returning a zero answer that reads the same as "open, but empty". A presentation block that cannot render fails where it renders instead of drawing nothing.

## Local authoring

Runtime workspace references and local authoring directories have separate owners. The Runtime validates and canonicalizes its filesystem paths, while a fixed client-local directory anchors attachment resolution, external editors, imports, and exports. Session switching never turns a remote workspace reference into a local file capability. Recent Runtime workspace references are persisted unchanged, including foreign path syntax.

Local command packages and Runtime packages share the Agent Plugins manifest
identity. `io.github.tangerg.flame.cli` declares protocol 2 and the CLI-side
executable and slash commands. Its command request carries the Runtime workspace
reference and the local authoring directory separately.

`application/extensions` owns local command identity, argument cardinality,
request snapshots, results and dependency ordering. The Host publishes a
package's declared commands together after checking its dependencies, names
and aliases. Unloading removes the package and its dependents. Reload appends
their commands in dependency order after packages that stayed active.
Terminal cancels provider-owned executions before changing that provider's lifecycle.

`adapter/sideload` scans the configured `plugins.directories` for trusted local
packages and translates bounded process I/O into the command contract. Built-in
transcript and Tool rendering belong directly to terminal delivery.

The terminal's `/plugins` combines a projection of the CLI command host with
Runtime's public installation catalog. Each entry shows its execution host.
`/reload` and `/unload` act on local command packages. `flame plugins list`
and `flame plugins call` address the Runtime catalog and installed contributions.
`flame plugins acquire` writes one checksum-pinned archive on the CLI machine.
The archive checksum belongs to acquisition. Frame derives release identity,
and Runtime owns admission and active release selection.
Mutating actions in callable terminal lists use the Workbench command-intent
lifetime. Native terminal actions capture an admitted view and enter the
canonical Feedback or Session operations. The terminal owns file publication
and the import confirmation. Both retire before dispatch when the original
installed view is withdrawn.

The terminal, Session fork and Session deletion select their Workbench using the
connected Runtime's durable idempotency namespace. Remote endpoints also scope
the partition by their canonical base URL. The resulting partition keeps the
local drafts and journals with the store that can acknowledge their commands.
Reopening the same store keeps its partition across Runtime process restarts.
Each command still carries its own replay deadline.

Terminal startup and Session switching recover the pending deletion, Steer and
rollback for the selected Session before reading its snapshot. A fresh Session
has no previous commands to recover. When rollback replay has expired, opening
the Session reads Runtime's current state and reports the unresolved rollback.
The original command remains in the Workbench.

Start and Resume acceptance belongs to Runtime's durable command receipt. Before delivery or redelivery, the Run workflow reads `runs.getAcceptance` using the original namespace, key, and operation. `accepted` settles the local submission using the original Run, Segment, and optional input Item references; observation then restores current material through the existing coherent snapshot boundary. A later active Segment never replaces the opening Segment in the receipt. `retired` settles historical acceptance without subscribing to or canceling replacement material. `notRecorded` proves only the absence of a receipt at that read: it permits a same-key attempt only while the original replay guard still admits delivery. Expiry, a changed waiting set, a finished snapshot, and another command's receipt never authorize a new key or local settlement. Lookup errors preserve the unresolved outbox. Workbench settlement and local write retries name the acknowledged command explicitly; Run lifecycle frames advance only their projection and cannot acknowledge the FIFO head. Missing prepared content blocks redelivery, while acceptance lookup itself requires no attachment or payload reads.

Workbench owns the entire installed-command intent lifecycle: capture and persist
the exact request and identity before I/O, admit retries against that retained
request, decode the original owner's acknowledgement, then retire the intent.
A failed write, unavailable owner, invalid acknowledgement or replay fence leaves
that intent unresolved. Runtime and the installed publisher retain routing and
business-outcome authority.

`ExecuteInstalledCommand` supplies that lifecycle to Schedule consumers. Typed
Memory entries additionally admit the original decision, nullable patch, target
and content before any provider preparation or dispatch. Read-only pending
projections support terminal retry presentation; delivery never decodes journal
input, stages or retires installed commands. Memory response identity and scope
checks precede retirement. A different desired request cannot replace an
unconfirmed intent, including after restart or provider replacement.

Workbench owns the authoring record keys, current encodings and mutation
semantics. The SQLite adapter holds the partition's directory lease and commits
record batches, with byte limits enforced at read and encoding boundaries.
Workbench installs one authoring state per Session after the transaction
commits. Drafts, queued prompts, and pending Resume, rollback, and Steer commands
advance through that same Session state.
Opening a Session commits the recent workspace, draft transfer, rollback
receipt consumption, and any deleted Session's local retirement together.
Stashing adds the stash and clears the draft in one commit. A confirmed Runtime
session deletion retires both its local state and its pending command together.
Session document publication continues to report file visibility and durability
through the SDK's `filesystem/commit` evidence value.

The Workbench queue owns prompt order, entry identity and the exact Start
command. Enqueuing the Session draft transfers it in the same write. A definitive refusal or
edit can assign a new command identity while retaining the queue entry.
Preparation and editing claims live only in the current workbench. A durable
dispatch captures the replay guard and can carry the original cancellation
request and its guard. Prompt settlement commits history and retires the
original queue or Steer entry in the same transaction. Terminal controllers
read the committed queue through detached snapshots.

Each partition opens `authoring.db`. The development cutover leaves prior
authoring databases and JSON state in their original directories.

Each local message stores every attachment as a file, its UTF-8 byte offset
in the plain text and whether its following space belongs to the occurrence.
Offsets are ordered. Equal offsets retain insertion order. Only the editor
owns live element identities. Replacing the entire body in an external editor
places retained files at the beginning when the text changes. Workbench
records with the former flat attachment array are incompatible.

Drafts and queued prompts keep attachment paths editable. Before the first
mutation dispatch, the binding adapter materializes those paths into Runtime
content within the existing file and encoding limits. A later attempt uses the
captured content, original key and replay guard. Plain text already lives in
the immutable command. The terminal prepares input in the background and only
the current callback can stage a command for delivery.

Workbench prepares attachment bytes in memory. Dispatch admission commits the
snapshot and its digest with the original pending command. The separate record
preserves the attachment limit independently of the authoring-record budget.
Startup restores command metadata. When delivery needs the input, Workbench looks up
the current command by identity and verifies the stored bytes against its digest.
Settlement, rejection and session retirement remove the snapshot with its
command. Missing or damaged content blocks redelivery while the Runtime receipt
remains available for reconciliation. The adapter checks the original physical
directory before database access and holds the lease until close.

## JSON

The CLI speaks one JSON vocabulary, `encoding/json/v2`. Duplicate members, trailing documents, and unknown members are refused by the decoder itself rather than by a hand-written validating pass, and `omitzero` marks the fields whose absence is a fact, so a present-but-empty value survives the round trip. Bytes that are hashed, compared against a second projection, persisted, or piped to another program are encoded deterministically; only the durable workbench records also keep a nil collection as `null`, because a reloaded record has to distinguish an unanswered interrupt from an empty answer. The two exceptions that still decode with `encoding/json` decode a JSON number into an `any`: only that package can preserve an identifier outside float64's exact range, which is what keeps a reviewed tool argument the same value when it executes.

## Package shape

A package must own a coherent CLI vocabulary, local aggregate, workflow lifecycle, external translation, or terminal mechanism. Related behavior stays in responsibility-named files inside one package. Context namespace directories exist only for several peer packages and contain no facade Go files. A package does not earn a boundary merely because its type has an interface or its workflow has one action.

| Owner               | Package                                              | Responsibility                                                                                                                                     |
| ------------------- | ---------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| Local authoring     | `domain/authoring`                                   | Message and attachment values, authored options, Start and Steer intents, FIFO editing and dispatch reservations, exact replay identity and guards |
| Conversation        | `domain/conversation`                                | Transcript folding, stream deduplication, interrupt review and Runtime projections                                                                 |
| Workbench           | `application/workbench`                              | Local authoring lifetime, durable records, draft transfers, queue transactions and outbox settlement                                               |
| Mutation admission  | `application/mutation`                               | Identity generation, replay clocks and exact acknowledgement policy shared by workflows                                                            |
| Agent workflows     | `application/agent/run`, `application/agent/session` | Run observation and command workflows over consumer-owned Runtime ports                                                                            |
| Extensions          | `application/extensions`                             | Plugin activation, command contracts, contribution ownership and cleanup                                                                           |
| Runtime binding     | `adapter/runtimebinding`                             | HTTP client lifecycle, negotiation and projection translation                                                                            |
| Voice input         | `adapter/dictation`                                 | Local recording, process lifetime and final transcript validation |
| Local storage       | `adapter/filesystem`                                 | Scoped filesystem adapters for attachments, editors, session artifacts and opaque state records                                                    |
| Sideload execution  | `adapter/sideload`                                   | Manifest translation, confined executable invocation and command-protocol validation                                                               |
| User delivery       | `delivery/cmd`, `delivery/terminal`                  | Cobra commands with private output renderers, Oolong interaction, rendering and view lifetimes                                                     |
| Editor delivery     | `delivery/acp`                                       | ACP session and turn projection, stdio transport and permission interaction                                                                        |
| Process composition | CLI root package                                     | Immutable Runtime target, lazy Workbench factory, port wiring and shutdown                                                                         |

`agent`, `integration` and `filesystem` are sparse namespace directories. They contain no facade package. The Workbench Store retains its queue, clocks, randomness and persistence in Application. Conversation is a CLI projection owner and does not become a second Runtime Session or Run state machine.

Do not create packages for individual actions, interfaces, or DTOs. Merge a single-consumer forwarding package into the consumer unless the package owns an external translation or reusable technical mechanism. Do not create broad `service`, `manager`, `backend`, `common`, or `helpers` packages.

## Verification

Process tests launch the CLI binary against a packaged Runtime with private data and workspace roots. A loopback model provider supplies responses and controls when the external request completes. Runtime creates the Session, records tool decisions and determines each Run outcome. PTY tests cover terminal modes, input decoding, resize and review interactions. They can read committed results through the Runtime binding. Architecture checks enforce dependency direction and framework isolation.
