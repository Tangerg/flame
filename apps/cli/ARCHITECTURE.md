# Flame CLI architecture

The CLI connects to a running Runtime over HTTP. The same Session can be
observed by a command, the terminal or an editor. Closing any of those
observers must leave an accepted Run intact. See the [user guide](README.md)
for flags, shortcuts and recovery commands.

## Entry points

[Process composition](main.go) selects one endpoint, owns signals and client cleanup,
and supplies the [Runtime connection](runtime_owner.go) and
[Workbench](workbench.go). The [local runtime module](../../packages/local-runtime)
resolves the product root and local connection defaults.

| Surface | Responsibility |
| --- | --- |
| [Cobra commands](internal/delivery/cmd) | Parse command input, select output and exit status, and keep diagnostics separate from machine-readable stdout. |
| [Terminal](internal/delivery/terminal) | Route input to the visible target, edit drafts, review decisions and present the current conversation. |
| [Agent Client Protocol](internal/delivery/acp) | Translate editor sessions, turns, permissions and cancellation over stdio. |
| [Runtime binding](internal/adapter/runtimebinding) | Negotiate capabilities, translate protocol values and failures, and own HTTP and stream lifetimes. |

Application workflows declare the Runtime capabilities they use. Domain types
own local decisions such as queue order and which stream event a conversation
can accept. Use public protocol types directly when they already express the
needed value. Keep Cobra, Viper and Oolong at their delivery or adapter edges.

## From draft to accepted command

1. [Authoring](internal/domain/authoring) holds text and attachment references.
   The local resolver reads files under the CLI's local directory. A Runtime
   workspace path can refer to a different machine.
2. [Workbench](internal/application/workbench) persists drafts, queues, prompt
   history and pending commands for the endpoint and store namespace. A queued
   prompt can still refer to a path. A staged command retains the exact
   payload, attachments and command identity for delivery.
3. [Mutation policy](internal/application/mutation) checks replay eligibility.
   The [opening workflow](internal/application/agent/run/opening.go) submits
   `runs.start` or `runs.respond`, and the
   [steer workflow](internal/application/agent/run/steering.go) `runs.steer`.
   Each goes on until the Runtime has decided. A receipt can outlive its
   result.
4. A [steer](internal/delivery/terminal/steering.go) is accepted before the
   model reads it. The terminal shows it until a snapshot or `inputs.get`
   settles its delivery. What the Run did not read becomes the next prompt, or
   returns to its writer after a stop.

A connection failure says nothing about whether a command committed.
[Acceptance](internal/application/agent/run/acceptance.go) asks `commands.get`
in the original scope and sends the same command again only while the Runtime
has no record of it. A fresh key could submit the same work twice, so work goes
back to its writer only after a refusal or after `commands.retire` has closed
the original key.
See the [Runtime receipt contract](../../runtime/README.md#run-commands-and-strict-request-identity).

## Reattaching to a Run

[Recovery](internal/application/agent/run/recovery.go) follows a Session
snapshot and its committed changes through `sessions.watch`. Apply each
batch with `SessionView.Apply` before projecting a new boundary. Check
the original Session and root. Read the full transcript when a bounded
window cannot establish the boundary. Reconnect with a fresh baseline.
Execution can continue while observation is disconnected.

[Conversation](internal/domain/conversation) retains the accepted view
and member identities. Completed Items replace previews by identity.
Each open Request retains its own Run. Submit the required set to the
root. The [stream follower](internal/delivery/terminal/run_stream_recovery.go)
discards work from a retired observation when the user switches Sessions.

The connection opens one Workbench for its endpoint and discovered store.
The terminal and scripted commands share its reservations. The Workbench
owns the original identity and replay guard. Runtime alone decides whether
a command was accepted. A changed precondition may trigger lookup of the
original and cannot authorize a changed request under that key.

## Terminal interaction

- [Session lifecycle](internal/delivery/terminal/session_lifecycle.go) owns the
  attached Session. The session picker and dashboard share the selected
  session preview. Only attaching changes the active Session.
  [Away sessions](internal/delivery/terminal/away_sessions.go) are the ones
  this terminal has left or given work. Runtime's catalog says which of them
  ask the user for something. The dashboard can observe other Sessions and
  submit to their queues. [Background dispatch](internal/delivery/terminal/agent_dispatch.go)
  advances queues that the user wrote to from the dashboard or left behind a
  Run. Runtime waits for the previous execution to release its Session. If a
  competing Run wins admission, the dashboard observes that Run before
  dispatching again. Other refusals keep the prompt for review.
- A queue goes on once after each Run that completed, or when the user asks.
  [Queue progress](internal/delivery/terminal/application_state.go) holds both
  facts and moves with the queue between the attached Session and background
  dispatch. Everything else that tries to send the next prompt only retries.
- Oolong owns editor elements, completion tokens, undo, reading anchors and
  transcript selection. The [composer](internal/delivery/terminal/composer.go)
  translates edits to authoring values. A completion belongs to its original
  input and target. The same scoped actions drive key handling and help.
  During [history recall](internal/delivery/terminal/prompt_history.go),
  the history cursor retains the original editor for autosave and return.
  Each preview uses a separate editor. Editing or submitting the preview
  commits it without mixing undo histories.
  Workbench session drafts and stashes store the selection anchor and caret
  as logical lines and UTF-8 byte offsets within each line, including inline
  labels. At a shared soft-wrap offset, `preferRowEnd` keeps the caret on the
  earlier row when there is space for it. A missing flag uses the next row.
  A missing position means the end of the prompt. Earlier clients reject
  stores containing unknown `selection` or `preferRowEnd` fields.
  Session activation saves position changes but transfers only edited content
  when typing continues during navigation. A detached Oolong editor retains
  undo and redo for the same draft in this process. Restarting, merging
  different drafts or restoring a stash starts a new undo history.
  History search also supports inserting just the selected text. It
  checks the original Oolong edit target before replacing the selection.
  [Paste summaries](internal/delivery/terminal/prompt_paste.go) project
  the editor's committed replacement range. The draft, clipboard and
  undo history always use the underlying content.
  Reading a conversation projects a multiline draft into one row without
  scrolling the editor. Clicking the preview checks the displayed edit
  target before restoring focus. Each draft keeps the dimensions of its
  last full editor frame. On resize, the shell uses Oolong's caret layout
  and scroll controller to keep a previously visible caret in view without
  starting a new undo group or overriding a manual scroll.
  [Inline suggestions](internal/delivery/terminal/prompt_suggestion.go)
  are painted from the attached transcript. Accepting a visible suffix
  checks the prompt origin and caret again before one editor transaction.
  [Runtime binding](internal/adapter/runtimebinding/content.go) extracts
  reusable prose from the original user input blocks, excluding references,
  images and CLI text file blocks. The transcript retains the complete input
  for reading, copying and search.
- The [reader](internal/delivery/terminal/reader_surface.go) follows the
  displayed transcript entry across refreshes by Runtime origin. Rendered
  text and Markdown read the same accepted stream update. Oolong owns
  layout, logical selection endpoints, search matches and scrolling.
  The transcript paints before the header and composer so the pinned
  prompt and remaining row count come from the same visible window.
  Opening the reader preserves the selected entry without scrolling the
  conversation. If a different entry arrives during reading, Oolong keeps
  the current page across appends and snapshot replacements.
  Centered readers keep search and pointer targets in that column.
  The rendered assistant view labels top-level `<language> render` fences
  as interactive blocks. Markdown source and machine output retain the
  complete answer.
  Oolong accepts navigation while a scan is pending and keeps a revealed
  match in view on resize until the reader scrolls away. The composer
  border shows the current occurrence without replacing the Run status.
  Navigation selects the matching entry. Ending search releases temporary folds.
  The [search bar](internal/delivery/terminal/find_bar.go)
  shares a layer with its opener so typed input and bracketed pastes
  reach the same editor even before the first paint. An Oolong focus
  bookmark returns focus to the opener. Opening a pending review still
  requires a displayed target.
  Cancel restores the previous Oolong reading state, mapped through any
  intervening transcript or reader replacements. Readers for the
  attached conversation and its retained shells can quote into that session's draft.
  Log output and command details retain separate Oolong reading states
  across view changes. Each state refers to logical sections, so the
  hidden view can receive new output without keeping a second transcript.
  While output is visible, new log deliveries replace the body of the same
  Oolong block. This preserves its scroll position even when multiple
  deliveries arrive before the next frame. Only the streaming replies of
  subagents and tool output default to a short tail. Other replies start
  expanded.
  The active status and live link use the same transcript entry. Runtime
  snapshots supply the active duration and take precedence during recovery
  and cancellation.
  The status link checks the displayed Run and live entry again
  before opening that entry independently of the transcript cursor.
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
  displayed form after checking the field identity and revision.
  The [decision field](internal/delivery/terminal/approval_choices.go)
  reveals the selection on resize. The wheel scrolls without selecting.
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
