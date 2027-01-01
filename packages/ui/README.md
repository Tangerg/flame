# Flame UI

`@flame/ui` provides the controls and reading surfaces shared by Flame and
installed React components. It builds HeroUI v3's look on Base UI and React
Aria Components. Keep primitive imports, event handling and focus management
inside this package. The design reference and theme variables are licensed
under [Apache-2.0](LICENSE-HeroUI).

## Use a control

```tsx
import { Button, FontScaleProvider } from "@flame/ui";
import { Brain } from "@flame/icons/react";
import "@flame/ui/theme.css";
import "@flame/ui/styles.css";

<FontScaleProvider fontSize={14}>
  <Button variant="primary">Review</Button>
  <Button isIconOnly variant="ghost" aria-label="Memory">
    <Brain />
  </Button>
</FontScaleProvider>;
```

Import both stylesheets once in the host. Installed components share them
along with the host's React and UI providers. Supply the words around Markdown
texts through `MarkdownLabelsProvider` and clipboard feedback through
`ClipboardReceiptProvider`.

Use `FileIcon` for files and folders. Pass the entry type for folders and
symbolic links, and `expanded` for an open folder. The host supplies its path
resolver through `FileIconContext` so installed components and file previews
use the same language and file type recognition.

Use the [public exports](src/index.ts) for components and [package exports](package.json)
for subpaths. Ordinary imports load compiled JavaScript and declarations.
Hosts compiling StyleX select the `stylex` condition for shared and local styles
in the same transform. Both can read `@flame/ui/tokens.stylex`. Portable
components use its variable groups in inline styles.

StyleX drops the shorthands `all`, `animation`, `background` and those of the
borders without a word. Write `animationName`, `backgroundColor` or
`borderBlockStartWidth` instead. An `animationName` also replaces the
animation of a component that has one, such as a `Spinner`, so give it to an
element around the component.

## Set the theme

[`theme.css`](src/theme.css) alone defines colors, type, spacing, shapes,
control heights, focus and motion. It is complete without a host. A host
overrides a variable in a rule on `:root` outside of any cascade layer, and
sets what its reader prefers on the document element:

| Preference         | Set                                                                                      |
| ------------------ | ---------------------------------------------------------------------------------------- |
| Light or dark      | `data-theme="dark"`                                                                      |
| Interface size     | `typeScaleVariables(size)` from `@flame/ui/typography`, and the same `FontScaleProvider` |
| Density, roundness | `--density-scale`, `--radius-scale`                                                      |
| Motion             | `--motion-scale` and Motion's `MotionConfig`. Without motion also `data-motion="off"`    |
| Fonts              | `--font-sans`, `--font-mono`, `--font-reading-han` for Han text in long passages         |

In a window with buttons of its own, `--window-controls-gutter` is the start of
the top edge that they take. A `Toaster` keeps clear of `--toast-top` and
`--toast-bottom`.

Styles outside the library read the theme through the
[tokens](src/tokens.stylex.ts), inline ones too, and scripts through
`themeTransition` and `themeTiming`. Nobody but a host writes the
name of a variable, and only to set it. One without a token is a matter of the
library alone, as are the variables that a component declares for itself and its
`data-slot` names. If the look or place of a component has to change, give it an
input.

## Name a control

A control is one element. Its `FormField` names it, describes it and marks it
invalid, so the control repeats none of that. Outside a field, a `Checkbox` or
`Switch` takes its name as children, and any other control an `aria-label`.

```tsx
<FormField label="Status" error={problem}>
  <Select value={status} onValueChange={setStatus} options={statuses} />
</FormField>

<Checkbox checked={included} onCheckedChange={setIncluded}>
  Include details
</Checkbox>
```

`className` and `style` place the whole control. The `ref`, `id` and every
other attribute belong to the element that takes focus.
Use `useSharedRef` to keep an existing control ref when another owner
also needs the same target. `errorRef` on a field points to its visible
validation message. A choice or flow group exposes the group, while
`RangeField` exposes its slider input.

Give a `Select` whose options grow with what the user has, such as models or
projects, the wording of a `search`. Its trigger shows up to two lines and
the open list shows the entire option name. A long list opens with a search field
above it, which also finds an option by its `keywords`. An option that is known
by its looks brings a `preview`, or the `fontFamily` its name is set in.
Choosing an option or pressing Escape returns focus to the trigger as the
list begins to close. The next shortcut works during the fade. Focus moved
to another control, including another open list, stays there.

A `SuggestField` offers known values and accepts any text, or an exact one such
as a path with `literal`. Use a suggestion's `content` to format its value
inside the list. A `TimeField` offers half hours.
It reads typed text as a clock time, so its `value` is always one.

Use `SavedValueField` when removing a stored value is a separate edit.
Pass `saved` as a string for literal text or a boolean for a secret. Keep
the pending `change` in the form. Returning to the original text or erasing
a draft key emits `undefined` to keep the saved value. Only the remove
button emits `{ op: "clear" }`. An empty replacement for nonempty plain
text remains a `set` edit.

Pass only the current draft to `SecretField`. For a saved key, leave the
value empty and use the placeholder or field hint. A nonempty, editable
draft has a button for checking it. Escape masks it first, before a
second Escape can close the dialog. Leaving the field or switching away
also masks it. Keep drafts out of observations and logs.

Show a named color with `ColorSample`. It expands one three- or six-digit
hex value to uppercase hex and CSS RGB, each with its own copy button.
Use `ThemeChoice` for a theme setting. Give a fixed theme its background,
surface and accent. Give a theme that follows the system a pair of dark
and light colors. The app resolves theme defaults before passing them in.

Use `ColorPalette` for named presets and exact colors. Give it one
six-digit hex value including the hash. Arrow keys move between presets.
The adjacent `ColorField` accepts a typed value or the system picker.
An option's `preview` can show how a theme renders its color while the
field retains the original value. Use `selectedRef` to focus the matching
preset or the text input for a custom color. Use `ColorField` on its
own when there are no presets.

Use `FolderField` for an editable directory path. It includes the field
label and error. The suggestion list shows each path once and emphasizes
the shortest suffix that tells it apart from the rest. Typing and choosing
keep the original spelling. The caller decides whether a path is valid.

Use `LimitedTextField` when the input already has a native `maxLength`.
Supply `rows` for a textarea. While editing, the count sits opposite the
label. It remains visible at the limit and `limitLabel` announces that
boundary. The count follows the browser's UTF-16 length, including normalized
textarea line breaks. Keep byte, word and grapheme limits in their own
validation. The field never truncates a supplied value.

Use `LiteralField` for a single technical value. Set `inputMode="url"` to
request the URL keyboard. The field passes the text through as entered,
leaving whitespace, parsing and validation to the caller. A picker for the
value belongs in `action`. It moves below the input when the two do not fit.
For individual controls inside a `FieldList`
use `Input` or `TextArea` with `literal` and give each an accessible name.
Keep secrets in `SecretField`.

A field that stands on a card or in a dialog takes a quieter fill by itself.
In a table cell or another place where the value reads as text until it is
pointed at, set `face="quiet"` on `Input` or `TextArea`. Set `face="bare"`
where the surface around it already shows the edge and the focus. Set `hang`
where its text should line up with the words above it, and `numeric` on an
`Input` for a figure, which then ends where the field does.

Use `CodeField` for a command or configuration that must keep its spelling
and spacing. It owns the field label, hint, error and optional action.
Use `aria-label` in place of `label` only when the surrounding view already
names the field. Numeric `rows` gives a minimum
height. Set it to `"fit"` for a short inline edit that grows to twelve
lines, and to `"page"` for a dialog that is about this text. Pass `onSubmit` for
a command that can also be invoked with Ctrl or Command and Enter. Enter alone
inserts a new line and Tab leaves the field.
Keep parsing and validation with the owner of the format.

A `TextArea` starts as high as its `rows` and grows with its text.

When a `Switch` asks its owner for the change, return the promise from
`onCheckedChange`. The switch keeps its place and the user's focus until the
promise settles.

## Choose a pattern

| Intent                                               | Use                                                                                                   | Keep in the caller                                                                      |
| ---------------------------------------------------- | ----------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| Perform an action                                    | `Button`, `Dropdown`, or `SplitButton` for the usual way with others in a menu                        | Command, accessible name, pending state and outcome                                     |
| Copy one value or choose what to copy                | `CopyButton`, `CopyMenu`, `CopyMenu.Item`                                                             | Named values or functions that read them on demand                                      |
| Choose a value                                       | `SegmentedControl` for a few short options, `Select` or `ChoiceList` for more                         | Options, selection and validation                                                       |
| Turn independent options on or off                   | `Switch`, or `ToggleButtonGroup` for a compact set                                                    | Each option's state                                                                     |
| Switch between panels of one item                    | `ContentTabs`                                                                                         | Label, selected value and a list of named panels, including any waiting on data         |
| Close, pin or reorder open views                     | `ViewTabs`, `ViewTabs.List`, `Tabs.Panel`                                                             | Current view, open tabs, allowed commands and the focus target after the last tab       |
| Open a view from an empty surface or menu            | `ViewLauncher` or `ViewMenu`                                                                          | Groups in priority order, a label, destinations and focus after opening                 |
| Show where actions apply                             | `ContextBar` with `Item` and `Trigger`                                                                | Named values, full names when shortened, any choices and trailing actions               |
| Pick files or insert at an editor selection          | `InsertMenu` with `InsertMenu.Item`                                                                   |
| Move between nearby commands with the arrow keys     | `ToolStrip` with `Action`, `Toggle` and `Link`                                                        | Names, icons and pressed states                                                         |
| Choose a mode and confirm a change                   | `ModeMenu` with a `ToolButton` trigger                                                                | Applicable mode, choices, how to apply and what to announce                             |
| Resize two adjacent work areas                       | `PaneSplit`                                                                                           | The area at the side with its limits, what the main one keeps and a resize label        |
| Keep a page that another one covers                  | `Retained`                                                                                            | Which page is shown and how the next one arrives                                        |
| Bring navigation in over a narrow window             | `Drawer`                                                                                              | Whether it is open, its label, the button that opens it and the one that closes it      |
| Work in two open views at once                       | `SplitView`                                                                                           | Ordered items, the active and companion values, controls and a pane per item            |
| Switch between open views in a narrow space          | `ViewSwitcher` adds a menu of all views when the buttons no longer fit                                | Full names, optional status, active view, group and menu labels                         |
| Show or reassign keyboard shortcuts                  | `ShortcutKeys` for one binding, `ShortcutList` for groups                                             | Key combinations, translated labels and a callback to resolve ownership                 |
| Search and read long entries in place                | `TextIndex`, `RecordExcerpt`                                                                          | Entries with readable IDs, source text and localized labels                             |
| Find an item                                         | `SearchList` in settings, `FilterBar` for panel controls or a standalone `SearchField`                | Controlled query, filtering and empty state                                             |
| Choose from a catalog with details                   | `RankedCatalogPicker`                                                                                 | Items, recent IDs, details and applying a choice                                        |
| Navigate matches straight from a search field        | `InlineAutocomplete`                                                                                  | Matching entries, the current destination and opening a result                          |
| Suggest a completion while editing                   | `SuggestionPopup`                                                                                     | Input owner, candidate rows, highlighted index and insertion behavior                   |
| Filter visible choices                               | `ChoiceField` with `search` and optional `multiple`                                                   | Options and the names of selections outside the results                                 |
| Distinguish folders with matching names              | `FolderName`                                                                                          | A unique suffix from `distinctPathSuffixes`                                             |
| Show a path in order                                 | `FilePath`                                                                                            | The exact path and where it appears                                                     |
| Browse matching filenames and lines                  | `FileMatches`                                                                                         | Hits, optional literal highlights and where to open a file                              |
| Summarize a set of changed files                     | `FileChanges`                                                                                         | Counts, available file destinations and review action                                   |
| Name a file in search results                        | `FileResult`                                                                                          | Path and kind                                                                           |
| Browse folders and reopen a file                     | `FileTree` from `@flame/ui/file-tree`                                                                 | Directory pages, expanded folders, current path, file marks and open actions            |
| Find a file by its name                              | `FileFilter` around the files it looks through                                                        | Query, results and what stands in for them                                              |
| Open a page and navigate                             | `AddressBar` with an optional second opening action                                                   | Address policy, active page, history and page tools                                     |
| Find text on a page                                  | `FindBar` in a toolbar or over the page's top corner                                                  | Matches, the one that is shown and where focus returns                                  |
| Go somewhere or run something by its name            | `SearchOverlay`                                                                                       | Results for a query, what each does and what stands in for them                         |
| Keep a change when the reader leaves a field         | `CommitField`                                                                                         | The last committed text, validation and applying the change                             |
| Adjust a quantity                                    | `NumberField`, or `Slider` when the position says more than the figure, which `showValue` adds        | Bounds, precision and names for the step buttons                                        |
| Enter a number a form must accept exactly            | `QuantityField` with a label and `invalidMessage`                                                     | Bounds, allowed decimal places and what to do with an incomplete entry                  |
| Choose the days of a recurring week                  | `WeekdayField`                                                                                        | Locale and at least one day, numbered from Sunday as zero                               |
| Enter a local date or time within limits             | `DateTimeField` with `useDateTimeField`                                                               |
| Adjust a value with a slider and exact input         | `RangeField` with `useRangeField`                                                                     | The scale, locale, labels and last accepted value                                       |
| Replace a saved value or undo its removal            | `SavedValueField`                                                                                     | Saved text or a flag for a saved secret, current edit and action labels                 |
| Check a newly entered key or token                   | `SecretField` inside `FormField`                                                                      | Draft only, show and hide labels, hint for an existing value                            |
| Enter a folder or choose a known one                 | `FolderField`                                                                                         | Field label, exact paths, editable value and any validation error                       |
| Write what is often the same                         | `SuggestField`, or `TimeField` for a time of day                                                      | The texts to offer                                                                      |
| Offer exact color values for copying                 | `ColorSample`                                                                                         | Color name, one hexadecimal value and copy labels                                       |
| Change matching switches across records              | `SwitchMatrix`                                                                                        | Identify each record and name both axes for each switch                                 |
| Turn a setting on or off                             | `SettingSwitch`                                                                                       | Value, optional action, failure message and the promise for a pending change            |
| Choose a theme by its colors                         | `ThemeChoice`                                                                                         | Theme options, preview colors and search wording                                        |
| Choose a color                                       | `ColorField`                                                                                          | Which colors are accepted, what they apply to and wording                               |
| Import one local file                                | `ImportField`                                                                                         | Accepted formats, the file, validation and what to do with the selection                |
| Accept a file over a view                            | `FileDrop` or `DraftBox` with `useFileDrop`                                                           | Drag cue, ownership and which files to handle                                           |
| Take a file from the disk                            | `FileField`                                                                                           | Accepted types, checks on the file and wording                                          |
| Choose which figure to examine                       | `StatSwitch`, `MetricTrend`                                                                           | The figures, how they are written and what follows the choice                           |
| Show a measured share                                | `Meter`                                                                                               | Measured value, positive range, a value that matters and handling of unavailable values |
| Inspect a limited resource from a toolbar            | `CapacityButton`                                                                                      | Visibility, label, value, limit if known, exact amounts and what to do about them       |
| Show task completion                                 | `ProgressBar`                                                                                         | Completed work and total. Reserve `value={null}` for a running task of unknown duration |
| Show a file transfer or a partial upload             | `TransferProgress`                                                                                    | Confirmed bytes, positive total, locale, label, amount wording and optional stop action |
| Choose a step on an ordered path                     | `Flow`                                                                                                | Ordered labels and details, one-based selection and change handler                      |
| Play a path or sweep through a range                 | `Playback` with one or more `Playback.Controls`                                                       | The current stop, the number of stops and a way to change the value                     |
| Follow work through its steps                        | `Steps` or `StepSummary` when the list opens on demand                                                | Order, each step's status and that status in words                                      |
| Edit text up to a native length limit                | `LimitedTextField`                                                                                    | Limit, translated announcement, value and validation                                    |
| Enter a path, address or identifier                  | `LiteralField`                                                                                        | Exact value, messages and optional action                                               |
| Edit code, commands or literal configuration         | `CodeField`                                                                                           | Value, field feedback and optional keyboard submission                                  |
| Add or edit a record                                 | `FormDialog`, or `TextEditorDialog` for one text                                                      | Values, the command and what became of it                                               |
| Open a control that owns its actions                 | `ContentDialog`                                                                                       | Trigger or open state, content and dismissal policy                                     |
| Show a drawing within a text                         | `FigureFrame`                                                                                         | The drawing as an `svg`, its natural width, its name and commands over its corner       |
| Enlarge and pan a diagram                            | `FigureViewer`                                                                                        | A natural-size figure with selectable text, its name and translated controls            |
| Enlarge a chart or document                          | `LightboxDialog`                                                                                      | The chart and controls, or a document and its name                                      |
| Cite a resource or link out in text                  | `ResourceLink`, `Link.External`                                                                       | Original address, optional title and note                                               |
| Reveal the source of a record                        | `SourceDetails`                                                                                       | Summary, language, text or a pure formatter for the current record                      |
| Read a selection or inspect a result                 | `ReaderDialog` with optional source and action                                                        | Title, content, source, close label, action and its outcome                             |
| Edit a record in place                               | `RecordForm`, `FormField`, `FormGroup` and `FormActions`                                              | Values, submission and translated feedback                                              |
| Add and remove sets of fields                        | `FieldList` with a `FormRow` for related inputs                                                       | The rows, their fields, a new row and translated action names                           |
| Confirm a destructive action at its button           | `ConfirmButton`                                                                                       | The target version, action, consequence and reason to check again                       |
| Ask before taking something away                     | `ConfirmDialog`                                                                                       | Which record goes, what that leads to and the command                                   |
| Resolve interruptions above an editor                | `NoticeTray` with `Item`, `List` or `Row`                                                             | Status, keyed messages and recovery actions                                             |
| Say what came of an action                           | `Notice`                                                                                              | What happened, its status and the way forward                                           |
| Read and retry a list                                | `AsyncContent`                                                                                        | Last value, loading label, failure with retry, and how to render a result               |
| Hold the place of what is being read                 | `SkeletonForm`, `SkeletonList`, `SkeletonText`, `TranscriptLoading`, or shapes in one `SkeletonGroup` | The words read aloud, and showing the last value instead once there is one              |
| Arrange icons or custom visuals                      | `TileGrid` with a `Tile` per item, `unframed` for artwork that stands on its own                      | Visual, caption and commands                                                            |
| Browse thumbnails and save originals                 | `ImageGrid`                                                                                           | Image IDs, alt text, preview labels and an optional download operation                  |
| Keep a short navigation list current                 | `NavList` with `NavRow`                                                                               | Stable IDs, current ID, initial row count and labels to expand or collapse              |
| Browse a compact navigation list                     | `NavGroup` and `NavRow`                                                                               | Open groups, active destination, optional preview and independent actions               |
| Navigate to a record                                 | `RecordEntry`                                                                                         | Destination, history and sibling actions                                                |
| Read a record in place                               | `RecordDisclosure` in a `RecordGroup`                                                                 | Expanded content and any retained editor state                                          |
| Review updates from a button                         | `UpdateFeed`, `StatusDot`                                                                             | Ordered groups, unread labels, read and clear actions and where each result opens       |
| Show how things stand without leaving the page       | `Glance` with `GlanceSection` and `GlanceRow`                                                         | What each row says, where it leads and what can be done from it                         |
| Follow a text that grows at its end                  | `ReadingList` with a `LatestButton`                                                                   | The lines, and whether the reader is at the end                                         |
| Look back on what happened                           | `DaySections` with `RecordEntry` or `RecordDisclosure`                                                | The records in their order and how earlier ones are reached                             |
| Read one item's activity                             | `EventHistory`                                                                                        | Events in reading order, each with optional text, a destination or expandable detail    |
| Show when a record changed                           | `RecordTime`                                                                                          | An ISO timestamp, locale and the precision the reader needs                             |
| Edit numbers by row and column                       | `NumberMatrix` with `useNumberMatrix`                                                                 | The initial values, names, label limits and where to apply the edit                     |
| Expand a table while reading                         | `TableReader`                                                                                         | Table markup, source text, labels and navigation                                        |
| Copy a reading with its context                      | `Readout`                                                                                             | Formatted figures, units, comparison or sentence parts                                  |
| Read, sort or copy rows of values                    | `ValueTable`                                                                                          | Stable row keys, scalar projections, controlled sort and selection                      |
| Compare rows and open their details                  | `ReportTable`                                                                                         | Name, columns, details and an optional shared scale                                     |
| Compare records                                      | `Table`, or `Facts` for one record's values                                                           | Row order, units, missing values and accessible labels                                  |
| Show a note or reply within a record                 | `ReadingBlock`                                                                                        | A short accessible name and plain text or a rendered body                               |
| Act on a draft while editing                         | `EditBar`                                                                                             | Editor ref, version, status, undo, discard and primary action                           |
| Edit a document with optional properties             | `EditorSurface` around the editing controls                                                           | Name, optional inspector, available undo and clear-selection actions                    |
| Edit text one paragraph at a time                    | `BlockEditor`                                                                                         | Ordered blocks, a selection, translated editing cues and per-block actions              |
| Lay out a text                                       | `Prose` with `ProseHeading`, `ProseTable` and `InlineCode`                                            | Its scale, what stands in it and the level of its titles                                |
| Name a file in a text                                | `FileReference`                                                                                       | Its path, the words for it and where it opens                                           |
| Read through many rows                               | `ReadingList`, in a `ReadingSurface` where its width changes at once                                  | Stable row IDs, source material and navigation                                          |
| Cite from an exact text                              | `PassageReader`, and a `SelectionBar` for what can be done with the passage                           | The text, the passage and how its place is called                                       |
| Move between pages of results                        | `ResultPager`, `resultPage`                                                                           | Directions, loading state and a target for the new page                                 |
| Turn the pages of a document                         | `PageStepper`                                                                                         | The page, how many there are and labels                                                 |
| Move through named items in order                    | `ItemStepper` for adjacent items and a searchable list                                                | Stable keys in reading order, names, search terms and labels                            |
| Pick document pages for review                       | `PageChecklist` with `usePageChecklist` and `PageChecklist.Summary`                                   | Current page, reviewed pages, selection and navigation labels                           |
| Find a page during review                            | `PageOverview` beside `PageStepper`                                                                   | Current page, page count and separate sets for human reviews and draft selections       |
| Read and edit a spreadsheet                          | `CellGrid` with `useCellGrid`                                                                         | Grid size, cell values, locks and edit commands                                         |
| Move to a spreadsheet cell or range                  | `CellJump` as the grid's `address`                                                                    | Selected address, labels and the workbook's navigation rules                            |
| Move through a long reading                          | `JumpRail` in the reading margin                                                                      | Stable marks, current location, preview text and jump                                   |
| Jump to related locations                            | `LocationLinks` for named places such as affected cells                                               | Stable IDs, visible names, a group label and where to move focus                        |
| Jump to specific pages                               | `PageLinks`, or `pageRanges` for a read-only list                                                     | One-based pages, locale, accessible labels and where to open the page                   |
| Show what somebody wrote in Markdown                 | `Markdown`, or `InlineMarkdown` for a line                                                            | Whether its line breaks count and whether its HTML is layout or text                    |
| Explore observations                                 | `Plot`                                                                                                | Series fields, units, exact labels, selection and a table of the values                 |
| Arrange objects on a canvas                          | `FrameCanvas` with `Select`                                                                           | Dimensions, labeled frames, selection, editing and a keyboard selector                  |
| Explain a shape or process                           | `Diagram`                                                                                             | Logical geometry, translated description and optional target keys                       |
| Find text or move to a line in a reader              | `CodeMenu` beside `CodeBody` or a file viewer                                                         | The displayed range, destinations and labels                                            |
| Compare edits across several fields                  | `EditList`                                                                                            | Targets, before and after values, optional selection and localized descriptions         |
| Show a path, identifier or color in a line           | `InlineLiteral`                                                                                       | Exact text and optional copy labels                                                     |
| Read an exact command or replacement                 | `LiteralBlock` or `LiteralChange`                                                                     | Literal text, translated labels and whether long lines may wrap                         |
| Review two versions                                  | `TextDiff`, or `InlineDiff` within a record or choice                                                 | Original and revised text, language extension for code, localized labels                |
| Review many files on one page                        | `ReviewBody` with `ReviewControls`, `ReviewNote` and `ReviewNoteEditor`                               | Patches, default folds, note positions and text                                         |
| Rate a reply or leave a comment                      | `RatingBar` for direct actions and `RatingEditor` inside `FormDialog`                                 | Accepted choice, draft, save and retry                                                  |
| Read an open discussion                              | `CommentList`                                                                                         | Ordered messages with their authors, times and actions                                  |
| Discuss a document or a selection                    | `CommentThread` in a record list with a `CommentForm` for replies                                     | The subject, quote, messages, actions and reply draft                                   |
| Write a comment or a review                          | `CommentForm`                                                                                         | The draft, length limit, context and submission                                         |
| Read one file from a set of changes                  | `DiffFileList`, `DiffFileHeader` and `PatchReader`                                                    | File summaries, patch data and the preferred layout                                     |
| Preview a few changed files together                 | `PatchPreview`                                                                                        | Paths, patches, counts and rename information                                           |
| Show an edit before it is made                       | `FileEdit`                                                                                            | The path, both texts and the words for a new or rewritten file                          |
| Load a picture before opening it                     | `AsyncImage` with `useAsyncImage`                                                                     | A stable source and reader, validation, labels and any retry details                    |
| Inspect an image                                     | `EvidenceImage` in a reader, `ImagePreview` for a custom trigger or `ImageViewport` inline            | Source, dimensions, alt text and labels                                                 |
| Inspect a screenshot or browse images                | `ImageGallery`                                                                                        | Grouping, selection, captions, action and return focus                                  |
| Write a message with attachments, tools and a status | `DraftBox`, `DraftBox.Input`                                                                          | Draft value or rich editor, attachments, commands and drop policy                       |
| Send, add to a reply or stop work                    | `DraftActions`                                                                                        | Commands, readiness, shortcuts and how to return to the draft                           |
| Talk with an agent                                   | `Conversation` with a `Transcript` and a `MessageField`                                               | What was said and done, the draft and its commands                                      |
| Hold a message of a conversation                     | `MessageFrame` around its text and `MessageActions`                                                   | Whose message it is and whether its actions are yet to come                             |
| Attach a file or a passage                           | `AttachmentChip`                                                                                      | Name, icon, preview, destination and removal                                            |
| Edit an attached text block                          | `TextAttachment`, `textAttachmentLabel`                                                               | Saved text, localized counts and editor actions                                         |
| Group pictures and named attachments                 | `AttachmentTray` with `AttachmentImage` and `AttachmentChip`                                          | Stable IDs, pictures, content, localized actions and announcements                      |
| Say what an agent did on the way                     | `ActivityLine`                                                                                        | What was done, to which file or by which command, and how it stands                     |
| Ask before the work goes on                          | `RequestCard`                                                                                         | The question, what it is about and the answers                                          |

## Forms and feedback

Use a `FormField` for one control, including a `SegmentedControl` or a
`ChoiceList` with one choice. Use a `FormGroup` for several controls that keep
their own names. Say what the control expects in `hint` and what to correct in
`error`. The error takes the hint's line, describes the control and marks it
invalid. A command on the value, such as Browse, goes in `action`. It sits by
the control or beside the label when a `TextArea` takes the full line.
`FormRow` aligns controls when a label wraps and stacks fields in source
order at narrow widths. Use `compact` for short values such as paired
coordinates that still fit in `8rem`.

Use `FieldList` when a form can grow one row at a time. Supply controlled
fields as children and replace the whole row with the updated values.
Use `rowKey` for rows with persistent identities. For other rows keep
every value in the array. Supply two controls in a fragment and use
`paired` for a short name and a longer value. They stack in a narrow list.
Give `removeLabel` a translated name using its
one-based position, keeping private field values out of the tooltip.
Use `maxRows` for a known limit. Pass `disabled` to both the list actions
and the fields when saving. Adding focuses the new row. Removing prefers
the next row, then the last remaining row, then the add button.

Give `ChoiceList` one array of `options` and the selected keys as `value`.
The first key is selected for a single choice. Set `multiple` for independent
choices. Each option has a `value`, a `label` and an optional `description`.
A short `note` beside its label is also read with the description. For a
richer row supply `content` and keep the text for its accessible name and
description. Rows extend into the surrounding gutter to align the marks
with the text.

Supply `own` when the reader may answer in their own words instead. It adds
one more row with a field for them.

Use `numbered` for a single choice with shortcuts 1 through 9. Its `handle`
can `pick()` a number typed elsewhere. A disabled option keeps its place and
cannot be selected. Use `pending` to hold the selection while a change is in
flight and `busy` to identify the option concerned. `selectedRef` points to
the first selected key's button. With `autoFocus` the selected button or the
first enabled option starts focused.

Use `RevisionChoice` for a field changed in both a draft and its saved
version. Give each option its action and full text. Similar versions
highlight the words that differ within each option. Both keep their full
accessible descriptions. Start without a choice and keep the answer only
for the two versions that were compared.
For a text correction, keep the same `FormDialog` open while switching
between `RevisionChoice` and `TextEditorField`. Bring the chosen text back
to the editor for review before saving it.

`SegmentedControl` takes an array of `options` with a value, a short label
and an optional `detail` such as a count. Give an option an `aria-label` when
the count needs a name. Use `null` until a choice is made. A `selectedRef`
follows the chosen button as the selection changes. Use `fullWidth` to
share the available space after each option's label has room.

`ChoiceField` gives a form's options one label and room for a hint or error.
Use `multiple` for independent choices and supply `empty` when the set may
be empty. Pass `compact` for short choices. A list with descriptions or
disabled options keeps full rows so the reasons stay visible. Filtering
keeps all selections and names those outside the results through
`search.hiddenSelection`.

Use `QuantityField` in a form that must keep a rejected entry for correction.
It includes its own `FormField`. It accepts whole numbers by default. For
fractions give it `decimalPlaces` and `locale`. Keep the value it reports,
including `null` for a blank, incomplete or invalid entry. Do not submit while
it is null. Escape restores the value from before the edit.

For a required whole number that feeds a live total, pass `useLiveCount` to
`QuantityField.Bound` as `field`. A blank emits `null`. An unfinished or
out-of-range edit keeps the last accepted count available to the calculation.
Check `field.invalid` before submitting. Escape abandons a rejected edit and
keeps focus. Call `field.discard()` when resetting the whole form, even if
its starting count matches the last accepted value.

Use `CommitField` for one value in a live editor. Pass the accepted text as
`value` and update it in `onCommit`. Enter or leaving the field commits a change.
In a `multiline` field, Enter inserts a line break. Escape restores a draft
to its accepted text. A second Escape can leave the surrounding editor.
Return a localized message from `validate` to leave the entry ready to fix,
including when the reader moves to a different field. For a `number` field,
`step` controls the arrows. Validate and convert the text in the units of the
record. Keep shared drafts such as a cell and its formula bar with their owner.

Give `DateTimeField` a `field` from `useDateTimeField`. Use the native
`date`, `time` or `datetime-local` string format for the value and its bounds.
Keep the local value, including seconds and the empty string. A time range
can cross midnight. Provide localized messages for each bound, a night
range, inverted dates and incomplete entries. Escape clears an incomplete
entry. Use `field.invalid` to gate submission and `field.discard` on reset.
Use `WeekdayField` when a weekly pattern must keep at least one day.
Supply numbers from Sunday (0) through Saturday (6) regardless of the
locale's first day. The field presents short weekday names in local order
and gives each button its full name. Use `formatWeekday` for the same day
in a summary.

Use `TimeField` for free typing with half-hour suggestions.

Give `RangeField` a `field` from `useRangeField`, the slider label and an
`exactLabel` for the number input. The scale supplies `min`, `max`, `step`,
`at(index)` for a stop and `index(value)` for the nearest stop. Use the same
scale as the chart or diagram. The field formats the bounds and the two
nearest stops for the messages. Set `continuous` when a typed number between
stops is allowed. The slider still follows the stops.

Keep `value` at the last accepted number. The field holds a rejected entry
until it is corrected or discarded. Use `field.invalid` to suspend playback
or submission, `field.move` for a drag on a diagram and `field.discard`
on reset. Escape drops the rejected entry without closing an enclosing
dialog. For a native date, time or number input, `useInputValidity` takes a
function that describes the unmet constraint. Spread `input` on the control
and pass `issue` to its field.

For settings that apply at once, use `SettingChoice` for one choice. Use
`segmented` to keep a few short options in view. Otherwise it uses `Select`,
including search for a growing list. Give it the setting's focus ref to reach
the chosen segment or the select trigger from search.

Use `SwitchMatrix` for the same independent switches on a list of records.
`identify` supplies a stable row id, its title and optional metadata or
description. Name each column once. Its label moves beside each switch when
the columns no longer fit. Give `control` a localized label for the action
and record together. Return a pending change from `onCheckedChange` so the
other switches stay available and only this one waits. Keep its checked
value and any refusal or recovery with the owner of the setting.

Use `SettingSwitch` for a named on/off setting. A separate action such as
a preview can sit beside it. The name and its messages stay next to the
switch at every width. Return a pending change to `Switch` through
`onCheckedChange` and keep the value with its owner.

Use `SettingField` for one other control beside its name, and `SettingGroup`
for several controls that keep their own names. All four take a description
and the messages of a `FormField`. A single setting can have an `action` on
its value, such as entering a model name by hand.

Wrap the fields of a page in a `Form` whose primary action is the submit
button. It takes Enter and the focus as a `FormDialog` does. Set `isPending`
while the command runs, and a field that is refused later takes the focus too,
unless the reader is at work elsewhere by then. For a live editor
that keeps valid changes on blur, check `refusedControl(editor)` before saving
the draft. Focus that control if the reader still has a value to correct.

A view has one `primary` action. Its others are `tertiary`, or `ghost` in a
toolbar or a row. At either end of such a row the label of a `ghost` control
stands on the edge of the text, and only its fill reaches past it. A row of
your own asks for this with `--ghost-hang` for its start and
`--ghost-hang-end` for its end. It holds for its direct children, so an element
in between passes it on with `inherit`.

Show what came of a command where it was sent. A refusal about one field is
that field's `error`; move focus there. Anything else is a `Notice` at the
top of the dialog, after the row in its record list, or above the list in a
`PanelFeedback`, which the panel places between its controls and scrolling
body so the notice cannot cover the focused row. It has a plane of its own on
a page only. The `status` of a notice decides how it is announced. Give it a title only when the
text explains it further, and the way forward as its `action`: a command, or an
`href` that opens in the browser. Give it a `dismiss` if it can be closed with
its cause still there. Keep what was entered. A success the view already shows
needs no notice. Read it out with an `Announcement`.
Set the `finalFocus` of either to return to an editor when the notice goes
away. Use a function if the target can change, as when filtering out the
row that held it. This only moves focus if it is still on that control.

Put a `NoticeTray` above an editor for updates that can wait while the user
types. Keep each `Item` to one message and at most one action. Give it a
`dismiss` if it can be closed with its cause still there. Use `pending`
while reconnecting. All messages are polite and describe their own action. For
several recoveries, give `List` stable IDs and mark only the active action
pending. A `Row` can hold related controls with their own semantics. Let
`shown` fold it away, or use `Fold` for the rows of an `AnimatePresence` of
your own. The tray takes focus when a focused row leaves and yields it to the
enclosing region when empty. Use `onFocusExit` on an `Item` or `Row` to return
directly to the editor when the focused notice closes.

Pass `AsyncContent` an `undefined` value until the first read completes. Set
`loading` to the placeholder that fits the content, such as `SkeletonList` or
`SkeletonText`. Use `null` for a secondary read that needs no placeholder. An
empty list is a result. Render its empty state in the child function. Keep
the last value during refresh so rows stay mounted and usable. On failure
the notice shows the reason and a retry action. Its `staleTitle` tells readers
when they are looking at earlier results. Omit the child function when the
results live elsewhere in the same view. Set `failure.status` to `"warning"`
when the rest of the view remains useful. Keep a failed read's notice and
focused retry button mounted while its retry is pending.

Use `SkeletonForm` for a labeled control or `variant="dialog"` for a single
input followed by two actions. These follow control density, target size and
type scale. When fields in a row arrive at different times, use
`layout.labeledFieldHeight` to reserve the same minimum height for the row.
`TranscriptLoading` uses the conversation column by default. Pass
`columnClassName` when the reader sets its own width and gutters. Each group
announces one loading label and keeps its shapes out of the tab order.

## Dialogs

A dialog opens in the middle of the window. From the first press or key inside
it, its top edge stays in place and only the lower one follows the content,
until there is no more room below. Put what comes and goes under the control
that changes it.

Use `ContentDialog` when the content owns its controls, including a form
supplied by an extension. Pass a `trigger` for a button in place, or `open`
and `onClose` for a command elsewhere. Keyboard focus starts at the first
editable field. A touch on the trigger focuses the dialog itself. Name the
close button with `closeLabel`. Allow a press outside with `isDismissable`
only if closing that way keeps user input.

Put `FigureViewer` beside a diagram's caption, or among the `actions` of the
`FigureFrame` that holds the drawing within a text. It supplies the expand
button and opens a second rendering of the figure. Use distinct IDs for
SVG fragments in the two copies. Start with a natural width and height,
so the viewer can fit the drawing without enlarging a small one. It
follows the available space until the reader chooses a zoom level.
Arrow keys pan the focused drawing. Drag to select text, hold Space to
pan temporarily or switch on the hand tool.

Use `LightboxDialog` for a larger view of the same content. A figure supplies
its own controls and way to close. The `viewer` kind gives the whole window to
one that can be moved and enlarged. For a document, give the scrolling region
a `contentLabel` and the close button a `closeLabel`. The region receives
focus and handles vertical arrow keys. Set `edgeToEdge` for a document that
keeps its own words clear of the edges.

`ReaderDialog` opens on the reading area. A string preserves line breaks.
Pass children for structured results and `source` for a file or page address.
If a reader can act on the content, supply one `action`. Its `failure` stays
beside the controls so the reader can retry without losing their place.
Use `bodyRef` to hand focus back to the contents when an inline action goes
away, and `finalFocus` to return to the opener on close.

`FormDialog` holds fields and the one command that uses them. Focus starts in
the first field. Enter submits from a field of one line, Command-Enter or
Control-Enter from anywhere. A press outside never drops what was entered.
Pass `isPending` while the command runs; the dialog stays for the answer. When
the work can outlast the dialog, report it in `feedback` and pass `disabled`
instead, so the user can leave. A refused `FormField` takes the focus by
itself. In a `FormGroup` it goes to the control marked `aria-invalid`. Any other
outcome goes in `feedback`, at the top, and so does that of a `secondaryAction`
such as a test of what was entered.

A `TextEditorDialog` with the `mono` font gives logs and tables a stable
reading area. Use `detail` for a line or character count. Keep the field name
stable as the count changes. A text area that overflows opens at the first
line. Short text opens with the caret at the end. Use `inputRef` to resume
writing after a secondary action. Pass `readOnly` while checking a save
that will close the dialog, so the submitted text stays selectable. If a
submission leaves the submit button disabled, focus moves from it to Cancel.
The same applies when the focused field disappears. A field that stays in
place keeps its focus. When the record being edited changes or disappears,
pass the reason as `invalidated`. It replaces the description and feedback
and blocks both submit and secondary actions. Leave the entered values
readable. Check any outstanding command before invalidating the form.

For longer drafts held by the caller, pass `resumeOnShow`. When a narrow
window hides the panel, the dialog leaves without canceling the edit. It
returns with the panel and focuses the same field. Set `finalFocus` to return
to the opener even after the window has changed. Cancel and Escape still
discard the draft.

Use `ConfirmButton` for a destructive command with a persistent button.
Set `target` to a stable identifier for the version the user sees.
The dialog keeps the original question. A changed target or a disabled
button replaces the consequence with `invalidated` and prevents confirmation.
Confirming closes the dialog and starts the command. The caller owns the
result and can mark the trigger `isPending` until it arrives.

When the command sits in a menu, `useActionConfirmation` asks in the same way.
Pass its `open` to the item's `onAfterClose` and render its `dialog` beside the
menu. Use `ConfirmDialog` directly when the trigger goes away, or when a failure
and retry belong in the dialog.

`ConfirmDialog` asks before a command that cannot be taken back. Name the
record in the title and the command on its button, and say what it leads to.
Focus starts on the way out. Keep the version shown when the dialog opened.
If it changes or disappears, pass the reason as `invalidated`. This replaces
the description and `feedback`, disables confirmation and returns focus from
the confirm button to Cancel. An outstanding command still needs its result
check in `feedback` even if its record has disappeared.

Render either one only while it is open, inside a `DialogPresence`. It keeps
what the dialog showed last while the dialog leaves. Focus then returns to the
control that opened it, unless something else has taken it meanwhile, such as
the draft that the command added to. When a menu item opened the dialog, or the
command takes the record away, `useFocusReturn` names the control and falls
back to the next record, then to the body of the panel. A record that moved out
of sight meanwhile is scrolled back into it.
A dialog that gives way to the next one reports its close too, so `onClose`
drops only the task it was opened for.

## Lists of records

`FilterBar` opens the page. Its first line holds the search and the action that
adds a record. Pass the field label, clear label, value and change handler in
`search`. The label doubles as the placeholder unless you supply a hint.
A `SegmentedControl` that chooses among several lists comes
before them, in `lists`. Choices that narrow the list are its children and take
the next line. Those rarely used go in a `FilterMenu`, whose `label` says how
many apply. Use `ChoiceMenu.Group` for mutually exclusive options and
`FilterMenu.Toggle` for an independent filter.

A page with nothing on it yet shows an `EmptyState` with the icon of the page.
Where a search or filter leaves nothing, make it `compact` and offer to clear
them. A part of a page that has nothing to show stays out of sight.

Use `ContextBar` to keep the current location, branch or other context
beside the actions that depend on it. An `Item` with a distinct `fullValue`
or clipped text can receive focus to reveal it. Short, complete values
stay out of the tab order. Give an editable value a `Trigger` in a
`ChoiceMenu` or a dialog opener. The menu affordance follows the trigger's
popup type. Use `inset` to line up the contents with other tray rows.

Use `ChoiceMenu` in a toolbar to switch one current view or version. The trigger
shows its name. A short `detail` such as a revision is visible in the menu only.
Keep the current value while switching and set `isPending` until it settles.
Use `Select` for a field in a form.

For a choice next to a draft, supply a `trigger` and use `onAfterClose`
to resume the editor after choosing. Escape returns to the trigger. An
option can render its own `content` while `label` supplies its typeahead
text. `loadingLabel` replaces only the list while the choices arrive.
An optional `action` sits outside the radio group. Use `onChoose` for
an alternative such as clearing the selection, or `onOpen` to ask in a
dialog. Both run after the menu closes. The latter restores the opener
first so a cancelled dialog can return there.

Use `MenuActions` inside a `Dropdown.Menu` or `ContextMenu.Menu` when a command
list has submenus or belongs to more than one trigger. Give each item a stable
sibling ID and a label. Supply `onClick` for an immediate action, `onAfterClose`
to take focus after dismissal, or `items` for a submenu. Conditional entries
can be false or absent. A submenu with no visible entries disappears. Keep
selection controls in `Dropdown.Section` and single row menus in `MoreMenu`.

Use `InsertMenu` when a file picker and insertion actions share a trigger.
Each `InsertMenu.Item` captures the destination at selection time. Return
a function that inserts when the menu releases focus. Return false if the
destination is gone. Set `origin` to return to the editor on a pointer
visit. The file picker delivers a fresh list to the callback from the time
it opened. Check the destination and the file types before adding them.
An `unavailable` reason disables just its action. Group further actions
with `Dropdown.Section`.

Use `ToolStrip` for related commands that take one stop in the Tab order.
Provide a label for the strip and for each action. The left and right arrows
move among available commands. `ToolStrip.Action` runs a command and
`ToolStrip.Link` opens a separate tab. An `icon` replaces the text with
a labelled icon and a tooltip. `ToolStrip.Toggle` takes `pressed` from
the caller. To ask before enabling it, give it `aria-haspopup="dialog"` and
open a `ConfirmDialog` that returns the focus to it.

Keep text inputs and controls that need the arrow keys in a `Toolbar`,
where each control has its own Tab stop.

Use a `ToolButton` to keep a value and a short detail together in a toolbar.
For a popup, the full value and the action label remain in the accessible name.

`ModeMenu` shows what applies here in its trigger. Its check marks the
configured `value`, which can differ from the effective mode. Return the
confirmation text from `onApply` on success. Report a refusal where it
happened and return `undefined`. Set `origin` to resume an editor after
a successful change or a pointer visit. For other pickers use
`useChoiceFocus` with the same origin, its trigger and popup refs, and
its open and final focus handlers.

Use `RankedCatalogPicker` when people need to check details before choosing.
Pass a flat list of items with unique IDs, optional groups and search keywords.
The picker takes the recent order when it opens. An item appears just once.
A plain list puts recent items first without adding a heading. Grouped lists
keep the group name with an item when it moves to recent or to search results.
The details button opens in place. Back or Escape returns to that result.
Enter in a search picks the first match. A pointer choice keeps adjacent
`actions` open for another adjustment.

A list follows its owner's changes, so it needs no refresh; a failed read
offers the retry in its `Notice`.

Use `SplitButton` for a usual action with alternatives. Supply `menu` for
a short list of actions, or `picker` when choosing needs its own dialog.
With no alternatives, only the main action appears. Set `pending` to `"primary"`
or `"menu"` to mark the choice that is running and block both buttons. A menu
returns focus to its trigger only if another control has not taken it. At the
foot of a page set `menuPlacement` to `"top end"`.

Use `SearchOverlay` to go somewhere or to run something by its name. Say in
`description` what the search covers, and in `status` how far it has come or
what it missed, which is announced. A choice runs once the overlay has left and
the focus is back, so it can open a dialog or take the focus itself. For paged
searches, place the controls in the `footer`. `query.ref` can receive focus
after changing pages.

Use `SuggestionPopup` when typing inside an existing editor offers a
completion. The editor owns the query, keyboard, composition and insertion.
Pass the focused element as `owner`, and provide a unique DOM id for each
option. Keep `selectedIndex` in sync with `onHighlight`. The popup keeps
the active result visible and exposes it to assistive technology.
Pass an existing `listbox` only when the editor already creates one.
The popup is as wide as the field, or as the `DraftBox` around it, and
stands outside of it. Descriptions share one column.

Use `InlineAutocomplete` to open a result with the arrow keys and Enter
while keeping the query in focus. Provide the field's `search` as in
`FilterBar`, and the results in the order they should appear. Pass
`undefined` to show the original content and an empty array to show `empty`.
Give each result an ID, a label and optional context. Adjacent results
with the same context share a heading. `currentId` marks the open destination.
Use `compact` above a file tree
and `menu` within a popover. The selection handler receives both the
original item and the field to come back to.

Use `FileTree` from `@flame/ui/file-tree` in a container with a
bounded height. Wrap it in `FileFilter` when search covers files beyond
the expanded folders. The tree owns arrow navigation, typeahead, virtual
rows and the path menu. Set `currentPath` to reveal a file opened elsewhere.
Pass back the expanded paths from `onExpandedChange`.

The tree calls `useDirectory(path, enabled)` for the root (`""`) and for
folders. Paths are relative and slash-separated. Only load while enabled.
Without `entries` the first page is pending. An empty array is a loaded
directory. Keep the last entries during refresh or failure. Set `more`
for another page and `more.manual` when the reader needs to request it.
For a renamed file give its mark a `previous` path and label.
`onOpen` receives the path, the originating element and a return function.
Keep the function for a reader that can outlive a row. It returns true
when the tree has taken focus, even while waiting for the row.

Use `FileResult` for file suggestions in a `SearchOverlay`, a `FileFilter` or
a draft. The filename comes first, the folder gives way to it, and the
accessible name gives the full path. Use `FileName` when the
row already has an icon. Pass `FileFilter` an undefined `paths` while idle
and an empty list for a completed search without matches. A failed search
offers a retry that returns focus to the query.

Use `FileMatches` to group search hits by path. Supply literal words to
highlight, even when the search itself accepts expressions. Arrow keys,
Home and End move between the files and lines in one tab stop. Opening a
file goes to its first match. Return to the supplied button on close.

Use `FileChanges` to summarize a finished change. Leave `totals` out when
the counts are incomplete. Use `onOpen` for a file destination or
`preview.content` for an inline review. In the latter case, `preview.action`
opens a separate destination and `preview.defaultOpen` starts the file
expanded. Omit `onOpen` and `preview` for a read-only summary. Mark an
action `pending` while resolving its destination to reserve its place
without offering a different action there.

The list shows four files first when at least two more would remain.
Opening the remaining rows moves focus to the first of them. Supply
`lessLabel` to let readers fold them again. Use `DiffFileList` for a full
directory-aware picker.

Use `FolderName` for the shortest suffix that distinguishes a location.
Pass `distinctPathSuffixes` the paths in the collection, then give each row
its suffix. The folder appears first, with space reserved for the first
directory of the suffix when names match. Give the full path to the row's
`preview` or the menu item's `title`.

`FilePath` keeps the original order. Its compact form gives the filename
the most room. Use `inspect` in a toolbar to make a clipped path focusable
and reveal it in a tooltip. Inside another button use the compact form, and give
that button a `Tooltip` with `canOpen={clipsText}`. Use `wrap` for the full path
in prose or a review.

A record found in a search is a `RecordSummary` with its `RecordTime`. Put
what tells two equal titles apart in `RecordMeta`, and show the times to the
second where they decide. Use `RecordExcerpt` for a text found by its words:
pass it on one line and the found words as spans in UTF-16 units, in the order
of the text and without overlaps.

`distinctPathSuffixes` in `@flame/ui/distinct-names` gives the shortest end of
each path that no other one shares. `distinctIdPrefixes` does the same for the
beginning of an ID, to tell records with identical titles apart. Open the exact
record on display using its full ID.

Use `ShortcutKeys` for a keyboard shortcut. Pass the binding as stored,
such as `Mod+K`. The component reads out the full key names. Use `compact`
at the end of a command and `shortcutLabel` where only text fits.

Use `ShortcutList` to search and change grouped bindings. Give each action
a unique ID. Fixed actions may have several `combos`. An editable action
has one optional `combo` and can mark an override for reset. Keep the
confirmed bindings in the caller. Return a conflict with a translated
message from `onEdit` if another action owns the proposed shortcut.

Include a `replaceId` only if the other action can give up the shortcut.
The recorder stops while the user decides. Check that the owner and
combination still match before applying a replacement. Escape cancels.
Backspace or Delete clears an assignment. When a change removes the
matching row, focus returns to the search field.

Use `TextIndex` to search a local collection of text entries. Each
`id` is both a stable key and a location the reader can search for.
It shows 25 entries at a time. A new search
starts on the first page. A match across lines keeps the original spacing
when expanded. An empty entry shows just its location.

For a list with its own filters, pass the literal phrase as `query` on
`RecordExcerpt`. It brings a late match into view and keeps the beginning
available to assistive technology. The parent decides which items match.

In settings, `SearchList` keeps the search field and actions visible as the
rows scroll. Pass the same `search` as for `FilterBar`. Supply `empty` with
an icon and title only when a completed read has no visible rows. With an
active search the list offers to clear it and returns focus to the field.
When an unanswered action loses its row to a filter or a deletion, move its
result check to `feedback`. Name the record there. Keep just one check per
action across the row, any open dialog and the top of the list.

Say a record's state in words after its name, in `RecordMeta`. A `tone` marks
the state that needs a look; the usual state needs no word. A record without a
name goes by the beginning of its text, cut by `shortName`. The whole row
opens or leads somewhere. Its other commands sit in a `MoreMenu` at the end,
behind three dots. An `icon` names commands that have one purpose in common.
Give each `MoreMenu.Item` a label, an icon if it helps, and `onAfterClose` when
opening a dialog. It receives the trigger, where focus returns when the
dialog closes. A menu about what people type names that field in `origin`, and
a pointer visit from the field then ends there. Put a risky command last,
mark it as `danger` and confirm deletion in a `ConfirmDialog` that names the
record.

Use `UpdateFeed` for notifications that stay available after a toast.
Give each group and entry a stable ID. The feed keeps their order and
omits empty groups. Use `title` for the result people are looking for,
`detail` for what happened and `time` for a localized time. The trigger
receives the full unread count even when the badge shows `9+`.

The caller owns read state. Keep running entries when handling `onClear`.
The feed offers no read action for work in progress. Opening an unread
result calls `onRead` once. The result and settings actions receive the
bell as their focus return target.

Use `StatusDot` with visible text as children. Pass a `label` for a
standalone signal or leave it unnamed when adjacent text says the same
thing. Long text wraps with the dot aligned to the first line.

Use `Glance` to show a short overview from a button. Give it a `trigger`
and a `label`. Pass `open` and `onOpenChange` when a command can also open it.
The arrow keys move among rows. Tab reaches their actions. Escape returns
to the button or, after a command, to the previous editing position.
A row's `onPress` receives the trigger so a new page or dialog can return to
it. Set `stays` when the action happens in place.

A `GlanceSection` groups rows under an optional title. For a longer group
pass `items`, `initial`, `moreLabel` and a function that renders the visible
items. The last item takes the place of a button that would show just one.
Expanding moves focus to the first newly available control.

When a `ListRow` leaves with focus inside it, the next record takes focus.
Use `ref={bequeathFocus}` on a temporary card, command or `Toolbar` such as
the actions for an unsaved draft. If there are no records around it, focus
returns to the closest region with a `tabIndex`. An `EmptyState` hands off
focus the same way.

Give `ViewLauncher` and `ViewMenu` the same groups of destinations. The
launcher shows the first nonempty group and puts the rest behind one row.
The menu opens destinations as commands. Pass `currentId` to switch among
open views. Choosing the current view calls `onOpen` again so a scrolled
tab can come back into sight. Keep the full name in `title` and use
`display` to distinguish similar names on two lines. Use `finalFocus`
to return to a draft or focus the selected tab.

Use `PaneSplit` for a work area with another one at its side. The main area is
its `children`. The `side` stands at the start or end `edge` and has a width of
its own in pixels, so it stays as it is when the window changes and gives way
once the main area is down to `minMainWidth`. Store the width that
`onWidthCommit` reports. A double click on the handle reports null, which
stands for `defaultWidth`. `shows` names what can be seen, and the rest is
`Retained`. Both areas take their new places in one step, so a long text wraps
once. Set `slide` to `drawer` for a side that stays where it is while the main
area moves over it. Omit the `side` when its content moves elsewhere, and set
`resizeLabel` to null while something covers the split. Where the areas stand
apart, set `room.paneGrip` around the split to center its bar in the gap.

Put what a reader comes back to, such as the page under a settings window, in
`Retained`. While it is not `shown` it takes no focus and costs next to nothing,
and it returns with its drafts and where it was scrolled to. Set `slide` to the
motion of what takes its place, so that it stays in sight until then. Name in
`fallbackFocus` what takes the focus of a dialog that closes along with it.

Use `SplitView` for a set of closable views, one of which can stay beside
another. Its items are `ViewTab`s, and the caller decides what follows a
close, as with `ViewTabs`. Keep `active` and the optional `beside` in a single
`SplitSelection`. Both must be present in the list, which also gives the
order. Too little room puts the second pane below the first. Switching keeps
every pane mounted.

Put the commands of a view in a `SplitView.Actions` anywhere inside it. They
stand at the end of the bar while it is the active one, which follows the
focus. Splitting shows the next item or, at the end, the one before it. With
only one view it calls `add.onAdd`, as the button for a new view does, with
the view that stays in sight. Select the new one once it is in the list.

`useContentVisible` tells a component whether what holds it is shown. Use it to
pause work and to release any open overlays. An animation without an end rests
with `vocab.paused` meanwhile, as the browser would go on drawing it.

Use `ContentTabs` when one item has several named panels. Use stable,
unique values. The list skips disabled items. While the requested panel
is unavailable the first ready panel is shown, without changing the
caller’s selection. Set `pending` for the interval when none are ready.
Keep edits with the owner so they survive a change of panel.

Use `ViewTabs` for a set of closable views. Supply the selected ID once
as `value`, or `null` for no selection. Place `ViewTabs.List` in the
header and use `Tabs.Panel` for each view. The list shows a `ViewMenu`
when space runs out. Keep the complete name in `title` and give files a
`path`. Use a short directory in `display.detail` for same-name files.
Pass a `pin` command to pin an unpinned file.

The arrow keys select the tabs they pass and stay on the strip. `onOpen` tells
that the reader pressed a tab, with the pointer or with Enter, or chose it in
the menu. Put the caret into the view then if work in it begins in a field.

The caller decides which views stay open and which one follows a close.
Delete, Backspace, a middle click and the close action use `onClose`.
Provide `fallbackFocus` when closing the last tab. Use `restoreFocus` to
resume an editor after a menu visit. For `reorder`, return the announcement
from `onMove` when the order changes, or `null` if it stays the same.
The menu, pointer and keyboard use the same zero-based positions. Tab from
the selected view to its grip. Space lifts or drops it, the arrow keys
move it and Escape restores the previous order and scroll position.

Use `NavList` when the first few destinations are usually enough.
Render one `NavRow` per item. Give each item a stable string `id` and
the list a `currentId`. A row outside the first `initial` entries stays
visible while it is current or in use. Put `aria-current` on the row
that represents the current page, even when the same item also appears
in another group.

Show more takes focus to the first additional row. Collapsing keeps the
control available in its new position. Wrap related lists in the same
`HoverTrack` so focus can follow an item that moves between groups.

Use `NavRow` for a destination in a navigation list. Give the current page
`aria-current="page"`. An active ancestor can share its appearance via
`active`. Where another row in view already stands out for the same page, set
`active="repeated"`. For a row that only folds its children, set `expanded`. When
the row also opens a page, give it a separate `toggle` beside its icon.
The trailing `action` can be a single command or a menu trigger. A `hint`, such
as the keys for the row, comes in at its end on approach. Keep interactive
elements out of the row label, detail, hint and preview.

A text label reveals itself on overflow. For a richer preview, supply
`preview.facts` and an optional `time` with an ISO value and locale. A
plain title heads the preview. The row's accessible description includes
the same facts and a precise timestamp even while the preview is closed.
Use `ArrivingText` for the same title in a heading.
`NavGroup` shows the count when closed and keeps its children mounted.
An empty group shows only its action, if provided. Put groups next to one
another in one column. An open one keeps its distance from the next, and folded
ones close up into a list.

A record too long for its row opens in the place of the list with `RecordPanel`.
Give its flex column a bounded height so the list has a viewport.
It keeps the list behind the record, shows the record's name, its commands and
the way back in one bar, and returns the focus to the row. The record takes the
focus when `initialFocus` is absent, hidden or disabled. Otherwise the
chosen control takes focus. A record can take a while to appear, and comes back
with its page. A reader at work elsewhere by then keeps the focus. Use
`bringFocus` for the same rule inside the record, such as for the passage that a
link names.

The commands go in `RecordActions`, inside whichever part of the record knows
them. Use `placement="footer"` for draft actions that must stay in reach as the
body scrolls. Mount these actions only while there is a draft to act on. Put
notices that concern both into `feedback`. When the record leaves its list while it is
read, keep showing it, say so, and take its commands away. Name each part of a
record that has several with the `view` of what is `opened`. A structured
`heading` such as `DiffFileHeader` can stand in for the visible title.
Set `backDisabled` while an operation has to finish on that page. It covers
the button and Escape together. A panel that
keeps its records mounted, so that each stays where it was read, takes the bar
alone: `RecordBar`.

For a record with one source text, pass its ref as `opened.reader.source`.
Select All then stays within that text, even from the record's controls.
While a selection is present, supply `opened.reader.clearSelection` so
Escape clears the choice before leaving the record.

Give an openable record a `RecordEntry`. Its `onOpen` receives the button
to pass as `opened.row`. Use `RecordButton` directly when the row needs
a custom body. For a record opened from a link or just created, supply a
`recordId` matching `opened.id`. Set `listPending` while the list is loading.
Returning to the list then focuses the matching row when it arrives, provided
the reader has kept focus on the list. Pass the actual `row` when opening from the list
so a neighboring record can take over if that row disappears. A matching
`recordId` also finds a record that moved to another group. For a button
in the list controls, pass its ref as `row`. Those controls mount again when
the record closes.

A list has three kinds of rows. A `ListRow` is something that stands there, a
`RecordEntry` or a `RecordButton` opens a page and a `RecordDisclosure` opens in
place. The last two are rows themselves: the whole row takes the press, so
neither goes into a `ListRow`. At the end of all three, `actions` come in on
approach, and `controls` such as a switch, the one command of the row or a value
stay at the edge. Each gets its own keyboard stop. When a focused row leaves the
list, the next record takes focus or, at the end of the list, the previous one. `LocationLinks` shows up to three
destinations directly. With more, the group label or a short summary opens a
menu. `onOpen` receives the selected ID and the trigger after the menu closes.
For a page-by-page review, share a `usePageChecklist` result between
`PageChecklist` above the preview and `PageChecklist.Summary` near the
review form. Pass one-based page numbers. Keep the pages already reviewed
separate from the current selection. Set `canAdd` from the preview's
readiness so removing a previous selection remains possible. The summary
skips both sets and wraps at the end. Use `checklist.reveal` for links
that should return focus to the page controls.

Use `PageLinks` for numbered pages. It orders the pages, removes duplicates
and summarizes ranges while keeping every page selectable.

Give `Steps` and `StepSummary` the same ordered `items`. Supply the
`description` and `status` of each step. Provide stable IDs for steps that can
move. Use `resting` on a list that records a past or proposed state.
`StepSummary` shows the step in progress, then the first pending step when
nothing is in progress. When all are complete it shows a completion count.
Opening reveals that step once. A reader can scroll through the list while
the work advances. Both components omit empty lists. Steps that stand among the
rows of a menu or a `Glance` line up with them as `asRows`.

Place `JumpRail` beside a reading with several positions. Supply stable
`id` values in reading order and an `itemLabel` for each one-based position.
The rail hides itself below two items. Provide a short title and description
for the preview when available. Pass the position in view as `current`.
Hover and keyboard focus leave it alone. `onJump` reports `activate` for a
click, Enter or Space, and `drag` for immediate movement through the reading.
Keep the destination in charge of scrolling its own content.

Use `Readout` when a result should copy with its context. Give it a
`metric` with an optional signed `change`, a list of named `entries`,
or sentence `parts` mixing literal strings with `{ value }` substitutions.
Format each value before handing it over. The display and copy keep its
precision, sign and unit. An absent reading keeps its place in a list.
A sentence with a missing substitution waits for a complete result before
offering copy. `Readout.tileWidth` sets the preferred width of a figure in
a wrapping row and can also size a `TileGrid`.

Use `Facts` for named values. Use `layout="rows"` to line up the values in
one column, or `layout="pairs"` in a compact summary where each name and value
can share the available width independently and wrap when needed. Use `Stats`
for a few prominent figures. Both omit null, undefined, booleans and empty
strings, including the whole list when nothing remains. Zero stays visible.
Pass `MissingValue` when an expected reading is absent and its label matters.

Give `ReviewNoteEditor` the draft in `text` and the last saved note in
`savedText` (empty for a new note). Escape closes only an unchanged editor,
including after reopening a file. Keep the draft with its line until the save
is confirmed or the reader cancels. Call `view.focusNote(id)` before opening
a note or editor, and pass `takesFocus={view.takesFocus(id)}` to both. That
request applies once, even if a long file renders the note several times, and
brings an editor into view.

Use `RatingBar` for an immediate rating with a separate comment action.
Pass the accepted value and the pending value separately. The bar keeps
the selected rating visible until the caller accepts a change. Use
`loading` when reading previous feedback and `readOnly` when the user
needs to review the result before choosing again. Give the comment
action a label that says what it will open.

Use the same options in `RatingEditor`. A second press clears the draft
rating without clearing the comment. The caller owns both values and
decides when the draft is ready. Use `autoFocus` to place the caret
at the end when opening a dialog. A read-only editor shows the chosen
rating and any saved comment.

Give `CommentList` messages in reading order. Each has an author, time, text
and optional actions. Use `renderText` to read formatted comments such as
Markdown under the author heading. For a discussion attached to a passage,
use `CommentThread`. The closed row shows an excerpt of the opening comment
and the time of the last message. Opening it reveals the quote, the list of
plain text messages and any controls after them.

Place a `CommentForm` in the thread for replies or on its own for a new
comment. Hold the draft outside the form so it survives closing and filtering.
The form preserves whitespace as you type and checks `limit` against the
trimmed text it submits. Keep `submitDisabled` on while the reader can still
edit but cannot post. Put other fields such as a review verdict in its children.

Use `AddressBar` to open a page, then navigate within a running view.
Supply an `alternate` when a second opening action is available. It runs
after its menu closes. A pending launch keeps the input read-only. With
`controls`, a pending navigation still allows the next address to be typed.
Omit the action of an unavailable history button. Supply `stop` only when
the current navigation can be interrupted.

The caller owns the typed value, address policy and history. Set `onRevert`
when Escape can discard an edit. Use `error` for an invalid address, and
`feedback` for a notice about a failed request. Pass `ToolStrip.Action`,
`ToolStrip.Toggle` or `ToolStrip.Link` in `tools` to add commands after
the navigation controls.

A `FindBar` shows the current match and the total. For an engine that can only
say whether it found anything, pass that message in `status` instead. Leave out
`labels.previous` when the engine can only search forward. Where the newest
text stands at the end, such as in a terminal, set `enterLeads="up"`.
While the reader loads, pass only `pending` in place of results and `onMove`.
Use `useFindBar` when the page opens the search itself. Call `show()` from
the trigger or shortcut, then spread `bar` on the mounted `FindBar`.
Repeated Find selects the current query. Close returns focus to its origin
or a page-specific `returnFocus` target. Use `dismiss()` to leave focus alone.
When one search takes over from another, `captureInput()` transfers the
focused query, its selection and the original return target to `show(input)`.

Use `ResultPager` for pages of results. For a cursor, pass `previous`,
`next`, `onMove` and `labels`. Use `pageLabels(t)` from the component SDK for
ordinary directions. A pending direction locks both buttons. To continue
at the start after a successful turn, pass `start={{ page, first }}` with
the displayed page index and a ref to the first row or search field.
Focus only moves when it is still on the pager.

For a local search use `resultPage({ items, page, size, locale, onPageChange })`.
Reset the zero-based page on a new query. Render its `items` and spread
`controls` on `ResultPager` for a compact range and arrows, with the `page` it
returns in `start`. A function in
`items` receives the number of matches needed through the next result.
The pager needs no total and disappears on a single page.

For a long local list use `useMoreRows(items, {initial, step, label})`.
Render `rows` and then `more`. Attach `refFor(item)` to each row’s trigger
or to a focusable read-only row. The first newly visible record takes
focus when more appear, even across day headings. Omit `step` to show
everything on the first press.

Use `EventHistory` for the short history of one item. Pass the events in
reading order with stable ids and an ISO timestamp in `at`. A plain event
has no button. Use `onOpen` to visit its source or `details` to expand it in
place. Keep notes in `body` so the reader can select them outside the button.

Use `RecordTime` for a record's timestamp. The default follows `formatMoment`.
Use `variant="clock"` under a date heading, `"day"` for a date or
`"relative"` for recent activity. The original instant stays in `dateTime`
and the full local timestamp is available on hover. Pass it as `time` on a
record row so it can move below the title in a narrow pane.

In a longer history, `DaySections` lists the records under the days they happened on.
The child receives `(record, time)`. Pass `time` to `RecordEntry` or `RecordDisclosure`
to show the clock at the end of the title line. The day and clock both come
from `at`. Set `precision="second"` for events close together. Elsewhere
`formatMoment` includes the date unless that is today. Write how long it took
with `formatDuration`.

A window stays open for days. `RecordTime` and `DaySections` keep up with the
clock by themselves. `formatMoment`, `formatDay` and `formatRelative` take
`now`: pass `useNow("day")`, or `useNow("minute")` for `formatRelative`, so the
text around them is written again when it stops being true.

For a record that opens in place, use `RecordDisclosure`. It takes the
same title, description, time, status and icon as `RecordEntry`, and what it
opens starts in line with the title. Its `actions`,
`controls` and `notice` remain available while the body is closed. A focused
notice action that leaves hands focus back to the record unless it has a
destination of its own.

Give a `Disclosure` a few words as its `summary` and put what it opens in its
children. It is no row of a list.
The optional `controls` sit beside the heading and wrap together.
Use `keepMounted` to retain an editor or a reading position while it is closed.
Use `triggerRef` to bring the heading into focus from a link or action.
Compose the parts for a trigger of your own: `Disclosure.Button` has the usual
look, and a `Disclosure.Trigger` holds any other control. In that case, pass
`keepMounted` to `Disclosure.Content`. Set `unframed` where another element
already holds the parts together, such as the rows of a table.
A `Disclosure` among the content of another, or below the text of a record,
reads as a detail of it, so what is rarely needed can wait there. Set `detail`
where it tells more about lines that no such part holds. A fold of your own
takes the same mark, `Disclosure.Indicator`, right after its words.

## Conversations

`Conversation` fills an `edgeToEdge` panel with a talk over the dock where its
reader answers. The `Transcript` opens at its end and follows what comes until
the reader goes up. Its `partOf` tells a message of the reader, a reply and an
activity apart, which spaces them. Show a message as a `SentMessage`, a reply
as `Markdown` and an activity as an `ActivityLine`. An `active` one is going
on. Its `status` says only what is out of the ordinary. What the talk led to,
such as the changed files, takes its place through `instead` and leaves it
where it was.

An `ActivityLine` takes a short label and an optional detail. Either may be
text or an `ActivityValue` with `kind` set to `path`, `machine` or `prose`.
Use `ActivityText` to present the same values elsewhere. The line adds a
disclosure only when it has children. A clipped path appears in full above the
opened result. Pass `open` and `onOpenChange` together when a transcript owns
the expanded items. The commands in `actions` come in on approach. Put what has
to stay in view, such as the way to stop the work, in `controls`, and a failure
of either in `notice`. A collapsed line keeps them within reach. One `active`
line can go through several steps. Change its words and icon in place and the
new words are written over the last ones.

Put the steps behind an answer into an `ActivityFold` with a `label` that says
what they came to. Several folds can share the line of the first. Steps that
close stand still while what follows them moves up. Set `reveal` to open them
at once for a passage that is about to be shown, and `searchable` to keep
closed steps where a search finds them. Use `ActivityLink` for work with a
separate view. Its `onOpen` receives the button that should regain focus when
that view closes.

Give `SentMessage` the full text and translated `labels` for opening and
closing long messages. A short `preview` can stand in for the text until it
opens. Search reads only the original. Before a match is shown, let
`readingRangeLayout(range, scrollport).reveal(revealMessageFold)` open the folds
around it. A match already above the fade keeps its fold closed.

Hold each message in a `MessageFrame`, with its `MessageActions` below the text.
The keyboard reaches a message as a whole, and its actions come in on approach.
Set `sent` for what the reader wrote. Set `awaitsActions` while a reply is still
being written, so that its end stays where it is once they are there. Set
`pinned` on the actions of the latest settled reply to keep the first button in
view. A pressed rating keeps its neighbors visible too. Use
`MessageActions.Button` for individual commands, `CopyButton` for text and
`RatingBar` for feedback. Expensive action details can subscribe while
`useMessageActionsActive()` is true.

Pass the same buttons as `actions` to `SentMessage`. Compose `SentMessage.Row`,
`SentMessage.Bubble` and `SentMessage.Body` for rich messages. On the row, set
`editing` to give the editor the whole width and hide the actions. Keep
attachments outside the body so they stay visible. Pass the active `editor`
to the bubble for a full-width draft. If a row can leave the render window,
record each message's expansion in `onExpandedChange` and restore it with
`defaultExpanded` when the row returns.

Use `AttachmentChip` for a named file, link or excerpt. Pass its name as
children and a short count or size as `detail` to keep that part visible.
With `preview`, the pointer can reveal the text and a press keeps it open.
When `onOpen` opens a source or an editor, Enter goes there and Arrow Down
opens the preview. Describe those keys in `hint`. Pass a validated web URL
as `href` for an external link. The separate `remove` button includes the
name in its accessible label. Its owner returns focus after removal.

Use `TextAttachment` for an editable block of text. It keeps changes
private until Save or Move. Return the selection from a pointer press
with `captureFocusReturn`. Keyboard activation returns to the attachment.
`onMove` runs once the dialog has left. Put the text into the containing editor
there and give it the focus. Give the tray a stable ID across edits.
Use `textAttachmentLabel(text, labels)` to announce the same name and
size or to distinguish duplicates with a prefix. For a quoted passage,
`firstLineLabel(text, limit)` keeps the first nonblank line and counts
whole grapheme clusters.

`AttachmentTray` puts pictures before named attachments and keeps each
group in input order. Give each entry a stable `id`. Pass `image` and a
button label to browse the ready images in one gallery. An explicit
`image: undefined` holds a place while the picture loads. Use `content`
for a chip or a failed read. With `draft`, the tray folds away when empty,
limits its height and announces changes. Return focus to the editor after
removing an entry. Use `align="end"` for an outgoing message.

When the message already owns a gallery that includes inline images,
pass its trigger as `content` with `picture: true`. Use `AttachmentImage`
for a full image, a small preview or a square tile. Keep image validation,
alternative text, read failures and download policy with the caller.

Use `ImportField` for one local file in a form. It includes its `FormField`,
a `FileField` and a `FileDrop`. The same `accept` hints guide the native
picker and check what it returns or what is dropped, by extension or media
type. Several files or a type outside that list leave the selection alone.
A successful pick or drop calls `onValueChange` with a file, clearing calls
it with `undefined`. Check the content in the caller before using it.
Choose `FileField` alone when a larger surface already owns drops.

Spread the result of `useFileDrop` on a `FileDrop` or a `DraftBox`.
The cue covers the target only during a file drag. Give it a short `label`
and an `icon`. Set `refused` for a warning cue. The caller receives the
files in either case so it can explain a refusal or a partial import.
A stable `owner` with a `current()` check ties a drag to its destination.
Replace the owner when switching drafts. Keep a keyboard alternative such
as `FileField` or `InsertMenu` available.

Use `DraftBox` when a message needs its own toolbar. Put an
`AttachmentTray` or a draft recovery notice in `before`, tools in
`controls` and the final commands in `actions`. The editor scrolls above
the status and toolbar. `loadingLabel` replaces just the editor while the
draft loads. Spread the result of `useFileDrop` on the box to accept files.
Give `status` an ID, refer to it from the affected action and set
`visuallyHidden` if that message is already visible elsewhere.

For plain text, use `DraftBox.Input` with a label and a controlled value.
With `onSend`, Enter submits and Shift+Enter inserts a line. Without it
Enter inserts a line. For a rich editor, pass the editor as children and
supply `onFocusEditor` to handle a click on its padding. Hold it in a
`DraftFrame`, which grows with the text, and give the text and its placeholder
the `draftText` styles. The editor owns shortcuts, selection and persistence.

A `MessageField` includes `DraftActions`. For a custom editor, pass
`DraftActions` its `send` command and an `onFocusExit` callback that puts
focus back in the editor. A `dialogIcon` means the next step is a choice
in a dialog. Use `descriptionId` to point to a reason sending is blocked.
While work is running, provide `stop`. Its optional `followUp` gives the
send command a visible label for adding to the current work, and a
`shortLabel` when the full name is too long to show. Set `isAside` when the
work waits for something else first, such as an answer, and `isQueued` once
the text was sent and waits for its turn. Pressing it again takes it back.
The stop button stays separate. Switching actions retires the old
button so a press cannot carry over to the new one.

The dock holds what waits for the reader over a `MessageField`. A `Notice`
directly in the dock shares its background and keeps its action alongside
the message when space permits. The next message can be written at any time.
Use `isHeld` while it cannot be sent.

A `RequestCard` stands on the field it holds up, on the same raised face. It
keeps its question and answers in view while the subject scrolls. Code always
wraps so that the whole command can be read before allowing it. Say what a
request is for in `description`, one quiet line under the question. Use
`leading` for what can be done with the subject itself. Its answers sit in a
`DecisionBar`. Use `DecisionBar.Action` for each answer, with the primary
action last. Set `pendingLabel` while an answer is on its way. The card keeps
its look, takes no other answer and shows progress only when the wait is long
enough to notice. Pass `focusAnswer` when the answer is written elsewhere.

For an inline decision outside a request, use `DecisionBar` directly. Put scope,
progress or an edit command in `leading`. Keep the answers together, including
any `SplitButton`. A double click cannot apply its second click to the next
decision. The caller owns which actions are allowed and what needs review.
Use `FormActions` for ordinary form submissions.

Pass `isFoldable` when the reader may have to look elsewhere before answering.
Escape then folds the card down to its question and keeps the draft. Reopening
the same question resumes editing at the caret or selection left in a text
field. Its `handle` can `open()` it from elsewhere. `onEscape` gives the key
another meaning on a card that stays open. For several questions supply
`progress` with a zero-based index and a different `questionId` per prompt.
Use that ID to label the controls. Returning to a question focuses its choice
or the first available field.

## Tables

Use `NumberMatrix` when both the headings and the numbers are editable.
Start the draft once with `useNumberMatrix({ rows, columns })`. Each column
has a `name` and one value per row. Use `null` for an empty cell. Pass the
draft as `field` and supply row and column labels that take a one-based
number. They also name cells where a heading is blank. Limit heading text
with `maxLength` as the underlying record requires.

Call `field.read()` from a `Form` or `FormDialog` on submit. It returns the
revised names and finite numbers, preserving the difference between zero
and an empty cell. On invalid input it returns `undefined` and marks the
cells for correction. The form focuses the first error. Keep the same draft
when a new revision arrives and pass `readOnly` until the editor reopens.

Use `ValueTable` for rows of text and numbers. A column reads one
formatted value per row. Null or undefined produces a named missing value.
For a column of quantities that may also contain text, a `numeric` predicate
keeps valid numbers aligned. Supply `sorting` to cycle from ascending to
descending to input order. The caller compares original records so precise
decimals and missing values keep their ordering rules. Selection follows a
row key. Supply an `unnamedLabel` for a missing row heading.

With `copy`, the heading menu copies the table or a visible selected row
as Markdown. It preserves displayed values and order. Pass `source` to show
field names and original row indices alongside the data. These references
stay out of the copied table.

Use `ReportTable` when each row opens more detail under its name. Supply a
stable `rowKey` so an open detail follows its row when the order changes.
Each column pairs its label with a renderer. Mark counts and amounts
`numeric` to align both the heading and the values. Spread
`useTableSort`'s `column(key)` into a sortable field. Give a fixed column an
`id` instead. Set `compare.value` to a nonnegative reading for proportional
bars behind the names. The largest reading fills the scale. For a filtered
report, pass the full set's `maximum` to keep that scale steady. Render
zero as a number and use `MissingValue` for an absent reading.

`Table` compares records column by column. Its `Table.RowHeader` names the row
and stays in view while the others scroll sideways. Pass `fluid` when that name
is a sentence, and `bar` when the rows share one scale that a glance should
compare. Values that differ by orders of magnitude read better as numbers.
A `Table.Cell` with `control` holds a switch or a button in line with that name.
When all values are independent switches, use `SwitchMatrix`.

`useTableSort` orders the rows and tells each `Table.Column` how they are
sorted. Call it above any condition that hides the table, so the order survives
a search without matches. In a `Panel` with its own body viewport the table
scrolls under its headings. Elsewhere, set a `maxHeight`.

Use `CellGrid` when the reader works with cell addresses and ranges.
Keep the result of `useCellGrid` with the sheet. Its `select(focus, anchor)`
takes one-based row and column numbers and discards an unfinished entry.
Pass enough rows and columns to include both endpoints. The grid mounts
the current cell even when it scrolls out of view. The visible text can
differ from the editable `input`, such as the result of a formula.
Provide a translated `lock` reason on protected cells. The caller owns
the data and checks which cells in a range can be cleared.

The cell and the contents field share one entry. Enter or F2 starts
editing. Typing replaces the cell. Escape cancels, Enter commits down
and Tab commits across, with Shift reversing the direction. Outside the
editor, Tab leaves the grid. Shift extends the selection while moving.
Use `cellBounds`, `cellInRange` and `cellAddress` for related actions.
Keep sorting and row commands in `Table`, and small chart inputs with
separate fields in `NumberMatrix`.

`CellJump` shows the current selection. Pass it to `CellGrid` as `address`, so
it stands before the contents field. Keep the address being typed in its
popover until the reader submits it. The workbook resolves sheet names and
ranges in `onJump`. Return a field error for an unknown destination. On
success, select the cells and focus the grid. Escape restores the previous
selection's button.

## Interactive figures

`Plot` takes named series and ordered rows. Each row pairs a stable key and
label with one entry per series. A missing entry interrupts a line. Supply
finite numeric positions in ascending order for number and time axes
(UTC milliseconds for time). Category plots preserve row order. Values carry
a display string distinct from the numeric estimate used for geometry.
A range supplies both endpoints. A category plot of ranges shows horizontal
intervals. Use the compact presentation for a small trend. Supply `readout` to replace
the caption and legend with a summary of the active row.

A single categorical bar series shows direct readings when the values and
all categories fit and no rule or band competes for space. A dash marks a
missing observation. Place the unit in the series name.

A fixed `reference` identifies one row by key and names its role in the
legend and the accessible point label. Keep the reference separate from
editable selection. Previewing another row leaves it marked. A tap previews
a read-only figure. Keyboard users can move across it with arrow keys.
Keep the exact data available alongside or directly below a plot.

Use `MetricTrend` to switch between figures above a plot. Supply the series
for the current metric in `plot`. The `readout` receives the row under the
pointer or keyboard cursor, then the selected row when the preview ends.
An undefined row calls for totals. Only `onSelectionChange` changes the
selection used by a breakdown. Clearing it returns focus to the chosen
metric. A single observation shows the figures alone.

Return a null or undefined figure for a missing reading. Use `disabled`
only for measures unavailable across the whole period. Use `MissingValue`
in a table to give the same dash a spoken label. Keep zero as a number.

Use `Flow` for a controlled, selectable sequence. Wrap it in `FormField`
with a label or provide `aria-label`. Pass `items` in reading order and
`value` as a step number starting at 1, or null. `onValueChange` reports
the chosen number. Only the selected detail is shown. The same radio
group stacks at narrow widths and large text sizes. Use `connector="line"`
for stops without a direction. Use `Steps` for work status.

Wrap related controls and their readings in `Playback`. Give each
`Playback.Controls` a name, translated button labels, the zero-based
`index` of the current stop and the total `count`, including both ends.
For a `Flow`, subtract one from the step and add it back in `onIndexChange`.
For a slider, map each index to a value using the same stops as the thumb.
The callback updates the displayed value. It must be safe to call on a timer.

Playback starts only by request. The default visits each stop. Use
`mode="motion"` for a sweep that can skip intermediate stops.
Reduced motion keeps the slower steps. Hiding the controls, changing the
motion preference or interacting elsewhere in the same group pauses playback.
The group suppresses reading transitions during a drag or sweep. Set
`suppressTransitions` while the initial values arrive.

Use `FrameCanvas` to arrange rectangular objects. Give it the original
width and height and each object's position and size in whole units.
Angles are clockwise degrees. Pass a label for the frame and an
`accessibleName` if the visible text alone would be ambiguous.

Keep a `Select` next to the canvas for keyboard access to every object,
including overlapping items and those without a frame. Only the selected
frame is in the tab order. Return focus to the selector when clearing or
deleting the selection. Omit both edit callbacks for a read-only layout.

Pointer movement previews a change. Release commits once. Escape cancels
the preview before it clears the selection. Arrows move by `step`, Alt
with an arrow resizes and Shift multiplies either step by ten. Give the
canvas a localized `description` of the available keys. Keep exact
measurements and undo with the editor.

`Diagram` fits a fixed logical view box. Coordinates start at the top left.
Provide a caption for the relationship. Give each selectable shape a unique
key and label. Decorations leave underlying targets clickable. Both figures
use `selectedKey` and `onSelectionChange` for a controlled choice. Passing
`null` to the callback clears the choice.

With a selection handler, number and time plots support horizontal
scrubbing to the nearest observation. A drag commits its last sample.
A click toggles an observed point. Gaps remain readable during preview.
Supply localized `labels` for missing observations, previews, selection and
keyboard instructions. The legend keeps a committed choice visible while
exploring other samples. Vertical touch gestures scroll.

Use `lineStyle` for solid, dashed or dotted contours and `stroke` for
weight. A closed shape can take a soft or solid fill, or an outline
alone. A curve takes one control point for a quadratic and two for a
cubic. Arc, angle and sector accept a signed sweep of up to one turn.
Positive angles advance clockwise from the right. For arc and sector,
`r` takes either a circle radius or an ellipse's `{x,y}` radii. An optional
`marker` places a point at the live endpoint or an arrow along its tangent.
At zero sweep only a point marker is drawn. Use a group for parts
that scale and turn about a common origin before translation. Line
widths, points and lettering keep their screen size. A group can be one
button or contain independently selectable shapes. Keep keys unique and
avoid nested controls. Keep anonymous top-level groups in stable order.
Use a null slot for a hidden layer so adjacent groups keep their identity.

`useMotionDisabled` observes the host's MotionConfig and system preference.
For readings edited continuously set `data-reduce-motion="true"` on their
common ancestor during the gesture. Meter, ProgressBar, Plot and Diagram
then update immediately. Discrete highlights and group transforms use
short, reversible transitions. Their data remains controlled by the caller.

A controlled `handle` is a
keyboard-accessible slider. Pass `start`, `end` and the fixed `cross`
coordinate in view-box units. The first two map to `min` and `max` in
either direction. A radius handle also takes its horizontal `center` and
tracks pointer distance from that center. The owner supplies a bounded
value and keyboard step and snaps changes using the associated control.

Use `EditList` for related edits. Group fields in an item's `lines`,
provide a short `status` for a move or removal, and supply `describe` for
readers who cannot see insertions or deletions. An item with a `target`
can open the revised content through `onOpen`. Keep removed items without
a destination. Use `page` for a long review. Supply `selection` when the
reader can accept some of the edits. All options stay visible while choosing.

Use `InlineLiteral` to keep a short value in reading order and preserve
its spaces and left-to-right direction. Pass `copy` to offer a button for
the whole value. Only offer it outside other interactive controls.

Use `ResourceLink` when the address itself matters. A distinct title opens the source and the original address stays visible below it. For an inline reference use `Link.External`, with `quiet` when it should follow the surrounding text color. Both open only HTTP and HTTPS destinations without embedded credentials. Other identifiers remain readable text. Keep in-app navigation on `Link`.

Use `SourceDetails` for secondary text such as a record’s original JSON.
Its summary also names the reader. Wrap and copy sit beside the trigger
while the source is open. Pass a string or a pure function of the current
record to defer formatting until the text is needed. Keep decision-critical
input visible in a `CodeBlock` when it is the only evidence for approval.

Use `LiteralBlock` for exact text without a code toolbar. Supply `copy` to
offer the full text, including spaces and line breaks. Use `wrap={false}`
when columns need to stay aligned. For a unified patch, set `diff` to tint
changed lines and keep file headers, context and line endings intact.
Patches default to unwrapped lines. Only an overflowing block joins the
tab order. Its label names the scrollable region. Inside a focused reader,
Select All selects that value. Copying a whole value keeps its final newline.

Use `LiteralChange` for a proposed command or exact replacement. Give it the
complete original and revised values. An empty string means deletion. Each
value scrolls independently so the proposed text remains visible below a long
original. Short values take only the space they need.

`TextDiff` computes a word comparison in the reader's locale. When most
words on both sides change, it shows the two versions on separate lines. For code it
uses the Host's diff and source renderers. The changes view copies the
revision, the original view copies the original. Long results scroll within
the reader. Both full versions remain available when the edit budget is
exceeded. Use `InlineDiff` for a single change within a record. It uses the
same word comparison. A complete replacement or a numeric value such as
a time shows both values together when space permits. If the budget runs
out, both full versions remain readable. When the record is a choice, name the target and describe the old and new
values for people who cannot see the insertions and deletions.

## Panels and reading

`CodeBlock` shows source under a caption that names its language. Source
without a name has no caption: its actions come over the corner of the frame
while the pointer or the keyboard is in it. For more in one frame, compose
`CodeFrame` from `CodeCaption`, `CodeActions` and `CodeBody`. Without a
caption, give the actions to the frame itself with `actions`. The frame is a card
of its own. For source alone, `plane="source"` leaves out the edge, and inside
another card `plane="canvas"` sets the frame off from it. A `bounded` frame
scrolls what does not fit the height that its place gives to source. With
`followsEnd` its `CodeBody` keeps the last line in view while source is being
written, until the reader scrolls away from it. `quiet` actions in a caption
show only on approach too, for a frame in the middle of a text.

Source stands there in the ink of the text at once, also while it is being
written. Its colors come from the host: `openSyntax` of `CodeHighlightProvider`
tells what the parts of each line are, as soon as it has read them. Coloring
moves no line, and the lines stay the same when the source is complete.

Use `CodeMenu` to share line wrapping with code blocks and reviews. The
find and line actions run after the menu closes. The range describes the
lines on screen. The reader can fetch a different part for any positive
line number and takes focus when the picker closes. Put additional commands
in a `Dropdown.Section` of `MoreMenu.Item`s.

Use `DiffFileList` to pick one file by its full path. The list shortens
directories only as far as the filenames allow. Its record ID is the path,
so a `RecordPanel` can return directly to that row. For a nested list,
`recordRow(list, path)` finds the same button.

`PatchReader` renders one file. Pass its ordered patches, including
both parts of a file type change. Use `single` for added and deleted
files, `comparison` for edits to an existing file. Both can wrap lines.
Only comparisons offer side-by-side reading. Pass `binary` or `metadata`
without source text. Keep the preferred `layout` in the caller. Columns merge while the reader is too narrow to split.
Inside a `RecordPanel`, use a compact `DiffFileHeader` in the opened
heading and set `inRecord` to place the actions beside it.

Use `PatchPreview` for a short list of changes. Each patch can fold
independently. A rename without changed lines shows both names and no toggle.
Set `omitSingleHeading` if the surrounding view already names a single file.
Mark partial patches as `excerpt` to avoid suggesting absolute line numbers.
Use `FileEdit` when you have the proposed text and the previous text instead
of a patch. Omit `before` for a new file. Large rewrites show the full new text.

`ReviewControls` combines `ReviewJump`, layout, find, wrapping and bulk
folding. Share one `useReviewView()` and the same files with `ReviewBody`.
Identify each file with `path` and, for a rename, `previous`. Set `onlySide`
to `before` for deletions or `after` for additions. Leave it out for edits
and file type changes, even when Git emits a deletion followed by an addition.
Keep the view above any switch that hides the reader. Each file supplies its
default `collapsed` state. Call `view.fold(path, undefined)` to return to that
default. For a narrow reader the view combines the columns and keeps the
reader's side-by-side preference for when both fit. To leave the page
altogether, save `view.bookmark()` and pass it as `initial` on return.
Use the `actions` slot for visible commands and `menu` for extra menu items.
With no files, only those commands remain.

Pair `ReviewPath` with `DiffFileTooltip` around its row or disclosure trigger.
The full path appears on hover or focus when the row runs out of room. A rename
keeps both names visible ahead of their shared folder. Show `ReviewCounts`
only for files with changed lines.

`Panel` sets the measure and responsive gutters, on the plane of its place. Set
`measure="reading"` for a page of text and single controls, such as settings.
Keep identity in `PanelHeader`, filters and actions in `controls`, and scrolling
content in the body. A hosted panel keeps its accessible heading when the shell
presents the title. Let the host scroll by default. When the reader searches or
changes sections, name what the body shows with `view`. The body, or a `Table`
that fills it, then scrolls under the controls. Each view comes back where it
was left and a new one starts at its top. While the next section is still being
read, keep the name of the one on screen. Set `edgeToEdge` for content that
scrolls itself and fills to the edge, such as a review. Its text starts at
`layout.edgeGutter`, in line with other panels. Where such content alternates
with a page, give the page `edgeToEdge="controls"`, so that the controls keep
their place. An `EmptyState` in place of such content stands in a
`PanelCenter`. What the host shows in place of the panel itself, while it loads
or after it failed, goes in a `PanelStandIn` to keep the same column. The host
gives the element that scrolls its panels the styles of `panelViewport`.

`ReadingList` delegates virtualization, anchor correction and end following to
Legend. Use its handle for navigation. Stable keys let the list retain selected
rows and rows with focus, composition or open portals. Rows wrap unless
`wrapped` is false. Then the list scrolls sideways too. While `renderAll` makes every row available to a search, keep
the list mounted. Both directions of the switch preserve the visible row and
its nested `ScrollFrame` positions, even when the search is reopened before
the first measurement. Keep disclosure state that should survive
virtualization with the owner of the rows. User scrolling releases automatic
reveal. An expanded disclosure keeps its focused trigger and as much of its
content as fits in view. A focused invalid field stays visible with its
feedback when both fit. When the list itself has focus, Home and End jump to
the ends of the list. Editors inside it keep their own keys.

`maintainScrollAtEndThreshold` is a fraction of viewport height. Zero follows
only at the edge. Mark an item that the reader just added with `isOwn`. The
list takes them to it from wherever they were and holds it at the top, over a
space for what follows. Mark a text with `keepsStart` to stop following it
before its first line leaves the view.

Use `onStartReached` to read earlier rows. It runs when the first row is less
than a view away. Rows put before it leave the reader in place as long as the
`header` keeps its height and the first row its margins. Wrap what comes in at
the end of a row in `Unfold`, so the list glides along instead of making room
at once.

`useReadingState()` returns a reader and a callback for `onFollowChange`. Pass
the reader to `LatestButton`. The button appears once there is something to
read below the view. Give the free room under the last row as `endRoom`, so
that it does not count. The button glides over up to two views and goes at
once from farther away, with reduced motion or with `isInstant`, for fast
output that can outpace a glide. Place it over the list in a positioned
container or pass `inline` in a footer. Supply `preserveFocus` for a pointer
jump from an active editor. Use `readingViewport(list)` to reach the scroller from
outside the list. It returns null while a reader is unbound. An element in a
row finds the scroller with `closestReadingViewport(element)`.

Put a `ReadingSurface` around a list that gets another width at once, as when a
panel opens beside it. Its `widthKey` changes with the width, and the passage at
the top stays there. If the button or a draft lies over the end of the list,
report its height with `coverReadingEnd(viewport, height)`. The text fades out
above it, and what takes the focus stays clear of it.

Use `data-reading-focus="passage"` for text that grows in place. A reader who
can still see the passage keeps their place as more lines appear. Use
`data-reading-focus="group"` for an inline form whose controls need to stay
together while editing. When the form exceeds the available height, the list
follows the focused control and its validation feedback.

Use `useAsyncImage(source, read, signal)` when a picture needs to be read
first. Keep both the source and the reader stable until the picture changes.
An undefined source or reader waits for input. The reader receives the
source and an abort signal. Validate the bytes before returning a `blob`
with optional dimensions. Return undefined for a missing picture.

Pass the result to `AsyncImage`. The hook owns the object URL and sets
`ready` only when the inline image loads. Use that flag for actions that
require the picture. A failed decode releases the URL immediately. A new
source, cancellation or unmount also releases it. Provide
`retry` to offer a fresh read and show details for a rejected request.
Without `retry`, unexpected errors go to the nearest error boundary.

`EvidenceImage` fits a page or screenshot into the reader and opens it at
full size. Give it an `unavailable` message to keep the image name and explain
a broken picture in place. If the caller owns recovery, supply `onError`
instead. The `onLoad` and `onError` events describe only the inline image.
Opening the zoom view leaves that state alone.

Use `TileGrid` with `Tile` for an icon catalog or a collection of visuals.
The grid normally reserves room for more items. To let available items fill
each row, pass `fit` with a `minWidth`, an optional `maxColumns` and a `gap`.
The grid drops columns as space narrows. The last column can shrink to fit.

Use `ImageGrid` for a set of named pictures. Give each a stable `id` and
brief `alt` for its caption. The image opens the set. An optional `download`
is available both beside the caption and inside the preview. Its `save`
receives the image. Resolve on completion or cancellation and reject on
failure. Only one save runs at a time. The failure and retry stay with the
original picture while the reader browses the rest.

Use `ImageGallery` for a screenshot or a set of images that belongs together,
such as the pictures in one reply. Supply the current image and, for a set,
its zero-based position. Use a text `action` for a choice such as adding the
screenshot to a message. Give the action an `icon` for a familiar command
such as Download. Keep any failure with the image the user acted on.
When several controls open the gallery,
use `useFocusReturn` to return to the one that opened it. Left and Right move
between pictures, Home and End reach the first and last. In the image itself,
the arrows pan. A fitted picture follows the available space as it changes.

`PassageReader` shows a text exactly as it was written, line by line. Its reader
chooses a passage by selecting words or by the numbers of the lines. A passage
that comes from elsewhere, such as a link, is brought into view. Pass
`actions` for a selection bar. Its `items` receive the place and the exact
excerpt, including whitespace. A blank selection has no actions. After
clearing, focus returns to the active line number.

Use `SelectionPopover` for a pointer shortcut beside selected prose. Mount one
for the surface. Its `capture` checks that the gesture and both ends belong to
one reader, then supplies a static range, that reader and the value to act on.
Pass its scrolling `viewport` to allow a short selection to use the gutter.
Keep a keyboard route to the same actions in the context menu or commands.
The shortcut leaves focus and the text selection alone.

For persistent selections put `SelectionBar` last in the panel body. List the
most likely action first. Omit unavailable actions and use `disabledReason`
for a temporary limit. Each action receives its button to return to from
a dialog. Set `returnFocus` to the place to resume after clearing.

`Prose` sets the type, measure and rhythm of a text. Its `scale` tells a `page`
that is read on its own, a `message` and a text within a `record` apart. Set
`han` for a text that is mostly Han. Put the paragraphs, lists and quotations of
the page itself into it. A `ProseHeading` looks as high as its `level` and
stands in the outline below the title of its place. A `ProseTable` takes
`ProseCell` and `ProseHeaderCell`, which keep a value and its unit on one line.
Set `numeric` where the text of a cell does not tell that it is one. Use
`InlineCode` for code in a line and `FileReference` for a file, with a `label`
to name it or the author's own words as children.

`Markdown` lays out a text as its author meant it: pass `breaks` for messages,
where every line break counts, and `html` for a text written for GitHub or a
similar reader. Such HTML is limited to what GitHub allows. Without `html` it
stays part of the text, as do the tags in a prompt. It has the scale of a record
unless you set another `scale`. The author's titles take the level of their
place. A remote image is a
link to it, because loading it would tell its server who reads the text. A
layout leaves out unused link definitions, and comments where `html` is set, so
show the source where somebody has to approve all of a text.

Use `FigureFrame` for a drawing within a text. Give it the natural `width` of
the drawing. A wide one reaches past the text up to `room.wideMargin` from the
edge of its list, then shrinks a little, then scrolls. Its `actions` come in
over the corner on approach.

Use `TableReader` for an authored table that can open at a larger scale.
Supply native table sections once, with `ProseCell` and `ProseHeaderCell`.
The table fills the reading width. Where its place sets `room.wideMargin`, a wide
one reaches past the text. The actions stand at the end of a title right above
the table. Without one they share the last heading when there is room on either
side of its label. For a series with row labels, give the first column
a heading so the reader can reserve its width. A wide table can show whole columns
beside a short row label. Left and Right move one column at a time. Tables
with uneven columns, links or controls scroll freely. The reader measures
the visible body rows and carries the first visible row and trailing column
into the preview.
Pass the original text to `copy.material`. A custom `copy.write` receives that
text and the rendered table HTML. Give a `Preview` component to go around the
table in the dialog when a link can move to another view. Pass the `origin` of
its `navigation` along and call `onOpen` when that view takes focus. Use
`Table` for sorting and row controls.

Use `EditBar` beside an editor or in a record’s footer. Keep it mounted
and pass the current draft version as `target` (a stable identifier or an
immutable draft). Set it to `undefined` when the draft goes away. Discard
confirms the version shown when the question opened. Focus returns to
the editor when the bar goes away or discarding succeeds. Set
`action.validate` for saves that should focus the first refused field.
Supply the current status and action from the editor, including
`isPending` until the new version is ready.

Wrap editing controls in `EditorSurface` to share keyboard commands with
their inspector. The inspector moves below the editor when the two no
longer fit. Give `onUndo` the same available action as the undo button.
Control or Command with Z leaves native text editing alone. Supply
`onClearSelection` while a selection can be cleared. A child control may
handle Escape first. The root ref is a focus destination.

Use `BlockEditor` for an ordered document with individually editable
paragraphs. Supply a stable key and either a paragraph or static content
for each block. A paragraph keeps its display formatting in `formatted`
and exposes its plain `text` for editing. Only paragraphs with an
`onCommit` handler are editable. A deletion remains selectable for
review and restoration. Supply a localized label for each change mark.

Keep the selection with the document. Up, Down, Home and End select
blocks. Enter opens an editable paragraph. Enter again applies the text,
Escape discards it and leaving the field applies it without pulling
focus back. Removing a focused block selects its successor or the new last
block. A paragraph has one logical line and wraps at the available
width. Put actions such as insertion, styling and undo with the owner of
the document. To locate a passage from a reference, pass the list ref to
`bringFocus` and select the block by key. The block comes to the middle of
the view, also when a reader at work elsewhere keeps the focus.

Use `ReadingBlock` to keep a long reply within reading height. A string keeps
its line breaks and wraps to the reading measure. Supply children for an
already formatted reply. Tab reaches the block when its contents overflow,
and Select All on the block selects just its contents. Use `focusMode="always"`
for a focus destination or a reply that should be selectable even when short.
For formatted source, pass `source` with the content ref and its exact text.
Select All then targets that element. Copy keeps the final newline even when
the browser drops it from the visible selection.

Use `ScrollRegion` to keep a wide formula or a row of controls within the
page. Set `focusMode="overflow"` to skip it in the tab order while it fits.
The region keeps a focused child in view as the window changes size.

Use `ScrollFrame` for independently scrolling code and tables. Its ref and
other props address the native viewport. Give it a `label`: Tab then reaches it
as a region for as long as it scrolls, or always with `focusMode="always"`.
Supply a `contentElement` when the content must keep its semantics, such as a
table with a sticky header. The frame scrolls natively and draws thin rails of
its own, which the browser moves with the scroll position.
Set `pinnedHeader` or `pinnedStart` for a table whose headings or first column
stay in view. The frame measures them and keeps clear of them whatever a search
or the keyboard brings into view. Set `wholeColumns` when each step of its
scroll ends on a column. A `ProseTable` pins the same parts with `pinnedHeader`
and `pinnedColumn`.
Set `railBelow` for content that reaches its lower edge, such as a drawing. The
lower rail then stands below it, as it does below text that ends with a margin.
Pass the reading direction as `dir` when it differs from the interface.
This keeps the scroll thumb and viewport moving in the same direction.
An owner that measures its own content, as `TableReader` does, says how much of
it shows with `share`. With `endRoom`, the room that content leaves at its end,
the rails stand beside the content and not over it.
Use [`readingRangeLayout`](src/advanced/reading-range.ts) to reveal a selection
or search hit inside nested readers. It respects scroll padding and returns the
passage bounds to the owner of the outer scrollport for final positioning.
Inside a table it leaves room for a sticky row label beside the match.
When following a match, observe the returned `table` as well as the
clipping elements. Column widths can change after the viewport resizes.
`centerY` follows the words even if a neighboring table cell wraps.
`reveal` moves the minimum distance by default. Pass `"center"` for an
explicit search jump or the result of `visiblePosition` to retain a
visible hit within a table or code block through reflow. Give
`visiblePosition` the previous position only while tracking the same hit.
If the page reaches an edge before the hit can return to its height,
the previous position remains the target. Scrolling within the page or
its nested reader sets a new position.

For a compact navigation strip, use `ScrollShadow` with `hideScrollBar` to
fade only the edges with more items. Keep keyboard navigation and scroll the
focused item past the fade.

A separate code renderer should expose the lines presented to readers through
the [reading text API](src/advanced/reading-text.ts). Capture the exact
material at copy time and announce success only after the [clipboard
operation](src/clipboard.ts) succeeds. Use `CopyMenu` when the values available
to copy can change. Give each item a distinct label. A single value gets a
labeled copy button, several share one menu, and an empty list leaves no
trigger. Between other tools, give it an `icon` that stands for its words. Use
`CopyMenu.Item` inside an existing `MoreMenu` or `Dropdown.Menu`. A function in
`material` reads the current text on activation. Menu items send the outcome to
the receipt provider even if the menu has already closed.

Use `CopyButton` for a persistent copy action. It confirms success in place
and sends failures to the receipt provider. Pass a translated `copiedLabel`
for the announcement. Use `showLabel` when the icon alone would leave the
copied material unclear. Reserve `useCopy` for custom controls such as a
context menu with its own interaction model.

## Interaction and appearance

- Text selection is opt-in. Use `Prose`, `RecordTitle`, `RecordBody`, code,
  record values and editable fields for material a user can copy. For
  plain text outside those components, put `data-copyable` on its text element.
  Keep surrounding rows, controls and layout surfaces unselectable.
- The [document styles](src/document.css) draw one focus ring around whatever
  takes the keyboard. Put `data-focus-inset` on a pane whose rows touch or are
  clipped, and their rings stay inside. Preserve system outlines in
  forced colors. Test fields, checked states and range positions with
  system colors in both palettes. A shadow alone disappears in this mode.
- A whole pane that takes the keyboard shows a short bar at its start, because
  a ring around it would outshout what is in it. Put `focusBar.pane` on what
  takes the focus and `focusBar.surface` on the positioned element around it. On
  an element that stands inside of it, `focusBar.surface` needs `data-focus-bar`.
- Ask the library about the page instead of looking for its parts:

  | Question                                    | Function                                                  |
  | ------------------------------------------- | --------------------------------------------------------- |
  | What stands over the page                   | `shownOverlays(page)`                                     |
  | Which overlay an element is in or opened    | `overlayOf(element)`, `closestDialog(element)`            |
  | Which part of a view an element is in       | `closestPanelBody`, `closestViewTab`, `closestFindBar`    |
  | What takes the focus around an element      | `focusRegion`, `closestReadingPassage`, `activityTrigger` |
  | Whether the focus is for a part to place    | `ownsFocus(part)`, `isReaderAt(place)`                    |
  | Whether an element is out of reach          | `isConcealed(element)`                                    |
  | Whether a text on one line is shown in part | `clipsText(element)`                                      |

- Move the focus only when nobody is at work elsewhere. `takeFreeFocus` gives an
  element the focus that nothing has, `handoffFocus` passes it on from a part
  that has it, and `bringFocus` follows a link. A part that can leave with the
  focus takes `ref={bequeathFocus}`.
- Let the innermost overlay handle Escape. A tooltip explains a control and
  leaves the key to what the control stands on.
  Put interactive content in a popover or dialog. Give icon-only controls
  their own names even when a tooltip is present.
- A `Trigger` holds the control that opens the overlay as its child, and adds to
  it what the keyboard and a screen reader need. Triggers can hold each other,
  such as one of a `Tooltip` around one of a `Dropdown`. The control keeps its
  own `ref`, which also reaches it through that of the trigger.
- Every overlay takes `open` and reports the change in `onOpenChange`.
  `onOpenChangeComplete` follows once it has come in or gone out. Run there what
  takes the focus itself or opens another dialog. `initialFocus`
  and `finalFocus` name where the focus goes, or a function that is asked at
  that moment. When something else has taken the focus meanwhile, it stays there.
  Give a button that opens a dialog `aria-haspopup="dialog"`, which also lets it
  take the focus back in WebKit, where a pressed button has none.
  Give a `Popover` or a `Tooltip` a `handle` to close it from outside.
- Popups stand at one distance from their controls and never outgrow the room
  beside them. A `Popover.Dialog` is as wide as what it holds, up to a
  comfortable measure, and scrolls the rest. Give a popup a width only where its
  content has none of its own.
- A `Popover.Trigger` with `openOnHover` previews what it stands for and leaves
  the focus alone. Give it `onPress` when a press goes somewhere, and show
  nothing there that only a pointer could reach.
- Give a `Dropdown.Item` its `icon`, its key in `shortcut` and, where a name
  alone does not say enough, a `description`. The row sets them in place and
  tells a screen reader which is which. A command that moves focus runs in
  `onAfterClose`, once the menu has let go of it.
- Use `Tooltip.Button` for a short action hint. It shares the button's
  accessible name by default. Pass the current shortcut when available.
  Scope `Tooltip.Provider` to neighboring controls so moving between them
  skips the initial wait. `Tooltip.ButtonGroup` shares that timing and a
  placement across a row. Each hint stays anchored to its own button.
- For a single preview that follows adjacent buttons, give the buttons
  unique IDs under one `Tooltip`. Its `onOpenChange` receives the trigger
  as the second argument. Set `triggerId` to move the open preview.
- Choose a button's height with `size` alone. One line makes exactly that
  height, with or without an icon or a border, so neighbors line up. A field
  of one line is as tall as an `md` button. `xs` is for a button inside a row, a
  tab or a field. Sizes follow the pointer: a coarse one enlarges every control
  in [document styles](src/document.css). The window's width only changes the
  layout.
- The props of a button choose the rest of its look. `raised` floats over what
  scrolls beneath it. `tone` gives a borderless button the ink of the text around
  it, of the accent or of a warning. `shape="pill"` rounds its ends, and
  `fullWidth` fills the cell it stands in. One that is switched on, with
  `aria-pressed`, takes the accent. One that stands for the place where the
  reader is, with `aria-current`, stays neutral.
- Set `leadsList` on a `SearchField` with the rows of a list right below it. Its
  text then starts where theirs does.
- Preserve focus while a button is pending. `Button` centers its spinner over
  a plain text label while retaining the label's width and accessible name.
  Most work ends before the spinner shows. Use the control's disabled
  semantics to block repeat activation. A filled button turns neutral while it
  is disabled, so that it never stands out from the ones that can be pressed.
  Neither look appears for a state that lasts only a moment. To say why a
  button is off, give it `focusableWhenDisabled` and a `Tooltip`: it takes no
  press, but the pointer and the keyboard still reach the reason. A focused
  `Input` or `TextArea` that becomes `disabled` turns read-only and keeps its
  focus, so a refused command returns the user to the field. Keep keyboard
  focus, selected value, current destination and disclosure state distinct.
- Use the [tokens](src/tokens.stylex.ts) for fills, shadows, boundaries,
  spacing, typography and motion. `draft` holds the measures of a message being
  written, for what has to line up with it.
- Leave an icon at its default 16px in buttons, menus and rows. Use `sm`
  beside small text and in a control that sits inside a row, `xs` for a
  chevron or a close mark in a chip or tab, and `lg` for a large round action.
  Set it on `Icon`, never in a style. It follows the interface size and
  chooses the optical drawing for the [size](src/icon-scale.ts). In a button
  with words it is a little softer than they are, and `ink="full"` gives it
  their strength.
- Give one meaning one icon, and an icon one meaning.

  | Meaning                          | Icon                                |
  | -------------------------------- | ----------------------------------- |
  | Project, plugin                  | `Briefcase`, `Plug`                 |
  | Subagent, thinking, skill        | `Bot`, `Brain`, `BookOpen`          |
  | A command and its output         | `Terminal`                          |
  | Open beside the conversation     | `PanelRight`                        |
  | Open in another application      | `ExternalLink`                      |
  | Back to the list, leave the page | `BackButton`, `ArrowLeft`           |
  | Reload, run again, restore       | `Refresh`, `RotateRight`, `History` |

- One mark says what a press does. A `›` after the words opens them in place and
  points down once they are open. At the end of a row it leads to a page. A
  button with a `⌄` at its end opens a list over the page.
- Whatever lies under the pointer in a list, a table or a tree takes
  `surface.hover`. It lets the plane beneath it through, so a part that covers
  others needs a ground of its own. The current one takes `surface.current`.
- What comes into place by itself fades in with `vocab.appear`. Words and marks
  about a wait take `vocab.appearLate`, because most waits end before they could
  be read.
- A paragraph breaks its lines the way its language needs. A sentence in any
  other element takes `vocab.sentence` for that, and sets no `textWrap`.
- A text on one line loses its end with `vocab.truncate`. One whose end matters
  most, such as a folder before its file, loses its start with
  `vocab.truncateStart` and holds the words themselves, without an element
  around them.
- Respect reduced motion even for hover and selection highlights.

## Add a component

Each folder in `src` is a level, and imports only point down.

- `basic` holds single controls, visual elements and layout primitives. No
  other level touches Base UI, React Aria or Floating UI, and no props name
  their types.
- `advanced` holds complete tasks, such as choosing a file, reviewing changes
  or following a conversation. They are composed of basic components.
- Files directly in `src` are what both share: tokens, vocabulary, contexts
  and functions. They draw no component.

Use another component as a whole rather than its recipe: what should look
like a button is a `Button`. If a task needs a behavior that no basic
component has yet, add that component first. Keep a helper at the lowest
level that uses it.

A component declares its own props: those that React has for its element, less
what it decides itself, and choices with named values. A callback reports the
new value and nothing about the event behind it. What the library knows is
how things look and work, never what an app calls them: a folder, a draft and a
message belong here, a model provider or a project do not.

`className` is a string and `style` an object, and both only place the control:
its size, its margins and its part in a row or a grid. No component takes
styles to draw itself in another way. That is a choice with named values, which
the component can then keep whole in every state and theme. Composed components
hold to this as well. Where they place a basic one, its defaults for that live in
the `components` cascade layer, which any class overrides. A component that is
only a box around what others draw, such as `ScrollRegion`, `ScrollShadow`,
`Retained` or `Popover.Content`, leaves the look of that box to its `className`.

Components run in a browser window and nowhere else, so they never ask whether
there is one. A module does nothing while it loads: what listens to the page
starts in an effect. A [compiler](../../sdk/typescript/build/README.md#react-components)
keeps what they compute, so they cache nothing by hand to save work.

A component keeps its marks and the variables behind its styles to itself, its
`data-slot` names as well as other `data-` attributes. No other component names
them. Only style sheets do, which set the type of whole texts, and they know no
more than their own level and those below. The files at the root define the few
marks that callers set, such as `data-copyable`. Give others what they need under
a name of its own:

- A choice of the caller is a prop with named values.
- What a place gives to the parts in it is a token of
  [`room`](src/tokens.stylex.ts), such as how high source may get. The place
  sets it on an element and the parts read it. Whatever paints a plane sets
  `room.ground` to its color. A part that covers others paints that plane once
  more with `vocab.ground`, and the rest of the content paints none.
- What a part takes from the text around it is a constant such as `prose.step`.
- What code has to find in the page is a function such as `closestPanelBody`.
- What a style waits for, around its element or within it, comes from a
  `.stylex.ts` file of the component that shows it. That is a marker for
  `stylex.when`, such as `draftEditor`, or a constant such as `noticeMark.box`
  for a place that `when` has no word for.
- What stands over the page spreads `overlayMark` on its element, so that
  `shownOverlays` and `overlayOf` know it.

Write styles in the file of their component, and in a `.styles.ts` beside it
once several files share them. CSS for what a component does not render itself,
such as the elements of a text, stands in the folder of its owner.
[`document.css`](src/document.css) is for the page as a whole.

A change of state should make the browser style only what it changes. In a
window that shows a long conversation, the rest is what makes a pointer lag.

- A style that waits for the state of something around it names its own element
  as well: `:is([data-row]:hover [data-row-end])`. With `*` in that place, a
  pointer that moves anywhere has whole rows styled again.
- A small control keeps the state to itself and hands it to its parts in a
  variable. What comes in on approach has
  [`actionVisibility`](src/action-visibility.ts).
- No size container stands around anything long. Whenever one changes its width,
  WebKit styles all of its content again, which made up most of each frame in
  which a pane moved. Write what follows the width as a length, such as
  `clamp(16px, 100% - 616px, 24px)`, ask the window for heights, and tell a
  single element what it has to know with `onResize`.
- A `:has()` stands after a name, as in `[data-list]:has(hr)`. Alone, it makes
  the whole page wait for what it looks for. To the left of a `+` a tag does not
  count as a name, so give that element an attribute.
- In a text, a `:has()` looks into its element and never at a sibling. With
  `:has(+ …)` a word that comes in at the end has every block before it styled
  again. Let the part that knows mark its neighbour, as a table does with the
  title above it.
- A `:has()` that finds nothing has gone through its whole element, and does so
  again for each word that comes in there. Around a text, say how deep it looks,
  as in `:has(> * > [data-key])`, or put in front of it what is rarely true, as
  in `:focus-within:has(:focus-visible)`. A frame or message that shows actions
  on approach has `data-approach="text"` for this reason.
- What follows another element, or stands first or last, names its place before
  that: `:where([data-prose] > *):where([data-title] + *)`,
  `:where([data-prose] > *):where(:not(:last-child))`. Alone, a `+ *` has the
  whole page styled again whenever an element comes or goes. With `:last-child`,
  WebKit does the same to all that stands beside that element, such as the
  conversation when the Dock opens.
- What moves without an end, such as the light over a running line, changes
  only its `transform` or `opacity`. A moving gradient is painted anew in every
  frame, for as long as the line runs.

Read the layout after a change of size with `onResize`. It lets every part of
the page read before the first one writes, so all of them share one layout. A
part with an observer of its own has the browser lay out a long text once more.
What depends on the result of a change returns its next reading from it, which
again waits for all the others. A part that needs no change returns nothing.

Name both sides in `transition-property`, as in
`margin-inline-start, margin-inline-end`. WebKit skips `margin-inline` and the
like, and what should move jumps.

A custom property written by its name belongs to the files of one folder that
start with the same word, such as `reading-*`. What more of them share is
declared in a `.stylex.ts` file, in an app as well. The variables and state
attributes of Base UI stay in `basic`, which passes measures on under names such
as `popup.width`.

Export components from `index.ts` alone. A subpath is for a module that hosts
load apart or without React. The source check at the root refuses imports that
point up, marks and variables that cross a boundary, styles handed to a
component and a theme read past its tokens. The check of the package refuses
types of the libraries behind the controls:

```sh
node tooling/check-source-boundaries.mjs
npm run check --workspace @flame/ui
```

Then show the component in the [Lab](../../apps/web/lab/README.md#extend).

## Verify

From the repository root after `make setup`, run

```sh
npm run check --workspace @flame/icons
npm run check --workspace @flame/ui
npm run lab --workspace @flame/web
```

The UI check packs both packages and installs them offline in a temporary
consumer without workspace links, application aliases or a StyleX compiler.
Inspect changed controls in the Lab and their installed consumers. Check
keyboard return, text scaling, constrained width, both themes and reduced
motion. Build the affected portable resources and verify Web and native
consumers for shared behavior changes.
