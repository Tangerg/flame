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
   Start or Resume and validates the returned stream. If the acknowledgement
   is uncertain, query the original acceptance. A receipt lookup remains
   possible after the delivery window closes.
4. [Steer](internal/application/agent/run/steering.go) retains the reserved user
   Item ID. The matching committed Item proves application at a model boundary.
   Until then the accepted instruction can still be pending.

A connection failure says nothing about whether a command committed. Preserve
unconfirmed work for recovery. A fresh key could submit the same work twice.
See the [Runtime receipt contract](../../runtime/README.md#run-commands-and-strict-request-identity).

## Reattaching to a Run

[Recovery](internal/application/agent/run/recovery.go) reads the Session and
locates its active root. For a running root, subscribe with a snapshot. Verify
the Session, Run and Segment before consuming that snapshot and its successor
events together. The earlier Session read may already be stale. A waiting
Session exposes its pending decisions without an active stream.

[Conversation](internal/domain/conversation) retains the accepted cursor and
member identities. Completed Items replace previews by identity. A child
starting while another is streaming must not displace that child's pending
output. Interrupts retain their member Runs, while Resume addresses the root.
The [stream follower](internal/delivery/terminal/run_stream_recovery.go)
discards work from a retired observation when the user switches Sessions.

## Terminal interaction

- [Session lifecycle](internal/delivery/terminal/session_lifecycle.go) owns the
  attached Session. The session picker and dashboard share the selected
  session preview. Only attaching changes the active Session.
  The dashboard can observe other Sessions and submit to
  their queues. [Background dispatch](internal/delivery/terminal/agent_dispatch.go)
  advances queues submitted in this terminal. Runtime waits for a closing
  Segment to release its Session. If a competing Run wins admission, the
  dashboard observes that Run before dispatching again. Other refusals keep
  the prompt for review, as do saved queues from earlier visits.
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
  A refused steer returns any missing files to the original editor even
  during a history preview. Each returned file is an undoable insertion.
  History search also supports inserting just the selected text. It
  checks the original Oolong edit target before replacing the selection.
  [Paste summaries](internal/delivery/terminal/prompt_paste.go) project
  the editor's committed replacement range. The draft, clipboard and
  undo history always use the underlying content.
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
  layout, logical selection endpoints, search matches and scrolling. The
  terminal checks the layout of the last accepted scan before reporting
  results. It queues navigation during reflow and tracks which folds to
  release when search ends. The [search bar](internal/delivery/terminal/find_bar.go)
  shares a layer with its opener so typed input and bracketed pastes
  reach the same editor even before the first paint. An Oolong focus
  bookmark returns focus to the opener. Opening a pending review still
  requires a displayed target.
  Cancel restores the previous Oolong reading state, mapped through any
  intervening transcript or reader replacements. On resize or restore,
  the terminal asks Oolong to reveal a previously visible match unless
  the reader was following the tail or had scrolled away. Readers for the
  attached conversation and its retained shells can quote into that session's draft.
  Log output and command details retain separate Oolong reading states
  across view changes. Each state refers to logical sections, so the
  hidden view can receive new output without keeping a second transcript.
  While output is visible, new log deliveries replace the body of the same
  Oolong block. This preserves its scroll position even when multiple
  deliveries arrive before the next frame. The streaming preview clips
  rendered rows. It leaves the source available for search and the reader.
  The status link checks the displayed Run, Segment and live entry again
  before opening that entry independently of the transcript cursor.
- [Tool presentation](internal/delivery/terminal/tool_presentation.go) uses
  built-in request and result types for inline summaries. Edit previews
  show requested snippets without reading the workspace. The full reader
  retains the recorded payload. A `tool_rejected` problem can carry
  feedback in the output field. It cannot supply a command log or file
  contents. Pending approval indicators come from the attached
  conversation's interrupts keyed by Run and Item.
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
  Preview scrolling and restoring the original arguments leave
  the interrupt open. A rule deletion carries the decision seen during review.
- [Interrupt forms](internal/delivery/terminal/interrupt_prompts.go) open
  automatically at an empty prompt following the latest output. Drafts,
  transcript navigation and dialogs keep keyboard focus when a request
  arrives. The composer, reader and search bar bind the review shortcut
  to the displayed item and dialog. The existing editor retains its selection
  and undo history. Oolong restores focus when the form pauses. Form
  submission checks the current field before the questionnaire advances.
  The review accepts an answer and advances to the next interrupt in one
  operation. Request details use a separate reader to preserve the original
  search, scroll position and live output subscription.
- The [turn navigator](internal/delivery/terminal/turns.go) projects retained
  user entries. A click resolves the displayed Runtime origin against the
  current transcript because a refresh can reuse local block IDs.
  The queue and status panels bind actions to the presented Session and
  queue entry or Run and Segment. A stale click cannot target the next Run.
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
