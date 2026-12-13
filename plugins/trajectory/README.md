# Session investigation

This optional package supplies a public Session trajectory view, a contextual
`sessionAction` component for naming an investigation, and a `clientEffect` for
session import and export commands. The first two declare Session scope; the effect declares client
scope and remains mounted across Session navigation. All share one namespace-local
prebuilt ESM module. The Go backend provides Markdown export and the automatic Session title policy.
The `session-title` contribution proposes a title from the original opening text.
Its scoped grant admits one bounded text exchange with Runtime's utility model.
Runtime owns model selection, usage and the conditional title commit. If the
provider is absent, Sessions can be named explicitly.

The `continuity-compaction` contribution supplies summary instructions for long
Runs. The shipped distribution selects it for `flame.compaction.v1`. Runtime
reads the selected instructions once per required compaction and keeps them for
every part of that operation. It owns the utility model call, protected tail,
capacity checks, and history commit. Strategy providers receive an empty
request. For an existing installation, stage and select the current release,
then select `continuity-compaction` for the role. If required compaction has no
available strategy, it fails with the existing history intact.

When the host is asked for Markdown, it captures one idle Session archive and offers
a per-call callback for bounded ranges of those immutable bytes. Only the captured
renderer can read the grant. The renderer verifies its digest, emits bounded UTF-8
fragments, and confirms the size and digest of its output. The host returns a complete
document after final verification. Disabling the selected renderer withdraws new
Markdown exports. Portable JSON remains available through the core Session API.

Markdown tool sections include the captured call record: original name and source,
Item/Run identity, admitted or rejected input, recorded status, timing, approval,
and failure when present. The complete result follows as literal text or JSON;
there is no preview limit or tool replay. Runtime supplies hydrated plain-text
results and preserves structured business results. When a result also has retained
model-visible text, the renderer joins the existing `ModelOnly` record by Item ID
and shows its original body in a separate evidence section, without replacing the
structured result. This is a read-only projection of the supplied records; the
renderer has no blob reader or recovery policy of its own. Missing or duplicate
model-text bindings refuse the export before any fragment is emitted.
Opaque JSON numbers retain their original literals,
and an explicit `null` result remains distinct from an absent result. Tool data is
enclosed by a code fence longer than any backtick sequence it contains, so result
headings, links, HTML and fences cannot escape into document markup. Encoding
failure refuses the export before any Markdown fragment is emitted. Markdown is a
readable projection; portable JSON remains the restoration format.

The effect registers Markdown, JSON and complete trajectory exports in the actual
command catalog, with ordinary user shortcut overrides. Dispatch captures the
selected Session before reading. The plugin owns command labels, format choice,
suggested filenames, MIME and UTF-8 encoding; canonical `sessions.export` and
`sessions.exportTrajectory` retain Runtime collection, admission and bounds.
JSON keeps exact opaque numeric values and the complete evidence envelope.
Pending reads cannot begin a save after withdrawal. An accepted native file
handoff is joined until it settles; cancellation is an ordinary outcome and a
failed save keeps its original cause. Host file transfer owns the actual destination.
The effect also imports portable JSON through the Host file picker. Runtime
validates the archive, commits its history and retains the original command
receipt. The effect opens the accepted Session and requests a fresh view of its
history. Connection replacement retires the pending picker. Invoking an unconfirmed
import checks its original command. After a component reload, selecting the same
archive in the same Runtime store recovers the retained identity. The picker
supplies the archive contents. Reassign import and export shortcuts to the
installed commands in Shortcuts settings.

The package also contributes `/export <markdown|json> [filename]` and
`/import <path>` to the terminal. The terminal owns the local directory,
publication and import confirmation. The terminal captures the Session before
reading an export and cancels a pending import confirmation when the
contributing release is withdrawn.

The Session row menu offers the action using local admitted metadata. Opening it
captures that row's accepted ID, revision and title as `context.sessionTarget`.
Navigation and refreshed row data cannot replace the open target. The action does
not fetch another revision while constructing its menu or silently overwrite a conflict.

The component owns its form and calls the canonical public `sessions.update` command,
the same Session owner used by `flame session rename`. It submits
an explicit title only, with the inspected revision. Unknown acknowledgement retains
the original mutation handle/key and offers same-command reconciliation; a new edit
is blocked until settlement. Accepted data is shown only from the canonical response.
Close and reopen for another edit or a fresh inspected revision.

While saving, the title stays read-only and focusable and the action says
`Saving title…`. Same-command reconciliation says `Checking original command…`.
Both refuse repeat activation without removing their control from the tab order.
A definitive refusal keeps the exact draft editable and respects later focus;
an unknown outcome keeps the draft read-only until the original command settles.

Disablement withdraws menu registration and ends supported component resources;
closing observation leaves the accepted command and its receipt with Runtime.

The release build compiles the component. Reinstall/select changed package bytes. React, SDK and UI come from
actual shared Host modules; code replacement can require a window reload. No guest
or historical script installation path exists.

The trajectory distinguishes logical model calls from physical provider endpoints.
Endpoints retain request and known response JSON as strings, preserve original
caller/parent/origin, and may belong to a Session without a Run. The Session-only
filter includes them; unknown outcome and failure remain visible. Counts are record
counts, not additive billing totals.

Status tones project recorded severity independently of the attention filter and
counts. An ordinary end (completed, finished) is not repeated on every row; other
settled neutral states, such as canceled, read as quiet summary metadata; running,
waiting, warning and failure states keep a toned badge beside the title. The
recorded state stays searchable by its localized label and visible in Recorded
evidence. Closed approval
decisions use the same localized label in the summary and expanded facts,
independently of execution status. Raw state/decision values remain unchanged in
Recorded evidence and exports. Opaque caller origins, provider/model/Tool
names, IDs and original errors remain literal captured values.

The accepted page number, matching/page record count, tool
call and attention counts share one wrapping status line above the records.
There is no separate loaded-count introduction or duplicate activity heading.
Failed, timed-out and lost Runs are failures; canceled Runs and refused or
canceled tools remain neutral. An incomplete tool call names its cause: a
refused call reads Denied, a canceled one Canceled and an errored one Failed; the
summary does not repeat a denied approval beside Denied. Attention includes
timed-out Runs
and retains incomplete, refused or errored tools without changing their recorded
state.

The visible page summary identifies the last accepted cursor range. Refresh
rereads that page and its captured descendant scope. Newer/Older navigation
updates the summary only after acceptance and moves reading focus there while
the initiating action still owns it. Failed reads retain the accepted page and
leave their action available for retry; later focus choices remain authoritative.
Filters and counts apply to that page, without implying a total page count.
A filtered record restores its expansion and its Recorded evidence state when
shown again. Its raw JSON reader also restores both scroll offsets for the same
accepted record. Closing the evidence or its enclosing record resets the reader
position. Closing the record also resets its evidence disclosure. Page acceptance
keeps expansion only for records still present.
Display-language changes preserve accepted and pending reads, their captured
scope, filters and expanded records. Actual Runtime, tracking function,
cancellation signal or Session replacement retires the previous read. App-owned
failure guidance and the missing-cause fallback follow the current language;
original causes retain their literal line breaks and indentation through the
shared RecordBody.

An empty result offers Clear filters for the active text, type and Run selection.
That local action restores the search field's focus and keeps the accepted page,
cursor and descendant scope without rereading. Local filter and display-language
changes leave failed-read feedback and its accepted-page warning intact. Starting
an explicit read clears that previous feedback while retaining the accepted page.
Empty pages are described as pages rather than implying that the whole Session
has no records.
An explicit Run filter survives page changes and refreshes, including pages
without that Run. Its current selection stays available in the control; an
empty match does not silently widen the scope to All Runs.
The trigger shows the localized creation date and time when that timestamp
uniquely identifies a Run on the accepted page. The menu keeps its full ID
visible and available to typeahead. If two starts display the same time or
the page lacks the Run record, the trigger keeps the literal ID. Filtering
and search always use the recorded identity.

Run summaries retain their full accepted Run ID alongside provider/model, state
and time. Summary metadata groups identities, timestamps and approval decisions
as separate wrapping values; long identities retain complete wrapping text.
Expanded Run facts name that identity once and retain the recorded root, parent
and delegating item relationships.

Message text, non-redacted reasoning and compaction summaries use literal recorded
prose. Expanded records show their identity facts, notices and complete JSON
entry before the body, so long content cannot bury its source or evidence action.
Message content keeps its text, reference and image order; a reference reads as
its label above the text the model received. When a readable body is present,
complete JSON remains available under Recorded evidence; structured records keep
primary JSON evidence. Both projections use the same redacted evidence, preserving
unknown fields while omitting redacted reasoning text.
Recorded-evidence code actions and accepted-copy feedback use the component's
active locale. Shared UI retains the literal reader and wrap preference; changing
an action label does not rewrite the captured evidence.

Recorded message images retain their bounded inline thumbnail and open the
original captured bytes in the shared image reader. Zoom, panning and dismissal
do not change the accepted page, its filters or the recorded message. Closing
returns to the image trigger; hiding the owning view ends that open capture.
A decoder failure shows the recorded image identity with a local unavailable
notice. The original bytes remain under Recorded evidence, the recorded status
does not change, and adjacent images stay independent. A replacement source
gets its own decode result; reading does not retry a completed operation.

Page search matches recorded evidence plus the current locale's readable state
label, Tool approval label and complete approval phrase, such as `Approval: Denied`.
Raw wire values, IDs and other evidence remain searchable; other interface text is
not. The evidence side uses the same redacted evidence as reading. It excludes only
the data bytes of canonical user/agent message image blocks, retaining their metadata.
Ordinary `data` properties in Tool arguments, results and extensions remain
searchable, including nested arrays and image-shaped business values. This local
search projection never changes accepted records or their complete raw evidence;
Run/type selection, page identity and disclosure/focus owners remain unchanged.

Search encodes accepted records with `@frame/sdk/json`'s `stringifyJSON`; raw
evidence uses its shared two-space `prettyJSON` formatter. Opaque Tool arguments
and results retain wide integers, exact decimals, exponent literals and negative
zero as JSON numbers. Neither projection converts them to JavaScript numbers or
quoted strings. The existing Host-shared JSON module owns their encoding and
formatting; rebuild/select the matching package resource with that Host SDK.
