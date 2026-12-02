# Schedules

The backend owns Schedule definitions, revisions, cron cursors, durable Occurrence
claims, pending manual dispatch, captured execution input and firing acceptance.
Runtime alone owns Session, Run and Segment acceptance, execution, recovery and
model/provider configuration. A browser timer or a saved UI draft cannot advance
any scheduling fact. Schedule definitions validate the exact model identity and
retain it as authored. Runtime admits the current installed adapter when accepting
a Run; Schedules does not keep a competing vendor catalog.

The installed stdio process holds an exclusive lease and opens only
`PLUGIN_DATA/schedules.db`. Its local declaration binds `schedules-provider` to
the `schedules` server/export and exact generated consumer contract. Product
composition selects a provider for human Core commands; each enabled background
entry runs its own captured installation independently of that selection and UI.
Source-qualified MCP Tools retain their concrete installation identity. The backend
owns the minute wake-up, bounded scanner and original captured dispatch lifecycle.
It claims due work and rotates pending pages fairly. Failed pending work cannot
starve new due definitions.

The actual Schedules tool adapter invalidates owner reads after an admitted Tool
invocation, including a failed or lost reply. The notice contains no Schedule
facts or competing success. Generic MCP source authorization has no Schedules
type branch. Withdrawal during tool preparation is rechecked before invocation
and emits no dispatch-dependent notice.

Human definition commands and manual Run operations retain their original
installation/release/method/input binding in Runtime before dispatch. Unresolved
commands prevent replacement, configuration and uninstall, even after the host
database is reopened. Disable/re-enable restores that same owner. Redelivery after
dispatch admission queries the original private receipt; absence or unavailability
does not authorize another mutation or a call to a replacement provider. The
backend atomically stores successes and known refusals, rolling back refused
mutations. Runtime's routing evidence contains no competing business outcome.
The private receipt contains `business_input_json`, the original admitted JSON, and `reply`,
the typed value/refusal envelope. Fingerprints derive from original JSON rather
than decoded DTOs. The shared command format permits a pending admission with
no final reply and stores no invocation metadata; Schedules' database-only operations still commit their reply in
the mutation transaction. Former call-context input, completed-only, digest-only and bare-result databases are refused
without mutation; retain the old directory separately and use a fresh directory
for this breaking change.

The optional public Tool-result query projects original create, update, delete and
manual Run Tool receipts inside this backend, using the same normal output/failure codecs. Core
never decodes a private Schedule record. The query matches the original Tool name,
logical identity and admitted input digest; edits and deletion do not rewrite its
historical output. Unsupported Tool reads remain absent evidence. No replay or
additional persisted output representation is introduced.

Before dispatch, the backend persists the exact instructions, title, workspace,
model selection, stable Session/Run identities and original calling-owner
invocation (origin, parent and concrete target). Captured work survives edits
and deletion. Fresh and resumed dispatch pass the committed manual request or
cron occurrence directly to Runtime, including its original Project. Manual dispatch
enters this durable queue before Runtime is called, so a lost reply or canceled caller
can be reconciled by the next dispatch. Pending scans return this original
evidence; a scanner cannot replace a human or model trigger with a new automatic
origin. The backend restores each captured invocation in its activation callback;
Runtime validates original human/model evidence against already dispatched routing
and the authenticated Actor. A new automatic trigger belongs only to this installation.

The schedule ID and due time in Unix milliseconds identify each cron occurrence.
Runtime receives that pair as the event version. The occurrence retains
`invocation_json` and the definition owns the next cron time. Each manual firing
owns its Run ID as the row key and retains the original command, Session, firing time and
execution input in `captured_request_json`. Both paths mark that firing accepted
and advance the surviving definition in one transaction. Concurrent acknowledgements
of the same firing advance the definition once. SQL guards protect the captured
caller evidence. A database with an earlier firing schema requires a
fresh Schedules directory. Keep the original directory separately.

When Runtime refuses a cron opening because its captured workspace is
unavailable, the backend retains that occurrence and refusal, then releases the
next occurrence to use the current definition. A lost or unknown admission
continues to reconcile the original request and identity.

Runtime rechecks installation authority inside the atomic Session/Run opening and
records acceptance in the same transaction. Its receipt names the accepted Run;
it is retained even after that Session or Run is deleted. Backend acceptance then
settles the private pending entry and updates a surviving definition once. A lost
acknowledgement redelivers the same identity and receives the existing acceptance,
including after terminal execution or Runtime restart. Selecting a new release
can reconcile captured work only through its original available current contract;
former incompatible routes are not converted or retargeted.

`contractgen/` is the original Go publisher of the Schedules contract. Handwritten
DTOs and schema hooks live in `internal/wire`; `internal/contract` binds the
published `contracts/contract.generated.go` descriptor for server registration
and query consumers. Its generated canonical capability, Schema, method references
and TypeScript data maps live under `io.github.tangerg.flame/contracts` in this
package. Run `make generate` from the repository root to update the original
publisher before package and client projections. An exported author uses local
`go generate` to refresh those projections from the published descriptor; relocating
its implementation types does not define another contract. The package builder
copies this namespace into the compiled package. Do not hand-edit generated
artifacts or duplicate schemas.
The backend publishes the named `schedules` capability. Runtime validates the
complete contract and declared export, including runNow, and captures the
contribution/export and complete capability for original command recovery. Public
installed operation entrances retain that same original business owner.

The backend executable connects through the public `ConnectCallback` and ordinary
Runtime Client. `runs.start.newSession` carries the captured Session/Run identities;
`runs.getAcceptance` checks that same original request before submission or
reconciliation. Dispatch carries the namespace verified when the backend binds its
private database. Runtime atomically refuses a different replay store. A retired
acceptance still proves the original opening. Core
observation detachment does not cancel an accepted Run. Each admission owns a
child observation context and releases it on return, including invalid or lost
acknowledgements, while retaining the original request for acceptance recovery.
The backend completes
pending work and its dispatch reply in one private transaction, with Runtime I/O
outside that transaction. A pending dispatch may reconcile again; a completed
receipt never invokes Runtime again.

Callback references travel as ephemeral MCP metadata, outside business input,
fingerprints and saved pending work. The actual managed connection establishes
the installed actor and its release/source authority. The private database binds
to one Runtime store namespace before capturing work and refuses another store.
Manual and cron captures reference that binding in SQLite. Runtime discovery
failure leaves a new manual command uncaptured. Use a fresh Schedules data
directory for the binding constraint and retain any previous directory separately. The host's former automation
receipt table and special opening API are removed in the same cutover.

Disable and uninstall withdraw new Run admission and stop the process.
Already accepted Runs continue under Runtime. Pending private work and command
receipts remain in the installation directory. Reenable and restart resume that
same owner; uninstall does not delete data. Definition disable stops future cron
claims, while captured dispatch remains pending. There is no host Schedule store,
legacy worker or fallback to a built-in tool.

An admitted scheduling Tool dispatch and an unconfirmed human command invalidate
human reads even when the reply fails. The notice carries no facts; the next query reads the backend owner.

Use [the local build workflow](../README.md). Backend source lives in
[`backend`](backend) in the independent first-party Go module. Verify from `plugins` with the workspace
enabled: `go test ./...`, `go vet ./...`, and `go build ./...`.

## Model management

The installed tools expose `list_schedules`, `create_schedule`, `update_schedule`,
`delete_schedule` and `run_schedule`. List/create/update return the current domain
revision. Updates require that observed `expected_revision` and enter the same
Coordinator/Domain edit as typed operations. Omitted fields are retained; explicit
empty title/workspace or `enabled: false` are real patches. Pausing stops future
cron claims without deleting identity or rewriting captured/accepted work. A
changed or deleted definition returns a revision conflict before the edit resolves
its workspace or applies its fields. The caller must read again and review a new edit.

Deletion requires the inspected ID and revision. The component command is
`flame.schedules/delete.v3` and the model supplies `expected_revision`. A changed
or removed definition requires fresh review. The transaction stores the deleted
ID and revision in its reply, so replay settles the original deletion.

Metadata edits retain `NextRunAt` and `LastRunAt`, including an already-due
occurrence. Only a changed cron or time zone while enabled, or a
disable/re-enable transition, recomputes the scheduling cursor. A disabled cron edit retains its zero cursor.
Every accepted edit, including an empty or same-value patch, advances the revision
once under the same compare-and-swap contract; a stale scanner must reread without
losing the original due occurrence.

Every schedule stores the IANA time zone its cron is read in, so `0 9 * * *`
fires at nine in that zone whatever the host later becomes. The workbench sends
the person's browser zone; `create_schedule` without `time_zone` uses the
host's zone and fails when the host cannot name one. A `CRON_TZ=` prefix is
refused because the zone is its own field.

`run_schedule` takes the same `id` input as the public manual operation; use the
exact `schedule_id` from a list result. It returns accepted `sessionId`/`runId`,
which do not claim execution has completed. Creation, edits, deletion and manual
Runs retain original raw inputs and private receipts. Outcome queries do not
reissue mutations or read a later definition to reconstruct a historical result.

The private manual capture retains the qualified command ID for the Tool receipt
and the original caller invocation for Runtime attribution. Restart resumes that
command and its captured execution, including after definition deletion.

Runtime retains the installed model caller's original routing evidence before
tool dispatch. A lost Core opening acknowledgement can therefore be reconciled
after restart and deletion of the requesting Session, without changing the
captured caller or replaying a confirmed opening.

## Public manual operation

`flame.schedules/runNow.v2` owns the complete manual use case. It captures the
current definition and original invocation with its pending command in one private
transaction, then invokes the existing Runtime Run admission outside that transaction.
Private acceptance and the original outcome reply commit together. Host human
commands and pending-manual recovery invoke this same operation; the separate
prepareManual export and host prepare-then-dispatch workflow are removed.

Session/Run identifiers derive from the admitted installation target and original
command identity, so recovery locates the retained private capture without another
route or mapping store. Edits/deletion cannot replace captured input. Success and
classified business refusal retain their private replies. Missing acknowledgement
remains uncertainty; receipt absence cannot originate another command or Run.

The Schedules capability identity changes; rebuild its generated contracts and
installed backend together. The current backend protocol and stored business formats are
unchanged by this operation cutover. The ordinary bound component and declared background contribution use
this public operation; no host prepare-then-dispatch path remains.

## Bound editing component

The client-scoped public component binds its own schedules-provider contribution
and generated capability. Reads use actual Rows/NextCursor/private Snapshot shapes;
NextRunAt is the existing enabled projection, not a separate flag. Add/edit/toggle/
delete and manual Run commands use the same private owner. Edits preserve the captured
revision, and model choices query each configured Provider through the public Runtime
catalog; no empty Provider stands for an aggregate model catalog. Same-key retry is
retained after unknown acknowledgement; new commands are blocked until reconciliation.

An accepted manual Run keeps the generated operation's structured Session/Run
reference as transient component feedback. Catalog reads and failures do not
replace that receipt. A graphical Host with public Session navigation offers
Open conversation on the receipt; only explicit activation selects its Session.
Unknown outcomes offer original-command reconciliation until it returns the
accepted reference. Starting another task clears the former feedback. Acceptance
does not imply execution completed. The action opens the Session using its normal
Host lifetime; it does not add a Run inspector or preserve another Session's
component-local filters across that switch.

Manual Run feedback uses one named, programmatically focused region through
progress, uncertainty, acceptance and refusal. A user-started Run transfers focus
from its retiring menu into that region, revealing it when the source row was
scrolled. Tab reaches the accepted Session action or original-command recovery.
The same node retains native focus during settlement; later user focus elsewhere
is preserved. Read refreshes do not originate that focus transition.

Each configured Provider's model catalog is read independently. Named failures
remain visible while successful catalogs stay selectable; a failed refresh retains
that Provider's last accepted catalog for the same Runtime, tracking function and
component signal. Language-only context replacement preserves that source, its
catalogs and any pending read without querying Providers or models. Replacing a
source collaborator retires the old read and catalog. A refresh never replaces a
saved selection. Missing and deprecated selections retain
their exact Provider/Model as labeled items until the user chooses another model.
Refresh model choices names its wait and keeps keyboard focus through a read using
the shared pending control; settlement retains the draft, selection and later focus.
Its read failure follows that same control in one named action group, so the
dialog body reveals the result beside a still-focused Refresh above the
persistent footer; focus that moved elsewhere is left alone.

A catalog row names the schedule by its title with a two-line excerpt of its
instructions; the full instructions read first under Schedule details.

Add/edit is a bounded dialog with scrolling field groups and persistent task
identity, Cancel and Save. Title and instructions lead directly into timing and
execution fields; their visible labels carry the hierarchy without an introductory
caption or a duplicate Task section. Editing retains the captured revision.
Deletion is a separate named alert dialog and initially
focuses Cancel. The catalog remains mounted beneath either task. Explicit
cancellation, the close action and unhandled Escape return to the captured opener;
if a canonical refresh removed or disabled it, the retained page search is the fallback and
keeps its query. Accepted deletion returns directly to search because its record
will disappear; accepted edits likewise return to search while the record refresh
keeps its actions disabled. New-task Add/Templates remain available during a
catalog read and regain focus on creation or cancellation. A later refresh never steals that focus. Nested model
choices consume their own Escape first.

Command progress, rejection and original-outcome reconciliation render in the
active task's persistent action zone, so scrolling the fields cannot hide the
outcome or its next action. Pending or uncertain commands disable dismissal and new submission;
they retain the exact draft and original command rather than treating cancellation
as a business rollback. A focused Save stays focusable and inert while its command
is pending or uncertain; an incomplete idle draft keeps Save natively disabled.
Original-command reconciliation moves focus from its retiring action to the
existing command status region, in dialogs as for manual Runs, only while focus
remains within that region or on the unclaimed document body. The region keeps
focus through a known refusal; later user focus is preserved. A rejected save
keeps the draft editable unless the existing revision-conflict rule retires it. The existing command owner alone
settles acceptance and refreshes the catalog.

Templates live in src/templates.ts as authoring content copied into a new draft.
The generic Domain/loader/Protocol owns no Schedule template or closed view kind.
The component consumes existing schedule notices and cancels/joins its I/O on
retirement. A background invalidation refreshes the cursor the user selected,
including during navigation. Failed pagination keeps the accepted page visible
and Refresh retries the selected cursor. Previous and Next
retain their keyboard position through reads using the shared pending control;
page bounds stay focusable and inert, while commands keep their native disablement.
An accepted explicit page transition focuses the existing catalog summary only
while its originating control or the unclaimed document body still owns focus.
Initial and background reads, Refresh, failures and retired reads do not move focus;
later focus choices are preserved. A paginated accepted summary names its current
page from the accepted cursor history, followed by that page's enabled/disabled
counts. Single-page summaries keep their existing wording. Shared-client recovery
and backend background activation are covered separately from excluded graphical
window-reload interaction.

An empty later page describes only that page and retains Previous. It does not
claim the catalog has no saved schedules or offer first-use creation guidance:
the live keyset cursor can outlast older records while earlier pages still exist.

Changing the page's search or status filter reveals the beginning of its results;
clearing either or both uses that same local action. An unchanged filter,
refresh, details disclosure and editor return retain the current reading
position. This presentation action issues no read or command.

Catalog loading, failed reads and accepted empty pages remain distinct. Only an
accepted page supplies records, counts or an empty result; it stays visible while
another read is pending or fails. A filtered empty result on a nonempty accepted
page offers Clear filters, which resets the local search and status and returns
focus to that same search field without reading or issuing a command. It remains
available during reads and after read failure; genuinely empty or unavailable
pages retain their distinct states. Read failures name Refresh as the recovery
action and claim retained data only when a page was accepted. Read and live
failures pair that complete localized status/recovery summary with a separate
literal publisher explanation, preserving its punctuation and line breaks rather
than interpolating it into the sentence. Refresh preserves
its keyboard position during reads while blocking repeated activation; unresolved
commands retain their independent native disablement.

## Declared background activation

The schedules-provider contribution declares background activation independently of
provider selection or an open component. Its setup uses the public activation callback
and verifies the attached Runtime against retained namespace evidence without writing
private state. Backend teardown joins that connection before closing SQLite.

Setup returns a provisional ActivationResource without scanning or changing business
facts. Runtime calls the public Activate handshake after setup succeeds; repeated
activation cannot start another loop. Disable/replacement/shutdown cancel and join the
backend's loop and callback connection; accepted Runs remain owned by Runtime.

The former host scan driver, Bootstrap worker/join and public scan/dispatch exports
are deleted. A pending manual entry resumes its existing private command and exact
original JSON, then commits private acceptance and the original runNow receipt in
one transaction. Recovery never rereads an edited/deleted definition or creates a
new command. Cron acceptance uses the existing private occurrence owner. The backend
publishes an authenticated contribution notice through `plugins.notifyChange`.
Current readers receive `plugins.dataChanged` and reread the backend's stored state.

Core .19 uses this generic plugin-data topic for command dispatch/recovery,
authenticated background notices and installed Tool calls. No first-party contract
match chooses a business topic, and no Schedule record IDs or results enter the
event. The ordinary component subscribes under its captured lifetime and refreshes
its bound owner; installation lifecycle remains plugins.changed. Private mutation
notices still follow actual commits. Rebuild current Go/TS/ESM consumers together;
the retired schedules.changed topic has no alias or double publication.
No second scheduler, receipt store or compatibility reader exists. Backend restart,
withdrawal and non-selected-entry activation use the same declared lifecycle.

The publisher's go:generate contract command emits canonical capability JSON, TS
and the typed Go projection the backend implements. Published fields are camelCase
under `v2`. The CLI reads schedules through the declared terminal view, which freezes
the selected binding and enters the same public installed list operation as the
ordinary component. CLI mutations use the public installed operations and original
receipt recovery; the former Core Schedule facades are removed without aliases.

## Feature boundary

Management commands decide their new Schedule under Frame's read-only lease and
return the exact state with its persistence operation. The original transaction
applies that decision and stores its receipt atomically. Preparation cannot write,
and write failures cannot become business refusals. The transport publishes only
after the private commit; the application maintains no parallel `OnChange` flag
or Core invalidation record.

Schedule identity parsing, the `sch_` namespace and occurrence framing belong to
this backend. Core no longer exports a Schedule identity type or Go/TS prefix;
external consumers obtain business identities from the published feature contract.
The opaque values and stored private format are unchanged.

Schedules accept five cron fields and a separate IANA time zone. Empty expressions,
descriptors and duration-based intervals return `invalid_cron` on create and edit. A malformed Project ID
returns `invalid_project`. The original command key replays either refusal.
