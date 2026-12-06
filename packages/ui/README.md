# Flame UI

Controls import Base UI directly at their implementation owner. A package-wide
primitive alias layer would republish the same semantics without owning them.
`ButtonPrimitive` remains public because it owns Flame's disabled and loading
interaction behavior. Font-scale and heading hooks used to implement controls,
and the code-wrap preference setter, are private implementation details.

`@flame/ui` owns the shared presentation vocabulary used by Desktop and portable views: Base UI interaction primitives, token-dressed controls, typography, icon layout, document focus rules and compact panel composition, record disclosures, facts, metrics and readable tables. `@flame/icons` remains the owner of drawings, optical masters, SVG exports and discovery metadata. Product icon-name mappings remain with their consumer.

The `stylex` package export condition supplies the authored components and document
CSS to a host that already compiles StyleX. That host compiles shared and local
atomic styles together. Normal exports supply built ESM and complete CSS for
consumers without a StyleX compiler. Both distributions come from the same sources;
a host selects one profile for its complete module graph.

Appearance preferences and theme selection belong to the application. Installed
components use the host's React/UI provider context and controlled font scale.
The host owns theme choice and persistence.

`surface.texture` reads the host's optional `--surface-texture` background image,
with `none` as its fallback. While the host marks `data-paper-texture` on the
document root, `Panel` and its controls paint this material
behind content; control and card skins keep their existing solid surfaces. The
application owns paper choices, strength, theme adaptation and persistence.

`ButtonPrimitive` keeps command labels outside native text selection. Dragging a
navigation or action button cannot begin selecting the surrounding document.
Reading content and editable fields retain their native selection behavior.
Focusable disabled buttons retain their focus and disabled semantics. Base UI
still blocks activation and submission; unrelated keys remain available to parent
navigation and native commands. The shared render boundary preserves that policy
for native buttons and custom renderers without a command-specific override.
Pending buttons enter that same focusable-disabled activation boundary, including
native form submission, and expose `aria-busy` without changing their accessible
name. The styled Button and IconButton mark the operation with an inset activity
track, without replacing the label or glyph or taking any layout space.
The mark remains visible without animation when motion is off. Reserve `pending`
for the operation the control represents; related controls blocked by that work
remain `disabled`. Non-activation keys also reach composed trigger handlers, so
Escape closes a tooltip before an enclosing reader handles another Escape.

Bare buttons preserve whole words in intrinsic width calculations, including
table sorting and location selection. A constrained label can still wrap inside
a word when it cannot fit; consumers do not need local sizing overrides.

Filled primary buttons, selected checkboxes and switches keep their focus
perimeter on the surrounding surface. Their `data-focus-outset` marker takes
precedence over an ancestor's `data-focus-inset`, so the focus color cannot
disappear inside the control's own fill. Unfilled controls and readers retain
the enclosing inset rule.
The `reading-focus-edge` class reserves the same inset on `ReadingList`'s
frame and shows its outline when the viewport has visible keyboard focus.
The viewport and its measured scroll area share the frame's inner edge.

Focus-ring visibility follows the browser's native `:focus-visible` heuristic.
Pointer-focused text fields may retain a ring. Shared CSS preserves validation
alongside focus, the inset/outset perimeter and `data-chrome-focus` controls'
existing chrome indication. A `data-focus-proxy` perimeter follows native
`:focus-visible` on itself or a descendant through `:has(:focus-visible)`; it does
not turn every descendant focus into a visible ring. Explicit command destinations
may indicate actual `:focus` locally when their navigation contract requires it.
Components do not track another pointer or keyboard modality.

`Checkbox` accepts either a visible `label` or an `ariaLabel` when adjacent
content already identifies the object. The latter keeps a named, controlled
checkbox without repeating a technical identifier in the reading surface.
The label meets the shared touch target, and the icon-only variant centers the
mark in its existing control size. `invalid` gives the mark the validation edge
and exposes the invalid state on the focusable checkbox. Use
`aria-describedby` to associate the checkbox with its field feedback.

`Tabs` owns horizontal Base UI tab navigation, token-dressed controls and retained
panels. Its controlled value belongs to the consumer; arrow focus activates the
corresponding panel. Hidden panels keep drafts mounted and use `ContentVisibility`
to retire descendant popups. `Segmented` supplies single-choice radio semantics,
including invalid and description associations for consumer-owned validation.
Its moving backplate uses the theme's selected segment fill and a contact shadow.
Forced colors use a system-colored edge for the selected item. The keyboard
focus outline is independent of that selected backplate.

`Tooltip` and `RichTooltip` accept the primitive's `disabled` state. Consumers
that reveal a label only while it is truncated keep the same trigger mounted
and disable its tooltip when the complete text fits. `useClampedText` detects
clipping across either axis. Plain `Tooltip` labels wrap unbroken paths and
identifiers within their existing bounded width.
Focus-opened tips retain their keyboard owner while pointer activation passes
through to overlapping controls. Hover-opened tips remain pointer-reachable,
so moving from a trigger into its supporting text keeps it readable.
Both tips use the shared `ContentVisibility` retirement boundary. Hiding their
retained owner closes an open tip without reclaiming outside focus; revealing the
same trigger requires a fresh interaction to reopen it.

`Popover` owns the same portal, floating surface, Base UI nesting and focus
contract for application controls and portable views. Focus-managed floating
panels share the modal panel's closed-state motion rule: entry stays animated,
while closing has no exit transition that would defer Base UI's focus return
until unmount. A consumer that retains
content declares its active subtree with `ContentVisibility`;
hidden roots retire through their existing change callback, and hidden portals
do not restore focus to an unavailable trigger. Effect disconnection also closes
an open root, so Activity or Suspense reconnection requires a fresh interaction.
Retained DOM cannot revive an opening from a retired visibility or effect connection.
Close intents precede owner notification, including synchronous unmount. Canceling
an earlier change preserves any newer intent committed during that callback.
Positioning, initial/final focus
and dismissal remain with Base UI. Consumers own their content measure and
available-height scrolling, not another document-level outside-press listener.

`ProgressBar` owns the themed track and its existing bar, row and seam weights.
Compact application chrome keeps its surrounding caption; portable reading views
use `labelVisibility="visible"` for a complete wrapping label and tabular value
above the track. Base UI derives the indicator, accessible value and localized
percentage from the same `value` and `max`. The default maximum remains 100.
The host supplies the locale and the meaning of the progress; the component owns
neither an elapsed-time estimate nor an execution state.

`Callout` owns its closed kinds, marker parser, icon mapping and geometry. Every
host supplies the visible kind titles through `CalloutLabelsProvider` with a
complete `CalloutLabels` record. Changing the host labels updates mounted
Callouts. The component has no built-in English titles; a missing provider or
empty label is an explicit contract error. Standalone and component-SDK hosts
must wrap their roots in this provider when using Callouts.

```tsx
import { Button, IconButton, FontScaleProvider } from "@flame/ui";
import { Brain } from "@flame/icons/react";
import "@flame/ui/styles.css";

<FontScaleProvider fontSize={14}>
  <Button variant="primary">Review</Button>
  <IconButton icon={Brain} aria-label="Memory" />
</FontScaleProvider>;
```

The build emits JavaScript, declarations and one stylesheet. Ordinary consumers need no StyleX transform or application aliases. StyleX consumers may import the shared token declarations from `@flame/ui/tokens.stylex`; those declarations are compiled by their existing StyleX pipeline. Installed components, which are built without StyleX, import the same module from the host and use its variable groups (`layout`, `space`, `color`, `surface`, `font`, `fontSize`, `edge`, `radius`, `leading`) as inline style values instead of spelling host custom property names. Component overrides use the existing `styles` contract so each element merges its styles in one `stylex.props` call.

```sh
npm ci
npm run build --workspace @flame/icons
npm run check --workspace @flame/ui
```

The package is private and is consumed through repository-local `file:` dependencies. Package verification installs locally packed UI and icon archives into an independent consumer. It never publishes to npm. Source owns styling; generated `dist` and token-name outputs are not committed. Changes to shared components require the Desktop gate and the portable resource build and component lifecycle acceptance.

The offline consumer derives external dependency selections from the root lock,
then installs packed artifacts without workspace links or the StyleX compiler.

`Panel` owns the content measure, normal-flow header, controls, body and
container-responsive gutters. The host normally owns the scroll viewport.
A Panel in a bounded flex column can supply `bodyViewportRef` to put the
header and controls above a single scrolling body. The ref gives the caller
the exact viewport for explicit reading and return commands.
Supply `bodyViewportLabelledBy` with the visible heading ID to name that region
and include it in keyboard navigation.
`useFieldVisibility` belongs to a form's actual viewport and observes its content.
It keeps a focused native field visible through reflow by changing only that
viewport's offset, preserving the browser's value and selection. Deliberate wheel,
scrollbar and viewport keyboard scrolling retire this behavior. Nested readers
keep their own scrolling; oversized fields keep native caret scrolling.
Inactive content disconnects observation, and later outside focus is never restored.
`FormActions.feedback` keeps command results next to their actions. Consumers own
explicit focus handoff before removing an editor or action.

`PanelHeader` owns the page title, description and contextual navigation.
Its title size can use the smaller existing display roles for workbench views.
Page actions and filters belong in the `Panel.controls` zone.
`PanelSection` groups one heading, supporting context, filters and content in
a single vertical flex flow. Wrapped controls keep their natural height when
retained content moves between main reading and a narrow Dock; the section
does not keep an inflated intrinsic grid row after native page zoom.
`PanelFooter` groups paging only when another page exists. `RecordGroup variant="list"`
belongs to its existing reading canvas, without an elevated card face; it keeps
the shared corners and clipping. Its rows follow their natural content height in a vertical flow, including
complete wrapping paths in native WebKit; existing row insets group the rows
without automatic separators. With no visible card, the list follows the shared
alignment line: row text starts on the column edge of the surrounding headings,
and rows narrow their inset (`--layout-row-inset`, read through `rowInset.inline`)
while the list bleeds by the same amount into the gutter, so hover and current
fills extend outward instead of indenting the text. A bounded `Panel` body
scrolls from inside that gutter so the fills are not clipped. Callers own read and empty state: a truly empty group uses the
native `hidden` attribute, and the group never infers visibility from transient
DOM emptiness while its children are replaced. Its `cards` variant provides the responsive schedule grid;
`ListRow variant="card"` owns each independent card surface.
`Disclosure variant="row"` owns resource summaries that expand directly. Hover
feedback belongs to its summary trigger; the expanded reading body remains
untinted while the pointer moves through it. Header and body keep the shared row
insets in normal content flow. The summary fill keeps the header gap beside
adjacent actions. Use `indicator="leading"` for a list with
varying row actions so the disclosure marks share one column. Whitespace
separates an expanded row's summary and body.
A consumer's `data-focused` record marker uses the summary button's shared active
state; it never tints the expanded source or its semantic change colors. A plain
`Disclosure` summary is text with its chevron stroke on the column edge, so hover,
focus marker and open state change its ink only, never a fill.
`DiffStat` gives Tool summaries, workspace entry points and portable Diff files one
compact numeric voice. Positive additions and removals use their semantic ink;
known zeroes and unrecorded counts remain quiet and distinct. A count keeps its
sign with its digits, and the pair wraps between counts when constrained.
`RecordButton` is a whole-row resource that navigates rather than expands: a
ghost `Button` with the shared row insets, start-aligned content, no row corners
or edge, and a trailing chevron centered on the complete row, matching the
`RecordSummary` identity mark beside wrapping copy. It accepts the native button
ref, events and attributes; `aria-current` selects the row with the shared selected state.
Navigation history, origin focus and the destination belong to the consumer.
`DiffFileList` renders `RecordButton` rows with the filename and shortest
distinct directory on the same line. Pass the complete path set so filtering
keeps the directory label stable. The row's accessible name preserves the
complete path and rename source, and its tooltip reveals shortened or clipped
paths and rename provenance. Status and line counts align beside the trailing
chevron. A rename with zero line changes shows its status alone there.
`DiffFileHeader` keeps the filename
to two visible lines beside state and reader actions, preserving its full heading
text and ref. Its row aligns the filename and same-row reader actions on their
first text baseline. Its grouped reader actions can wrap below the heading,
and controls within the group can wrap on their own line. A compact header
fits a filename, counts and a single line for the relative directory into a
shared toolbar. If the filename or directory is clipped, the heading reveals
the full path. The consumer places the full path and rename provenance in
scrolling reader content;
path-only patch results may omit state/count evidence rather than invent it.
`DiffFilePath` allows complete directory segments to wrap. Selection and source-return history belong to the consumer;
these components do not query files or own a second navigation model.
`RecordSummary` owns the optional identity mark, copy and state alignment. Its
`size` (`md` by default, `sm` for a record nested under a quieter row) sets one
type step for the title line, so a plain-text state matches the title; the
description sits one step below. Badges keep their own size.
`RecordBody` preserves recorded line breaks and allows selecting its complete text.
`PanelHost` always means the surrounding chrome already shows the view identity:
the `PanelHeader` title stays in the accessible outline without repeating a
display heading, and context and descriptions remain complete and visible.
Its `density` chooses spacing separately from that identity. `compact`, the
default, gives Dock views compact shared insets and quieter supporting copy;
`page` keeps the independent page's content gutters, group spacing and supporting
text size for a full-width view beneath its window header. Hosted context omits
the spacing reserved for a visible display title. Standalone pages omit the
provider and keep their display title. Density changes preserve the content instance.
Portable components do not inspect viewport width or create another placement state.
`usePlacement` reads the facts that belong to a mount site rather than the app:
`PanelHost` density, `ContentVisibility` and the heading level. A host that renders
a subtree in a separate React root, such as an installed component, reads them at
the mount site and re-provides them with `Placed`; otherwise that subtree repeats
its view title and keeps popups open while hidden.
`FilterBar` owns the control zone in three meanings, in reading order: the
growing search column, the page `actions` after it, and the refining filters as
`children`. Search and actions share a row while they fit, where the growing
search carries the actions to the inline end; the filters follow, joining that
row when the width allows. Each group wraps as a unit, so actions never strand
between filters. Wrapped actions and filters start at the search's inline-start
edge rather than jumping to the opposite edge. The search/actions group and the
filters keep their intrinsic heights and begin at the same top edge when either
wraps, so a single filter row never floats between wrapped search and action
rows; controls stay centered within each group's own rows. The whole bar hangs by the row bleed, so
whichever control starts a line, before or after a wrap, puts its fill on the
panel's fill line and its glyph or text on the column edge. Multiple actions use
one named `Toolbar` in the `actions` slot. A filled control that starts a
column outside `FilterBar` (a leading `Segmented` or `Select`) is wrapped in
`Hang` for the same alignment. When a page's actions are creation commands, as in
Schedules, refresh stays with the filters it re-reads so the creation pair keeps
one row. Scope and catalog navigation keep their own preceding `Toolbar` group.
It can share the same visual row as a file filter when both groups fit.
`Toolbar.actions` follows the toolbar's content as one related action group.
With actions, the content forms a leading group that wraps within the available
width and grows to carry the actions to the trailing edge while both fit on one
row. Once the actions wrap as a unit, they start at the leading edge beneath
the content; DOM and keyboard order and each control's size role are unchanged.
A toolbar without actions keeps its controls directly in its own wrapping row.
Controls wrap naturally rather than shrinking their labels to fit one row.
Section headings and form legends use the smaller, semibold supporting role;
record identities retain the main text role within each group.
Management filters use the shared `lg` size for both search and selection; compact
workbench controls keep their own smaller roles.
`Disclosure` keeps content lazy by default. A sustained reader can opt into
`keepMounted` to preserve its local reading state; the primitive still hides
the closed content from keyboard and accessibility navigation. When a repeated
row's visible title leans on that row (a count under a server name), `label`
gives the trigger an accessible name that contains the visible title and the
row's identity.

`RecordHeading` groups identity, state and the main action. Use `titleActions`
for compact controls that should stay centered beside the title block, even
when the title wraps or the description grows. Use `actions` for controls
such as switches that sit centered beside the full title-and-description
column and wrap below it once the column falls below its `12rem` basis.
The actions are at least an md control tall. Long prose in a description (schedule instructions, MCP tool
descriptions) goes through `RecordExcerpt`: collapsed whitespace and two visible
lines, with the whole text kept for assistive technology. `Disclosure` owns a
full-width expanding panel with an optional adjacent action slot. The growing
trigger carries the actions to the trailing edge while both fit on one row; once
the actions wrap as a unit, they start at the leading edge beneath the trigger.
DOM and keyboard order follow the normal-flow header and body. Base UI owns
expansion, keyboard activation and content visibility.
`Select` keeps its popup anchored beside the trigger rather than overlapping the
selected item with it. Base UI tracks ancestor scrolling and resizing, handles
viewport collisions and retains selection and focus ownership. Desktop appearance
sizes and portable filters use this same positioning contract. The popup consumes
the shared focus-managed panel closing rule; selection, focus restoration and
active-anchor policies remain with the control.
`Select.label` names the trigger and supplies the default text for a `null`
value. Set `placeholder` to give that empty value a shorter visible prompt.
`Select.invalid` exposes the same semantic invalid state and field boundary as
text input. Its `aria-describedby` links the trigger to field-specific feedback;
`FormGroup` accepts that description and invalid state for composite choices.
Consumers own validation and error content.
`Select.focusableWhenDisabled` keeps a disabled trigger available to keyboard
focus through its existing Button. The Select root still blocks opening,
typeahead and selection, and ordinary disabled controls retain native disabled
behavior. Consumers own the pending command and accepted value; the control
neither moves later focus nor creates another command state.
When Base UI reports the trigger fully clipped, the Select retires its own root
without choosing a value. It returns focus to the nearest focusable scrolling
owner without moving that viewport, and preserves any later outside focus.
Revealing the trigger again leaves the menu closed. Geometry remains with Base
UI; the component does not maintain a second positioning or scroll listener.
Base UI retains closed item content and its last anchor sample. The component
waits for its positioned frame before hiding or retiring an open popup; the
initial zero-opacity frame can still carry the closed pass's clipping result.
Actual clipping after positioning still retires the popup, including on reopening.
`FLOATING_PANEL` and `FLOATING_TIP` apply the theme's backdrop filter directly to
the surface. Keeping the filter on a negative-layer pseudo-element inside a
scrolling popup can leave its options unpainted in WKWebView at native page zoom.
The surface keeps the same background, blur token, corners, shadow and motion.
`ActionMenu` owns secondary action presentation, keyboard behavior and focus return; each command
receives its actual trigger as the opener for an inline editor. `triggerContent`
replaces the default ellipsis with a text trigger for named action menus; an
ellipsis menu ends on its trigger's trailing edge, a named one opens from its
trigger's start so its items begin under the label.
`DropdownMenu.IconItem` and `ContextMenu.IconItem` use the same wrapping label
and first-line glyph alignment. The menu surface owns the minimum control
target. Floating row sizes can raise that minimum and supply the row padding.
`finalFocus` delegates a task handoff to Base UI's popup focus lifecycle, for
example when admitting a command disables its original trigger. Omitting it
retains the ordinary trigger return. Hidden owners suppress the handoff as well
as the default return.
`ContentVisibility` lets a host that retains hidden content tell its descendants they
are hidden; nested providers combine, so any hidden ancestor wins. While hidden,
`Select` and `ActionMenu` close their open popup without choosing or acting, release
focus only from inside the popup, and skip focus return; the control, its value and
any focus the user moved elsewhere survive the reveal unchanged. A host may supply
`fallbackFocus`, inherited by nested providers. An open `ModalDialog` is a bounded
task above its owner: its content stays visible while the owner hides, so nested
popups keep working. Closing it over a hidden owner keeps an explicit `false`, a
do-nothing callback, or a visible target, and otherwise focuses the host's
`fallbackFocus` rather than the hidden opener, or nothing without one. A target
whose computed `visibility` is `hidden` or `collapse` keeps its layout box but is
not a visible final-focus target.
`Facts` keeps labels with their values in equal, container-responsive columns.
Column edges remain shared across rows; narrow containers reduce the column count.
Long identities and paths wrap completely inside each pair, and visual reading
order follows the source order.
`TileGrid` reserves text space at the tile's font scale plus the shared card
inset. Filtering retains the column geometry, so a lone result keeps the
catalog's card width; narrow containers retain complete, wrapping identities.
`Tile` keeps its `visual` outside the declared focus unit around its text and
actions, so a focused action reveals with its title and description even when a
large preview cannot fit beside them. A text body taller than the frame keeps
the Panel's focused-control fallback. That body is a vertical flow that takes
the card's remaining height, so a caller can align a trailing action across
equal-height tiles with an auto block-start margin; tiles without one keep their
natural text layout. The body centers its children on the tile's centered text,
so a trailing action sits under its title rather than on the leading edge.
`Stats` groups metrics in one shared card with a single inset and compact,
content-driven columns that wrap with the available width;
`MetricValue` and `ShareBar` render existing values without calculating business totals. `Segmented` owns controlled single-value selection in
Desktop and portable views. Settings, catalog/scope filters and document display
modes use Base UI RadioGroup/Radio semantics, preserving typed values, one roving
tab stop and arrow-key selection. Actual workspace and Settings panels keep their
separate Tabs owners and panel lifetimes.
`Form`, `RecordForm`, `FormSection`, `FormRow`, `FormField` and `FormGroup` provide responsive form grouping and visible
native labels; `DocumentBody` styles already-parsed semantic document content.
These components own presentation only and do not query or advance product facts.
`CodeBlock` frames its single literal string child with the same `ARTIFACT_SURFACE` skin
as the transcript's code and diagram artifacts. Its named code viewport is the
bounded keyboard scroll region. An optional `caption` keeps a captured source's
identity visible in its header without changing the `language` used for highlighting.
An optional `sourceBodyRef` exposes that same scroll region for local reading continuity.
`CodeBody` owns that stable literal source region,
its code typography, shared wrap preference and host-supplied highlighting. It
reserves a transparent 2 px edge outside the content clip, so scrolled glyphs
cannot cross its inset keyboard focus perimeter. The edge stays within the existing
inline inset, preserving the caption and source's leading alignment. The literal frame minimum
includes those source edges as well as its caption, padded line and outer edges. It
limits long code to the smaller of 28rem and 60vh, keeping the caption outside
the scrolling source. A complete `CodeBlock` is one Panel focus unit so its caption
stays visible with the focused reader when the block fits the available space.
The complete block uses the host's optional `--reading-frame-height` budget,
falling back to the window height, below the existing Panel and disclosure
clearances. Its caption does not shrink; the source flexes within the remaining
height. A visible literal frame observes its actual caption height to retain
that caption and at least one padded source line when the budget is smaller
than their minimum. The measurement retires with content visibility and unmount.
Oversized blocks retain the Panel's existing focused-control fallback. `CodeFrame`
accepts host StyleX composition and semantic classes; transcript Shiki blocks
share this frame without adding another wrapper or reading policy.
A consumer's `styles` override merges on that same viewport.
Compact Tool inspectors retain their smaller existing bound. Highlighting changes
only the child `code`, preserving the reading region, scroll position and focus.
The unwrapped code viewport keeps its horizontal reading position when a width
change temporarily reduces the available scroll range. A deliberate pan updates
the position at the current width.
The literal remains natively selectable even inside an otherwise non-selectable
host. With the region focused, Ctrl/Cmd+A selects the presented code.
Host renderers can expose their mounted source boundary through
`CodeSourceProps.selectionContentRef` and clear it on unmount. Shadow DOM
renderers supply the actual code element so native selection highlights the text.
Left and Right pan its horizontal overflow. When WebKit retains a live
selection in an outside editor, a plain arrow keeps focus in the code viewport
and preserves the editor's selection, including at a scroll boundary.
`ReadingList` uses the same guard for its vertical arrows on the active Legend
viewport.
`selectAllInReader` gives custom read-only viewports that same boundary, leaving
composition, modified commands, handled events and editable descendants with
their existing owner. `copyReaderSelection` writes its caller's text for the
complete native range produced by that command. Unmarked partial ranges and
editable descendants retain native copy. Virtual source readers mark each real
line with its zero-based index through `readerLineProps` or `markReaderLine` and
put exactly that line's presented text inside it. Styling may split the text into spans; DOM UTF-16 offsets still
address the same presented source. `copyReaderSelection` serializes those partial
ranges through the complete source, preserving unmounted middle lines, Unicode,
blank lines and newline boundaries. A root marked with `readerSourceProps` or
`markReaderSource` gives stable source boundaries without adding hidden full text.
Quotable readers, host or installed, declare their origin with `quoteSourceProps`
and number quoted lines with `markQuoteLine`; `quotedReaderOf` and `quotedLineOf`
read that declaration back from a selection. These functions are the only owners
of the attribute names. `readerSelectionLines` reads
the current browser Range's endpoints for a virtualizer's finite retention policy,
including a collapsed anchor. Neither helper stores or advances selection.
Both helpers accept an optional content element inside the event owner.
`selectAllInReader` also accepts a boundary in an owned shadow root. A named
scroll viewport can therefore keep focus and editable-field ownership while
selecting only its presented source, excluding paths and other reader framing.
The default boundary remains the event owner for existing readers.
Readers with changing rows keep their contents under one stable child so DOM
reconciliation cannot shorten the browser's whole-reader range.
`CodeFrame` is that frame alone, for portable views
that own their own body, such as recorded Tool results. `CodeCaption` pairs a language
label with `CodeActions`. Plain output can place the same actions beside its body.
They accept consumer actions as children, bind wrapping to the page-wide
`useCodeWrap` preference and copy the exact literal. They confirm a copy when
the clipboard accepts it. Callers can supply localized `CodeActionLabels`.
The default labels are English. `CodeWrapButton` can place the same action in
persistent reader controls. The wrap label names
the next action. It is an ordinary button rather
than a pressed toggle whose label reverses meaning; its active visual indicator
and the shared wrap preference remain unchanged. Syntax color is a host capability:
`CodeHighlightProvider` supplies the source components for a captured code literal
and for one Git file patch, which `DiffBody` presents as a scrollable reader.
`CodeBody` and `DiffBody` project the same page-wide wrap preference. Custom source
readers use the read-only `useCodeWrap` hook with the same caption action. The
host renderer and the plain patch presentation use it for line layout.
Without them, code and patches render as plain text. Packages present source
through these slots rather than bundling a highlighter. The desktop installs Pierre
File and FileDiff with the `shiki-js` engine and one shared worker pool. Code,
file previews and diffs use the shared semantic syntax colors.

Code renderers with a separate DOM tree mark each presented logical line with
`markReaderLine` and call `CodeSourceProps.onContentRendered` with their host
and content element after each committed render. They pass `null` on unmount.
`presentedCodeIn(scope)` reads those line elements in order and notifies
subscribers when their text nodes change. It applies named highlight declarations
inside its own source readers and retires them when the match moves or closes.
Plain code remains in the light DOM.
`readingTextPresentation` identifies assistive-only content and standalone actions.

`copyText` returns the clipboard result. `useCopy` captures the exact material and
publishes an immutable receipt through `ClipboardReceiptProvider`, including when
the initiating control has unmounted. Each receipt records its attempt, source
label and accepted or refused result. The host projects receipts into its existing
Toast feed; controls do not maintain a copied timer or replace their focus owner.
Input and output wells retain their own sunken surface.

`DocumentBody` opts into the shared `data-prose` reading grammar: paragraph and
heading rhythm, nested list markers, quotes, rules, emphasis, inline code and
tables. Other semantic renderers use that same root marker while retaining their
host's content measure and font size. Paragraphs, lists and quotations cap their
reading measure at `65ch` within that space, aligned to their text direction;
media paragraphs can use the host's full width. `data-prose-level` records an authored
heading level when the host nests its physical heading below a surrounding
outline. The `inline-code` and `prose-table` data slots also supply those reading
roles outside a complete prose root, including table lightboxes.
Explicit row headers share their row's top alignment, block padding and intermediate
divider. Column headers retain their separate bottom alignment and header boundary;
the final body row has no header-only trailing rule.
Paragraphs share one block gap. Headings use unitless leading and keep supporting
content visibly separated even at the deepest levels; weight and ink distinguish
levels that share the body size. The host owns the prose size, independently of
its interface and code roles.
Generated footnotes use a quiet supporting-text section and retain their native
reference links. Return links keep the common link underline beside surrounding
text; superscript reference markers keep their raised numeric cue instead.
Reference targets reserve reading space above the marker for native fragment return,
keeping the marker and its focus perimeter clear of the viewport edge.
The shared `rehypeFootnoteLabels` transform scopes the supporting label to the
renderer-provided prefix, matching its generated reference and definition IDs.
Transcript and GenUI adapters supply unique lifetime prefixes and localized note
and return labels. `isMarkdownFragment` identifies local navigation without
broadening an adapter's external URL admission. Captured file previews retain
their inert-link policy. The renderer owns document-local identities and navigation.
The link appearance marks content that navigates: anchors with a destination
and actionable workspace file references, which mark themselves as the
`file-reference` slot. Both read as accent text with a tinted underline that
strengthens on hover; an anchor without a destination remains ordinary text.
Emphasis and inline code inside link labels inherit the link color. A literal
file path label uses inline code's mono family and code size. An authored
Markdown link label retains the surrounding prose typography and its markup.
Both file reference labels remain selectable and retain button activation.
Captured documents
do not navigate: their link labels remain ordinary text, and a destination shown
beside a label uses the muted `link-destination` slot.
Prose color comes only from the host's accent roles: headings and inline code use
`--color-accent-strong`, links and list markers `--color-accent-text`, quote rules
`--color-accent-line`; body and strong text keep the neutral ink. Panel titles use
the same heading role.
`Callout` owns the GitHub alert presentation for every Markdown adapter: the
marker grammar (`readCalloutMarker`), the shared remark transform (`remarkCallouts`),
the icon per kind and the host-supplied
title's layout and ink. A callout stays on the surrounding reading
plane without its own fill, rule or corners: its content keeps the paragraph
reading edge and the shared block rhythm. `ImageNotice` is the one inert image
description: an alternative text and a muted detail, used for unavailable
transcript images and for captured file images that are never loaded.
Quotes and loose lists retain paragraph boundaries around nested blocks; quote
spacing applies to direct content without overriding a nested list's own flow.
`taskListContent` projects remark task checkboxes into one captured state and primary
visible label; `visibleText` reads the same React content for labels and inert links.
The transcript and file preview share these reading projections while retaining their
own HTML, link, image and math policies.

`TaskListItem` renders one recorded task as a list item with an immutable,
named checkbox marker. Its caller supplies the captured checked state and primary
visible label; paragraphs and nested lists remain selectable document content.
The marker follows the reading font size and does not enter the keyboard path.
Its primitive projects document semantics without registering a form control.
`IconMark` owns the decorative identity frame of centred empty states. It keeps
the default accent emphasis derived from the host accent, so changing the accent
recolors those marks and selected rows together; semantic tones keep their
existing fills. Modal headers carry their title alone.
`EmptyState` centres a whole-surface empty result by default. An empty result
inside a start-aligned flow uses `align="start"` and sits on the column edge:
a bare glyph at the title's size, in faint ink or its tone's ink, leads the
title on one line; the sub and action start at the title's text edge. It keeps
the size's type steps, a list row's block padding and no inline inset, so it
belongs beside a `RecordGroup variant="list"`, whose bleed would offset it, not
inside one.

## Review preview

The component lab renders the library with the real Flame appearance owner. Run `npm run lab --workspace @flame/web` from the repository root and open `/lab/?story=product-atoms&mode=inspect&theme=light` or the dark counterpart. The shared-panel specimen includes the Memory toolbar, status filter and record row. This preview uses an isolated in-memory transport and does not contact a user Runtime.

Field `invalid` owns both error styling and the accessible invalid state. Search
clear actions require an explicit localized label. Compact controls retain a
24px minimum target; hover effects run only on hover-capable pointers.
Invalid fields retain their validation border while the document focus rule adds
the existing outset ring for keyboard focus. Valid fields keep their own focused
border, and pointer focus keeps the existing field skin.
Text buttons wrap long labels and grow vertically within their available width;
size tokens define their minimum height. Standalone icon controls retain square
geometry. Within a flex row, joined controls share the row's actual height and
their default pressed feedback keeps the seam intact.
The shared stylesheet owns the 44px coarse-pointer floor; controls and their
layout hosts include that floor in their geometry.

`SearchField` requires a controlled string value. Its input and clear action obey
the same disabled, read-only and pending constraints. Its explicit clear action
returns focus to the input and replaces the browser's native cancel action.
The query is literal text: capitalization, autocorrection and spellcheck are off
unless the caller passes those native props. The caller's `onKeyDown` runs first
and keeps any key it handles. An unhandled Escape over an editable, nonempty query
then belongs to the field, from the input or its clear action: it clears through
`onClear`, keeps input focus and does not reach enclosing navigation. Without
`onClear`, the field still keeps that Escape local and leaves the browser's native
search clearing in place. Escape in an empty or immutable field, and any key during
IME composition, reaches the host. A bounded task that closes on Escape claims it
in capture on its own owner. `isImeKey` is the shared composition test for
`isComposing` and the legacy `keyCode` 229.
The field paints its focus ring on its frame. A popup whose only input keeps focus
for the popup's whole life passes `ring={false}`; the caret then marks focus.
A `Button` with `variant="outline"` is the secondary action beside a filled
`primary` (Deny beside Approve, Test beside Save). An action that stands alone
in a row, header, empty state or error state is `soft`.
`IconButton` requires either
`aria-label` or `aria-labelledby`; `title` only overrides the tooltip.
`BackButton` is the small left-chevron `IconButton` that returns from a detail
view. It requires `aria-label`, and its chevron stroke, not its button, starts
the header's text edge.
`CodeFrame` opts into the shared viewport-height budget with `bounded`; its
caption measurement owns that geometry for bounded literal code. Workspace diffs
leave vertical reading with their enclosing viewport.
Workspace diff parsing and rendering belong to the installed Diff component.
`ScrollRegion` defaults to a `div`; `as="span"` keeps a bounded, named keyboard
reader valid inside a heading. Both forms retain native refs, attributes and the
same scrolling and focus contract.
When a reader itself receives an unmodified horizontal arrow key and has overflow,
it moves its own horizontal position by 10% of its visible width, including at
either boundary. Child controls, composing or modified keys and vertical reading
retain their existing behavior. Caller key handlers run first and can prevent this
default. The DOM scroll position remains the only owner of the reading position.
Consumers that retain their own scroll element use `scrollWithHorizontalArrow`
after their local key handler to apply this same policy. Their markup, overflow,
focusability and accessible name remain with the consumer.
Renderers that own synchronized columns supply their public movement operation
as the helper's second argument. The shared key policy then advances that owner
without creating an outer DOM scroll position for the same movement.
A fitting focused descendant is revealed within this reader's inner horizontal
clip after keyboard or programmatic entry, and remains visible when the reader
or control resizes. This moves only the reader's horizontal DOM position;
focus, values and enclosing vertical reading remain with their existing owners.
A horizontal wheel gesture or a moved scrollbar that leaves the control behind
retires following until a new focus entry. Outside focus, inactive content and
unmount also retire it.
Pointer-caused focus does not move a pressed control before activation finishes.
`ScrollRegion` contains horizontal overscroll while allowing vertical scrolling
to continue through the enclosing reading viewport. Bounded image and diagram
viewers explicitly contain both axes in their own viewport styles.
Read-only code regions follow the same horizontal-only containment policy.
For an empty or collapsed selection, `scrollReaderWithLocalArrow` can route
vertical arrow keys from the focused reader to its nearest vertical scrollport.

`ComparisonTable` gives a native table and its horizontal reader the same name.
`ComparisonCell` uses native row and column headers and aligns numbers at the
inline end with tabular figures. Mark the first column as leading when it
identifies each row. It stays visible during horizontal panning from a 22rem
scrollport, with its width limited to leave space for values. In narrower
readers the whole row pans together. Keep units in the column headings and
format values and their missing states in the consumer.

`LightboxDialog` owns expanded figure, document and media reading over Base UI.
It retires when its inherited content becomes hidden, releases only its own
portal focus and keeps that capture closed when the owner returns. Ordinary
dismissal retains Base UI's trigger return; an explicit final-focus policy stays
with the caller. The optional `renderEntry` places the native trigger inside
the caller's inline content. A controlled popup can stay open while that entry
renders without a trigger, and the trigger keeps its identity when it returns.
These are the same semantics used by transcript previews.

`ImageViewport` delegates transform, fit, zoom and pan to react-zoom-pan-pinch.
The library owns x/y/scale and gesture state. Fit allows scales below one, actual
size requests scale one, and a source replacement creates a new camera. Toolbar
controls supply public intents. EvidenceImage retains its own captured source,
Lightbox and localized labels; acquisition and saving remain host responsibilities.

`EvidenceImage` accepts known intrinsic width/height and native loading/decoding
hints without inventing dimensions or making every image lazy. The shared
`imageSizeFromBase64` and `imageSizeFromBytes` read the same bounded PNG, JPEG, GIF
and WebP headers. Recorded computer/trajectory images and downloaded document page
bytes can project these dimensions before decoding; remote GenUI images retain
unknown dimensions. The detached image decoder still owns final natural geometry.

A `search-line` slot with `data-current-match` marks a line-based result with the
selected wash and a leading accent rule, preserving its ANSI ink and fixed row height.
Each consumer retains its own query, matching and navigation.

`TextArea autosize` uses progressive CSS `field-sizing: content` with native rows
as the fallback on hosts without support. Because content sizing ignores the
`rows` attribute, the requested `rows` (two by default) set the visible minimum
height. Native controls own caret, selection,
composition and scrolling. There is no JavaScript height or caret mirror.
A one-line `TextField` with `font="mono"` sets its value in the code face and its
placeholder in the interface face, because the placeholder is a prose hint.
Code-face fields and areas hold literal text, so spell checking, autocorrect and
autocapitalization default to off; a caller's explicit value still wins.

Focus return is delegated to Base UI for popups. Explicit removal actions may
call handoffFocus before mutation; it refuses disconnected, hidden, inert or
outside-owned destinations. Copy operations publish immutable receipt identities
through ClipboardReceiptProvider, independent of the originating view's lifetime.

`FormActions` groups
inline editor actions, with `auxiliaryAction` leading and children trailing;
cancellation precedes the primary action. Both groups wrap within the available
width, using the shared control gap internally and content gap between groups.
The parent form or record composition owns spacing before the actions;
`FormActions` adds no outer inset or separator.
`isPressedReadingTarget`, `readingViewportBounds` and `withinReadingFrame` keep
labels, focus proxies and scroll padding consistent. Panel, modal,
horizontal reader and transcript retain their actual viewport and axis ownership.

Reading owners use the outermost declared `data-focus-unit` that fits their
available frame, without crossing the current body boundary. Nested actions or
fields remain the fallback when the complete task is too tall, followed by the
native label or focused control. A cohesive inline task can mark its `RecordForm`
to keep its heading, identity, content and actions together when they fit.
`modalPanel()` owns the elevated modal face, corners, shadow and motion. Modal
panels and `MODAL_SCRIM` keep the shared entry motion but have no transition once
Base UI marks them `data-closed`: a dialog holds its focus isolation until the
exit finishes, so an animated exit would swallow a Tab pressed right after Escape.
Document lightboxes own their close control and reserve its space alongside their content;
callers supply the localized close label. Top-aligned overlays derive their
available height from the same inset that positions them, preserving the compact
bottom gutter. Search overlays keep the query row fixed while their results scroll.
A notice can precede usable results, while feedback replaces an unavailable
result set. A recovery action can use the query input ref to return focus.

## Shared visual ownership

Fields share a quiet filled surface without a resting outline. The host supplies
`--field-background`, `--field-border` and `--field-shadow`; the default host
uses its sunken plane, a transparent edge and no shadow. Shared keyboard focus
remains independent from validation. Search outlines its existing composite root;
its inner text field keeps the chrome exception. Unboxed invalid fields retain
an inset validation mark beside the focus perimeter. Forced colors restore a
system-colored field edge.

The host visual-style contribution owns colors, shape, layout, and timing tokens.
`FIELD_SURFACE`, `MENU_SURFACE`, `CARD_SURFACE`, and `CHOICE_SURFACE` own their
respective control skins. Desktop atoms and portable components consume these
same surfaces. `layout` tokens own page measure, gutters, section and field gaps,
card padding, row padding, label and content gaps, compact viewport gutters,
control spacing, and menu insets; consumers keep only structural
layout and content-specific geometry.

`HoverTrack` and `ItemHighlight` own the moving item backplate, also used by
`Segmented`. They share the host's Motion runtime. The spring reads the slow
motion rung and motion scale from the current CSS projection, so a theme change
affects the next movement without a second animation preference. No animation
runs before styles are available, during server rendering, or when motion is
disabled. Both system reduced motion and a zero computed transition duration
retain the static backplate without shared layout projection. Each `Segmented`
item supplies a non-animating layout root on its existing button, so surrounding
reflow and scrolling carry the label and its selected background together.
Changing the selection still hands the shared backplate between items and can
reverse from its painted position. The controls themselves retain native layout;
no position state or scroll listener is added. A `Segmented` track uses
`segmented-radius`; its items and backplate share the host-derived
`segment-radius`, the track radius minus the track padding.

All field sizes use `field-radius`. Independent cards use `app-card-surface`.
Resource lists retain their frame while reading on the existing canvas.
Repository consumers migrate together; external authored components must use
these shared roles when rebuilt.

`FIELD_SIZE` owns the minimum height and inline inset for single-line text,
search, and select controls. Large fields have the same skin as compact ones.
For interactive preview, append `&motion=full` to the fixture URL. Geometry
fixtures disable motion by default; they do not represent the application
motion preference.

Fields and groups placed directly in a `FormRow` share the intrinsic height of
the row's label track, so their controls start at the same top edge when a
translated label wraps. Controls and validation or feedback keep their own
natural heights, and fields stack in source order when the row is too narrow.
Standalone fields keep their intrinsic layout. `FormField` uses a native label
for one labelable control;
`FormGroup` names a composite control group without replacing its option names.
Both share field spacing and label typography.
Boxed single-line and multiline fields share `FIELD_SIZE` text insets and reset
native WebKit appearance; focus and invalid borders remain with `FIELD_SURFACE`.
Keyboard focus reinforces an invalid field's existing semantic edge with a
thicker stroke.
Under a `FormField` or `FormGroup` label a boxed field, `Select` or `Segmented` hangs by the row bleed: its
text starts on the label's edge, its fill starts outside it, and its end edge
stays on the column's end. A `FormField` without a label holds a sole field that
its surface's title already names, such as a text editor dialog's; the field
keeps the same hang onto the title's edge and carries its own accessible name.
Provider, MCP, and hook lists consume `RecordGroup` and `ListRow`, while inline
editors consume `RecordForm`, `FormField`, and `FormActions` rather than defining
another set of row insets, field spacing, and footer alignment.

ReadingList delegates virtualization, following and anchor correction to Legend.
Its public pinning retains the complete selected range and rows owning native
focus, composition or a React portal. It exposes only the library handle for
navigation. Clipboard receipts are projected by each host's existing Toast feed.
Focus inside a row stays clear of the viewport’s scroll padding when it returns
from a popup or the row reflows. A focused invalid control also reveals its
linked, visible validation alert inside the same row when both fit. A reader’s
wheel movement releases that reveal.
The optional `maintainScrollAtEndThreshold` uses Legend's viewport fraction.
Zero uses the physical edge tolerance for automatic end following.

The `fitContent` option lets a bounded viewport take the height of its content
up to the host's limit. Its name and Tab stop appear when the visible viewport
has vertical overflow. A containing disclosure can name the fitting content.
With `trackScrollEdges`, the visible viewport exposes `data-scroll-before`
and `data-scroll-after` only when content extends past the respective edge.
These styling cues do not change navigation, following or keyboard focus.

When the viewport holds focus and both selection endpoints remain in a separate
editing host, plain Up and Down scroll the same viewport by the native WebKit
line step. Legend accepts the browser's relative movement and anchors it
through row measurements. The held editing range remains available on return.
