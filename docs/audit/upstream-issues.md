# Open upstream issues

Describe the library behavior in terms another consumer could reproduce.
Record its impact on Flame separately, along with the evidence that would
justify revisiting the integration. Keep product decisions in Flame.

## MCP Go SDK fork

Scope, Frame and Flame use `Tangerg/go-sdk`, upstream
`modelcontextprotocol/go-sdk` with local patches for elicitation content, exact form
values and numeric bounds, schema number precision, frame budgets and
cancellation across shutdown. The fork retains the received `CallToolResult`,
validates result states and required content fields, preserves precise
metadata and annotations, and distinguishes missing payloads from empty
strings and structured null.
The transport also distinguishes local pre-send rejection from a lost reply,
reports HTTP status, scopes OAuth token acquisition to each request and
rejects repeated pagination cursors. Its SSE reader preserves committed
cursor updates and resets across reconnects, bounds each wire block and
closes the response stream as soon as the call finishes. The JSON-RPC
decoder checks the envelope and required error fields, and keeps payloads
intact when the caller reuses the input buffer. HTTP and stdio reject a
whole batch with duplicate call IDs before delivering any member.
Return to the released SDK when upstream supports these guarantees and
the MCP integration checks pass.

## MCP Go SDK questions of a server

Two parts of `Tangerg/go-sdk` v1.9.1-scope.17 concern a server that asks the
user while it works on a call.

`ClientSession` retires a cancelled call first and sends
`notifications/cancelled` afterwards, from another goroutine. Once the session
closes, it answers no request of the server and sends a notification only while a
call or a request is open. If a call is cancelled because its session closes, a
server that asks the user then hears neither the cancellation nor an answer. Its
Tool handler keeps waiting, and the server never lets go of the session.
[The connector](../../runtime/internal/adapter/integration/mcp/open_call.go)
keeps the question open until the notice has left, and lets the calls end before
it closes the session. Remove `awaitCancelNotice`, `observeCancelNotice` and
`awaitCalls` when `Close` announces the calls it ends. To check, close a session
while a server of protocol 2025-11-25 asks, and see its handler return.

`ElicitParams.RequestedSchema` has the type `any`, so a received form loses the
order of its properties. Runtime asks for the required ones first, in the order
in which the server lists them, and for the others by name. Remove
`propertyOrder` when the client gets the schema as it was sent.

## Frame claims of a stored release

`Store.Acquire` of Frame v0.32.2 reads and hashes every file of a release before
it returns the claim. Each claim repeats this, even while another one holds the
same release. A caller that needs a single file pays for all of them: on Apple
silicon the claim of a 66 MB release takes 31 ms, and reading one 61 KB file
through it takes 0.6 ms.

Runtime claims a release only where it uses the files, so listing installations
and calling Tools no longer pay for it. Every component module, locale and Skill
file still costs one read of its whole package.

Remove this entry when Frame proves a single file by itself or shares the proof of
an open claim, and read [package resources](../../runtime/internal/adapter/integration/pluginpackage/releases.go)
that way.

## Frame copies of an executable

The runner of Frame v0.32.2 writes a private copy of the executable for each
process and removes it after the exit. macOS checks every new executable file on
its first run, which takes longer the larger the file is. On Apple silicon the
first run of a copy takes 0.96 s for Node (147 MB), 0.51 s for a 65 MB program and
0.22 s for one of 16 MB. A second run of the same copy takes 10 to 20 ms.

Every start of an installed backend pays for this. The first call of a Node
backend takes 1.2 s. The runner also launches one process at a time. The first
message after a start of Runtime needs the model providers and the hooks, and
reaches the model after 1.2 to 1.4 s. Later messages take 55 to 80 ms.

The copy disappears as soon as its process ends, also while macOS still checks it.
`syspolicyd` of macOS 27.2 then crashes with a null pointer in
`SecStaticCodeCheckValidityWithErrors`. launchd waits longer after each crash
before it starts the daemon again, and until then no program on the machine can
start. Runtime was closed 0, 40 and 80 ms after it had begun to start a Node backend.
Both runs crashed the daemon, which stayed away for 19 minutes each time.

Remove this entry when the runner reuses one verified copy per digest and leaves
it in place when a process ends.

## Frame outcome of a failed query

Frame v0.32.2 returns `ErrOutcomeUnknown` for every unclassified handler error,
for a query as well as for a command. Over a process the caller reads `the request
failed and may have taken effect`. A query has no effect that could be unknown.

Runtime calls the providers of plans, goals and skills this way, and an unknown
outcome would end the Run as lost. [`queryError`](../../runtime/internal/adapter/integration/backend/lease.go)
drops the claim and says that the provider could not answer.

Remove it when a failed query no longer matches `ErrOutcomeUnknown`. Check a
provider query that returns a plain error and one whose process exits first.

## Frame end of a connection in TypeScript

`serve` of `@frame/sdk` 0.32.2 returns when the Host closes the connection and the
backend reads the end of its input. When the backend learns of it by writing to
the Host, `serve` rejects with the `EPIPE` of that write. A Host that gives up a
start closes the connection without a close request, so either can come first.

[`Backend.serve`](../../sdk/typescript/backend/src/backend.ts) takes both for the
end of the connection. Without that, a normal shutdown writes a failure to the
plugin log now and then.

Remove `endedByHost` when `serve` returns in both cases. To check, close both ends
of the connection before the backend has answered `hello`.

## Frame end of a busy instance

`Host.RetireInstance` of Frame v0.32.2 withdraws an instance and waits until its
last Use has ended. The Host offers no way to end calls that never return, so
their process keeps running and the instance never retires.

Runtime's [process driver](../../runtime/internal/adapter/integration/backend/processes.go)
keeps the lifetime of every instance and cancels it when a person reconnects the
plugin. Frame then ends the calls as it does when a process dies.

Remove that driver when the Host can end an instance with a cause. Reconnect a
plugin during a call that never returns to check.

## Frame refusal of another schema

`sqlite.OpenSchema` and `sqlite.Open` of Frame v0.32.2 refuse a database that another
build created with `use a new file`. The error is unexported, so a caller cannot tell it from
a locked or unreadable file. The advice is incomplete as well. SQLite applies a
`-wal` file that is left beside a new database of the same name, so the whole
folder has to go.

[Local state](../../apps/cli/internal/adapter/localstate/database.go) of the CLI
therefore adds to every failure which folder to move away, also where that does
not help. The [Runtime store](../../runtime/internal/adapter/persistence/persistence.go)
also has to include conditional advice on every open failure. Opening the
database with a changed owner schema reproduces the same refusal.

Limit both messages to schema refusals once the error can be matched. Check a
changed schema and a locked database separately.

## Scope Delegate answers

`interaction.DecodeToolSettlement` reads the result of a Tool from its settled
Effect. Scope v0.89.0 has no such reading for a Delegate. It renders that
result inside the Interaction, and only `ProjectHistory` returns it from the
complete log.

Flame stores each result with the commit that settles it, so it reads the whole
log when a [Delegate's child ends](../../runtime/internal/adapter/run/execution/settled_calls.go).
The cost grows with the log for every Delegate, not for every round.

Remove the history read when Scope can render the answer from the ended child.
Check a Delegate that completes, fails, is canceled and cannot start.

## Scope context of a model that thinks

`chat.ValidateContextReplacement` of Scope v0.89.0 refuses a replacement that
leaves out a message with provider state, or a result of its tool calls. Signed
reasoning is such state, and so is the reasoning text of DeepSeek. In a long Run
of a model that thinks, this covers nearly every message. No summary can shorten
the Run, and it ends with `model_input_too_large` when the window is full.

[The compactor](../../runtime/internal/adapter/run/compaction/compactor.go)
therefore writes no summary that makes no room. `sessions.compact` is not
affected. It works between two Runs, and the next one starts a new process from
the summary alone.

A provider needs such an exchange back whole or not at all. In a trial, a copy of
Scope let a replacement drop a whole exchange unless it disclosed tools that the
provider holds. The same Run then compacted once, from 75,000 to 7,000 tokens, and
went on. Two tests of Scope,
`TestReplayCannotSkipPartiallyMatchedNativeExchange` and
`TestContextReplacementPreservesOpaqueReplayWithItsMessage`, ask for the stricter
rule.

Remove this entry when Scope accepts the replacement. Change
`TestLongRunWritesNoSummaryThatMakesNoRoom` so that it expects one summary.

## Scope media in Tool results

The Chat Completions and Mistral clients of Scope v0.89.0 refuse a request with
media in the result of a Tool, also for a model that reads pictures. The Gemini
client sends them to every model, but models before Gemini 3 answer with an error.
The result stays in the history, so each later request fails in the same way.

The [provider adapter](../../sdk/go/plugin/modelprovider/adapter/tool_media.go)
moves the pictures into a user message after the results for the providers that do
not declare `ToolMedia`. Remove it with that declaration when the clients do this
themselves. To check, let a Tool return a picture to a model of an OpenAI-compatible
endpoint and to `gemini-2.5-pro`, and send another message afterwards.

## LibreOfficeKit workbook import on macOS

The macOS x64 worker in `@deepseek-ai/libreoffice-kit-darwin-x64` 0.2.4
can wait indefinitely for an AppKit event while opening an XLSX file.
On macOS 15 Intel, run the [native deliverables tests](../../plugins/deliverables/backend/engine.native.test.ts)
with the [pinned worker](../../plugins/deliverables/backend/office-release.json).
Both [recalculating a workbook](https://github.com/Tangerg/flame/actions/runs/52659575336/job/162964221627)
and [rendering it](https://github.com/Tangerg/flame/actions/runs/52687637069/job/163059609986)
have hit the conversion deadline. The failure is intermittent.

Both samples taken halfway to the deadline show the main thread in
`nextEventMatchingMask` at worker offset `0x4ca6ca9`, waiting until
`distantFuture`. The [sheet importer](https://github.com/LibreOffice/core/blob/bce0998afefdbc355585ca324285661a2170ba77/sc/source/filter/oox/workbookfragment.cxx#L322-L359)
yields while sheets are outstanding. The [macOS event loop](https://github.com/LibreOffice/core/blob/bce0998afefdbc355585ca324285661a2170ba77/vcl/osx/salinst.cxx#L632-L662)
can then block even in a batch worker. Limiting the thread pool still
leaves this wait in place.

Remove this entry when a published worker can complete sheet import
without user events and both operations pass under confinement on Intel
macOS, including the chart text and the refreshed formula cache.

## A2UI parser dependency

`@a2ui/web_core@0.19.1` and `@a2ui/react@0.17.3` read Zod 3 internals and depend on
`zod@^3.25.76`. No release in that range is covered by the fix for
[GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5).

Remove the `zod3` alias GenUI writes its schemas with when A2UI runs on Zod 4
([#4884](https://github.com/a2ui-project/a2ui/pull/4884)). Reject an unknown component
property and read the child references of a `Button` to check.

Retest the installed GenUI catalog and bounded Express admission when that
dependency advances. Until then, Flame limits the incoming [Express source](../../plugins/genui/contracts/express.ts)
and bounds the [surface graph and action context](../../plugins/genui/contracts/capacity.ts)
by size, node count and depth. Graph checks run after compilation.

The Express stream in `@a2ui/agent@0.4.1` spends increasing time on long
runs of spaces and tabs even with `wrapped: false`. Padding the same short
form with 1,024, 2,048 and 4,096 spaces raised median parsing and admission
CPU time from 2.3 ms without padding to 4.7, 11.0 and 32.8 ms locally.

GenUI bounds consecutive horizontal whitespace before feeding the SDK.
This also limits literal strings because rewriting them would change the
answer. Revisit the bound when an SDK release processes padded blocks in
linear time. Check streamed and complete input against the same examples.

In `@a2ui/agent@0.4.1` a name can identify both a calculation and a
component. With `lowest = min(20,18)` and then
`lowest = Metric("Lowest total",lowest,"USD")`, a single chunk turns
the value into the string `lowest`. A chunk ending after the calculation
can instead reject the parent's child reference. [ExpressBlock](../../plugins/genui/contracts/express.ts)
checks the SDK's assignments incrementally and at close. Revisit the extra
parse when the SDK enforces unique definitions across chunks and identifies
complete statements separately from healed text. Check `invalid-shadow`
in the UI lab on first render and replay.

The Express compiler excludes standard component envelope keys from
ordinary arguments. In 0.4.1 it emits checks from check rules, but has
no corresponding argument for `@accessibility`. The React renderer has
separate targets for controls and visible errors. When authoring support
lands, check a distinct spoken label, a changing description and a hidden
control in the installed renderer before publishing syntax in the Skill.

The Skill build uses the public experimental `CatalogSchemaInspector`
for Express property order and restrictions. Move to the SDK's stable
catalog model when it exposes the same information. Compare the generated
references and replay captured answers on both versions, including
positional arguments, validation and inline children.

## React Compiler results

`babel-plugin-react-compiler` 1.0.0 writes four forms wrong, and nothing
reports it.

- In a function inside a component, `const id = next.current++` takes the new
  value ([react/react#35205](https://github.com/react/react/issues/35205)).
- A block whose result is kept forgets a local that it increased. After
  `if (!entry.read) unread++` in a loop that also builds a list, `unread` is
  zero in every render that skips the loop
  ([react/react#38138](https://github.com/react/react/issues/38138)).
  `unread += 1` is remembered.
- In `{ first: useRef(null) }`, the hook moves into the block that keeps the object.
  Only the first render calls it, and the next one fails with another number of
  hooks. A list and JSX do the same. No report is known in the React repository. The
  Rust port in Oxc had the same fault
  ([oxc-project/oxc#27422](https://github.com/oxc-project/oxc/issues/27422)).
- An event handler that reads `waiting!.digest` makes every render read it, and
  the first one without `waiting` fails
  ([react/react#34194](https://github.com/react/react/issues/34194)). A fix is
  proposed in [react/react#38191](https://github.com/react/react/pull/38191).

In Flame the second tab of the terminal was named "Terminal 3", and the plugin
settings failed on opening the dialog that takes another release.
[`compileReact`](../../sdk/typescript/build/react.mjs) puts the operand or the
name of the hook in parentheses in the first three places. The compiler does not
take that form, so it leaves the function as written, and the build warns with the
place. It writes the asserted value as `(0, waiting)`. The compiler does not look
into that form, compares the whole `waiting`, and keeps the function.

Remove `losesStep`, `losesRef`, `readsEarly` and their build tests when a release
gives the examples their written result.

Two rarer faults stay open. A kept block that depends on a local and changes it
compares the next first value with the last final one. `[x, (x = y)]` can refer to a
name that nothing declares
([react/react#38905](https://github.com/react/react/issues/38905)). No component of
Flame is written in either way.

## TanStack Hotkeys recording guard

The [recording guard](https://github.com/TanStack/hotkeys/blob/main/packages/hotkeys/src/_recording-guard.ts)
keeps a captured key pending if WebKit drops its release. A new press of the
same shortcut can then be ignored after recording ends. The
[Web build](../../apps/web/vite.config.ts) clears that pending entry on a new
non-repeating keydown and preserves the guard for repeats.

Remove the transform when the selected release handles that press itself.
Verify in the packaged macOS app by recording Command+K, canceling its
reassignment, and immediately pressing Command+K to open session search.

## Pierre Diffs file headers

In `@pierre/diffs` 1.7.3, `processFile` splits a mode-only header for
`scripts b/start.sh` at the first space followed by `b/`. It reports
`start.sh b/scripts b/start.sh` as the new name. When Git replaces a regular
file with a symlink, it emits two file patches. Passing both to `processFile`
preserves both sets of lines but gives the result the type `deleted`.
The split view can then omit the addition side.

Flame binds the [review](../../apps/web/src/lib/highlight/PierreReview.tsx)
to the paths and sides of the comparison. Recheck the library with a chmod
on the path above and a regular file replaced by a symlink when its parser
accepts file identity separately from the patch.

## Pierre Diffs room for a new note

`CodeView` of `@pierre/diffs` 1.7.3 contains the layout of what it draws and sets
the height to scroll through by itself, once its `ResizeObserver` has told it of a
taller file. A note that has just become an editor at the end of a review has no
room to scroll into before that, and the view does not tell when it has.

`show` of the [review](../../apps/web/src/lib/highlight/PierreReview.tsx) waits in
an observer of its own. Browsers call observers in the order in which they were
made, so the height is set by then, and the editor stands in view in the first
frame that shows it. Remove the observer when the view can scroll to a note or
tells that it has measured one. Check a note under the last line of the last file
in a window so low that the review scrolls.

## Legend List boxes around rows

`@legendapp/list` 3.10.0 takes a class for the element around everything that
scrolls, and none for the boxes in it. It writes styles on these itself: a
`min-width` that it measured while a hidden list came back, which keeps rows from
wrapping in a narrower window, and paint containment, which cuts off card edges
and focus rings at the border of a row.

Flame takes the [boxes](../../packages/ui/src/advanced/reading-list.css) as the
children of that element and theirs. It overrides both styles there, and
[moves the boxes](../../packages/ui/src/advanced/reading-end.ts) for what arrives
at the end. Name the boxes instead when the list takes a class for them, and drop
each override when the list no longer writes that style.

## Legend List wheel listeners

The web list of `@legendapp/list` 3.10.0 replaces its passive `wheel` listener with
one that can stop the wheel whenever it begins to scroll by itself, and puts the
passive one back a second after that. It needs to stop the wheel only while it runs
an animated scroll, but does this for instant scrolls as well, such as those that
keep a reader at the end.

WebKit keeps the kinds of wheel listeners around an element in its style. Each
exchange therefore styles the whole list again, which takes 45 ms with 7,000
elements. Opening or closing the Dock beside such a conversation took 80 to 105 ms
and takes 30 to 60 ms without the exchange. Chrome goes through the list to
update its hit testing.

[`ReadingList`](../../packages/ui/src/advanced/reading-list.tsx) keeps a listener
of this kind of its own, so that the exchange changes nothing. The first turn of a
wheel then waits for the page, which adds 7 ms in Chrome.

Make that listener passive when Legend keeps one listener, or exchanges it for
animated scrolls alone.

## Oolong line breaks in Chinese prose

Oolong UI v0.48.0 prefers spaces when wrapping a line, then falls back to
grapheme boundaries. In a narrow transcript this can leave closing punctuation
alone on a row. For example, `text.Of("甲乙。", grid.Style{}).Wrap(4)` produces
`甲乙` and `。`. Inserting breaks in the Markdown source would change the text
used for search, selection and copying.

A run of Chinese text without spaces also wraps as one word. When it does not
fit beside the Latin word before it, the whole run moves down and the row above
ends early, so mixed prose has a ragged right edge.

Flame [reflows prose](../../apps/cli/internal/delivery/reading/prose.go)
in submitted prompts and top-level Markdown paragraphs. It uses Unicode
line breaks within Oolong's styled rows. Oolong still places the input
caret, list markers, quotation bars and code.

Remove the adapter and its `uniseg` dependency when Oolong supports
punctuation-aware wrapping in both paragraphs and Markdown. Resize a
mixed Chinese and Latin reply across a break, select the row of a search
match, and quote it. Check that the closing punctuation stays with the
text, copying restores the original paragraph and streaming the next
sentence leaves earlier rows in place.

## Oolong tab stops

`text.TabStop` is fixed at eight cells through Oolong UI v0.48.0. Go code in a
reply, a file preview or a diff indents twice as far as readers expect and
wraps early in a narrow terminal. Expanding tabs before rendering would put
spaces into copied code.

Remove this entry when the tab width can be set for displayed text. Open a Go
file in the reader, check that each level indents by four cells and that a copy
still contains tabs.

## Oolong match reveal

In Oolong UI v0.48.0, `Transcript.RevealMatch` finds its target by the text of
the item. When that item changes, the target is dropped: a match in view no
longer stays there across a resize, and a step taken since the last frame never
scrolls. `RevealBlock` survives the same change. In a log that keeps growing,
the key for the next match then does nothing.

Flame's [reader search](../../apps/cli/internal/delivery/terminal/transcript_search.go)
notes in each frame whether the match belongs in view and reveals it again
after the rescan. Remove that record when Oolong keeps a revealed match until
the next scroll command. Select a row of a running command, wait for new
output, press `n`, then make the window smaller.

## Oolong editor reflow

In Oolong UI v0.48.0, place the caret near the end of a wrapped draft in
a height-limited editor, then narrow the window. The caret can leave the
viewport as earlier lines wrap. Setting the cursor again splits the undo
group even if the position is unchanged.

Flame uses the last editor frame and Oolong's layout and scroll APIs to
reveal the caret or preserve the first visible text after manual scrolling.
Remove this adjustment when the editor handles both cases across a resize.
Check selection replacement, a single undo across widths and a draft
restored after a history preview.

## Oolong picker refresh

`Picker.Refresh` of Oolong UI v0.48.0 starts the list over: the cursor moves to
the first row, the view to the top, and subscribers hear of it. `List.SetItems`
keeps the cursor on its item, but a picker with a Source refuses it.

The session list and the agent dashboard refresh whenever a session changes. The
[session pane](../../apps/cli/internal/delivery/terminal/session_center.go) puts
the cursor and the view back and reports one change, because a reply in progress
belongs to the highlighted session.

Remove `refreshRows` and its flag when `Refresh` keeps the cursor on its item. To
check, write a reply to the second agent in the dashboard and rename the first
one from another client.

## Oolong accept key

A `Completion` of Oolong UI v0.48.0 accepts only a candidate that the last
written frame showed. A `Tab` read together with the last letter of the query,
as happens when a slow SSH connection delivers several keys at once, is used up
without effect. The text typed next continues the query, so `@arch`, `Tab`,
`@app` ends as the word `@arch@app` with no file attached.

`Refresh` offers the candidates anew, so a key right after it is lost even when
they are the same. The commands of plugins arrive some seconds after a start of
the CLI. [`replaceCommands`](../../apps/cli/internal/delivery/terminal/composer_completion.go)
refreshes only when they change the suggestions.

Remove this entry when the key waits for the frame with the candidates. Write
`@arch` and a tab to the terminal in one piece and check that the file is
attached.

## Oolong form feedback

When a field of a `Form` of Oolong UI v0.48.0 fails its check, the field shows
the problem below its control and the form repeats it in the row at its end. In a
form of two fields the second copy stands below the other field and seems to
belong to it.

The [connection form](../../apps/cli/internal/delivery/terminal/runtime_providers.go)
checks its answers when it is submitted and gives the first problem in the notice
of the dialog. Give the checks back to the fields when the form no longer repeats
them, then submit the empty form.

## Oolong formulas

`latex` v0.31.8 refuses a formula with `\left`, `\right`, `\big`, `\text`,
`\mathrm`, `\boldsymbol`, `\le`, `\ge`, `\iff`, `\implies`, `\bmod`, `\pmod`,
`\tag`, an accent such as `\hat`, or any environment. Every script takes a row of
its own, so `H_0` is two rows high and cannot stand in a sentence. `markdown`
v0.36.3 reads only `$$` alone on a line and has no hook for a formula in the
text or for `\[`. Models write most of their formulas in these forms. The
limits of `\sum` stand to its right instead of above and below it.

Flame [rewrites the formulas](../../apps/cli/internal/delivery/reading/formula.go)
into what `latex` accepts and sets those in a sentence itself. It splits aligned
[equations](../../apps/cli/internal/delivery/reading/equation.go) into rows.
`cases` and matrices still show their source.

Move these rules out of Flame when `latex` knows the macros, can lay out a formula
on one row, and `markdown` passes on formulas in the text. Check
`$$f(x) = \begin{cases} x^2 & x > 0 \\ 0 & \text{otherwise} \end{cases}$$` and a
table cell with `$|x|_2 \le 1$`.

## Oolong emphasis beside Chinese punctuation

`markdown` v0.36.3 follows CommonMark, which looks for a space or punctuation
outside a closing mark that has punctuation inside. `**注意：**后面` and
`这是**“引用”**说明` therefore show their asterisks. Chinese, Japanese and Korean
write no space there.

Flame puts an empty comment between the mark and the letter in the
[source for Oolong](../../apps/cli/internal/delivery/reading/inline.go). Remove it
when both examples are bold without it.

## Oolong task lists

`markdown` v0.36.3 draws the bullet of a list and then the box of a task, as in
`• ○ write the test`. Nothing in its look leaves out one of the two for tasks only.

Flame [draws the box in the place of the bullet](../../apps/cli/internal/delivery/reading/prose.go)
and takes it out of the text. Remove this when a task has one sign.

## Oolong unknown code languages

`highlight` v0.28.6 asks Chroma for the language of a block and, for a name that
Chroma does not have, compares it with the file patterns of all lexers. That takes
4 ms, against 2 to 10 µs for a known name. `Lines` does it again for every
update, so a streaming block in an unknown language pays it with each delta. Chroma
then guesses a language from the text and colors it accordingly.

Flame passes Mermaid sources as plain text. Other unknown names still take the
slow way. Remove this entry when an unknown name is remembered and shown without
colors.

## Oolong tables

`markdown` v0.36.3 gives every column of a table that is too wide the same width,
so a path breaks inside a word while the column beside it stays half empty. At
less than that it shows one value on each row. The cells are not available, only
the rows that are drawn.

Flame [reads the cells from a layout with room for all of them](../../apps/cli/internal/delivery/reading/tables.go)
and fits the columns to their words and paths. Remove this when the columns of a
wide table follow what stands in them.

A `text.Row` has one range of text, and only whole rows can be joined. Two cells
that wrap side by side would each need a range of their own. Search therefore
misses a phrase that continues on the next row of a cell, and a selection takes
the cells beside it, unless the cell is the last one on its row. Give each cell
its own range when a row can have several. Check a search for `大的分潮` in a cell
that wraps after `大`.

## Oolong pictures of diagrams

`WritePNG` of `mermaid` v0.30.4 uses an Arimo of Sketch that was cut down to 317
characters. Chinese, Cyrillic, Polish or emoji labels become boxes, without an
error and without a way to ask for the characters that the font has.

Flame shows a picture only for a
[source in Latin-1](../../apps/cli/internal/delivery/reading/diagram.go) and keeps
the drawing with characters for all others. Remove the check when a font can be
given to the picture or a missing character is an error. Check a flowchart with
`A[读取常数]`.
