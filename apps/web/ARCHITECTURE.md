# Flame graphical client architecture

Browser and [Wails](../desktop/README.md) run one React client.
[main.tsx](src/main.tsx) constructs the host, connection, navigation and feature
instances. [Built-in plugins](src/app/builtinPlugins.ts) and React providers
receive those same instances. A pane can unmount while its command, draft or
installed component still has work to finish.

## Where to change behavior

| Question | Start here |
| --- | --- |
| Which server receives the operation? | [Connection](src/features/connection/adapters/runtimeConnection.ts) checks the endpoint, credential, capabilities and store identity. |
| What did a Session commit? | [Agent](src/features/agent/adapters/agent.ts) owns the client projection, command bindings, interrupt coordination and stream lifetimes. |
| What is the user writing? | [Composer](src/features/composer/adapters/composerStatePorts.ts) captures the draft, ordered attachments, editor selection and delivery intent. |
| Which material is visible? | [Navigation](src/lib/navigation.ts) defines the URL. [Workspace](src/features/workspace/adapters/workspace.ts) manages tabs, readers, inspections and local actions. |
| What can an installed component do? | [Installed plugins](src/features/plugins/installedPlugins.ts) bind the [Component SDK](../../sdk/typescript/component/README.md) to a release and a live connection. |
| How does it look? | [Web design](DESIGN.md) describes product interactions. [Shared UI](../../packages/ui/README.md) supplies controls and [icons](../../packages/icons/README.md) supply drawings. |

Cross-feature code imports the owner's `public/` surface. Pass a narrow capability
to commands and expose the same instance through hooks. Keep deterministic
decisions in the domain and I/O in adapters. The shell composes product surfaces.
The [extension host](src/extensions/) handles registration, lifetime and
lookup independently of the shell.

Source points down, and a type or a re-export counts like any other import. From
the top the folders are `app`, `pages`, `features`, `extensions`, then `ui` and
`platform`, then `lib` and `foundation`. Inside a feature what draws is at the
top, with the files that put the feature together. Below it stand `adapters` and
`presentation`, then `application`, then `domain`. When `application` needs an
effect, it declares what it needs and the feature's own composition hands it in.
A file in `public/` offers either what a feature knows or what it draws, so that
code below the UI of another one can use the first without the second.
An outside library with a model of its own is known to the folder that adapts
it: Pierre and Shiki to `lib`, Wails to `platform`, Lexical to the composer.

A mark on an element has one owner as well. The file that sets a `data-`
attribute exports what to spread on the element and a function for each question
about the page, as [`excerpt.ts`](src/ui/atoms/excerpt.ts) does. Nobody else
looks for the attribute, and no file exports a selector. What shared components
draw is asked of [their library](../../packages/ui/README.md).

A size that several files have to agree on is a token in a `.stylex.ts` file of
its owner, such as the room between a conversation and the composer in
[`shell.stylex.ts`](src/ui/agent/shell.stylex.ts). Nobody writes the name of the
variable behind it, nor one of the theme, which is read through the
[tokens](../../packages/ui/src/tokens.stylex.ts) of the library. A class given to
a shared component places it and leaves its look alone.
[`check-source-boundaries.mjs`](../../tooling/check-source-boundaries.mjs)
refuses what breaks these rules.

## Connection and resource lifetime

[ClientRenderer](src/app/renderer.ts) starts the host and owns window observation,
the React root and teardown. Closing a window or replacing a module retires
pending startup too. A late bootstrap result cannot mount over a new renderer.

[Runtime services](src/features/connection/public/services.ts) keep the process
a window shows apart from its connection to it. A lost connection leaves that
process in place: views keep their last answer, reads pause and commands wait
until it answers again. Another process replaces what belongs to the first.
A read is current only from the first `runtime.watch` acknowledgement of its
connection, and that acknowledgement also releases the paused reads.
[Workspace events](src/features/workspace/events.ts) carry the changes of every
[observed catalog](src/extensions/catalogs.ts), whichever client wrote them, to
the reads that follow it. A command receipt can select the created resource or
settle its own action. Refetching the catalog from that receipt would cancel
reads already started by the observation.
On a new connection, invalidate the old reads before releasing the new ones.
The [connection](src/features/connection/adapters/runtimeConnection.ts) keeps
one [stream socket](../../sdk/typescript/client/README.md) for the window and
its components. Replacing the process or credential retires the client and
socket together, even when the URL stays the same.

Capture a client once per logical read, including every page. A feed reconnect
can continue the same command against its original store. Selecting a target
withdraws the previous scope until discovery verifies the new one. Each check
uses a fresh client constrained by any saved store. A different store at the
same host URL retires the old scope without rebinding existing readers. A late
reply can settle its original request without publishing into the new view.
Credential failures go to Connection for sign-in and Session recovery.

Native file actions require the Runtime bootstrapped by the desktop host.
[Browser capabilities](src/platform/browserHost.ts) use downloads and browser
permissions. Keep IPC, launch credentials and local paths behind the host.

The Session card names the active root and the last settled root. A copied
turn keeps its result in history without raising a new notification. The Web
client records the last ordinal seen or hidden in each Session, scoped to
the Runtime store. Rollback preserves earlier ordinals. New Runs and restored
archives receive fresh ordinals.

## From draft to committed history

1. Capture the editor, Session and model choice before asynchronous work.
   Changing focus or opening another Session cannot redirect a submission.
   Composer detaches the submitted draft before opening a Session. The pending
   input and later edits move to that Session together. Agent sends only the
   captured input. Acknowledgement consumes it. Refusal restores it ahead of
   any later edits. Replacing an unsent draft, including its
   references, requires confirmation.
2. The [Runtime client](../../sdk/typescript/client/README.md) owns request
   identity, receipt lookup and retry. Web supplies [journal storage](src/features/connection/adapters/runtimeMutationJournalStorage.ts).
   Start, Respond and Steer may retain sensitive input, images and approvals.
   Check unresolved commands on reconnect. Retry only the original request
   within its scope and deadline. A new conversation is a [draft](src/features/agent/adapters/sessionDraft.ts)
   and exists only in the client. Its first message stands on the page at once.
   Behind the draft it [creates the Session](src/features/agent/application/session/openDraft.ts),
   observes it and moves the input into it, so the message goes the way of
   every other one and keeps its row when the page turns to the Session. A
   Session left over by a lost reply has no work and appears in no list.
3. A Session change can arrive before the admission. The
   [Session binding](src/features/agent/adapters/agentSessionBinding.ts) holds
   the one view of a mounted Session. `sessions.watch` and earlier history
   pages extend it, and the page is drawn from it without another read. A watch
   can carry the preceding Run without any of its messages. Follow the Item
   cursor through the last turn and any earlier turns already shown, then
   merge the pages with the live view. Observe changes while those pages
   are in flight. A history reset or a refused stale page ends that watch,
   including its outstanding reads. Waiters for the first usable view follow
   the replacement history. Only referenced content is fetched,
   once for each record. Commit metadata,
   details and action conditions together. Match receipts and local message
   rows within the admitted history. Restoring the same Run and Item IDs
   cannot carry those associations over. Bind forks to the history and version on the
   selected Session. Confirm the displayed preview. Rollback keeps the original
   history even while it waits for a turn to stop. Report a failed refresh
   separately from the command result.
4. [Session projection](src/features/agent/application/session/sessionSnapshot.ts)
   joins each input to its committed user Item by ID. A Start that appears in
   the watch before its receipt keeps its row by matching the command key digest.
   Paging and another window's messages leave pending rows alone. Delivery and model
   observation come from Runtime. A pending input can be visible before an
   Item exists. A steer can settle as `notApplied` without entering history.
   Read its actual reason from the input record. A rollback command stays
   recoverable until the composer receives its restored text and attachments.
   The recovered draft owns each file's bytes for both download and resubmission.
   Discard the expiring Runtime reference. Files with the same bytes still keep
   their own names, labels and media types.
   The saved delivery marker prevents a second insertion after reopening.
   A text preview and the committed assistant Item share a transcript row
   identity. The preview ID tracks byte delivery only. The committed view
   replaces the temporary blocks without dropping focus in a live answer.
5. Keep an approval at its tool Item. Review the Request proposal. Preview
   changes to arguments or remembered rules and send the full answer set
   with its condition to `runs.respond`. Stop sends the observed Run's cancel
   condition. Reconnect to the same store with the original command and key.
   Keep the button held until the bound Session shows the Run stopping or finished.
   Resolve the original receipt even if the Run has already ended.
   A successful receipt never restarts that read. Only the recorded outcome
   establishes how the Run ended.

The [HTTP suite](tests/integration/runtime-http/) exercises lost responses,
rewrites, interruption and recovery against disposable Runtime processes.

## Rendering

The React Compiler [compiles](../../sdk/typescript/build/README.md#react-components)
the app, the shared UI and the components of plugins, so what a component computes
is kept until something that it reads has changed. Leave that work to it and
repair the rest where it begins. Measure before and after.

- Cache nothing by hand to save work. A `useMemo` or `useCallback` that stays
  keeps an identity: for an effect that depends on it, for an instance that
  outlives a render, or for a library that compares it.
- Make each row of a list a component of its own, whose props are plain values or
  records that keep their identity. The elements of a `map` are all new
  whenever its list changes.
- Keep state beside what draws it. Hand out state and commands in two contexts, so
  that a control which only acts is not drawn along with every change.
- Pass what changes with every word as a prop. When the value of a context changes,
  React searches everything below it for readers, finished paragraphs as well.
- Read what changes in place in an effect or through `useSyncExternalStore`.
  While rendering, a method is asked once for each object.

An answer that is being written would draw the conversation again with every
word if its text went through the state above it. Its block holds a
[`LiveText`](src/lib/liveText.ts) instead, and only the part that shows the words
listens to it. The [Markdown reader](src/features/chat/message/ui/markdown/readMarkdown.tsx)
keeps what is finished, whole blocks as well as the items and rows of one that
goes on, and parses the open end alone. Code is
[read in a worker](src/lib/highlight/syntax.ts), which goes on from the last line
that was complete, so it has its colors while it is written. The last words of a
long answer must take no more time than its first ones.

Half of a link or a formula is not yet what it will be. The
[stops](src/features/chat/message/ui/markdown/markdownStops.ts) name the places
where an unfinished text may end for a moment, so nothing that a reader has seen
turns into something else. The [reveal](src/ui/atoms/stream-reveal.ts) only keeps
the pace between them.

The [shared UI](../../packages/ui/README.md#add-a-component) has the rules for
styles, measurements and motion.

## Navigation and persistence

The URL selects the Session, main view, Dock location and Settings pane.
An incoming link carries its own target. A Session switch recalls the Dock as
it was left, closed or on its last tab. The Dock fills the workspace when the
main view names the Dock's own tab. Opening another material in the main pane
preserves the Dock's return address. Closing a tab removes its address.

[Dock state](src/features/workspace/adapters/contextDockStore.ts) belongs to one
Runtime store. The active Session owns its readers. A draft owns its own until
its Session takes them over. Switching away saves a snapshot with fresh read
identities, so a late page cannot change a reopened file. Pinned files keep
their own tabs. Ordinary opens reuse one preview. Reload restores paths, lines,
modes, pins and material addresses. Page windows and scroll positions stay in
memory. A folder visit has its own temporary reader outside the Session.

## Queries and extensions

- Register each read with its feature. There it names the
  [catalogs it follows](src/extensions/dataProvider.ts) and which parameters a
  change affects, so no feature knows the reads of another.
  [Shared queries](src/extensions/dataQuery.ts) alone decide under which key an
  answer is kept, and fetch current state from Runtime after a change. Include
  the source in the cache identity and retire reads with their provider. Follow
  SDK pagination for complete lists.
- Plugin settings and view registration share one read per catalog change.
  Taking a plugin out of the window affects only local presentation. A plugin
  dialog keeps the installation version that the person reviewed. Only its own
  command receipts advance the steps of that task. A concurrent change
  requires a new review.
- Register resources with the Dougong lifetime as they are acquired. A package
  attempt owns its views, themes and event iterator together. Join the old
  installation before starting another. All work of a contribution scope ends
  with the `AbortSignal` of its lifetime. `scope.track` returns the original
  promise, which the lifetime joins, and can combine a query's cancellation
  without withdrawing the scope. Report unresolved cleanup and keep the
  affected host quarantined until release is confirmed.
- Resolve installed views and renderers through the captured release and
  recorded tool source. An unknown tool uses the generic inspector. A matching
  name alone grants no built-in action or installed capability.
- Markdown dispatches explicitly marked fences from assistant text through
  the [assistant block extension](src/features/chat/public/assistantBlocks.ts).
  Preview and history use the same origin and source offsets. Each installed
  renderer owns its parser, local state and interaction policy. The transcript
  retains the original text for replay, selection and fallback.
- A native component mount owns its delegate connection. Replacing the input
  context retires that context's operations, including old interaction permissions.
  A reply can settle while the connection opens. The same mount receives the
  latest input without acquiring a second grant.
- Keep [plugin storage](src/extensions/storage.ts) scoped to the encoded
  namespace. A parent plugin cannot read or clear a child's keys.
  Component retirement joins outstanding work and flushes release evidence
  even when a cleanup fails.

See [Web verification](README.md#verify) for the production gate and the
[Lab](lab/README.md) for interaction review.
