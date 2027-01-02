# Flame visual design

Keep the conversation readable while work continues around it. A user should
be able to open a file, inspect a tool decision and return to the same passage
with their draft intact. Browser and Wails use the same layout.

| Decision | Source |
| --- | --- |
| Theme colors, readable ink and contrast | [Scale](src/features/theme/domain/scale.ts) and [palette](src/features/theme/domain/palette.ts) |
| Type, spacing, density, shapes and motion | [Theme of Flame UI](../../packages/ui/src/theme.css) |
| Planes of the window, its bar, the reading margin and the end of a conversation | [Shell](src/ui/agent/shell.stylex.ts) |
| Shared fields, actions, menus and documents | [Flame UI](../../packages/ui/README.md) |
| Icon geometry and optical sizes | [Flame icons](../../packages/icons/README.md) |
| Session, navigation and recovery state | [Client architecture](ARCHITECTURE.md) |

## Boundary roles

The window is a floor with the work lying on it. The floor carries navigation,
and Settings and the workspace are laid out the same way. **Islands** rounds
the planes of the work, leaves a strip of floor between them and stands their
headers on it. Resize grips appear in those strips on hover, focus or drag.
**Classic** lays the same planes edge to edge, headers included, with one
hairline where two of them meet. [A plane](src/ui/agent/planes.ts) paints itself
and draws its own edge. A feature that paints its page again, or separates it
from its neighbour, doubles both.

Within each region, group related material by spacing. Use a filled surface
for independently readable records, a recessed fill for fields and an overlay
shadow for floating content. Keep the composer and tray distinct by fill even
during editing. Reserve outlines for keyboard focus, validation and forced
colors. Show errors with text and a semantic icon so meaning survives a
theme change.

Both schemes follow the same hierarchy. The system preference tracks OS
changes. Neutrals come from the theme. Use accent ink for active links,
focused references and selection. Use the theme's action colors for primary
commands. Check normal text at 4.5:1 and interactive boundaries at 3:1 on the actual
background, including hover and selection. Verify light, dark, custom accent
and forced colors.

Use the system face for prose, monospace for code, paths and identifiers,
and tabular numerals for quantities. Let translated labels and increased type
wrap. Density changes affect navigation and controls independently of reading
measure. An icon-only action needs an accessible name on its control.

## Workbench and navigation

- Open the window in one piece. Draw the mark in the document itself, lay the
  app out behind it and let the app take its place once nothing in the first
  picture is still being read. Two seconds after the page is there, open it
  anyway and let each part show its own loading state. Never hold the window
  for models, branches or the Dock, and never claim that a list is empty
  before it was read.
- Keep the active Session identifiable when its list scrolls. Show pending
  decisions before routine history. Preserve the user's expansion and search
  choices across resize. A compact drawer must return focus when dismissed.
  Slide the work over the desktop sidebar, whose rows stay where they are.
  Keep labels on one line and remove a closing section from keyboard
  navigation as soon as it folds.
  Close the section gap as its rows recede. A folded heading takes one
  navigation row, with the full height available to click. Keep the heading
  under the pointer still.
- Start section names, icons and session titles on one leading edge. Give a
  row's state a single mark in one trailing column: running, waiting, failed
  or unread. Leave words and counts to its hover card and accessible name. On
  approach the row's action replaces the mark, and a folder's chevron its
  icon, in the same place. A folded group shows the most pressing mark inside
  it. Show a failed load as one row that retries.
- The Session title and sidebar row expose the same actions. Keep the title
  visible while its details load. Call an unnamed Session a new one everywhere
  and write its name in place when it arrives. Show the welcome title only
  for a draft or a confirmed empty Session. Let the dialog finish closing
  before releasing its opener.
- Start a conversation on an empty page. Open it at once, without a dialog,
  and keep whatever is already typed. The first message creates its Session
  behind that page, so the page turns once, with the message on it and the
  Dock as it was. When that fails, leave the text in the composer and say why.
- Keep the composer at the bottom of the conversation from the first moment,
  so sending moves the message and not the field. Until then name the working
  folder in the title and let the name change it. Put the rest of the
  environment on the tray behind the composer's top edge, start its sides
  where that edge is straight, and fold it away with the first message. A row
  that follows on the tray takes the same height, so the two trade places.
- Suggest the folder and Project last worked in. Once chosen they stay, and
  never change by themselves. Ask for a folder with the system's own panel,
  and by path only where that cannot be used. **New session here** takes the
  exact folder and Project being browsed.
- A Session keeps its folder and Project for good. When the folder is gone,
  say so above the composer and offer to go on in a new Session with the text
  that could not be sent.
- Show that work has started in the place its first words will take, under the
  message or, for a goal, at the top of the page.
- Head the Dock with its tabs, and follow the last one with the button that
  opens another view. An empty Dock lists the views people open every day and
  keeps the others behind one row. Shorten long names before scrolling, keeping
  the directory visible when two files share a name. When the tabs overflow,
  offer every open tab in order, with the current one marked. Choosing it
  brings it back into view. Enlarging the Dock leaves its tabs and controls in
  their places.
  Closing the last tab closes the Dock. A Session comes back with its Dock as
  it was left.
- Say in the task overview what waits, what runs and where the work stands, one
  row for each. A row leads to the place that has more. Plugins add to it with
  one row too.
- Size the Dock from [available panel space](src/features/shell/workbench/panel/shellGeometry.ts).
  Give every view the same width, so changing tabs never moves the
  conversation. Save a width only after an explicit resize. When the reader and
  conversation cannot both fit, give the reader the available width. Restore
  the split when space returns. Respect an explicit full-width choice. Open and
  close the Dock in one step, so that the conversation wraps once. Keep the
  reading width of a hidden pane.
  Dragging follows the pointer. A pointer toggle preserves the draft selection
  unless the newly opened view needs focus for input. Keep the same passage
  through a width change. Keep a visible search hit at the same height while
  opening, closing or resizing a pane. Respect a reader who scrolled away.
  A new search jump replaces the old reading position. Keep Find beside
  the Session title so the first line stays legible. Both share one toolbar
  row. A clipped title still opens the Session menu and shows its full name
  on hover or keyboard focus.
- A plain file open reuses the preview. Pinning reserves the tab and reading
  position. Reopening a pinned path returns to that reader. An explicit line
  jump replaces its position. Keep the visible passage through reflow and
  restore scroll only for the matching file version, range and mode.
- Review changes on one page. A file's header stays in view while its lines
  pass, and the fills of changed lines reach the edge of the Dock. A comment
  sits under the lines it is about and waits in the draft with the others as one
  reference. Folding, refreshing and changing the layout keep the reader's
  place.
- Qualify same-name files with the shortest distinguishing directory suffix.
  Reveal the full path on hover or focus. Keep a withdrawn panel's last known
  title while it remains open. Distinguish installed views by source.
- Close the focused surface. Give a menu, autocomplete or dialog first use
  of Escape. Return to the captured origin when possible and respect a newer
  focus choice. Preserve the Dock tab when returning from full-width reading.
  Closing, moving or pinning a background tab keeps the current panel in view.
  Drag from the label and switch on click. Cancelling a drag restores the
  strip's position as well as the order.
  Give keyboard users the same resize, pin and close operations as pointer users.

## Reading a conversation

Keep prompt, response and tool activity on one reading measure. Group by
turn and use tighter spacing within a response. Let a table or diagram that
needs more than the column use the empty room beside it: a table from the
start of the text, a diagram around its middle. Only then scroll within the
content block, as wide code does. Fill the reading column with every table,
including short summaries. Keep actions in the last column when they clear
the label, on either side of it, and otherwise in the gap above the table.
Keep a leading number column near the start of the line. For clipped code
and tables, keep a thin position indicator visible and widen it in place on
approach. Count only body rows in a table's reading range. Open the
expanded reader at the first row shown in that range. Copy selected cells
as a grid, including when the selection starts or ends partway through a
cell. Keep line numbers and pinned headers clear of selected text. Highlight
the focused reading surface outside its scroll mask.

Give an expanded table at least one reading column when space permits.
Align the first header with the leading edge of the document. Use the extra
width for columns before asking the reader to scroll. Leave the type at the
user's chosen size. Let the header set the reading direction of both views.
Keep numbers aligned with their headings and respect explicit cell alignment.

Keep short row labels in view when the table overflows and each other
column can fit beside them. A thin rule separates the label from the values.
Leave tables with links free to scroll to the focused cell. Fit whole
columns of regular data between the edges. Give evenly spaced numbers the
remaining width after the row label. Let the scrollbar track the pointer and
settle between columns on release. Keep mixed widths free to scroll.
Keep short dates, times and words together in the header. Wrap longer
labels before they can force an extra-wide column. A scrollbar must not
change line breaks. At the same width, readers should see the same rows,
regardless of which way they moved the divider.

Tighten the gaps in numeric series before asking for a horizontal scroll.
Wait for the separator to set a streaming table's alignment. Keep any
preceding text in place. Reserve room for the row label from the first
heading. An empty cell or a sign alone should not widen a column.
Keep the top corner of a long table with the header and leave room for
both scrollbars. Keep the last row in view when the reader is at the bottom
and the horizontal thumb appears. Preserve the first or last column
through a resize at that edge unless a visible search match needs to
move into view.

When opening a finished text conversation, show one placeholder until
the first passage is in position. Keep the draft, Find and pending
decisions available. If formatting cannot load, keep the original text
readable and selectable. Offer one retry for the whole conversation.
Preserve the draft selection on a click. After a keyboard retry, restore
the selection only if focus came from the editor and is still on the
notice when it closes.

Show history in whole turns, so an answer never appears without its question.
Read earlier turns by themselves once the reader is within a view of the first
row, and leave the passage at their eyes where it is. Say so only when it takes
long. If it fails, offer one retry in the same line. After a reconnect, show
everything again that was there before.

When a reply's table separator is off by one cell, use the matching header
and data widths to recover the grid. Preserve the original Markdown for
copying. Leave ambiguous rows as written so no values disappear.
Read a standalone, rectangular HTML table in an assistant reply the same
way when it has plain text cells and one header row. Keep source examples,
other markup and incomplete tables literal.

Give prose, code and the composer one column of 45 Han characters. Han text
fills it; Latin lines stop at 40 em. Never move a line that is already full
while the rest of a reply arrives. Set Han emphasis upright and heavier, close
the gap between neighbouring full-width marks, and keep a quantity with its
unit. Use proportional figures in prose and tabular ones in number columns.
Start and end table text on the prose edges and let row fills reach past them.

Use three inks in code: the accent for keywords, its complement for names and
green for strings. Leave the rest in the text color.

A single dollar sign opens a formula only when it stands right before it and
apart from the word before. Prices and shell variables stay text. Read the marks
of LaTeX as well, since many models write them, and center a formula that has its
lines to itself. Show what cannot be read as a formula the way it was written, as
quiet code. Chinese follows an address without a space and puts a tilde between
two numbers: end the address there, and strike text through only between two
tildes. While a diagram is written, show one line in its place and never its
source. Open the drawing in place once it is complete.

Use a quieter heading scale in replies than in standalone documents.
Keep list markers, checked tasks, quote rules and inline code neutral.
Underline links.
Use the workspace file icon and emphasize the filename in detected paths.
Keep directories and line numbers selectable. Preserve authored link labels.

Keep turn navigation in the conversation's leading margin. Distinguish the
current turn from the one being previewed. On hover or keyboard focus, show
the prompt, its position among loaded turns and a short reply excerpt.
Keep the marks close together. Fade overflowing edges without adding a
scrollbar. Let readers browse the rail independently until they leave it.
Follow a drag immediately. Animate nearby jumps only when motion is enabled.
Hide the rail when the margin narrows. Leave the title and reading measure in place.

Reserve the last line of a folded prompt for **Show more**. Opening it keeps
the first visible lines in place. Closing a long log brings back its beginning
under the same control. Remove the fade and the control when the full text
fits, including after a Dock resize. Reveal search matches immediately.

Sending takes the reader to the new message: glide to it within two viewports,
and go there at once from farther away or with reduced motion. Put the message
at the top and write the reply into the free view below it, so nothing moves
until that is full. From then on, follow the end while the reader stays at it,
with one glide for each new line. Stop once the start of a passage reaches the
upper third, so that it can be read from its first line. Scrolling up,
selecting text or working in a row must leave the passage in place. Scroll
text behind the floating jump control down to the composer edge. Keep the gap
after the last reply inside the transcript, and keep room there for the
actions of a reply while it is written. Pointer jumps between turns or to the
end preserve focus and selection in an active draft. Otherwise the jump to the
end returns focus to the reading region. Glide to a measured reply within one
viewport. Go directly to a more distant or unmeasured reply. A paused reader
returns to the same position after inspecting another surface. Keep the main
conversation in place when opening a child.

Smooth reveal keeps words together. Typewriter advances by grapheme. Bring in a
link, a formula and the head of a table whole, and hold a mark until it is clear
what it opens. Never take back or change what a reader has already seen. Keep
punctuation attached across stream boundaries, settle the final burst promptly
and show corrections or reduced-motion updates immediately. Fade in the
actual text everywhere, including code and tables. Fade a cell's text
together from its first character. Keep the first digit visible as the
next arrives. The fade must not change line breaks. When a reader returns,
show everything already received and animate only new arrivals. Every digit
and symbol must be accurate from the first frame. The transcript always
retains the complete source.

Keep the live Run mark anchored beside the workspace controls. A waiting Run
needs a decision. For a running Run, use its active tool items, including work
resumed after approval. Slow the mark while waiting and keep it still with
reduced motion. Show a brief check only for an observed, confirmed completion.
Keep unresolved outcomes reachable. Show the initial thinking cue with the
sent message. Put the first line of the reply in the cue's exact place and
replace it without painting both over each other. Nothing claims to think, run
or send while the Runtime is out of reach.

Give the steps between two passages one activity line at their place in the
transcript. During the work it names the step under way, each long enough to be
read. After a few seconds without a new step it counts how long the model has
been thinking. Write the next words over the last ones, so that the line
never blinks or stands empty, and end with a count of what was done. A single
step keeps a line of its own with the action, target and outcome.

Once a Run has answered, put its steps and remarks behind one line that says
how long it worked. The answer and the changed files stay. Leave the steps open
for a reader who is among them or asked to see every step. A Run that
stopped or failed keeps its steps in view.

Open a step to inspect the actual arguments, reported output, range or
failure. Scroll just enough to show the details above the composer. Keep the
heading in view for long results. A declined proposal and a failed execution
after approval must read differently. Group citations with the block they
support. Show the command that ran and mark an edited approval as such. Keep
the original arguments available for inspection. Exclude time spent waiting
for a decision from execution time. Display provider-defined targets as text
unless their owner supplies a safe open action.

Let the reader change a proposal where it stands and run it as they wrote it.
Show it once more only if it then reaches further than what they have seen,
through a new risk, a conflict with a rule or a permission that needs consent
of its own. Keep the approved edit in the conversation. Show the proposed
lines during review and keep the original proposal available when the owner
revises them. When comparing file edits, place the original above the
revision. Give each the full reading width, with the edit to be approved
closest to the decision. Keep file headers and line markers visible in a
patch.

Below a finished reply, give each changed file one row. Include only changes
confirmed by successful calls. Open the recorded lines in place and step
through successive edits in order. Show a single revised edit immediately.
Keep the action for today's workspace separate. A later change on disk
must never rewrite the record of an earlier turn.

Show a subagent on one line at the step that started it: its task, how it
stands, and the step it is at or why it failed. The line opens its page in the
Dock. The page is a conversation that begins with the task. A subagent it
started itself opens from there and leads back there. List the subagents of a
Session newest first, each with the beginning of what it came to.

Copy a settled message from its source. A block action copies only that block.
A selection copies and quotes an answer as it reads, with the numbers of its
lists, the boxes of its tasks and the table's columns. A formula is taken whole,
as TeX. Code keeps its own lines. Words from inside one item stand alone. Follow
the [UI selection rules](../../packages/ui/README.md#interaction-and-appearance).
Check cross-message selection in the native WebKit host. Controls, gutters
and paragraph gaps must stay clear. Keep actions reachable by keyboard and
touch without shifting adjacent text. Editing or regenerating waits for the
relevant Run to settle. A Run stopped before its answer still offers
regenerate on its last row.

Offer selection actions when a drag ends inside one reader. Keep the selected
words visible and still. Escape dismisses the actions and keeps the selection
available to copy. Returning to a quote should never open the actions again.

## Authoring and decisions

Group attachments and permissions at the start of the toolbar. Keep the
model beside Send. Let the draft grow above these controls without clipping
the caret or moving Send. Confirm permission changes on the control and in
history, leaving the approval buttons clear and the unread count unchanged.
Anchor each picker to its toolbar button. Keep the button highlighted and
the gap constant as the draft grows. Align Add and permissions to the
start of their buttons and the model picker to the end. When a pointer opens
a picker from the draft, Escape restores the selection. With keyboard
navigation, Escape returns to the trigger.

List only default approval modes in the permission menu. State the shared
scope once and use a short, stable description for each choice. Mark the
selected default with a check. The toolbar still reflects read-only
restrictions on the current session.

A narrow or short window gives suggestions and the tray their own
scrolling space.

Place attachments above the draft and the sent message. Show pictures first,
then chips, each in authored order. Hover to read the text. Press a reference
to return to the quoted passage. If a phrase occurs several times, identify
later occurrences on their chips. Keep the position visible when the label
is shortened. Reveal the words inside the table, code block or folded message
before moving the conversation. Preserve the draft selection when adding
a quote. Name each remove action with its attachment.

Enter on a reference should take the keyboard to the quoted block so Tab
reaches its own actions. Show the actions and the quoted text together when
they fit. Give the text priority when they do not. Mark keyboard focus in
the margin beside the start of a reply or the end of a prompt.

Identify a pasted block by its first line and length. Open long text at the
top. On Save or Cancel, restore the draft selection for a pointer and focus
the chip for a keyboard. Accept the next keystroke while the dialog fades.
Moving the text into the message places the caret at its end.
Undo each paste, edit, move or removal in one step. Keep the other attachments
in order, including pictures added while editing. Sending starts a new undo
history. If delivery fails, restore the original message once and keep any
new writing.

The model picker marks the exact current selection and retains an unavailable
model ID. Search across provider, name and ID. Match a whole name or ID
first, then a continuous phrase, then separate terms. Keyboard confirmation
returns to the draft. A pointer choice keeps the effort controls available.
Inspecting details returns to the same query and focused option. Preserve the user's
editor selection through a popup and let input methods finish composition
before acting on Enter or a search change.

Answer every request in one place, on top of the composer, whichever agent
asks and wherever the reader is. The conversation only marks the step that
waits. Show one request at a time, name the subagent that asks and count the
others. Leave the caret in the draft when a request arrives. Escape denies an
approval, and Enter allows once if the draft is empty. Ignore both keys for a
moment after the request appears, because they were meant for something else.
Clicking **Allow once** or **Deny** while writing preserves the draft
selection. After a keyboard decision, focus the next request, or the draft
after the last. Keep a one-time decision within a single click. Put longer
permissions behind the adjacent menu and show the proposed scope before
confirmation. Show file replacements in context. Keep the edited value and
selection when returning from a preview or correcting an error. Escape cancels
a pending preview or returns one step without submitting a decision.

Write the answer to a question, and the changes to a plan, in the draft. There
a number alone picks that option of a single choice, anything else answers in
the reader's own words, and a slash opens no commands. A draft begun before
the question came up stays the next message, and the card then has a field of
its own. An approval takes no words, so a draft is always the next message.
Hold a message sent before the answer, say so on its button, and send it once
the request is settled. Pressing the button again takes it back. An answered
card stays as it is until it goes. Put the words back in the draft when the
Runtime refuses the answer.

Take a message out of the draft on Enter, also while its Session is still
being opened. What is written next belongs to the next message. If the first
cannot be sent, put it back above what was written since.

Keep Send and Stop in the same position with separate press targets. Show
Stop as soon as a message leaves, and ignore a second press until there is a
Run to stop. When an action disappears under keyboard focus, return focus to
the draft. Leave the user's focus alone if it moved elsewhere. An opening
message pending acceptance has no delivery verdict. Reserve delivery notices
for steer input.

| When | Show |
| --- | --- |
| A question arrives | Leave focus in the editor. Preserve partial answers on collapse and in another Session, and identify unanswered questions before submission. |
| Approval is required | Show the captured target, change or command, reason and relevant timing. Offer edits only where supported. Keep the settled decision beside the actual result. |
| Input is queued or awaiting confirmation | Keep the text in one row on the composer's tray from the moment it is sent. Keep Stop and connection recovery reachable. |
| A Steer reaches model context | Move the message into the conversation in the same frame, so it is never in both or in neither. Put definitively unapplied input after its Run. Let the user add it before the current draft without sending. Keep unresolved delivery visible. |
| A command fails | Name the affected work and the available recovery action. Keep earlier failures beside their own Run. |
| A Run fails | Say why in one line, below its work and above the actions of its reply. Beside the last one, put what fits the cause: Retry before any work, Continue after some, the settings when a key was rejected. Count down a wait the provider asked for. |
| A Run is sent again | Keep its message where it is and put the wait for the new reply below it at once. Show none of the steps between. |
| The Runtime refuses, or a send, rollback or fork stays unconfirmed | One row on the composer's tray: what happened, and at most one thing to do. Never the operation's key, state or JSON. |
| The connection is lost | Keep the page as it was, half-written answers included, and say so in one row on the composer's tray. Take a message, a supplement, a stop or a regenerate as usual, show it as pressed, and carry it out on the next connection without asking again. |
| An action may have taken effect | Mark its row in the conversation. Give each action a link on the composer's tray and ask the user to check them together. Keep copying and branching available. Restore sending, editing, rollback and regeneration after confirmation. Keep the original outcome on record. |
| A Session takes no more messages | Say so on the composer's tray and offer a new Session in the same place, with the draft or the unanswered message in its composer. |

A failure counts as read once it is on screen. Keep diagnostic details
collapsed, and leave them out when they only repeat the reason. When a retry
rewrites history, wait for that revision before resubmitting.

## Settings and review

Sort the pages of Settings into three groups: the app, the agent and what
extends it, which is where the page of a plugin belongs. The rail names each
page beside its icon. The page repeats that name as its title and keeps to the
reading width. A key, a value or a switch ends on one edge down the whole page,
and what is needed less often comes in on approach to its left.

In Settings, Find selects the current search text so typing replaces it.
Keep focus in an open menu or dialog until it closes. Search by the displayed
label and location. Reveal the matched group before moving focus.
Preserve keyboard selection while results narrow. Escape clears
the settings search. From an empty search, Escape returns to the previous view.
Return to the control that opened Settings. A draft that had focus must
accept the next keystroke at the original selection.
Show the connected Runtime separately from edits to its address. Identify
the Runtime and release when editing a plugin. A busy operation keeps the
last confirmed value visible until it settles, and says that it is busy only
once the wait is long enough to notice.

Derive shortcuts from the command and editor registries. Search labels,
printed chords and typed key names. Name the current command before moving
its shortcut. Release recording while the user decides.

Use the [Lab comparisons](lab/README.md#design-comparisons) to inspect
selection, commands, disclosure and recorded material. Follow the
[native review](lab/README.md#native-review) for keyboard return, text zoom,
theme changes and native window behavior.
