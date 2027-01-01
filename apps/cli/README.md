# Flame CLI

Flame CLI is a scriptable client and an interactive terminal for a running
[Flame Runtime](../../runtime/README.md). Build from the repository root:

```sh
make setup
make build-cli
./out/cli/darwin-arm64/flame --help
```

Use the binary from `out/cli/<platform>/`. Running `flame` in a terminal opens
the Workbench. Use `flame run` for redirected input and output. Use
`flame <command> --help` for the current flags and arguments.

## Connect to a shared Runtime

The default endpoint is `http://127.0.0.1:17171`. Start the distribution through
[the repository setup](../../README.md#connect-to-a-runtime).

Set `--runtime-url`, `FLAME_CLI_RUNTIME_ENDPOINT` or `runtime.endpoint` in a
trusted user or explicit configuration file. Use the base URL, including any
reverse-proxy prefix. The SDK appends `/rpc`. For an authenticated remote
connection, use HTTPS and supply the bearer directly through `FLAME_RUNTIME_TOKEN`.
The default local connection can read the serving Runtime's private token file.

```sh
flame sessions ls
flame --session ses_example
flame --runtime-url https://agent.example/flame -C ./local-context \
  run --workspace /srv/project --file notes.md "review these notes"
```

`--workspace` names a folder on the Runtime host. With a Runtime on this
machine, a relative path starts from the folder of `-C` or the current one. Any
other Runtime needs an absolute path. The CLI resolves the folder through Runtime
and sends its ID. `sessions ls --workspace` matches that identity even when
several paths name the same directory. The Session JSON includes `workspace.id`,
`workspace.path`, `workspace.availability` and, for a repository, `workspace.repositoryId`.
Use `--version` for Session metadata. For favorites, pass the
`preferencesVersion` from `sessions ls --json` to `--preferences-version`. For
defaults, pass the listed `defaultsVersion` or `session.defaultsVersion` from
`sessions show --json` to `--defaults-version`. Both show the saved model and
call limit when set. Refresh after a version conflict before deciding again.
Keep the full opaque value for each edit. A new Session uses the
Runtime's default workspace when `--workspace` is omitted. `-C` selects the CLI's
local configuration and the folder that attachments, imports and exports start
from, in place of the current one.

`sessions rename` prints the ID, version and title committed by that command.
`sessions fork` prints the new ID. The JSON from `sessions update`,
`sessions favorite` and `sessions defaults` describes the Session read after
the change and may include later edits. If that read fails, the CLI reports
that the change was saved.

Commands, the Workbench and ACP use the same Runtime Protocol client. If the
endpoint is unavailable, check the service and the selected URL. The CLI
never starts a Runtime or opens its database.

## Configuration

The CLI loads one preference file. An explicit `--config` takes precedence over
a workspace `.flame.yaml` in the selected local directory and the default file
in the user's OS configuration directory. Flags and `FLAME_CLI_*` environment
values override file values. A key that is not a setting or a value that cannot
be used stops the CLI, which names the flag, the variable or the file.
Automatically discovered workspace configuration cannot choose the Runtime
endpoint, executable plugin roots or the voice key.

`FLAME_HOME` selects an absolute product root shared with other local clients.
Runtime process settings, model credentials, and its data directory belong to
[the serving Runtime](../../runtime/README.md#run-the-server).

## Scripted Runs

```sh
flame run --max-model-calls 8 "review the current changes"
flame sessions ls --json
flame sessions show ses_example --json
flame sessions favorite ses_example on --preferences-version "$preferencesVersion"
flame sessions defaults ses_example --model "$provider/$model" --max-model-calls 8 --defaults-version "$defaultsVersion"
```

`flame run` joins multi-argument input with spaces and appends nonempty piped
stdin after two line breaks. It waits until that input ends, so a program that
leaves it open has to pass `/dev/null`. Without `--session`, the original acceptance
commits the new Session and first Run together. The model-call budget covers
that Run and its delegates and carries through resume. If another client
replaces the history, the command stops following the Run and exits with an
error. A restored copy can have the same Run ID and different output.

Keep `sessionId`, `historyId` and `runId` together from the `--json` result
or the `run.snapshot` records in `--output-format streaming-json`. Use
`flame runs show "$runId" --session "$sessionId" --history "$historyId"`
to inspect that exact Run.

An interrupt in a one-shot invocation requests Run cancellation. The process
reports 130 for SIGINT and 143 for SIGTERM. A second interrupt exits immediately.
Closing the Workbench detaches its observation and saves local authoring state.
Accepted execution continues in Runtime.

When a streamed reply is interrupted, the CLI preserves any committed text
and marks its transcript block `incomplete` in session JSON and NDJSON.
Read the Run outcome to distinguish cancellation from failure.
The Workbench keeps observing after a stop request until Runtime reports the
outcome. A Run that finished before cancellation can still show as completed.

In JSON and NDJSON, `outcome.kind` describes the ending. The `arguments` of a
tool call include what the user edited at approval. `output` holds what the
call returned, also when it failed, and `feedback` what the user wrote when they
denied it. A call with the status `unknown` may have taken effect, and its
`problem.message` says why nobody knows. Run summaries include `stopping` and
`recovering`.
The Session picker keeps inherited failures out of its alerts. Open the
copied transcript to inspect those outcomes.
`runs ls --json` orders Runs by descending `ordinal`, the decimal position in
local admission order, and omits usage. Where present, `usage.calls` counts the
model calls of the Run. `usage.tokens` covers the `usage.reported` ones and
`usage.cost` the `usage.priced` ones. Both are absent when they cover no call.
Read token counts and `activeMs` as decimal strings. Cost retains the original
amount and currency. `runs show --json` returns Runtime's detailed record.

An action that may have taken effect holds its Session until you have checked it.
The Workbench names it when you press `Enter`, and an ACP editor asks for
permission to continue. For scripts, `flame sessions acknowledge ses_example`
prints the actions and `--yes` continues the Session. The session JSON lists
them as `unresolved`.

An approval in NDJSON carries its `reasons` and `risk`. Text, Workbench and ACP
word each reason. A saved Workbench review keeps the original reasons and risk
with the pending decision across restarts.

## Terminal interaction

The Workbench opens in the composer. Before your first prompt, click a
welcome action or use the key beside it. Start typing to clear the menu.
If your model needs a connection, the setup action stays available.
Clear the draft to bring the menu back. When space permits, the first
prompt shows how to find commands (`/`) and files (`@`). Both still work
on follow-ups.

Once you type a message or attach a file, the footer shows the send key.
Press `Shift+Enter` to add a line or `F2` to switch to multiline editing and
see both keys. During a Run, the footer shows how to queue a follow-up.
Add text to see the key for steering the Run. The line above the
composer shows what the Run is doing and how to stop it. In narrow windows,
the action and stop control take priority over elapsed time. If you attach
midway through a Run, the timer stays hidden until Flame sees the next
execution segment start or receives the final active time. When a short reply
finishes, its status, elapsed time and cost appear below the reply if space
permits. Notices and controls for ongoing work stay by the composer.

Press `Ctrl+X`, use `/shortcuts` or click **shortcuts** when it appears at
the right of the footer. The guide hint makes room for a kept search,
a selection, a pending decision or work during a Run. `Ctrl+X` still opens
the guide. It lists the controls for the focused area first.
Search by key, action or area. The mouse wheel moves the
selection, which stays in view when you resize the terminal. Press
`Enter` to show the shortcut and its alternatives by the composer.
Long hints wrap above the draft. Choosing a hint leaves the action for
you to perform.

Both `/` and the command palette show the configured shortcuts. A command that
cannot run now says why and comes last when you search.

When you resize the terminal, the composer keeps the insertion point in view.
When the draft overflows its frame, a marker on the right shows your
position. Scroll over the draft or the marker to read it. The composer
follows the caret again on your next edit or cursor movement. In a short
window, a second line of text takes precedence over the shortcut hints.

| While writing | Default keys |
| --- | --- |
| Send a prompt, or queue a follow-up during a Run | `Enter` |
| Insert a newline | `Shift+Enter` or `Alt+Enter` |
| Edit the prompt in another editor | `Ctrl+E` uses `FLAME_EDITOR`, `VISUAL`, `EDITOR`, then `vi`. If the editor fails after saving changes, the original prompt stays in place. The warning gives the path to the edited copy. |
| Select text | Hold `Shift` with the arrows, `Home` or `End`. Add `Alt` to `Shift+Left` or `Shift+Right` to select by word. `Alt+A` selects the whole draft. |
| Edit selected text in a draft | Type or paste to replace it. The send key, `Ctrl+Enter` in the main composer and `Ctrl+S` in the dashboard replace it with a newline and leave the draft unsent. `Left` and `Right` move to either edge. `Esc` clears the selection. |
| Copy, paste and undo | `Alt+C` copies the selection, `Ctrl+V` or `Alt+V` pastes clipboard text and `Ctrl+_` undoes an edit. Undoing a replacement restores the original selection. |
| Inspect a large paste | Click the summary or press `Right` to expand it in place. You can also keep editing, undo the entire paste with `Ctrl+_` or send the original text directly. |
| Toggle multiline editing | `F2`, `/multiline` or `/ml` exchanges the send and newline bindings in the main composer. With the defaults, `Enter` now inserts a newline and `Shift+Enter` or `Alt+Enter` sends. |
| Steer the current Run | `Ctrl+Enter` sends the draft to the active Run, which reads it at its next step. Until then it stands above the composer. With suggestions open, the key completes the candidate for review. Without a Run the key sends an ordinary prompt. Use `/steer <instruction>` if the terminal cannot distinguish this key from `Enter`. |
| Start or finish voice input | `F8` or `Ctrl+Space`. `/voice` also starts dictation. |
| Follow the active response or tool | `F9` opens live output. With no active entry it lists retained session shells. |
| Complete a command or file | Type `/` at the start or `@` before a path, then click a candidate or use the arrows and `Tab`. At the end of the draft, `Enter` runs the highlighted command if it needs no further input. Otherwise it completes the name. `Esc` dismisses suggestions even during a lookup. Undo restores the query in one step. |
| Complete a previous prompt | Click the dim suffix or press `Right` or `Tab` to insert it. `Esc` hides the suggestion and `Ctrl+_` undoes an insertion. |
| Browse previous prompts | `Up` on an empty composer, or `Alt+Up` from a draft. Use the arrows, `PageUp` / `PageDown` or click a nearby prompt to preview it. Press `Esc` or `Ctrl+C` to return to the draft. Exiting during a preview also preserves the unsent draft. |
| Search prompt history | `Alt+R` or `/history` opens search. Repeat `Alt+R` to cycle through matches. `Enter` recalls the whole prompt, including files. In a nonempty composer this opens a preview until you edit or send it. |
| Insert earlier text | In the main composer's history search, `Tab` inserts the selected prompt's text at the caret or replaces your selection. Files from history stay behind. Undo with `Ctrl+_`. |
| Add files | Type `@`, press `Alt+O` or run `/attach` to search the files of the workspace, except those that Git ignores. Choose one to insert at the caret, or run `/attach <path>`. |
| Inspect or remove files | `Alt+X`, `/attachments` or `/files` lists names, types and sizes. Filter and press `Tab` to read the path, `Enter` to detach one or `Esc` to leave it in place. `Ctrl+_` in the composer undoes a removal. `/detach` also accepts a number, name or `all`. |
| Stash a draft with its attachments | `Ctrl+S` or `Alt+S`. On an empty composer the same key restores and removes the newest stash. Use `/stashes` to restore a copy, or `Alt+D` there to delete one. Both restore the caret and selection, even after a restart. |
| Review queued follow-ups | `Ctrl+;` opens the queue. Point at a prompt to send, edit or remove it with the mouse. When prompts are waiting, `Up` on an empty composer selects the newest one and `Enter` opens it for editing. Each edit starts with fresh undo history. In the editor, `Esc` or `Ctrl+C` discards the edit and keeps the queued prompt and active Run. |
| Open commands, switch sessions, or choose a model | `Ctrl+P`, `Ctrl+R`, or `Shift+Tab` |
| Change the default approval mode | `Alt+P`, `/mode` or `/approval` |
| Start a new Session | Press `Ctrl+N` twice |

In both composers, `<path>` marks a required argument and `[title]` an
optional one. These hints stay outside the draft. For example, press
`Tab` on `/rename` to type a title inline or `Enter` to open the rename
dialog. A full-width space, tab or line break can also separate the
command name from its arguments.

The composer selects a combined character or emoji as one unit. When a wide
character wraps, moving vertically or dragging to the end of the previous
row keeps the caret there, even after a dialog, undo or draft restore.
When you narrow the window, the up and down arrows stay within the new
width and remember your previous column for when you widen it again.
With `NO_COLOR` set to a nonempty value, reverse video marks the selection.
Older terminals can show only part of a compound emoji. Editing, copying
from the composer and sending use the original text.

Click the approval mode, model, attachment count or Multiline label on
the composer frame to use that action. In a narrow window, the model may
appear without its provider, the attachment count may say **1 file** and
**Multiline** can move to the top edge. The shortcuts still work when a
label does not fit.
Terminals that forward the Super modifier also support macOS-style `Cmd+A`,
`Cmd+C`, `Cmd+X`, `Cmd+V`, `Cmd+Z` and `Cmd+Shift+Z` for select all, copy,
cut, paste, undo and redo. `Cmd+Left` and `Cmd+Right` move to the start
and end of the line. Add `Shift` to extend a selection.

The model chooser marks the current provider and model. Search by name or
ID. In a narrow list, the selected ID moves to the preview when there is
room. You can keep editing while the session changes models. The send hint
returns when the session is ready. Use `/status` to see the full model ID.

`/providers` connects a model provider. It asks for the API key and, for a
gateway or proxy, the base URL. The Runtime tests both before it saves them, so
a key that the provider rejects never replaces one that works. If nothing
answers at the address, a second `Enter` saves them anyway. With the selected
provider in view, `Alt+T` tests its connection and `Alt+D` asks before
removing a saved connection. While the provider of the current
model is not connected, the lower edge of the composer says so, and a prompt
opens this page and stays in the draft.

Inline suggestions come from single-line prompts in the current transcript.
They exclude attachments and commands. Only the text you accept enters the
draft, autosave and outgoing request. Suggestions make no model calls.
The composer keeps the same text width as your draft grows. It initially
folds pastes longer than six lines or wider than six rows of text.
For a paste at the end of the draft, the summary shows the
start of both the first and last lines when space allows. Click the summary
or press `Right` to see the insertion point, even after resizing. Commands
remain visible. Stashing and restoring a folded draft preserves its text
and inline files.

Switching Sessions or quitting saves the main draft with its caret, selection
and inline files. Reopen the same Session to continue editing. Within one
terminal session, switching back to an unchanged draft also restores its
undo and redo history. Restarting the CLI starts a new undo history.

Press `Tab` to read the conversation. The composer shows your reading
position and a one-line preview if you have a draft. Scrolling over the
preview moves the conversation and keeps your place in the draft.
Click the preview or press `Tab` again to resume with the caret and
selection in place, even after resizing. With a decision pending,
`Tab` opens the review and `Esc` switches between the conversation and
the draft after you clear any selection or search.

Returning from a history preview keeps the caret, selection, attachments
and folded paste in place. You can still undo and redo earlier edits.
When browsing several prompts, the preview keeps the same height as you
move between them. Scroll over a long preview to read the other rows.
The first edit lets the composer grow with the text again. During a Run,
the history and completion lists leave the stop control in view.
During a preview, `Ctrl+S` stashes the original draft. If you started with
an empty composer, it stashes the preview instead.

The queue goes on by itself after a Run that completed. When a Run fails, when
you stop it and when you come back to a session after leaving the terminal, it
waits for you. `Enter` in the empty composer then sends the next prompt, and
whatever you write instead goes first, also while the Run is still stopping.

The terminal keeps track of your steering instructions when you reopen a
Session. If a Run ends before it reads an instruction, the instruction
becomes the next prompt, ahead of the queue. If you stop the Run, the
unread instructions return together to an empty composer in the order
you sent them. If you are already writing something else or the files
exceed one draft's attachment limit, find each instruction with its
files in the input history. A local save failure holds the queue until the
terminal can record what happened.

If another client deletes the session during a send, the terminal checks
the original command before opening a replacement. An unaccepted message
returns to an empty draft. If you have started another draft, look for
the earlier message in input history.

Search history and stashes by prompt text or any attachment name.
The preview follows the match in long drafts. In these lists and other
picker dialogs, `Ctrl+P` and `Ctrl+N` move up and down like the arrow keys,
and `Ctrl+Home` and `Ctrl+End` select the first and last row. `Home` and
`End` move in the search text.

While a Run is active or waits for a decision, `Ctrl+C` in an empty composer
requests cancellation. With a draft, the first press clears it to prompt
history. Press `Up` to find it again. The reminder to press again to stop
applies only to the current Run. To stop and keep editing the draft in place,
click `[stop]`. The final status comes from Runtime. In a dialog, `Ctrl+C`
closes only the dialog. Click the queue count to manage waiting prompts or
a row to edit that prompt. Terminals shorter than 30 rows show only the next
prompt and the current plan step. The header shows the context size, and a
settled turn its rounded cost. Click either one or run `/usage` for exact
session and Runtime totals, including token and cache usage.

Open `/status` to read the session ID, model, approval policy and Runtime
information.
If the latest run failed or was lost, its diagnostic appears first.
A turn that fails, gets canceled or is lost also says so below its own
messages, with what to do next. Press `Enter` on that line for the diagnostic.
In the empty composer `Up` brings the prompt back for another try.
When the Runtime cannot be reached, the status row says so until it is back.
Prompts, answers and stops go on by themselves once it is. `Ctrl+C` takes a
prompt back that has not become a Run. A prompt that is refused returns to the
composer with the reason in the conversation. While another one is queued or
in the composer, it stays first in the queue and `Enter` sends it again.
With a draft in progress, press `Ctrl+P`, select `/status`, then press
`Esc` to return to the same draft. The report stays out of the transcript.

Completions follow the caret. When you move back into a command name with
more text after the caret, even on the next line, `Enter` accepts the
highlighted name and leaves the rest of the draft for review. Press `Enter`
again to run the command.

Wait for the new selection to appear before accepting a suggestion or
acting on a search result, queued prompt, run or agent. If a shortcut
takes over Tab, the completion panel shows the
available key. On terminals that report key transitions, holding a
shortcut cannot confirm a second action or carry it into a new control.
Terminals sending identical bytes for repeated presses cannot distinguish
these gestures.

A draft can attach up to 16 local text files or images, each up to
20 MiB. If `/attach <path>` fails, edit the path in place and try again.
This also works in Agent Dashboard. The inline label shortens long paths,
keeping the filename in view. In the main composer, press `Alt+X` and
filter by any part of the name. Press `Tab` to read the full local path
or the name of a restored file. Press `y` there to copy it or `Esc` to
return to the filtered list. When the recorded message has more than
one file with the same label, the conversation shows their order and sizes.

Stashes, history and queued drafts retain each inline file position.
Cutting a line with Ctrl+U and restoring it with Ctrl+Y keeps its files in
the same editor. Restoring the same file twice or exceeding the attachment
limit leaves the previous draft and undo history intact. Restoring a stash
starts a new edit history. Pasting plain text from another program never
grants access to a file.

### Voice input

Wait for **Listening**, then speak. Press `F8`, `Ctrl+Space` or `Enter` to
finish. The recognized text replaces the selection or goes at the caret as
one undoable edit. Review it before sending. `Esc` or `Ctrl+C` discards a
recording without clearing your draft or canceling a Run. An incoming approval
or question also stops capture. A recording has a two-minute limit.

The native macOS build uses the system microphone and requires on-device
speech recognition. Allow Microphone and Speech Recognition when prompted.
Flame keeps the audio in memory. Set `FLAME_VOICE_LOCALE=zh-CN` to request
Mandarin or omit it to use the system language. If the language is unavailable
on this device, recognition stops.

On any platform, `FLAME_VOICE_COMMAND` can point to an absolute path to a
trusted dictation executable. This is required outside macOS and in builds
with CGO disabled. The program owns audio capture and its privacy policy.
Flame starts it directly without arguments, closes its stdin to finish, and
inserts plain UTF-8 stdout only after a successful exit. Keep diagnostics on
stderr. Change `keys.voice` in user configuration or an explicit `--config`.
An automatically discovered workspace file cannot bind voice input.

### Reading

Use `Ctrl+T` or `/jump` to search recent prompts and jump directly to a turn.
On taller terminals the picker previews the highlighted turn's latest reply,
even when it is folded.
A prompt you send goes to the top of the conversation and the reply is
written into the free rows below it. The text stays where it is until they
are full, also when output folds. After that the conversation follows new
output. A long reply stops with its first line in view so you can read it
from the start. `Ctrl+End` takes you to the end and follows from there.
If you fold so much that little is left below, earlier messages come back
into view.
When a prompt scrolls out of view, its first line stays in the header.
Click it to return to the start of the turn.
By default the conversation uses up to 120 columns. At 156 columns and
17 rows or more, a sidebar opens beside the conversation without narrowing
it. Click a recent prompt to read it, or click the heading to search.
Use `F6` or `/sidebar` to show the sidebar from 120 columns or hide it
to give code and tables up to 160 columns. Short windows of 16 rows or
fewer always hide the sidebar.

In the full reader, rendered Markdown uses a centered column
up to 120 cells wide. Markdown source, diffs and logs use the full width.
In submitted prompts and replies, Flame can wrap Chinese, Japanese and
Korean text between characters, including inside lists and quotations.
It keeps closing punctuation with the preceding text when space permits.
On wide screens, reply paragraphs use up to 92 cells for Chinese, Japanese
and Korean text or 96 cells when wrapping whole words.
A submitted line that fits stays on one row. Long unbroken words, code
blocks, table grids and logs can use the full column.
In narrow code blocks, a long identifier can wrap within the word to
keep the indentation with the code. Select the wrapped rows together to
quote the original line with its indentation.
Narrow windows give more of the margins to the conversation. You can
search across a soft wrap or copy a list item with its original spacing
and without the list marker.
A table keeps its columns, also in a list or a quotation: long text wraps
inside its cell, and words and paths stay whole. When the columns don't fit
that way, each row becomes a record of labeled values. You can search for a
full path and copy it across wrapped lines without adding line breaks. Search
doesn't find a phrase that continues on the next line of a cell, except in the
last column. Press `r` to read and search the Markdown source.
You can resize the window while reading or selecting code. A table that
wraps differently above the code leaves your place and selection intact.

The current plan step takes one line above the composer during a Run.
The sidebar shows the surrounding steps when it is open. Between Runs the
status row names the step where the plan stopped, until every step is done.
Click the plan in either place or in the sidebar, press `F7` or run
`/view-plan` to read and search all steps. The reader follows plan
updates from Runtime. Click the Git change count in the header or run
`/changes` for the changed files. `Enter` reads the diff of a file or of all of
them, and `b` returns to the list. In the sidebar, click a file to read its
diff or the **Changes** heading for the list.
The view follows the retained transcript.
Use `Ctrl+G` or `/timeline` to browse older Runs.

Press `Tab` to read the conversation. Use `Up` and `Down` for entries,
`Shift+Left` and `Shift+Right` for user turns, `Alt+Left` and `Alt+Right` to
align the previous or next turn at the top, and `Ctrl+K` and `Ctrl+J` for
individual lines without changing the selection. `Left` and `Right` fold and
unfold long prompts, replies and tools. A folded reply keeps its first line and
line count. `Ctrl+O` toggles the details of all tools.
`Enter` toggles a foldable entry or opens a message. Use `v` for the full reader,
`Alt+M` for Markdown source and `Alt+C` to copy selected text or the current
entry. `Alt+Y` copies a command, path or entry IDs. A brief **copied**
confirmation leaves the Run status and stop control in place.
`Alt+Q` inserts a Markdown quote into your draft and returns to the composer.
Select a user prompt and press `Alt+U` to insert its original text at the
caret without attaching files. Undo either edit with `Ctrl+_`. You can
quote or reuse text while a decision is waiting. Press `Tab` from the
draft to return to the request. The row below the composer offers actions
for the selected entry.

While you read the latest entry, it can keep growing on screen. If a
different entry starts, the conversation holds your place. Press
`Ctrl+End` to follow the new output.

A sent prompt over six lines starts folded to its first two and last two rows.
Click the row between them to unfold it. Replies start expanded so you can read
earlier paragraphs as they arrive. Folding a reply keeps it folded when the Run
ends. The full reader and copy action include the entire entry.

A subagent's work sits one step in, below the call that started it or below
its task name when several run at once. While a longer reply of it arrives, you
see the latest five rows. It then folds to its first line, so the main reply
stays in view. Expand the entry to read from the start.

A goal keeps working after your turn ends. Each turn it starts opens with
`Goal round`. While it runs, the row under the header shows its objective and
usage. When it pauses or is blocked, that row gives the reason and
`/goal-resume` continues it.

Shell calls show up to five recent lines while running and three after
settlement. The preview combines stdout and stderr, keeps terminal colors
and updates progress in place, including tools that move up to redraw
multiple lines. If the next call rereads the same shell page, its folded
preview starts at the first changed or new line. Expand the call or open
the output reader to see the entire page.

A tool that succeeded shows no status. Running, waiting,
failed, denied and canceled tools show their status beside the command
or on the next line. Nonzero exits and incomplete output appear there too.
A command that you stop keeps its output and reads `stopped`, and the
session takes your next prompt. Click any line of a foldable heading to
toggle details or a preview line to open the output reader.
On a folded command with output,
`Alt+C` and `Alt+Q` copy or quote the decoded output available in the
transcript, including hidden lines. A text selection takes precedence.

Expand a tool to inspect its command, requested changes, search hits with
source locations or the requested lines of a file. An expanded plan lists
its steps, a delegation shows its instructions, and a failed call states the
problem once.

Adjacent reads and searches share a fold that names their targets, or counts
them when the list is long. Open it to list the calls, each with a fold of its
own. Click a call to see what it returned, or press `Right` again to open them
all. A call that failed says why in the list.

Press `v` for the full reader. It opens on what the call returned. A running or
retained command opens at its output. Press `r` to switch to the arguments,
times and complete result. If you edited a call before approving it, the reader
shows the approved arguments above the original proposal. The request total
includes any time spent waiting for approval. Pressing `F9` just after
approval follows the output as soon as the command starts. If Runtime moves
the command to the background, the open reader keeps following the same
process.

Click the running shell count in the status bar or use `/shells` to find
background commands and retained logs in the attached session. Running
commands appear first. The list refreshes when a shell
is retained, exits or is discarded. Filter by command or shell ID. Click the
footer actions or use these keys while the filter has focus.

| In the shell list | Action |
| --- | --- |
| `Ctrl+R` | Switch between running commands and all retained logs. |
| `Alt+S` | Stop the selected process and keep its log. |
| `Alt+D` | Discard the selected finished log for all clients. |
| `Enter` | Read the original log. Press `b` to return to the filtered list. |

In the log, press `r` for the command, directory and start time. Log output
and command details keep separate reading positions and search matches.
Switching back resumes following if you left the log at its live edge.
Select lines and press `Enter` to quote them into the draft.

Runtime pushes new output and the final exit status to each open reader.
After a connection loss, the reader shows `reconnecting` and resumes at
the last received byte offset, including output produced while offline.

In a retained log, `s` offers to stop a running process and keep the log.
After exit, `d` offers to discard the retained log for all clients. Both
actions show the target command and default to Cancel in both views.
If the process exits or another client discards its log while you are
confirming the corresponding action, the prompt closes. Already downloaded
text stays readable. Closing the reader leaves the process and log intact.
After that or a Runtime restart, the conversation still has the recorded
result page.
In the shell list and reader, `Ctrl+C` backs out of the visible control
without clearing the draft or canceling the Run.

`Ctrl+F` or `/find` opens a search bar below the conversation. Type or paste immediately
after the shortcut to preview matches, including text inside folded prompts
and replies. While searching, shortened tool headings and output previews
wrap to show the full lines. Open the output reader to search earlier lines
outside the preview. The same bar works in the reader. Results update as new text
arrives. Unchanged matches stay highlighted while the log grows. If a match
leaves the preview when a command finishes, you can still find it in the
full log. Resizing keeps a visible match in view. If you have scrolled away,
you stay where you are. You can step through matches while the text reflows.

Use `Up` / `Down`, `Shift+F3` / `F3` or `Ctrl+P` / `Ctrl+N` to preview the
previous or next match. With multiple results you can also click **prev**
and **next** when both fit below the query. In narrow windows the count can
move into the **Find** heading to make room for `Esc` and a pending review.
`0/0` means there are no matches. If the review label shortens to **tab open**
or **tab**, pressing `Tab` still opens the pending approval or question.
`Enter` keeps the search and its current match. `Esc` or `Ctrl+C` returns
to the previous query and reading position without interrupting a Run,
even if you resized the terminal while previewing another search.

After closing the bar, use `F3` and `Shift+F3` or click **next** and **prev**
above the draft to select the matching entry. Without a saved query, either
function key opens the search bar. The arrow keys return to the composer
or conversation. Reopen search to edit the query. Click **clear**
to end the search and restore folds you left untouched. `Esc` does the same
once any selection, suggestion or history preview is dismissed.
`PageUp`, `PageDown` and `Ctrl+End` also work from the composer.
Scroll to the top to load earlier messages. The first message you were
reading stays in place as the next page arrives. Keep scrolling up to read it.
Earlier messages stay available across turns. After a disconnect, Flame keeps
your place when the latest page still reaches the last completed turn you saw.
If the conversation has moved past it, scroll up to load older messages again.
When you scroll up, a thin bar on the right shows your position. The line
above the draft shows how many rows are below the window. In narrow windows
the count can shorten to a down arrow and a number, or **latest** on the
bottom edge of the draft. The Run status still refers to the latest request.
Click the count or press `Ctrl+End` to follow the latest output again.
For a completed Run, the time and cost return when available and space
permits. `Tab` returns to the composer.

#### Full reader

Open the matching entry with `v` to continue a search in the reader.
Press `F9` (configurable as `keys.live-output`) or click `live` above the
composer to open the latest active entry without leaving your draft or moving
the transcript selection. A running shell
opens at the tail of its output. Use `r` to review its command and
execution details.
The reader follows incoming text and tool output and reads `live` in its
lower right corner. Scroll up to read earlier lines and see how many rows are
below the window. Click the count to resume following, even when only a
down arrow and a number fit. You can also press `End` or click **follow**.
While text is selected, new output waits behind a `paused` indicator.
Clear the selection to catch up. In a finished entry that does not fit,
the corner shows how much of it you have read.
After its heading has scrolled out of view, the section at the top of the
window is named beside the title. Click the name to go back to the heading.
When there is room beside the title, a kept search shows the query and
match count there. Click **prev** or **next** to step in either direction.
In command output or beside a long title, look for both directions in
the footer. The line count appears if space remains. Clear the search to
bring back the discard hint for a finished shell. In a narrow window,
click the query or count to reopen the search bar.
The footer offers clickable actions. During live output and reviews, select
text to see the copy action. `y` still copies the whole entry without a
selection. These keys work with either navigation mode.

| Action | Keys |
| --- | --- |
| Scroll or jump | `Up` / `Down` or `k` / `j`, `PageUp` / `PageDown`, `Home` / `End` or `g` / `G` |
| Go to the previous or next section | `[` / `]` or `Shift+Left` / `Shift+Right`. A section starts at a heading of a reply, a changed file or a titled part of a page. |
| Switch between rendered text and Markdown for a reply | `r` or `Alt+M` reveals the current match in the new view. |
| Switch between a tool's result or shell output and its recorded details | `r` or `Alt+M`. In the output view, `y` copies the log text and `Y` copies the command. |
| Find text and step through matches | `/` or `Ctrl+F` opens the search bar. Use `n` / `N` or `F3` / `Shift+F3` to step through matches or start a search if none is set. Click the query or match count to edit it. Clear the reader search with `x`. |
| Select lines | Click a line or press `v` for the visible match or first visible text row. Extend or shrink with the arrows or `j` / `k`. |
| Return to a selection outside the window | Press `v` or click **show** next to the row count. If the selected text itself changed, clear it with `Esc` and select again. |
| Quote the selection in the current draft | `Enter` or `Alt+Q` in a transcript entry or session shell. Undo the entire quote with `Ctrl+_`. A waiting request stays open. |
| Copy the selection or the full text | `y` or `Alt+C`. Use `Y` or `Alt+Y` for a transcript command, path or entry IDs. A brief confirmation leaves the selected rows in place. |
| Clear a selection, then close | `Esc`, `q` or `Ctrl+C` |

#### Vim navigation

Toggle Vim navigation with `/vim-mode` or start with `--vim-mode` or
`ui.vim-mode: true`. The composer stays in ordinary text mode. Press `Tab`
to read and `i`, `Space` or `Tab` to resume the draft or pending decision.
While reading, unbound letters leave the draft untouched.

| While reading in Vim mode | Keys |
| --- | --- |
| Select entries, jump to the start or follow the end | `j` / `k`, `g` / `G` |
| Previous / next user turn, relative to selection or viewport top | `H` / `L`, `K` / `J` |
| Scroll half a page up / down | `U` / `D` (`Ctrl+D` keeps its quit binding) |
| Collapse, expand, toggle one entry or toggle all folds | `h`, `l`, `e`, `E` |
| Read Markdown source, copy content or copy command, path or IDs | `r`, `y`, `Y` |
| Search, next match, previous match | `/`, `n`, `N` |

### Approval modes and permissions

The composer shows the effective session mode. `Alt+P` opens the Runtime's
policy table for writes, commands and network access. Select a mode and
press `Enter` to review it. Confirmation starts on Cancel. You can also use
`/mode safe`, `/mode balanced`, `/mode auto` or `/mode yolo`. These change the
default approval mode for **all clients**. Other connected terminals follow
changes automatically.

Use `/auto` to make Auto-review the default approval mode, or Safe again.
Auto-review sends eligible local shell and workspace edit arguments to the
utility model. Uncertain, unavailable or malformed reviews ask for approval.
See [Runtime approvals](../../runtime/README.md#approvals) for the scope.

`/always-approve` proposes YOLO, or Safe when YOLO is already the default.
`Ctrl+O` on the current session's tool approval opens the same confirmation.
A change affects future checks. It leaves pending requests unanswered.
Hooks and other Runtime restrictions still apply.

Use `/plan` to enter read-only Plan in the current idle session. Use
`/plan <task>` to send the task once Runtime acknowledges the change.
`Alt+P` also offers a session-only Plan switch. Use `/mode plan` to review
entry or `/mode default` to leave Plan without approving the plan or running
anything. Runtime rejects manual changes during a run or a pending decision.

Rejecting a proposed plan keeps the session read-only. Approving the current
revision or leaving manually returns the session to the then-current default.
`F7` opens the saved steps even after leaving Plan.

```sh
flame approvals mode
flame approvals mode --session ses_example --json
flame approvals mode auto --yes
flame approvals mode plan --session ses_example --yes
flame approvals mode default --session ses_example --yes
flame approvals mode safe --yes
flame approvals ls --session ses_example --json
flame approvals delete RULE_ID --version VERSION --yes
```

`--session` on `approvals mode` is read-only. Omit it to inspect the default
and its policy table. `--json` prints the corresponding protocol response.
The CLI requires `--yes` for a default change or rule deletion.

Use `/rules` to review remembered permissions. Search by tool, target or
scope and press `Enter` to forget one. You can also give a rule ID or unique
prefix. The terminal only forgets the version you reviewed. The CLI
equivalent is `--version`, which `approvals ls` prints after the rule ID. A rule
that changed meanwhile stays, and both say so.

An approval, question or plan review takes the composer's place, with its keys
below it. The conversation ends above it, and the mouse wheel still scrolls it
there. Press `Ctrl+F` for the full request or question and its options. In that
reader, `Ctrl+F` searches the content and `Esc` returns to the form. On a choice
list, use the arrows or the displayed numbers `1` through `9`. Numbers
select one choice or toggle a check. Press `Enter` to submit the step. The
`Esc` hint on the right names the way back when space permits. Even when
only **esc** fits, clicking it works just like pressing the key.
When several requests wait together, the frame counts them. A last step
then pairs each request with your answer and sends nothing until you submit
it. A request from a subagent names its task.

Select **Other** to write your own answer. You can type on the choice,
press `Tab` or click in the answer. If the text outgrows the space beside
the choice, it wraps below the list. Arrows beside the text mark more
lines above or below. Pasted line breaks become spaces.

While you write, digits are text and `Up` / `Down` move through the choices.
A checked **Other** keeps its answer visible when you move to another
option or return from an earlier question. Use `PageUp` and `PageDown`
to read a long question without moving the selection. On a short screen
the bottom border shows which lines are visible.

A question of an MCP server names the server and shows its message above the
prompt. The line below the prompt says what fits, such as a whole number from
1 to 14, and the form keeps an answer that does not. **Skip** is there when the
server can do without an answer. A server that only needs your consent gets
**Accept** or **Decline**. `Ctrl+C` declines any question as a whole, and the
agent goes on without an answer.

Scrolling the list keeps your choices. If you scroll past a selected answer,
the submit key shows the choice or the total number of checked options.
Changing a check or editing the text brings that row back into view.

A plan review lists the steps above the decision. To request changes, select
that choice and describe them. A reason is optional when you reject the plan.
The conversation then keeps your decision, and each answer below its question.

When Runtime flags a catastrophic command, the form starts on Deny once,
even if you configured a broader remember scope. You can change the choice.
The approval shows the command or proposed changes above the decision. If
only one preview row fits, it shows the first nonblank line of the shell
command. A shortened command keeps its ending. After an edit, the short
preview follows the choice between allowing the replacement and
denying the original. In a scrollable comparison, selecting Deny also
shows the original command next to the choices. The form leaves out raw
arguments that the preview already shows. Press `Ctrl+F` or click the preview
to inspect the full request and pending choice. Press `Esc` to return.
Use `PageUp` / `PageDown` or `Ctrl+Home` / `Ctrl+End` to scroll the preview
without moving the choice. You can allow or deny the request once, or always.
On an Always row, `Left` and `Right` narrow or widen the rule between this
session, this workspace and every workspace.
In a narrow window, **Allow+save** and **Deny+save** are remembered
decisions. Look for the selected scope on the bottom border when it does
not fit beside the choice. If the selected row scrolls out of sight, the
submit key names the decision. When the heading offers the opposite
decision, click it to select that choice for this request only.
Press `Enter` to submit. Before a remembered decision or an edit applies,
confirm what the rule covers or the arguments that will run.
**Edit arguments first** opens the tool arguments. You can replace individual
values within the editable fields. Keep the same keys and array positions.
The path for `read` and `edit` stays fixed, as do the tools for `run_script`.
Save with `Ctrl+S` to compare the replacement with the original. The choices
then say which of the two they cover. Allowing uses the edited arguments and any
remembered rule applies to that request. Denying applies to the original
request and discards the edits. If the preview fails, the form keeps the
edit and shows the reason. Press `Ctrl+F` for details, including the list of
editable fields if Runtime rejected a field change. Choose **Edit arguments
again** to revise the edit or press `Ctrl+R` to restore the original arguments
and default choice. Neither action submits the decision.

Feedback goes with a denial. Type it on a Deny row, or press `Tab` first if it
starts with a digit. `Ctrl+C` on the approval form denies once with
the current feedback. In the argument editor or a mode confirmation, it closes
that layer and leaves the approval pending.

After a denial, the tool shows `denied` and any feedback you sent.
A tool rejected before execution has no output log. Select the tool and
press `v` to inspect its arguments and the recorded rejection.

If an approval or question arrives while you are writing a draft, reading
earlier output or searching, keep typing or scrolling. The pending request
appears at the bottom. Press `Tab` or click the request to review it.
During file completion, `Tab` still accepts the file and `Shift+Tab` opens
the request. Use `Right` to accept a dim suggestion. With custom bindings,
follow the shortcut shown next to the request.

A request can also come up just as you start to type. Text typed or pasted at
its choices goes on in your draft, so the `Enter` that ends a message queues it
and never answers the request. Only a choice that takes words, such as a denial,
keeps them. No letter is a shortcut there.

While the request waits, `Enter` on a follow-up queues it for a later turn.
An empty prompt leaves the queue alone. Commands and shortcuts work as usual,
so you can read a file, open another session or start a new one before you
decide. The request waits with its session and opens again with what you have
entered. `Ctrl+R` and `Ctrl+\` also work from the form. Outside the form,
`Ctrl+C` clears a draft to history first and then stops the Run.

On the first step, `Esc` returns to your draft, search or reading position
without answering. When the form opens automatically on an empty prompt,
`Esc` lets you read the chat. With a decision pending, use `Esc` to switch
between the chat and the draft after clearing any selection or search.
From the chat, `Tab` or `Space` resumes the same field. Later steps use
`Esc` to go back. Submitting the decision resumes following the latest output.

During generation, `Esc` leaves the Run active.
`Ctrl+C` clears an ordinary draft to history first. With an empty composer it
requests cancellation. When idle, pressing `Esc` twice stashes the draft or
opens the timeline if the composer is empty and the transcript has entries.

### Sessions

Press `Ctrl+R` or run `/sessions` to search loaded sessions, latest activity
first. The preview shows the selected session's goal and pending decisions,
then its latest prompt and reply as the conversation shows them. `Alt+R`,
`Alt+F` and `Alt+D` rename, favorite and delete it. `Esc` returns to the draft.
You can browse while a Run is active. Switching sessions leaves accepted work
running in Runtime and a pending decision waiting there. Prompts queued behind
that Run follow it while the terminal is open. Steering instructions stay
with their original session. A missed instruction still comes before the
queue, and stopping the Run returns unread text to that session.

The row below the composer tracks sessions you have left and agents you
have dispatched since starting this CLI. It shows a count such as
`ctrl+\ 1 session waiting` when a decision is pending or an idle session
has a paused queue. If another client starts a Run in that session,
the queue reminder disappears until the session is idle again. Each
session reports new requests independently.

Click the count or press `Ctrl+\` to open the dashboard. It lists waiting
sessions first. An unfocused terminal also sends a notification. After
restarting the CLI, open the dashboard to find earlier pending decisions.

A session without a title goes by the draft that waits in it. Sessions that
were opened and left without a word are not listed, here or in the dashboard. A
search with `id:` finds them too.

Both the session picker and dashboard accept filters after an optional search
term. Combine `s:running` or `s:favorite` with `w:workspace`, `id:session-id`,
`m:provider/model` or `a:session title`. For example, `s:idle w:flame a:code review`
matches idle sessions whose workspace contains “flame” and whose title contains
“code review”. Use `Alt+L` in the session picker to load more sessions.

Start with `flame dashboard` or open **Agent Dashboard** from the Workbench
with `Ctrl+\` or `/dashboard`. The command accepts the same `--session` and
`--workspace` flags as `flame`. The dashboard follows Runtime changes and
previews the selected session's latest turn, goal, decisions, usage and
subagent activity. Pending decisions come first. For an approval, the preview
shows the risk and, when space permits, the command or tool target. Counts
cover loaded sessions.

Press `Tab` once to review a waiting agent. If the requests are still
loading, **opening review** stays in the footer. Press `Esc` to cancel
without clearing the filter. Editing the filter or selecting another
agent also cancels the wait. Opening a review leaves every decision for
you to confirm.

The footer follows the visible selection and the draft. To search dashboard
shortcuts, press `?` with an empty filter or use `Ctrl+P` and choose
`/shortcuts`. Press `Enter` to take a hint back to the list or draft. This
leaves the command for you to run. Press `Esc` to return without a hint.

| In the dashboard | Default keys |
| --- | --- |
| Dispatch several agents in parallel | `Ctrl+N`, type a task and press `Enter`. The box stays ready for the next task. |
| Choose a Runtime workspace for new agents | `Ctrl+L`. The attached session keeps its workspace. |
| Isolate a task in Git | Press `Ctrl+W` with an empty input to choose a task worktree, return to the source checkout or confirm a new detached checkout from `HEAD`. |
| Reply to the selected agent | `Tab`, type a message and press `Enter`. The input shows whether the reply will send or queue. Busy agents take replies in order after the current Run. A reply goes ahead of a queue that waits for you, and the queue follows it. |
| Answer a waiting agent | From a draft, press `Tab` to return to the list. Press `Tab` on the waiting agent to review its approvals or questions. Review all decisions before submitting a group. `Esc` on the first step returns to the dashboard and keeps your entries. |
| Send and open the agent | `Ctrl+S` in the dispatch or reply box. For slash commands this works like `Enter`. |
| Insert a line break | `Shift+Enter` or `Alt+Enter` |
| Return to the list with a draft | `Tab` or `Esc`. The dashboard preserves the draft, inline attachment positions and caret for each agent and dispatch workspace until the terminal exits. |
| Attach local files | Press `Ctrl+O` while writing, run `/attach` to search, or enter `/attach <path>` for a text file or image. Use `/attachments` or `/files` to inspect, and `/detach <number, name or all>` to remove. |
| Dictate or restore input | `F8` or `/voice` starts dictation at the caret. `/history` restores a prior prompt and its attachments into an empty draft. Review before sending. |
| Reference a file in the target workspace | Type `@` and part of a path. The suggestions follow the dispatch workspace or the agent you are replying to. Accepting inserts a relative path such as `@"Release notes.md"` without uploading the file. |
| Complete a command or reference | Start a command with `/`. Click a candidate or use the arrows and `Tab` to complete. As in the main composer, `Enter` runs the highlighted command only at the end of the draft and only if it needs no further input. `Esc` dismisses the menu or pending lookup. `Ctrl+P` or `/help` opens the searchable command list. In the list, `/` starts a command unless you are searching or using Vim navigation. |
| Filter loaded sessions | Type in the list, or press `Ctrl+F` from the editor. In Vim mode use `j` / `k` to move, `/` to search and `i` to reply or review a waiting agent. |
| Open a session | `Enter` in the list or an empty reply while the selected session is visible |
| Group by workspace or status, favorite, rename | `Ctrl+G`, `Ctrl+T`, `Ctrl+R` |
| Confirm stopping an agent that works or waits, or deleting an idle session | `Ctrl+X`. Switch away before deleting the attached session. |
| Load more sessions or review unconfirmed new agents | `Alt+L` or `Ctrl+Y` in the list |

Use `s:running`, `s:waiting` or `s:idle` to filter by Runtime status. A row
names its state when the agent is waiting, busy or ended without completing.
An idle or completed agent shows only its dot. Filter by last root outcome with
`s:completed`, `s:failed`, `s:timedOut`, `s:canceled` or `s:lost`. Use `a:parser`
to match part of a name. A newly dispatched agent shows its first prompt line
until Runtime supplies a title. Its opening label stays searchable for this
dashboard visit so a title change keeps the task in view. Press `Ctrl+F`
in the list to clear a filter. A `+2` beside a status dot means two replies
are queued for that agent.

Use `/new` to start a draft and `/workspace` to choose where it will run.
`/cd mobile` resolves a child directory on the Runtime host. An absolute path
also works. `/worktree` opens the Git worktree picker and `/resume` searches
the loaded agents. Use `/group`, `/pending`, `/shortcuts` and `/vim-mode`
from either input.

`/browse`, `/grep`, `/read`, `/diff` and `/changes` use the target
workspace. `/usage [days]` shows Runtime totals and includes the selected
session when replying. In a reply, use `/queue` to inspect waiting prompts,
`/copy-last` to copy the last answer, or `/open`, `/pin`, `/rename`,
`/stop` and `/delete` to manage the selected agent. Stopping and deleting
require confirmation. Commands unavailable here stay in the input for editing.

The worktree picker requires Git support in Runtime. New worktrees contain
committed files only. The selected directory stays active for further dispatches
in this dashboard. Choose another worktree to isolate the next task. Closing
the dashboard leaves created worktrees in place.

Relative attachment paths start in the target workspace. They start in the
current folder if that is inside the workspace or if Runtime is on another
machine, and in the folder given with `-C` in any case. `/attach @` completes
paths there. In `/read @` and `/diff @`, the same key completes a path in the
target Runtime workspace. These paths work even with attachments already
in the draft. Reading a file leaves those attachments in place.
Queued prompts keep their paths until dispatch. If a new agent cannot read
a file, restore it and use `Ctrl+Y` in the list to review and retry the
original prompt. Once uploaded, the same files go with the prompt even
if another client starts a Run first or a steer becomes the next prompt.
A prompt keeps the model override in effect when you wrote it, even
when you reopen the queue with a different override. Without one the
session chooses its model when the Run starts.
If the upload expires, review the files and edit the prompt to send them
again. Sending from the draft reads local files again.

The terminal delivers queued replies after you close the dashboard. If you
quit it, accepted Runs continue in Runtime and the queue stays in its
session. An answer that never left opens again in its form for you to submit.

- `/timeline` lists the prompts in the current Session, newest first, with
  subagents below the Run that started them. Type to search. `Enter` opens a
  saved Run as the conversation showed it, and `Alt+F` forks the Session from
  it. In a saved Run, press `r` for tool arguments, times, results and the run
  ID. `/rollback` lists the same prompts to go back to before one of them. You
  then choose whether to restore the conversation, the files or both. The first
  removed prompt returns to the draft. Runtime keeps its attachments
  available for one hour unless the source session is deleted or replaced.
  The CLI can resubmit those files without downloading them. They do not
  count against the local file limit. `/rollback <run-id|all> [scope]` names
  the last Run to keep instead. If another client replaces the history, wait
  for the new conversation before browsing, forking or rolling back. A fork
  uses the workspace and project shown when you request it. Use
  `flame sessions show <session-id>` for the complete saved transcript.
- Drafts, stashes, queues, answers and prompt history belong to the exact
  endpoint and Runtime store. History retains up to 1,000 prompts and 16 MiB.
  Entering another Session loads its own draft. One terminal at a time works
  with them. Commands, `flame run` and an editor can work beside it.
- `flame commands pending` lists the commands to this endpoint and store whose
  end nobody has seen, from every `flame` process. Do the same thing again to
  settle one. What already took effect is not done twice. What never arrived is
  closed first, so it cannot follow later. The same goes for the next change of
  the same thing, such as another credential for a provider. Repeating an upload
  requires identical bytes and metadata. The list retains no secret and no
  uploaded bytes.
- `flame commands get --request '{"key":"…"}'` reads what Runtime knows about
  one of them. Add `--acknowledge` to take it off the list after printing its
  final decision. A timeout, a missing body or a missing record cannot by itself
  establish success.
- `/rollback retry` recovers an unconfirmed rollback together with the prompt
  that it returns.
- The local state is in `$FLAME_HOME/cli/targets`, in one folder for each
  endpoint and Runtime store. A build that stores something else refuses it and
  names the folder to move away. Settle the pending commands first.
- `/diff` reads every change, `/diff <path>` those of one file. `--base` compares
  with the merge base instead of `HEAD`, `--raw` shows the original patch and
  `--limit N` stops after that many rows. A copy of them, or of a patch in the
  conversation, is text that `git apply` accepts.
- `/browse [path]` lists a folder, and typing there finds the files and folders
  below it. `/grep <text>` lists the lines that contain a text, in any letter
  case. `Enter` opens the folder, or the file at that line, and `b` goes back to
  the list. If a matched file has changed, search again before opening that
  line. `/read <path>:<line>` opens a file at a line.
  A long file opens in parts with up to 200 lines above the requested line.
  Its title names the command for the next part.
- `/tools` lists every tool under the plugin or MCP server that provides it, and
  `/tools <name|source>` reads full descriptions and schemas. Both say why a
  source offers nothing and which command helps. `/tool <name> disable` keeps a
  tool of a plugin or an MCP server from new runs, and `/tool <name> allow` or
  `deny` remembers a decision about all its calls.
- `/plugin-restart <plugin>` starts the program of a plugin again. It takes the
  plugin's title, package name or installation ID.
- `/<skill> <task>` asks the agent to follow a Skill that it can load in this
  folder. The `/` menu and the command palette list those Skills by name and
  complete a part of it. The message goes to the agent like any other, so it
  also steers a running turn or waits in the queue. Commands keep their names.
- `/skills <name>` reads the selected Skill document. `/utility default` uses the Runtime default
  and `/utility <provider/model>` selects an exact utility model.
- `/feedback` selects the latest finished reply once. Repeating an unresolved
  submission with the same payload checks its original Item and provider,
  even if the Session has advanced. On import, choose a pending original by
  key and target history or review the new destination separately.
  `/copy-last` copies the latest
  saved reply with text. Installed views appear under their admitted commands.

Oolong renders Markdown, formulas, and completed Mermaid diagrams. A diagram is
drawn with characters. In a terminal with Kitty graphics and known cell
geometry, one that uses only Latin-1 letters is an image. Formulas can be written as `$…$`, `\(…\)`, `$$…$$`, and
`\[…\]`. A diagram or formula that cannot be drawn, or is wider than the window,
shows its source, and `r` in the reader shows the source of the whole reply. A
live reply waits with a mark such as `**`, a formula, or a table row until it is
complete. Scripted output preserves the original content.

## Agent Client Protocol

Configure an ACP v1 editor to launch `flame` with the arguments `["acp"]`.
ACP uses stdin and stdout for messages and stderr for diagnostics. It connects
to the selected Runtime. Its Session `cwd` is a path on that host.

ACP can create, list, load, and resume Sessions. Prompt text and resource
links keep their order. The editor observes assistant messages, tool calls,
plans, and one-time approvals. Answer a parked interactive question in Flame.
An editor cancel requests cancellation of the accepted Run. Supply an empty
`mcpServers` array and manage server configuration through Flame's connector.

## Runtime plugin commands

Use `flame plugins list` to inspect release digests, installation versions,
effective status and input presence. Only install, select and enable code you
trust. See the [package guide](../../plugins/README.md) for authoring policy.

### Upload and enable a release

Point `release` at a built directory or ZIP on the CLI machine. Keep the same
Runtime and credentials for all steps. The following example uses `jq` and a
new installation. Stop on any error.

```sh
uploaded=$(flame plugins upload "$release") &&
installed=$(flame plugins install --request "{\"source\":$uploaded}") &&
enable=$(printf '%s\n' "$installed" | jq -ce '{installationId: .id, version, release: .selected.digest, enabled: true}') &&
flame plugins set-enabled --request "$enable"
```

`upload` returns a staged reference and SHA-256 digest. `install` takes that
source object. For an existing installation, `stage` takes `installationId`,
the observed installation `version` and a new `source`. Inspect the candidate
with `plugins release` and explicitly `select` its digest with the current
version. Read the new version after each change. `configure` and `set-enabled`
require the selected digest as well. Disable before uninstalling.

`plugins backends` lists the state of every enabled plugin's program.
`plugins restart --request '{"installationId":"…"}'` starts one again, and the
plugins that require it.

`plugins set-management --request '<JSON>'` takes `installationId`, `release`,
`version` and `management`. Use `manual` to pin or `distribution` to follow
the verified bundled package at startup. A staged candidate pauses automatic
updates. Selecting a release from the distribution or catalog the installation
already follows keeps that policy. Selecting an upload pins the release.
[Distribution management](../../runtime/README.md#first-party-initialization)
requires a verified distribution source, even when an upload has the same
digest. Use `plugins track` on a manual installation to stage a catalog
update for review.

`plugins search [query]` searches Runtime's trusted catalogs. `--catalog`
takes a catalog ID. A catalog source uses `kind: "catalog"` and the exact
`catalogId`, `entryId` and `sha256` from a result. `plugins track` takes
the installation ID, version, selected release and `catalogId`. Set
`catalogId` to `null` to stop tracking. For a separate HTTPS download,
`plugins acquire <url> --sha256 <digest> --output <absolute-path>` verifies
and saves a ZIP locally. Upload it before installation.

### Bindings and command recovery

`plugins roles` and `plugins compositions` list provider choices and ordered
collections. Use `plugins choose` or `plugins compose` with the corresponding
version and exact candidate sources. `choice` survives a compatible rebuild.
Use `resolved` for a new call. When it is null, inspect `availability` before
changing the choice. `plugins point` resolves values for a consumer's point.

`plugins call --request '<JSON>'` takes `source`, `operation`, `target` and
the typed JSON `input`. Supply a fresh `--command-id` for a command. Omit it
for a query. Retain that key with its original request and Runtime scope.
Management commands and package uploads find their own keys. After a lost
response, do the same again or look at `flame commands pending`.

```sh
flame commands get --request "{\"key\":\"$key\"}"
```

Check the original receipt before you send a call again. A missing record
does not exclude a delayed request. `flame commands retire --request
"{\"key\":\"$key\"}"` keeps it from ever taking effect, or is refused when it
already arrived. Retirement has its own command key. Dispatched work reconciles
with the original backend.

[Terminal views](../../plugins/README.md#terminal-views) use their declared
query or command. Use `/view:<installation-id>:<view-id>` to disambiguate a name.
An unconfirmed action blocks another submission to the same action and row,
because the form values are not saved and could differ. `/plugins` names its
command ID. `/plugins check <command-id>` finds out how it ended, or closes it
if it never arrived, even after switching workspaces or disabling the plugin.
If a single release cannot be read, its views are withdrawn and the other
installations remain accessible.

## Local CLI packages

A local command package uses the Agent Plugins `plugin.json`. Put its directory
in a trusted user-level `plugins.directories` setting or pass `--plugin-dir`.
The executable runs on the CLI machine. The Runtime's namespace is separate.

```json
{
  "$schema": "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
  "name": "example.local-notes",
  "version": "1.0.0",
  "extensions": {
    "io.github.tangerg.flame.cli": {
      "protocol": 2,
      "entry": "bin/local-notes",
      "commands": [{"name": "local-notes", "title": "Read local notes"}]
    }
  }
}
```

The CLI captures and verifies the entry's executable bytes. It sends one JSON
request through stdin and expects one response with `protocol: 2` and a
`message`. Use its `localDirectory` for local file access and its
`workspace` for the Runtime-side reference. The manifest supports `requires`,
command aliases, arguments, and timeouts. `/reload <name>` and `/unload <name>`
control local packages for the current process.

## Verify

Read the [CLI architecture](ARCHITECTURE.md) and
[workspace checks](../../DEVELOPMENT.md#verification-and-toolchains). From this directory:

```sh
go test ./...
go build ./...
```

Use an independently built Runtime for product integration and a real PTY
when terminal input, focus, or resize is part of the contract.

## Module instructions

Read the [repository rules](../../AGENTS.md) and [CLI architecture](ARCHITECTURE.md).

- Select one immutable Runtime connection in composition. Keep the external
  translation in `internal/adapter/runtimebinding` and define narrow ports at
  their CLI consumers. Runtime operation state remains authoritative.
- Keep Cobra and Viper at process or command delivery, and Oolong in terminal
  delivery. `internal/application/workbench` owns what a user writes and decides
  in a terminal, `internal/application/journal` every other command without a
  known end, and `internal/application/mutation` how that end is found out.
- Use the captured Runtime snapshot and original command evidence after delivery
  gaps or restart. Preserve exact provider and model identity and keep credentials
  out of saved history and presentation data.
