# Flame CLI architecture

The CLI connects to a running Runtime over HTTP. The same Session can be
observed by a command, the terminal or an editor. Closing any of those
observers must leave an accepted Run intact. See the [user guide](README.md)
for flags, shortcuts and recovery commands.

## Entry points

[Process composition](main.go) selects one endpoint, owns signals and client cleanup,
and supplies the [Runtime connection and Workbench](runtime_owner.go).
The [local runtime module](../../packages/local-runtime)
resolves the product root and local connection defaults.

| Surface                                            | Responsibility                                                                                                  |
| -------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| [Cobra commands](internal/delivery/cmd)            | Parse command input, select output and exit status, and keep diagnostics separate from machine-readable stdout. |
| [Terminal](internal/delivery/terminal)             | Route input to the visible target, edit drafts, review decisions and present the current conversation.          |
| [Reading](internal/delivery/reading)               | Lay out documents, prose, code and the page that shows them while they grow, on Oolong alone.                   |
| [Controls](internal/delivery/control)              | Present dialogs, pickers, forms, decision sheets, notices and key hints in one look.                            |
| [Agent Client Protocol](internal/delivery/acp)     | Translate editor sessions, turns, permissions and cancellation over stdio.                                      |
| [Runtime binding](internal/adapter/runtimebinding) | Negotiate capabilities, translate protocol values and failures, and own HTTP and stream lifetimes.              |

Application workflows declare the Runtime capabilities they use. Domain types
own local decisions such as queue order and how to present a tool result.
Use public protocol types directly when they already express the needed value.
Keep Cobra, Viper and Oolong at their delivery or adapter edges.
Terminal presentation is layered: Oolong supplies general widgets, the reading
and control parts build what Flame needs on them, and the terminal decides what
to show. Controls use reading, and neither imports anything else of Flame, so
every screen gets one style and a change stays in one place. `tooling/check-boundaries.mjs` keeps this direction.

## From draft to accepted command

1. [Authoring](internal/domain/authoring) holds text and attachment references.
   The local resolver reads files under the CLI's local directory. A Runtime
   workspace path can refer to a different machine.
2. [Workbench](internal/application/workbench) keeps what a user has written or
   decided in a terminal: drafts, stashes, prompt history, queues and answers,
   and the start, steer or rollback that a session has sent. A prompt has one
   identity from the queue to its Run. A waiting prompt can still refer to a
   path. Each upload reads the local file once. Reconnecting retries only
   the interrupted transfer with those bytes. A file restored by rollback
   already has an input reference and digest. Capture uses them directly,
   preserving the image description. The same references stay with the
   prompt across attempts. A steer that missed its Run joins the
   queue as the original prompt, with its files and launch overrides. Each
   Start records the target and command for that attempt. Returning to the
   draft or editing the prompt gives the author the original paths again.
   Writes commit in order. The terminal can still read the last committed
   state while a draft saves. A successful write publishes all changes together.
   Session activation commits the initial draft. The composer keeps editing
   during one [autosave](internal/delivery/terminal/draft_persistence.go) at a time.
   Sending, stashing, switching sessions and closing wait for that write
   before committing the visible draft or consuming it.
3. [Journal](internal/application/journal) records every other command before it
   is sent, and only until its end is known.
4. [Delivery](internal/application/mutation/delivery.go) is the one way to send
   a command and to find out how it ended. The
   [Run commands](internal/application/agent/run/commands.go), a
   [rollback](internal/application/agent/session/rollback.go) and each
   [write of the journal](internal/application/journal/submit.go) go through it.
5. The [workbench](internal/application/workbench/steers.go) keeps steering
   instructions in submission order. A receipt names the user Item. The
   [terminal](internal/delivery/terminal/steering.go) uses `sessions.watch`
   and the loaded history to determine delivery. Only an input outside the
   view needs `inputs.get`. A watch update or an earlier page can settle
   it while the lookup is in flight. This lookup holds the next Run, but
   the user can leave the Session. Navigation cancels the lookup and
   the source Session resolves the instruction from its own history.
   A refusal can arrive before the watch reports a stop. Keep the refusal
   until the original Run decides whether its missed instructions go to
   the draft or the queue. If its history or Run is gone, leave the refused
   input with the writer. Settle each Run's unread instructions together,
   even across visits. A failed local commit holds the queue while the
   workbench retries the write. It does not repeat the Runtime command.

A connection failure says nothing about whether a command took effect. Delivery
asks `commands.get` in the original scope. It sends the same request again only
under its original key, while the Runtime has no record of it and still promises
to keep one. A fresh key could submit the same work twice, so work goes back to
its writer only after a refusal or after `commands.retire` has closed the
original key. An error that leaves the end open carries `ErrOutcomeUnknown`.
Every other error is the end of the command.
See the [Runtime receipt contract](../../runtime/README.md#run-commands-and-strict-request-identity).

The journal knows a change by its subject. The next change of the same subject
first settles an earlier one without an answer. It takes over that result only
when both requests are equal. A command that creates something is known by its
whole request, without the versions this was decided on. A request can hold a
secret, which even a digest would make testable offline, so only the process
that sent it can compare it. A record that cannot be removed does not change how
its command ended. The process warns when it exits, and a later one that meets
the record asks for the end again.

An MCP server can already list a pending sign-in when the reply to
its start was lost. The connection settles any unanswered start for
that server through the command ledger before following the listed
attempt. The next sign-in after completion can then start afresh.

[Local state](internal/adapter/localstate) has a folder for each endpoint and
Runtime store. One terminal at a time holds `terminal/state.db`. All `flame`
processes and editors share `commands/state.db`. A database of another schema is
refused with the folder to move away.

## Reattaching to a Run

The SDK checks the Session and history of each Item, Run and request.
The [Runtime binding](internal/adapter/runtimebinding/snapshot.go) resolves
message content and the workspace before delivering a change. Each reader
applies that change to its [view](internal/domain/conversation/view.go) with
the SDK's `SessionView.Apply`. Review forms use the resulting Items.
[Recovery](internal/application/agent/run/recovery.go) opens a new watch
after a disconnect. Execution can continue while observation is disconnected.

Command output and ACP prompts follow the Session history and root from the
Start admission, including after a lost reply. Check that history on every
watch opening. A stop targets the same admission. The binding passes the root
to `sessions.watch` and continues its cursor through `items.list` for the
rest of that turn. All renderers read the same Run tree, with requests only
while it is active and the Session plan only while it is the latest turn.

The [terminal](internal/delivery/terminal/session_watch.go) opens the selected
Session with `sessions.watch` and keeps that watch through idle periods,
reviews and new Runs. A catalog notification refreshes lists and previews.
The attached conversation advances only through its watch and earlier pages.
Its catalog preview uses that same view. A different Session has its own
preview. A dashboard review keeps the view that supplied its requests, even
when the catalog moves to a different row.

Stop uses the Run and cancel condition from the displayed view. A command by
ID or an opening receipt that precedes the first watch update needs a Run
lookup. Check the journal first so a lost reply still resolves the original
command even after the Run has ended. The terminal stops waiting when the
view leaves that Run, even if a new watch starts on its successor.
The dashboard tracks outstanding stops by Run so a slow reply cannot
block the next Run in the same Session or release its queue.

When a prompt reaches the front of its queue, capture the history and Start
condition from that view. A background queue takes them from the same read
that released the prompt. A history rewrite invalidates this destination.
Timeline pages, rollback choices and forks use the history key from the
displayed Session or Run. An open timeline keeps its search and selected
Run as the watch updates that history. Both the shortcut and its hint read
current Run admission, which can change when a late receipt arrives without
a new snapshot. Capture the fork destination from the same view.
Only a standalone fork by ID looks up its source, after checking for an
unanswered command.

Create, update, fork and import return the Session from the command receipt.
Its identity and title describe what committed even if opening it fails or
a later edit has already arrived. During navigation the source watch keeps
showing changes until the new Session and its draft have opened. A prompt
that comes due during navigation stays with its original Session, whether
the user leaves or stays. If the source disappears or its history or
workspace changes, the terminal waits for navigation to finish before
replacing it. Script commands that print the current Session read its
metadata separately after the write.

Show the outgoing prompt as soon as its turn comes. The watch stays live
during attachment uploads and can publish the Run before the Start reply
arrives. Match the prompt by `openingKeyDigest` and replace its echo with the
recorded message. The user can answer a request or stop the displayed Run
while Start is still in flight. Keep the prompt in the workbench until its
receipt arrives. If the Run has already ended, resume the queue from its
outcome.

The terminal keeps local state such as an outgoing prompt that has no Run
yet, a cleared screen and the reading position. Completed Items replace
previews by identity. Each open Request retains its own Run. An approval
preview belongs to the form that requested it. Closing the form cancels
the read, and a dashboard preview cannot block another Session's queue.
Submit the required set to the root. Pending answers belong to that set. When
the watch replaces or closes it, retire the local answers and stop waiting
for the reply. Only the recorded resolutions identify who answered.
After a command or lookup has a result, a failed workbench write retries
only that write. The result stays with its queue, including in background
dispatch. Once saved, check the queue even if the watch already showed
the Run finish.

Runtime alone decides whether a command was accepted. Look up a Start that
an earlier visit left without an answer. The lookup stays with that Session
even while the user works elsewhere. Its next prompt waits for the result
while the watch continues to show the Run. If Runtime has no record of the
Start, retire its key and requeue the prompt because the Session may have
moved on. Answers of an earlier visit open again in their forms and never go
out by themselves.

When a Session disappears, withdraw an upload and settle unanswered Starts
and steering instructions by their original keys before opening a
replacement. Only input that Runtime did not accept can return to the empty
editor. If the user has already written a draft, keep the input in history.

## Terminal interaction

- [Session lifecycle](internal/delivery/terminal/session_lifecycle.go) owns the
  attached Session. The session picker and dashboard share the selected
  session preview. Only attaching changes the active Session.
  [Away sessions](internal/delivery/terminal/away_sessions.go) are the ones
  this terminal has left or given work. A `sessions` catalog notification
  refreshes the affected Session card independently of its workspace and
  other Sessions. The prompt and dashboard count a pending decision or
  an idle Session with a paused queue as waiting.
  The dashboard can observe other Sessions and submit to their queues.
  [Background dispatch](internal/delivery/terminal/agent_dispatch.go)
  advances queues that the user wrote to from the dashboard or left behind a
  Run. A steering command follows its Session across visits. Background
  dispatch settles the same instructions against its view before taking
  the next prompt. Only the original Session's draft can receive an
  instruction from a canceled Run.
  Runtime waits for the previous execution to release its Session. If a
  competing Run wins admission, the dashboard observes that Run before
  dispatching again. Other refusals keep the prompt for review.
- [Pickers](internal/delivery/control/picker.go) use the rows drawn by
  Oolong in the current frame to display the visible range and the actions
  available on the selected row. An action resolves its target with
  `PresentedCurrent` against the frame the user saw. Scrolling a list
  leaves the selection unchanged except in the shortcut guides, where
  Oolong follows the selected hint across scrolling and resizing. On a
  shorter dashboard the list reveals the agent that was in view before
  resizing. A selection scrolled out of view stays off screen. The
  [session preview](internal/delivery/terminal/session_preview.go) reserves
  a row for each pending request in review order before adding tool details.
- A queue goes on once after each Run that completed, or when the user asks.
  [Queue progress](internal/delivery/terminal/application_state.go) holds both
  facts and moves with the queue between the attached Session and background
  dispatch. Everything else that tries to send the next prompt only retries.
- Oolong owns editor elements, completion tokens, undo, reading anchors and
  transcript selection. The [composer](internal/delivery/terminal/composer.go)
  translates edits to authoring values. A completion belongs to its original
  input and target. Both composers handle a selection before a completion
  or submission, including steering and sending from the dashboard. The
  same scoped actions drive key handling and help. Dashboard shortcuts
  open a separate picker so searching and accepting a hint cannot activate
  a session or replace a draft.
  During [history recall](internal/delivery/terminal/prompt_history.go),
  the history cursor retains the original editor for autosave and return.
  Each preview uses a separate editor. Editing or submitting the preview
  commits it without mixing undo histories.
  While adjacent prompts are clickable, the composer measures the original
  draft for its height. The preview editor owns its own scroll position
  and scroll range. Both history and completion lists stop above the active
  Run controls so opening a list leaves those controls available.
  Drafts and stashes store the selection anchor and caret
  as logical lines and UTF-8 byte offsets within each line, counting full
  inline file names. The composer translates both endpoints at save and
  restore so shortening a label never changes a stored position. The
  attachment itself remains the value of the Oolong element.
  At a shared soft-wrap offset, `preferRowEnd` keeps the caret on the
  earlier row when there is space for it.
  A missing position means the end of the prompt.
  Session activation saves position changes but transfers only edited content
  when typing continues during navigation. Settle unread instructions after
  the switch or its cancellation so an automatic return cannot travel with
  edits to a different Session. A detached Oolong editor retains
  undo and redo for the same draft in this process. Restarting, merging
  different drafts or restoring a stash starts a new undo history.
  History search also supports inserting just the selected text. It
  checks the original Oolong edit target before replacing the selection.
  [Paste summaries](internal/delivery/terminal/prompt_paste.go) project
  the editor's committed replacement range. The draft, clipboard and
  undo history always use the underlying content.
  Reading a conversation projects any draft into one row without scrolling
  the editor. Even when the draft fits on one line, clicking the preview
  checks the displayed edit target and restores focus without moving the
  caret or changing the selection. The shell caps the editor's height so
  its natural row count still covers the full draft. Only a visible editor
  with overflow takes the wheel. Its marker uses the same Oolong scroll
  controller and fits in the padding, keeping the text width stable as
  the draft grows. Each [editor view](internal/delivery/control/editor.go)
  keeps the revision and geometry of its last full editor frame. The
  shell and dashboard measure the available rows before painting. On
  resize or when a warning takes space, the editor uses Oolong's caret
  layout to preserve a reading position within the same revision or
  reveal the caret after a new edit.
  A command that needs the original draft controls when to consume it.
  `/attach <path>` checks the file, model capabilities and draft limits
  before replacing the command. A rejection stays with that version of
  the draft. Background notices keep their own reading time. The composer
  briefly confirms a copy or cleared search beside the reading position.
  If a query occupies that border or the editor has no border, the
  confirmation can use spare cells between the Run state and its controls.
  The composer checks a stop reminder against the Run it described on each paint.
  Above the shell, the [key hints](internal/delivery/control/hints.go) of the
  layer in front give way to a reminder to repeat a key.
  Clearing a draft can still be acknowledged after that Run ends, even
  if a queued prompt has already started a new one.
  [Inline suggestions](internal/delivery/terminal/prompt_suggestion.go)
  are painted from the attached transcript. Accepting a visible suffix
  checks the prompt origin and caret again before one editor transaction.
  [Runtime binding](internal/adapter/runtimebinding/content.go) extracts
  reusable prose from the original user input blocks, excluding references,
  images and CLI text file blocks. The transcript retains the complete input
  for reading, copying and search.
- [Scrolling up](internal/delivery/terminal/session_history.go) reveals
  completed entries outside the live window before requesting older Items.
  Each page extends the current SDK view, so changes received during the read
  take precedence. The terminal keeps the reading position and live previews.
  A replacement watch cancels outstanding page reads and retires previews.
  Keep loaded pages from the same history only when the new page reaches
  the previous settled root and there were no unresolved effects. Open tools
  can appear beside a page even when there is a gap in the conversation.
- The [reader](internal/delivery/terminal/reader_surface.go) follows the
  displayed transcript entry across refreshes by Runtime origin. Rendered
  text and Markdown read the same accepted stream update. Oolong owns
  layout, logical selection endpoints, search matches and scrolling.
  A [tool heading](internal/delivery/terminal/tool_block.go) uses the same
  rows for drawing and text selection. Its measured height separates clicks
  on the fold from clicks on the output. Search and whole-entry copies
  wrap shortened lines without changing the disclosure state.
  The [reading page](internal/delivery/reading/page.go) decides
  before each frame how many rows the conversation fills. Oolong keeps the
  scroll position. The page draws the transcript in fewer rows than the
  window has and leaves the rest free, so the end of a short turn can stand
  above the bottom. While the reader follows the end, rows that fold on their
  own leave their space free instead of pulling the text down. A fold that the
  reader closes brings earlier rows back if it would leave the window empty.
  A streamed reply takes the view along until its start reaches the upper
  third. Every scroll command goes through the page, because only it knows
  about the free rows.
  The transcript paints before the header and composer so the pinned
  prompt and remaining row count come from the same visible window.
  Opening the reader preserves the selected entry without scrolling the
  conversation. If a different entry arrives during reading, Oolong keeps
  the current page across appends and snapshot replacements.
  Centered readers keep search and pointer targets in that column.
  In the full reply, each top-level Markdown block has its own Oolong
  text coordinates. Rewrapping a table can change its projected text
  without invalidating a selection or a match in the next code block.
  A block that names what follows it, such as a Markdown heading or the title of
  a changed file, says so itself. The reader [steps between them](internal/delivery/terminal/reader_headings.go)
  and keeps no second outline.
  The conversation and reader show the same [document](internal/delivery/reading/markdown.go).
  A [table](internal/delivery/reading/tables.go) that is wider than the page
  takes its cells from a layout without wraps and fits the columns itself, at
  any depth. For submitted prompts and
  [CJK prose](internal/delivery/reading/prose.go), Unicode line breaks
  are candidates at Oolong cluster boundaries. The resulting rows carry
  the text and spacing for both drawing and selection. Within lists and
  quotations the original document still draws the margin on each line
  and the full width of code blocks. This keeps markers out of copied
  text. A stream can reuse complete sections within Oolong's shared row
  prefix at the same width.
  Oolong is given a [projection of the source](internal/delivery/reading/source.go):
  formulas and emphasis in the forms that it reads, a label for a top-level
  `<language> render` fence, and in a live reply only the marks, table rows,
  formulas and code blocks that are certain. Finished lines are projected
  once. A final update releases any remaining literal text even when no more
  bytes arrive. The source reader and machine output retain the complete
  answer. A [diagram](internal/delivery/reading/diagram.go) or
  [equation](internal/delivery/reading/equation.go) draws itself for each
  width and falls back to its source where it does not fit.
  Oolong accepts navigation while a scan is pending and keeps a revealed
  match in view on resize until the reader scrolls away. During a rescan
  the previous count and visible highlights can be painted together for
  the same request. The view checks the marked cells against the new text
  and uses Oolong's text ranges to remap soft wraps. Only Oolong's search
  results can move the cursor or select an entry. The composer
  border shows the current occurrence without replacing the Run status.
  Navigation selects the matching entry. Ending search releases temporary folds.
  The [search bar](internal/delivery/terminal/find_bar.go)
  shares a layer with its opener so typed input and bracketed pastes
  reach the same editor even before the first paint. An Oolong focus
  bookmark returns focus to the opener. With little room the bar puts the
  count in its heading so the controls stay put as the query changes.
  The reader reserves its close key and kept match beside the review
  shortcut. Opening a pending review still requires a displayed target.
  Cancel restores the previous Oolong reading state, mapped through any
  intervening transcript or reader replacements. The bookmark records
  whether the match was visible before the preview so a rescan can keep
  either the match or the page the reader scrolled to in view.
  Readers for the attached conversation and its retained shells can quote
  into that session's draft even while a request is waiting. The reader
  offers the quote action only when it has a destination. A successful
  copy uses the existing line above the footer for a brief confirmation,
  so the selected text stays in the viewport. Warnings take precedence.
  Log output and command details retain separate Oolong reading states
  across view changes. Each state refers to logical sections, so the
  hidden view can receive new output without keeping a second transcript.
  While output is visible, new log deliveries replace the body of the same
  Oolong block. This preserves its scroll position even when multiple
  deliveries arrive before the next frame. Only the streaming replies of
  subagents and tool output default to a short tail. Other replies start
  expanded.
  The active status and live link use the same transcript entry. Runtime
  snapshots supply settled active time and take precedence during recovery
  and cancellation. Only an observed transition can start a live clock.
  Each frame reads that clock directly, even before the first animation tick.
  Replacing the view within that segment preserves its original time base.
  The status link checks the displayed Run and live entry again
  before opening that entry independently of the transcript cursor.
  The transcript reports how many rows extend past the viewport or
  remain empty in the current frame. The composer uses the overflow
  for the distance back to the end. While earlier text is in view, the
  status row identifies the latest Run and omits its duration and cost
  until the end is visible. With room to spare, the shell places
  the completed status row under the reply using the same geometry for
  display and pointer input. This keeps the transcript viewport stable.
- [Tool presentation](internal/delivery/terminal/tool_presentation.go) uses
  built-in request and result types for inline summaries. Edit previews
  show requested snippets without reading the workspace. The shell preview
  uses Runtime's reviewed target. The full reader keeps the original
  arguments separately and reports the request interval from creation to
  settlement, including any approval wait. A `tool_rejected` problem can carry
  feedback in the output field. It cannot supply a command log or file
  contents. Pending approval indicators come from the attached
  conversation's requests keyed by Run and Item.
- [Shell output](internal/delivery/terminal/shell_output.go) uses Oolong's
  incremental scanner and decoder to render progress in logical rows.
  The committed result replaces the tool preview. When it carries a shell
  handle, the [reader](internal/delivery/terminal/shell_logs.go) follows
  the original log from byte zero through the [Runtime binding](internal/adapter/runtimebinding/session_shells.go).
  The binding checks the shell ID and page boundaries. The reader owns
  observation across Run settlement until dismissal or session change.
  The [shell list](internal/delivery/terminal/shell_catalog.go) and reader
  share stop and release confirmations. They use the command from the serving
  Runtime and address the captured session and shell ID. Runtime owns the process
  and its log.
- [Approval controls](internal/delivery/terminal/approval_policy.go) display
  the Runtime default and the effective mode of the attached Session. They
  read both on subscription, resync, session changes and approval changes.
  Only Runtime can enter or exit Plan or persist a default or rule. The
  approval form holds the choice, feedback and argument override until
  submission. The heading shortcut selects a one-time answer through the
  displayed form after checking the field identity and revision. The
  [decision sheet](internal/delivery/control/sheet.go) binds
  its clickable hints to the displayed form and the revisions of its
  controls, including the editor for feedback or a custom answer. The
  primary action keeps the decision it would submit in view. The return
  key takes priority over secondary hints and gains a caption in spare space.
  The [decision field](internal/delivery/terminal/approval_choices.go)
  reveals the selection on resize. The wheel scrolls without selecting.
  Narrow forms place the same editor below the list and use the bottom
  border for a remembered scope or the question viewport's line range.
  A custom choice wraps there when its text outgrows the inline field.
  The form budgets rows for the question, choices and answer. The Oolong
  editor owns the text, selection and undo history across both layouts.
  Reflow uses the last displayed editor geometry after panel padding is
  settled. Pasted line breaks still become spaces in a choice.
  Preview scrolling and restoring the original arguments leave the request
  open. A remembered decision or argument edit requires a Runtime preview.
  Preview errors return to the submitting form. Only its current submission
  can open or accept a confirmation. A rule deletion uses the version seen
  during review.
- [Interrupt forms](internal/delivery/terminal/interrupt_prompts.go) open
  automatically at an empty prompt following the latest output. Drafts,
  transcript navigation and dialogs keep keyboard focus when a request
  arrives. The composer, reader and search bar bind the review shortcut
  to the displayed item and dialog. The existing editor retains its selection
  and undo history. Oolong restores focus when the form pauses. Form
  submission checks the current field before the questionnaire advances.
  The review accepts an answer and advances to the next interrupt in one
  operation. A closed form leaves its entries with the
  [review](internal/delivery/terminal/interrupt_review.go). The attached
  Session and the dashboard share one review per waiting Session, so a request
  opens again with those entries as long as Runtime still waits for it.
  Request details use a separate reader to preserve the original
  search, scroll position and live output subscription.
- The [turn navigator](internal/delivery/terminal/turns.go) projects retained
  user entries. A click resolves the displayed Runtime origin against the
  current transcript because a refresh can reuse local block IDs.
  The queue and status panels bind actions to the presented Session and
  queue entry or Run. A stale click cannot target the next Run.
- [Dictation](internal/adapter/dictation) controls local recording and recognition.
  The [voice dialog](internal/delivery/terminal/voice.go) applies a successful
  result to its captured editor. Cancellation or failure leaves the draft intact.

## Extension authority

[Local packages](internal/adapter/sideload) run trusted executables on the CLI
machine. [Extensions](internal/application/extensions) own their command
contracts and lifetime. Installed Runtime packages execute on the server and
retain their own command receipts. The terminal can list both sources. Their
trust decisions, filesystems and execution permissions stay separate. See
[Runtime plugin commands](README.md#runtime-plugin-commands).

## Verification

Use the [CLI checks](README.md#verify). The [process fixtures](internal/runtimefixture)
start a packaged Runtime with private roots and a loopback provider. For a
delivery failure, inspect the original command and resulting Session through
the Runtime binding. For terminal input, resize and restoration, drive the
[standalone binary through a PTY](terminal_pty_test.go) and check the resulting
interaction and terminal modes. To target a newly displayed review, use
[Oolong's acknowledged repaint and pointer capture](internal/delivery/terminal/shortcut_integration_test.go)
with the same Runtime. A PTY can read the last byte of a frame before the
terminal event loop has committed its hit map.
