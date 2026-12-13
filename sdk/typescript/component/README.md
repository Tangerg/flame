# Public component authoring

`@flame/component-sdk` is the public TypeScript boundary for ordinary installed React
components. It exposes an explicit Runtime client, frozen installed contribution
binding and owned cancellation signal. The binding is absent for a component
without its own callable contribution; `bindOperations` refuses such a context.
Static content uses ordinary Hooks and shared UI controls without a backend. The
SDK exposes no application alias, private state store or ambient service lookup.

Components with `settingsPane` placement contribute optional settings entries in
the host's Extensions group. Client, workspace and installation contexts use the
same captured identity, component Use and command lifetime as workspace views.
Their optional `context.runtimeLabel` identifies the connected Runtime for
settings that take effect there.
Disabling the installation removes its entry. Locale changes update the display
projection while preserving accepted work and its original cancellation signal.
The optional `settingsIntent` is a package-declared identifier. Clients can address any admitted intent, including `model-providers` for model
configuration navigation and `mcp-servers` for the tools shortcut. The host opens a unique
available entry; absence or ambiguity opens plugin management. Those two intents and
`notifications` also place the pane in Settings beside what it configures (Models,
Integrations, General); any other installed pane is listed under Extensions.

Components can declare static `localizedTitles` keyed by canonical locale tag.
The English `title` owns the fallback. The installed catalogue can label and
search an entry before it evaluates JavaScript.

A `workspaceChangesAction` in workspace scope targets an exact workspace-view
ID from the same release. It appears in the session summary and receives the
captured file changes and a lifetime-bound `openView` operation. A workspace
view may declare a `toolCategory` to expose its own action on matching recorded tool calls.
Withdrawing the release withdraws those controls and their observations.

State that must survive a view close uses `defineComponent(source => View)`. The
host constructs that source once after native component acquisition and retains
its returned React component across mounts. `source` supplies an opaque Runtime
identity, the component identity and a signal bound to the contribution, resource and browser
Host lifetimes. Construction is synchronous and performs no I/O. The source clears
sensitive drafts and retained command observations when its signal ends; it never
publishes a module-global feature instance or port installer.
The Providers and MCP settings components consume this boundary.
Ordinary stateless exports remain React components.

`context.signal` belongs to the mounted component. New I/O still enters that component's
`context.track` boundary; source construction grants no additional execution path.
The Host passes `locale` as a React prop while the captured `context` and its
signal stay stable for the same target. `useContextState(context)` associates
reads and notices with that signal and ignores updates from a retired capture.
Rebuild the graphical Host and packages together when the component runtime
profile changes. The compiled module graph declares the target runtime profile even for
components with zero shared imports. Pass `locale` to `useTranslator` and
locale-sensitive formatters.

Use `context.views.reference(componentId, target)` to share an exact installed
view target in an external document. The host produces an absolute Web link
or a native Desktop view link. The target remains the installed component's
opaque address. Opening a link follows ordinary installation and access checks.
`context.views.taskReference?.(componentId, target, openedTarget)` includes the
original transcript item when the current material was opened from that item.
Supply the exact target used to open the material. The host can then return the
reader to the source even when the material is unavailable.

`clientEffect` placement requires client scope and has no navigation material or
renderer selector. The Host mounts it for the admitted release independently of
Session navigation. It receives no implied active Session or workspace snapshot.
The Trajectory package uses this lifetime for its import and export commands.

Client effects (including shared client effects) use `context.registerCommand({id, label, combo?, run})`.
It contributes an actual command
and optional shortcut through the Host's existing command catalog. IDs are local
to the installed component; the Host namespaces their persistent shortcut identity
by installation and component, rejects duplicate local registrations, and returns
an unregister function. Labels are already localized display text. Dispatch
captures the current `sessionId` before asynchronous work and passes it with the
component's signal. When the Host has already focused a temporary field for
Find, the owning command receives `initialInput` with the committed text,
selection and a focus return action. Other invocations omit it.
A command's `pickTextFile(accept)` opens the Host file picker
within that invocation; cancellation returns null and retirement aborts any
pending selection. A command may return localized text for a success notification.
Components can request a fresh history projection when opening a rewritten
Session with `openSession(id, { refreshHistory: true })`. Accepted work is joined; withdrawal refuses new dispatches and
ends the captured signal. Failures retain their cause and appear in the command's
notification and plugin diagnostics while its source remains current.
Search workbench owns the default Mod+K binding. Users can assign a shortcut to
any installed command in Keyboard shortcuts.

Workbench and installed Session search use `createSessionSearchCatalog` from
`@flame/component-sdk/session-search`. Supply the displayed title, workspace path,
update instant and any displayed project. Matches prioritize titles, then
combinations of title, project and path, newest first within each group. The
catalog supplies unambiguous workspace labels and flags titles repeated in the
same project and workspace. An empty query returns up to twenty recent Sessions;
the workbench requests five.

Client effects can register a `ComposerSlashHint` with the command text and
its description. The hint contributes to Composer completion for the lifetime
of the installation. The Composer inserts the selected text and owns the draft
and its submission. A hint marked `starter` needs no prior conversation; an
empty Session may offer it beside the Composer, and choosing it starts the
draft with the command.

A `sharedClientEffect` runs once per package and local contribution in one
workbench, even when that package is installed twice. When multiple admitted
installations compete, the Plugins pane can select one explicitly. A withdrawn
explicit selection remains unavailable until the user selects another or resets
to automatic; repeatable per-installation commands retain `clientEffect`.

Client effects also use `context.subscribeRootRunSettlements(listener)`.
The Host supplies detached readonly `{sessionId, status, errorMessage}` facts from
its root-run attention owner. On an `error` settlement, `outcomeUnconfirmed: true`
indicates a terminal run with an unconfirmed result. The callback receives the
captured signal and is joined by that lifetime. Unsubscription refuses late
producer callbacks. Observer failures appear in plugin diagnostics without
advancing Run state.

`context.registerSessionReviews(entries)` is available to installed client
effects that have workspace navigation. It presents the producing Session, title
and exact reader target in the Work Index. The supplied cleanup withdraws the
entries, and the Host also withdraws them when the captured context retires.
The component continues to own review progress. On a Runtime advertising
`toolResultHistory`, `items.list` with a `toolResults` scope can read successful
recorded results for one captured Tool reference across Sessions.

`context.notifications` is the Host's system notification channel. It supplies the
application name, cached permission snapshot and subscription, explicit refresh
and authorization requests, and `send({id, sessionId, title, body})`. Permission
remains Host-owned; components project it with `useSyncExternalStore`. Requests
and sends enter the component's existing I/O lifetime, and retired contexts
refuse further effects. IDs are local to the installed component. The Host owns
actual delivery, window reveal and opening the captured Session. The Notifications
package consumes this boundary for its optional policy and settings.

PNG imports are embedded as data URLs by the component build. Components can
display those images and transfer their original decoded bytes through
`context.saveFile` without opening an additional resource request.

Hosts render shared `Callout` controls under `CalloutLabelsProvider` from
`@flame/ui`, supplying their own complete localized `CalloutLabels` record. The
shared control owns kinds and icons; the host owns visible titles and locale
changes. Rebuild hosts using Callouts with this required label contract; there
is no English-title fallback inside the component.

Use `observeRuntimeSnapshot` for a view that can still read when live updates
are unavailable. It subscribes before the initial read, delivers matching events
and resyncs, and returns a disposer. Register the component's reads with its
lifetime and honor the supplied signal. If opening fails, the view gets one
read and a separate observation error. A successful read cannot clear that error.
Use `watchRuntimeTopics` directly when the consumer requires a live subscription
before doing any work.

## Consumer-owned component composition

An installed component can call `context.compose({ contract, target, attributes,
order, input, children })`. The contract is the consumer's ordinary Runtime point
declaration, published in `points`; independent packages contribute `pointValues`
against that exact contract. Its value schema describes `{ component, props }`.
`component` names a local component ID in the contributor's own release, declared
with `placement: "export"`. Exports have no automatic host placement, navigation
material or renderer selector. They use the same resource admission, shared ESM
modules and cancellation as directly placed components.

Runtime alone resolves applicability, current enabled membership, exact release
and composition order. The host realizes those bindings without choosing another
provider or changing their order. Collection renders the consumer's children then
the contributions; selection renders its explicitly selected contribution (or
children for an allowed empty selection); decoration nests the ordered components
outermost first around children. A required absence, stale binding, invalid export,
module failure or cycle is an explicit error, never an empty successful chain.
Order entries identify point-value contributions, not callable exports.

`PluginComponent<Input, Props>` receives `input` from the consumer, `contribution`
from its point value's `props`, and React `children` for decoration. Each instance
receives its own frozen `context.component` identity and its own optional callable
binding. Captured workspace, file, Session and Tool-result data come from the parent;
composition cannot retarget them using current navigation. An export requiring
missing captured context is refused. Business commands still enter the existing
Runtime/receipt owners through the contributor's binding.

Installation notifications refresh the existing package projection. Membership
changes cancel and join the old composition before publishing its replacement;
staging and unrelated catalog changes preserve instances when the resolved exact
bindings and values are unchanged. Query lifetimes do not own rendering lifetimes.
Late resolution/import results cannot publish into it. Disable/uninstall of a
consumer retires its descendants. Rendering exceptions retire the failed instance.
Repeated component identities on one ancestry path report a cycle; independent
sibling contributions may use the same component. No plugin-to-plugin import or
second client registry is required.

The browser window owns ESM evaluation. After an evaluated release's resource
lease is retired, reenablement requires a reload; changing evaluated release bytes
or Runtime generation also requires a reload. The loader refuses reuse of retired
exports. Reloading creates the current resource graph; it does not replay business
commands. A failure before evaluation remains distinct from a business outcome.
Resource acquisition is joined by the connection generation; a late lease is
closed before retirement completes. Failed acquisition can be requested again,
while an attempted ESM evaluation stays window-owned even when it fails.

See the independently installable [composition example](../../../examples/plugins/composition/README.md)
for two-way contribution, collection, selection and actual decoration. The new
`component`, `compose` and `saveFile` fields are required on custom `ComponentContext` hosts;
rebuild those hosts and this SDK together. Existing Runtime storage formats are
unchanged. Packages using exported placement require the current Runtime/host.

## Captured contexts and operations

Components save generated files through `context.saveFile({ filename, mime,
bytes })`, where `bytes` is a `Uint8Array` and `filename` is a suggested basename.
The host captures the exact byte range synchronously, owns the browser download
or native save panel, and joins accepted saves through the captured component
lifetime. A retired context refuses new saves; an accepted native panel remains
owned until its user choice and write settle. Composed components and their Frame
Uses retain that same boundary.

The result is `"requested"` after a browser download request, `"saved"` after a
completed native write, or `"canceled"` after native cancellation. A browser
cannot confirm a disk write. These transfer observations do not change a plugin's
document revision, validation, approval or delivery facts. The producing plugin
owns its exact content and format policy; the host owns only the destination and
transfer. Errors reject the original promise. A component must use this public
collaborator instead of importing application platform modules or creating a
parallel download implementation.

Workspace-scoped components receive `context.workspace`: a frozen public
`WorkspaceRef` plus file-focus path and revision from the Host's existing owners.
They use `context.runtime.workspace(ref)` for canonical workspace operations. The
context has no private store or navigation object. Target or focus replacement
retires the captured context. Calls honor its signal and track boundary. A
component may publish an optional generic material key for a navigation consumer;
the loader projects it without a business-specific branch.

`context.views.open` opens a component of the same installation.
Use `openRelatedMaterial(dependency, installationId, material, target?, origin?)`
for a declared dependency. Its bound release must contribute exactly one
workspace view for that material. The provider and consumer agree on the
opaque target. The provider chooses its own component ID.

The Host chooses the initial location by material. `files`, `worktrees`, `browser`,
`terminal`, `trajectory`, `diff`, `document` and `usage-live` open in
the Dock when available. `diagnostics` and `usage` open in the
main pane by default. A workspace-scoped `files` view can accompany a file
reader. Automatic navigation requires a single eligible file browser.

Within one workspace, a `workspaceChangesAction` keeps its mounted source
control across file-focus revisions so the Host can restore focus when the user
returns from inspection. The action receives a new captured context for each
revision. Workspace views remount for the newly captured file focus.

Client-scoped components receive optional frozen Session/workspace targets and can
render when either is absent. They do not receive file-focus changes; workspace-scoped
components retain their required focus projection. Memory uses this scope to keep user
memory available without a workspace while capturing project targets explicitly.
`WorkspaceContext.focus` is optional for client scope; focus consumers require it.

A `projectView` has client scope. Project Home adds the view when its package
is admitted and supplies the opened Project ID through
`context.views.subscribeTarget`. Views can use their own target syntax for
links to details. The initial Project is the one opened from Project Home.
`context.project` describes the active Session's Project.

A `sessionSummary` has client scope and contributes to the active Session's
Task Overview. It can render nothing when it has no relevant content. Its
optional checkout input is the Runtime's current Git checkout observation.

A `composerStatus` has Session scope and provides supplementary progress above
that Session's composer. While a run awaits a question or approval, the host
withdraws this surface to give the pending decision priority. It mounts again
when the run leaves that state. The host also withdraws it with its
installation and retires the captured context when the displayed Session changes.

Client effects use `registerTextSelectionAction` to offer an action in a
reader's selection menu and command palette, with an optional keyboard
shortcut. The invocation captures the selected text, reader source and
Composer draft. The component determines the reference content, and the Host
applies it to that original draft while the action remains admitted.

A `transcriptRail` has Session scope and receives a `TranscriptRailInput`.
It contains the rendered Session's message identities, text and navigation.
The Host measures the transcript and applies reveal requests to that captured
reader. Turn navigation uses those facts to group turns and present previews.

A `transcriptSearch` has Session scope and receives a `TranscriptSearchInput`.
Search may hold the captured reader's rows rendered for its lifetime, observe
the marked message content and request exact range navigation. It owns search
state, controls and highlights, and releases them when it closes or retires.
It may register its Find command while the captured reader is active.
`literalSource.linesAt(element)` returns the presented logical
lines of a code literal in reading order. An undefined result leaves the element
in ordinary message traversal. Subscribe before reading to receive changes
within the captured scrollport, and unsubscribe on close.
Pass named CSS highlight declarations to `literalSource.styleHighlights`. Its
returned function styles the supplied ranges in the captured source readers.
Pass an empty list to release the styles. The reader's `presentationOf(element)`
identifies assistive-only content and standalone actions that interrupt the text flow.

A `customThemeEditor` has installation scope and appears in Appearance for
the selected Custom theme. It receives the current color pair and defaults,
can preview the effective contrast and requests one atomic palette edit.
The Host checks contrast and saves the accepted colors in its preferences.

A `goalEditor` has Session scope and declares its Goal workflow contribution.
It receives a `GoalEditorInput` only on a Goal authored by that installation,
release and contribution. The component can open its editor from the Host's
Goal summary and submit the objective using the captured Goal incarnation.

File-scoped renderers receive `context.file`, a frozen `CapturedFile` containing
one accepted Runtime read and its workspace, path and bounds. It is recorded data;
navigation does not retarget it. Loading, failure and retirement retain the existing
source inspection. Partial/truncated reads remain in source mode. The Markdown
component is the concrete consumer; its parser is bundled while React/SDK/UI stay shared.

Session-scoped components receive `context.sessionId`, a frozen projection of the
existing navigation owner. They call public Session operations directly. A changed
Session remounts the instance and cancels/joins its old reads; rendering never becomes
an owner of Session or Run transitions. Trajectory is the concrete consumer.
Workspace views also receive the active Session ID when one owns their current
view. The workspace remains the source of file reads. The Diff view uses the
captured Session ID and directory to resume its reading state.

Tool-result components receive `context.toolResult`, a detached frozen
`CapturedToolResult` with the original call/Run IDs, argument/result bytes and recorded
status, bounds and error. Its optional `source` is the Runtime's `RecordedToolSource`.
For an MCP call, `source.ref.server.origin` distinguishes a user server from an
installed server and carries the installation ID only for the latter.
The snapshot contains data, never historical module or replay authority.
The current installed component may format it with ordinary Hooks and shared controls;
generic inspection remains available when a renderer fails or is absent. Navigation
never retargets the captured record.

For an installed Tool, declare a selector such as
`{ "type": "mcpTool", "server": "web", "name": "read_page" }`. The Host
matches the captured installation and the original server and Tool names.
It never matches by the model-visible alias. Only a server declared by the
renderer's own package can supply a match. A `builtInTool` selector takes a
built-in `name` and precedes a `resultShape` selector for that built-in.
An unknown source stays in the generic inspector.

`@flame/component-sdk/recorded-result` provides `RecordedRows` and
`RecordedOutput`. Supply the unchanged source for copying, the presentation
rows and the current locale. The reader owns Find, selection, wrapping and
local expansion. The plugin owns the meaning of the captured fields.
The Web and Tool results packages use these readers independently.

The graphical Host also supplies optional `context.interaction` for an installed
Tool-result component. `source` freezes its original `{ runId, itemId }`.
`submit({ action, payloadJSON })` submits ordinary Agent input to that Run's
Session; the Host resolves the Session at submission time. `action` is descriptive
text, never a Core method or Tool authority. The input contains the source IDs,
action and exact JSON source. This preserves traceability without mutating the
captured result or adding a separate structured transcript record.

The returned `InteractionSubmission` reports `accepted` with the Session, Run and
user Item IDs, `retired` when Runtime reports that the original acceptance retired,
or `unknown` with the original `idempotencyKey` and `recover()`. Acceptance does not
mean the Agent has completed the requested work. Retirement is not a fresh
successful execution. Known refusals reject with their original error. Keep an
unknown result and invoke its recovery; do not replace it with another submit.
Recreated components check the existing command journal before admitting input.
Closing a component prevents new submissions and recovery observations, while an
already dispatched input remains owned by the existing Session/Run lifecycle.
Hosts without this collaborator may still render captured content; authored
components must make its absence explicit before offering submission.

The graphical Host supplies optional `context.openSession(sessionId)` for an
explicit user action on a Runtime Session. It checks the exact Session before
publishing the selection and resolves to `opened`, `missing` or `superseded`.
A later navigation selection or a retired scope withdraws an in-flight open.
The action refuses after the captured component signal ends. Hosts without
Session navigation omit it so the receipt remains readable. Opening selects a
conversation and may retire the source component. For a request returned by
`interrupts.list`, pass `interrupt: { itemId, childRunId }` to reveal that item
in the conversation or its Subagents panel. Use `childRunId: null` for a root
request. This only opens the request for inspection.

The graphical Host also supplies optional `context.views` for a plugin's own
workspace views. `open(componentId, target?, origin?)` opens a view in the
active Session's Dock or in the main pane when no Session is active.
`href(componentId, target?)` returns a link that opens the view on its own,
and `subscribeTarget(listener)` delivers each target the component's own
view is shown with, the current one first. A target is an opaque string the
view's component defines and validates, such as a document and an object in
it; the Host only carries it in the URL and drops it when another view is
shown. Showing a view does not remount it, so a target is a request to locate
something, not the view's state.
An installed view can call `replaceTarget(target)` to keep its current material
address after a direct selection inside the view. This applies to the currently
shown view and preserves the pane and its focus. Passing `null` clears the
address.
When a control opens an inspection, returning to its source view restores
the target that view was showing. The component owns its draft and selection
throughout the visit.

A `workspaceView` also receives optional `context.workspaceFiles` for its
captured workspace. It observes admitted directory pages and working-tree
changes. `useChanges()` and the workspace changes action read the same immutable
Runtime file statuses. Call `refreshChanges()` after an explicit refresh that may
observe external edits before a Runtime notice. It invalidates only the captured
workspace’s full change list. Use `hasNextPage` for continuation. File selection opens the workbench's
raw reader, and native reveal is available when the host owns a local filesystem
connection. The workbench retains file navigation and expanded directories for
the current Session.
`workspaceFiles.open(path, origin, restoreFocus?, line?)` can target a one-based source line.
When present, `context.composer.addImage(file)` submits a user-selected image
to the same captured draft's regular attachment intake. It returns false for a
retired draft. Attachment preparation and model compatibility remain with the host.

`workspaceFiles.openTerminal()` is available on the native host for the
connected local Runtime. It opens the captured working directory and accepts
no path or command from the component.

On a local Desktop connection, `workspaceFiles.openBrowserPreview(element, signal, update)`
mounts a private WebKit page at the given viewport. The Host hides the page
when the viewport is covered or hidden. If positioning fails, the Host closes
the view and reports `{ closed: true, error }` so the component can reopen it.
Close the view explicitly by aborting the signal.
Component retirement also releases the native view. The component gets
navigation state and explicitly requested selections and viewport captures.
The page receives no component context, native bridge or persistent data.

Client, workspace and Session components can receive optional `context.composer`,
a frozen `CapturedComposer` bound to the Composer draft that was current when the
context was captured. `addReference({ label, text })` attaches a reference to
that draft and focuses it, using the same path as quoting a selection. The
component owns what it points at: `label` is the one line people see on the
reference, and `text` is what the model receives, naming the exact object,
version and position so the reference stays valid after the view moves on. The
user can open and remove the reference before sending; once sent, Runtime keeps
it in the user message exactly as attached. It returns false once another
Session's draft has replaced the captured one, and refuses after the component
signal ends. It never sends anything. Hosts without a Composer omit the field;
components fall back to copying the text, for example.

The graphical Host supplies optional `context.captureFocusReturn(origin)` to prepare focus restoration for a dialog opened
from the current editor. The returned action still belongs to that editor and
its captured component lifetime.

Client and workspace components receive `context.project`, the frozen `{ id, name }`
of the active Session's Project, when it has one. A changed Project remounts the
instance. Project-scoped components key their reads and writes on it instead of the
Session's folder; the Host renders a loading state rather than an instance that
could fall back to the folder while that Project's read is pending. Memory is the
concrete consumer.

Contextual Session actions receive `context.sessionTarget`, a frozen `CapturedSession`
projection of the accepted row's ID, title and revision at interaction time. The action
placement is local metadata; offering a menu does not activate code or query a backend.
An opened component submits public Core/installed operations with this inspected target
and retains original mutation handles on unknown acknowledgement. The Trajectory
package's naming form calls canonical `sessions.update`; it owns no special Core action
or private Host form. Later navigation never replaces an open action target.

Every component receives `context.telemetry`, the explicit client-local observation
collaborator. Public row types describe traces, metrics and logs; `read()` returns
a detached snapshot of the current buffer and `clear()` delegates to that buffer's
owner. Both refuse after the component signal ends. Runtime accounting and remote
telemetry are separate facts. Diagnostics is the concrete ordinary component consumer.

`bindOperations` consumes the owner's generated `CAPABILITY_JSON` and
`MethodInputs`/`MethodOutputs`. Its query and command functions enter the ordinary
`plugins.call` endpoint. Runtime admits the exact callable contract and validates
input/output at the owner boundary. Contracts and feature input/output/chunks
cross Core as JSON strings, so JavaScript cannot round their numbers before
admission or receipt recovery. The binding uses the shared exact JSON codec;
generated numeric fields use `JSONNumber` (`number | bigint | ExactNumber`).
Safe ordinary numbers stay ordinary; use bigint for wide integers and
`new ExactNumber("1.0")` to retain another original literal. Render numeric values
with `String(value)` and choose any arithmetic conversion explicitly. Copy exact
values through this codec or preserve their JSON source; `structuredClone` does
not retain an `ExactNumber` prototype.
Known refusals become `OperationFailure`;
unconfirmed transport remains the shared Runtime client's uncertainty. The mapped
command preserves its original idempotency key and explicit retry closure.

`context.track(factory)` reserves work in the component's original Frame Use
before invoking the factory synchronously. The factory receives the owned signal
and must start the operation inside that call. The returned Promise is the
factory's original object, including a command's idempotency key and retry
entrance. Admission failure leaves the factory uncalled. Closing a component
joins all accepted work before its Use exit proof can be submitted.
`bindOperations` applies this rule to queries, commands, streams and recovery;
direct Runtime calls use `context.track((signal) => startOperation(signal))`.

The component captures its inspected resource/revision before submitting a
command. It must not turn response loss into another command identity or render
an unconfirmed change as saved. Closing a component cancels observation; it does
not cancel an independently accepted Runtime Run or replace a business receipt.
The existing client mutation journal retains original command evidence. For a
logical command that must survive client/provider generation changes, use
context.runtime.plugins.command with a stable intent, generated contract/method/input,
a binding preparation callback and an output decoder. Recovery runs before the
callback and retains the original route/key/retention guard. The caller supplies
the original input meaning and exact numeric lexemes; changed input is refused.
Object order and string escape spelling follow Go's admitted JSON identity.
The decoder must validate
the publisher acknowledgement before settlement. Journal routing/fingerprints are
durable; authored input and business results are not copied into it. Low-level
calls and stable-intent commands share that journal and retain routing metadata.
For a recreated component, `bindOperations(...).commands(...methods)` projects
unresolved commands, including streams, for the same installation, release digest,
contribution, method contract and target. Use the Runtime client journal to inspect
retained commands from another release.
Components that associate pending work with an authored action also check the
Runtime handle's `matchesIntent(originalIntent)` through
`context.runtime.plugins.commands()`. A shared binding does not establish
the originating document or action. The predicate reads the existing salted
journal fingerprint without introducing another intent registry.
For a panel that admits one authored command at a time, `bindOperations(...).authoring(name)`
binds one named intent per installation. `submit` returns no attempt while the
original is active or recoverable. `originalCommand()` selects that exact entry
for a recreated panel. `subscribeCommands` and `commandsVersion` keep each live
panel current as an original is claimed, released or settled.
Use a resolved notification to update an editor tied to that exact key after
another view recovers or retires its submission.
When the editor needs the original typed output, register
`observeRecovery(method, key, listener)` with the key returned by `command`.
The observation belongs to the captured binding and supplies the receipt even
when another view recovered it. It ends after confirmed recovery, retirement or
disposal. Release the observer when the direct attempt definitively settles.
`CommandActivity` holds foreground feedback for a component source lifetime.
A recoverable command's handle reads `plugins.getCommand` from Runtime's saved route before
querying the original backend receipt under the same key. It does not reconstruct
input from the current draft, prepare another provider or persist business output.
Unavailable, missing, expired or conflicting evidence stays unresolved. Runtime
refuses route recovery before dispatch admission, so this read cannot initiate work.
`context.runtime.plugins.commands()` exposes the same journal projection
for client management. Stream recovery reads the original final receipt without
replaying chunks. Recoverable entries in both projections expose `retire()` for Runtime-confirmed
never-dispatched work; a failed retirement preserves the original journal and
cannot authorize a replacement command.

The client journal requires method metadata and captured original request
metadata. Recovery keeps that capture even after client defaults change.
Incompatible records fail admission and remain available to their original client.
The original backend receipt owns the business outcome.

Use `buildComponent` from `@flame/component-sdk/build` with the source `input`,
the declared `output` path to a `.js` module and `compiler: rolldown` from the
author toolchain's locked dependency graph. Pass `expectedExports` to check the
declared exports before publishing the module and its graph.
The authored `runtime-profile.json` names the exact modules shared by the host
and installed components. It also owns the browser targets, component export name
and module graph filename and version. The generated TypeScript, JSON and Go
projections are rebuilt together by `make generate`.

The Host compiles the shared UI StyleX declarations and serves their stylesheet.
The component runtime profile versions the shared JavaScript contract. Compatible
updates to the shared stylesheet use the current profile.

Components can import `validateWire` from the shared
`@flame/runtime-client/validation` entry. Their input checks then use the same
generated protocol rules as the running Host.

`buildComponent` applies those browser targets to the author's supplied compiler;
individual callers do not select a different target. The Web Host and Lab consume
the same policy. The pure `@flame/component-sdk/browser-policy` projection supplies
the early Host diagnosis without importing the SDK's application modules. The current floor is Chrome 137 / Safari 26. The Host diagnoses the standard
`Selection.getComposedRanges({ shadowRoots })` contract before evaluation.
Targets govern syntax transformation. The Host verifies runtime capabilities.

The SDK owns shared-module externalization and the prebuilt ESM
format. Authors supply the compiler explicitly. Private dependencies and dynamic imports are
bundled into one entry; PNG imports inline their bytes. A private `?raw` import
captures UTF-8 text as a string in that same entry, without evaluating the source
or creating a runtime module request. Invalid UTF-8 is rejected. This lets an
installed component include a self-contained worker script within its approved
bytes. Frame verifies the captured entry
bytes against the approved digest before evaluating them. `HOST_MODULES` names shared React,
React DOM, JSX runtimes, SDK, Runtime-client, Frame exact JSON and the selected UI
entry points. Pure formatting imports such as `@flame/ui/workspace-labels` and
`@flame/ui/provider-labels` are bundled with the component. Package exports can
grow independently of the shared host contract. The workbench derives its import map from
that same declaration and deduplicates the Runtime-client package. Both
`@flame/runtime-client` and `@frame/sdk/json` therefore use the actual
Host's error constructors and exact-number codec. Source-only tests cannot prove
this identity; component builds and the production ESM linkage check exercise it.
Unresolved imports, including Node built-ins, fail the browser build instead of
becoming undeclared runtime dependencies.
The graphical client must map those imports to its actual shared instances before
evaluating an entry. The workbench emits an import map to its actual shared ESM exports. Core resource
subscriptions own the original component resource lifetime; exact-release asset queries
capture its entry bytes without a second module fetch. The
component signal cancels observation; its explicit track boundary joins SDK calls
through the original approved Use lifetime. Development uses this same format.

The checked Reviews Board is the concrete consumer. It displays current owner
data, submits inspected-revision changes, exposes conflict and uncertainty,
retains the original recovery identity and invokes the installed analyzer query.
The Reviews workspace declaration and actual ESM loader use the same shared
module graph as other components. Source, type, build and actual graphical
qualification retain their own recorded scope; compilation alone does not prove
component or recovery lifetimes.

Core Runtime failures are classified with the shared Runtime-client's
`isErrorType` export or the SDK's identical re-export. Components must use these
host modules rather than bundling another RPC error class;
class identity is part of the Runtime client's typed failure contract. Business
operation refusals use the shared Runtime client's OperationFailure and code/message,
which the SDK exports as the same class.
The same rule applies to `ExactNumber`: host-produced query results and plugin
expressions must use the shared JSON codec, which preserves the original numeric
lexemes. These module mappings apply to graphical components. A backend is a
separate process and bundles its own codec for its JSON wire boundary.
Rebuild components and update their graphical Host together for this shared
module contract. Previously published private bundles do not acquire the Host's
class identity retroactively.

`failureText(error, fallback)` presents a typed Runtime problem by its nonempty
published `detail`, falling back to the RPC message when the detail is absent or
empty. Other errors keep their own message, and unknown thrown values use the
caller's fallback. Error classification and command recovery still use the
original shared error object.

Generated streaming methods publish a distinct chunk schema and final result.
Supply the generated MethodChunks as bindOperations' third type map to use its
stream(intent, method, input, consume, signal) function. The captured target/binding
and original contract are checked before the common client plugins.stream entrance.
Each consume(chunk, signal) may return a Promise; the request waits for it while
nested RPC remains available. The returned Promise resolves only the final output.
Consumers must honor the supplied signal; client closure cancels and joins their
returned Promises alongside the transport reader.
Component tracking and signal bound the same operation; no browser relay is added.
Ordinary query/command bindings still refuse stream metadata before delivery.

The TS stream uses the existing durable intent journal. Missing/invalid terminal,
consumer/decoder failure and client replacement preserve the original identity,
binding and input; restoration reads the original receipt without chunk replay or
current-provider preparation. Raw JSON source and the shared exact codec preserve
numeric evidence; already rounded unsafe JS inputs are refused. Installed
model/dependency lifetimes stay with their captured backend and calling owners.

Streaming query methods use `bound.queryStream(method, input, consume, signal)`.
Their chunks follow the same shared client backpressure and component lifetime as
command streams, but carry no mutation intent or journal reservation. Query failure
is a read failure; it cannot become an unconfirmed command or a private receipt
lookup. Command streams continue through `bound.stream(intent, method, input,
consume, signal)` with their original durable command identity.

`CursorPager` owns navigation for one cursor-paginated query. Subscribe to its
snapshot and call `move` for user navigation. Call `refresh` for invalidation so
the read follows the selected cursor while the view keeps its last accepted page.
Give each captured query its own pager and stop its active read when the view
releases it.
