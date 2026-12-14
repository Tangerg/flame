# Flame visual design

The visual specification for the desktop app: what each surface, colour, type
step, shape and motion token is FOR.

Shared vocabulary and document rules live in `../../packages/ui`; application palette values live in `src/styles/globals.css` and
`src/features/theme/themes/*.ts`, and a document that copies them is a
document that goes stale. This specification describes design intent and names
the tokens whose values remain in those source owners.

Companion documents: `DESKTOP_UI_POLISH.md` is the desktop-feel regression list,
`ARCHITECTURE.md` the structure and Runtime-to-view projection boundaries.
Wire types and field presence belong to the
[generated Runtime contract](../../runtime/contract/API_REFERENCE.md).

## 0. Design language (the five pillars)

The whole system reduces to five decisions. Everything below elaborates them.

1. **Reading islands on one floor.** The drawer and window toolbar sit on the
   same floor. The conversation, the Dock and full-pane views begin beneath
   them as rounded work surfaces in both schemes. The
   [boundary roles](#boundary-roles) own the surface and its gaps. The
   Appearance setting **Layout** keeps a **Classic** alternative: the reading
   plane sits flush on the floor and meets the drawer at a seam.
   Cards group independently readable
   content through fill. Ordinary tool activity stays linear. Floating
   menus and popovers share the same overlay shadow. The composer
   uses a neutral fill that deepens during editing. Boundary mechanisms
   belong to the visual style, never individual call sites.
2. **Theme-owned neutrals, one accent family, readable color in the content** — the
   neutral scale belongs to the theme and never moves with the accent, and the accent (**Flame Orange**
   `#FB6E30` by default, user-selectable) carries links, list markers, quote rules,
   inline code, the user's own messages, chosen values, focus and primary actions.
   Every role is a step of one generated scale, so the page gains color without
   gaining hues. Primary action fill and label belong to the theme's CTA tokens.
3. **Dual-theme parity, follows the OS** — light and dark are both first-class
   and polished; the default theme is "system" and tracks `prefers-color-scheme`
   live. The two are mirrors of one region algorithm, not two hand-built skins.
4. **Native system font, mono as the technical voice** — SF Pro / PingFang on
   macOS (the OS UI face) for language; mono for everything that is data — paths,
   counts, durations, tokens, shortcuts, code. That split is what makes a dense
   agent transcript scannable.
5. **Dense, not cramped** — a workbench rhythm: 46px chrome bars, short rows, one
   centred reading measure flanked by navigation rails. Features are first-class
   grouped entries in the sidebar + settings, not buried in the command palette.
   One active Session; opened materials remain in the existing Dock tabs or a
   full-pane workspace view.

Theme variables, plugin-contributed chrome, restrained accents, tabular numerals,
keyboard focus and reduced motion apply across the workbench.

---

## 1. Overview

Flame is an agent client — a desktop application (Wails / React) that streams Flame Runtime Protocol events from a Go runtime and renders them as a chat surface with inline tool calls, code, diagrams, and approval flows. The frontend is a **view onto a runtime**, not the runtime itself — but it presents as a refined, calm product surface, not a dense console.

Light and dark are **equal first-class themes**; the default follows the OS (`prefers-color-scheme`) and tracks it live. Neither scheme is second-class.

The desktop workspace follows HeroSpace's continuous window canvas, local
toolbars and task-specific work surfaces. HeroUI's React source guides the
shared controls, and the published HeroUI Pro examples guide compositions
such as the sidebar, conversation, composer and command picker. Business code
uses Flame controls from `@flame/ui`, which owns the Base UI integration.
Shared StyleX declarations preserve HeroUI’s visual defaults
in the components cascade layer, which gives local StyleX customizations
precedence. Flame’s palette overrides the light and dark theme variables.
[HeroSpace](https://hero.space/)
[HeroUI](https://heroui.com/en/docs/react/components)
[HeroUI Pro](https://heroui.pro/docs/react/components/app-layout)

- Plugin pages share `Panel` and `PanelHeader`, with one content measure and
  container-responsive gutters. Search, filters and content share alignment edges.
- Every page follows the user's task model: establish location and data scope,
  summarize the relevant objects, then expose the current object's content and
  actions. A scope that changes the underlying read precedes local search and
  grouping. Retained results identify their actual scope beside that control,
  including during refresh and after a failed scope change.
- Navigation, inline disclosure and a bounded command are different operations.
  Use a list-to-detail path for sustained file or task reading; use inline
  disclosure for supporting evidence that belongs to the current record. Menus
  contain secondary commands, popovers contain short contextual choices, and
  dialogs contain a bounded decision or editing task. Do not force every page
  into an expanding resource card.
- A detail entered from a list returns to that list's query, position and current
  object. A detail opened directly from the conversation returns to that actual
  source; a separate directory command remains available. Escape dismisses a
  transient layer before unwinding the path the user took. Focus follows that
  path and remains with the current reader during background updates.
- Search is a local task within that path. Queries retain the user's literal
  text, including paths and identifiers. In a nonempty editable filter, Escape
  clears the query and keeps input focus; an empty filter lets the enclosing
  navigation handle it. A bounded Find task instead closes back to its reader.
  Composition keystrokes do not clear, close or navigate, and a caller that
  already handled the key retains ownership.
- Settings, plugin resources and inline editors share the semantic layout roles
  for card insets, row padding, field labels and content gaps. Compact page gutters
  also bound modals. Translated field labels keep their intrinsic height; they do
  not stretch neighboring controls. Field labels contain their control only;
  related commands belong in the shared action zone. Auxiliary actions lead;
  cancellation and the primary action trail. The parent composition owns the
  spacing before this zone.
- Resource identities and descriptions lead; current state and the primary action
  remain visible. A row either opens sustained detail or expands supporting
  content according to that task. Secondary commands use the shared action menu.
  Menu labels name the action or destination. Supporting copy explains a
  prerequisite or consequence when it affects the choice.
  Technical provenance belongs in details; current user-facing state remains visible.
- Schedules are independent tasks and use a responsive card grid. Dense evidence
  feeds remain linear lists. Add/edit uses a bounded modal with a named task,
  scrolling fields and persistent Cancel/Save; deletion is a separate named
  confirmation. The catalog stays mounted beneath both tasks. Cancellation
  returns to the available opener, with retained search as the fallback; accepted
  deletion returns to search because its record is removed. An unresolved
  command keeps its original task, identity and reconciliation controls visible.
  Neither layout introduces its own business state.
- Management search and selection share the large control size and radius tokens.
  Fields in panel controls and filter bars share the inset fill used in
  Settings. Search highlights the magnifier on focus. Select keeps its
  keyboard focus ring.
  Compact workbench controls retain the smaller size roles; all sizes respect the
  coarse-pointer floor and grow with translated labels.
- Metric summaries use one shared card with tabular values. Columns wrap by
  their content width; labels stay close to their values. Resource lists group
  through fill and subtle separators; summaries, independently actionable cards
  and editor forms share the card surface and quiet contact shadow.

## 2. Color

### Philosophy

Color carries information and hierarchy. The system is a small set of **role
scales** in the Radix sense — twelve steps whose position names a job (canvas,
subtle plane, component fill, hover, selection, separator, border, strong border,
solid, solid hover, readable ink, high-contrast ink) — projected into
HeroUI-style semantic roles (canvas, surface, elevated, field, separator,
accent, success / warning / danger). Components consume roles, never steps.

There is **one neutral scale, one accent scale and four status scales**, generated
for each scheme by `kit/scale.ts` and mapped to tokens by `kit/palette.ts`. That
pair is the only place a color value is decided. Built-in Light and Dark, the
Custom theme and package themes all derive through it; `globals.css` restates the
built-in result for first paint and a test holds the two equal.
The pre-module bootstrap uses the neutral canvases for built-ins and the
remembered background for custom and package themes.

### Scales

- **Neutral.** Steps mix the theme's ink into its declared background at fixed
  shares that step finer near it, scaled by the contrast preference for the plane
  and hairline steps. Nothing else enters the scale: the accent never tints it, so
  floor, reading plane, surfaces, wells, hairlines and neutral ink hold still when
  the accent changes. The declared background is the window floor; with islands the
  reading plane is lifted one plane toward the light — near-white in light, step 2
  in dark. Classic reads on the floor itself and recedes the drawer to step 2 in light.
  Built-in themes are achromatic — light `#f5f5f5` floor under `#fdfdfd` islands
  with `#1b1b1b` ink, dark `#0f0f0f` under `#161616` with `#eeeeee` — and a theme
  that declares its own background or ink keeps those exact endpoints. Steps 10
  and 11 are lifted until they read at 4.5:1 on the deepest plane text sits on.
- **Accent and status.** Step 9 is the solid fill: the seed itself when white reads
  on it at 4.5:1, or when the seed is too light to carry white even as a 3:1 mark
  and black reads on it at 4.5:1; otherwise the seed deepened in lightness, hue and
  chroma held. Deepening a light seed such as Flame Orange or amber that far would
  turn it into rust or brown, so it keeps its own colour under dark ink. Step 10 moves away from the solid's label ink,
  so a hovered primary action never loses its label. Steps 1–8 follow lightness
  and relative-chroma templates read off Radix's scales and anchored to the
  theme's canvas. Steps 11 and 12 are searched until they clear 4.5:1 and 7:1 on
  every plane text sits on. Light and dark are separate ramps, not reversals.

### Roles

Flame's palette overrides HeroUI's base theme variables on the document root;
HeroUI's own formulas in `@flame/ui` derive the hover, soft and status colors from
them. The scheme switches with `data-theme="light|dark"`.

| Role                                              | Step (light / dark)    | Use                                                                                           |
| ------------------------------------------------- | ---------------------- | --------------------------------------------------------------------------------------------- |
| `--background`                                    | neutral 1              | The window floor: the native window and first paint.                                          |
| `--color-canvas`                                  | near-white / neutral 2 | The reading plane: every island. Classic: the floor.                                          |
| `--surface`                                       | near-white / neutral 3 | HeroUI's lifted plane: cards and the plane fields share.                                      |
| `--color-drawer`                                  | neutral 1              | The drawer: the floor itself. Classic: neutral 2 / 1.                                         |
| `--color-dock`                                    | `--color-canvas`       | The Dock. Classic: the canvas with a quarter of `surface-secondary` mixed in.                 |
| `--surface-secondary`                             | neutral 2 / 3          | Region chrome inside an island.                                                               |
| `--overlay`                                       | `--surface`            | Menus, popovers, dialogs and other floating surfaces.                                         |
| `--surface-tertiary`                              | neutral 3 / 4          | Wells: code bodies, terminals, tracks.                                                        |
| `--default`                                       | one depth step         | HeroUI's neutral control fill: secondary buttons, chips, hovered list items.                  |
| `--field-background`                              | `--surface`            | Text fields and select triggers; inside a surface they take the `--default` fill.             |
| `--separator` / `--border` / `--border-strong`    | neutral 4, 5, 7        | Separators, bars, region boundaries (weakest to strongest).                                   |
| `--foreground` / `-soft` / `--muted` / `-faint`   | neutral 12 → 10        | Ink ladder; soft, muted and faint track the contrast preference.                              |
| `--accent`                                        | accent 9               | Solid fills: primary actions, checked and on controls, progress.                              |
| `--accent-line`                                   | accent 7               | Quote rules and other accent strokes.                                                         |
| `--accent-soft-foreground`                        | HeroUI derived         | Links, file references, list markers, accent labels and marks drawn on a plane.               |
| `--accent-strong`                                 | accent 12              | Inline code.                                                                                  |
| `--{success,warning,danger}-soft-foreground`      | HeroUI derived         | Status words and icons.                                                                       |
| `--{accent,success,warning,danger}-soft`          | HeroUI derived         | The tint behind status chips, alerts and callouts.                                            |

The focus ring (`--focus`) and the unchecked control edge are derived by the
palette to clear 3:1 on every plane they sit on.

### Boundary roles

This section owns the boundary intent; other design documents and checklists
reference it. The [visual style](src/features/theme/visualStyles/tokens.ts) owns
token geometry, and shared rendering rules apply it. Feature call sites consume
those roles rather than drawing their own region boundaries.

- **Islands** sit beneath their toolbars with `--app-island-gap` of floor and
  `--app-island-radius` on the work surfaces. The fill and the gap define each
  surface in both schemes. The drawer inset forms the gap to the first island.
  The Settings navigation blends into the window canvas. The detail pane uses
  the island radius where it meets the navigation and at the window edge.
  The sidebar and Dock rails take no width and show a short grip in their gap
  on hover, drag or keyboard focus.
- **Classic** has no islands: the reading plane meets the drawer at one
  `--app-card-edge` in `border-strong`, emphasised while the sidebar rail is
  aimed at, and an attached Dock takes the end-side `--app-pane-wash` seam.
- **Internal seams** in Classic use the style-owned half-pixel
  `--app-pane-split-end` beside the Settings navigation and
  `--app-header-edge` under the toolbar. Region separation takes
  `border-strong`; a bar inside a region takes `border`.
  At 2x, half a pixel is one device pixel.
- **Controls** show focus on the field. Inset searches with a magnifier deepen
  the fill and accent the icon. A focused invalid field uses a thicker stroke
  on its error edge. In both layouts the composer and its recessed tray use
  distinct fills without borders or shadow rings, including during editing.
  Goal, queued input and plan progress share a single tray above the draft.
  Classic keeps its translucent backdrop. Forced colors restore system outlines.
- **Resource surfaces** group through fill and the shared contact shadow.
  **Floating overlays** use the theme's overlay shadow. Menus and select
  popups share the popover treatment, with a system border in forced colors.
  Wells and row states use fill.
- **Semantic attention** uses HeroUI's `Alert` with its status tint and icon.
  Failed and unconfirmed runs sit on a soft status fill in the transcript.
  A ghost action restores the original message. Only forced colors outline the alert.
  Hairline colors are opaque per theme so they do not shift across surface lifts.

Optional paper grain sits behind the reading surfaces and navigation. The
window frame stays solid. The dark theme uses a smaller grain contrast so
the texture stays secondary to file and conversation text.

### Accent in content

Page titles and prose headings use the neutral foreground. Size, weight and
spacing establish their hierarchy. Links, file references, and list markers
take `accent-text`, with a tinted underline on links and references. Quote rules
use `accent-line`, inline code uses `accent-strong` on a 9% accent tint, and the
user's messages sit on a neutral surface. File references and
inline code use the mono face at the code size. GitHub-style callouts take their
status: a 2px solid rule, the status soft tint, and a title and list markers in
the status ink (`--{accent,success,warning,danger}-soft-foreground`). Titles read in natural case ("Note",
"Warning"), and the body keeps the quote's paragraph rhythm.

Forbidden: accent as a section or card fill, decorative borders, a second
accent hue, and a bright ring or halo on input focus or click. Bordered inputs
strengthen their edge on focus. The composer uses an accent caret while editing
and a filled drop target with a status icon during file drags.

### Semantic palette

| Token                       | Use                                                                   |
| --------------------------- | --------------------------------------------------------------------- |
| `--success-soft-foreground` | Run finished cleanly, action confirmed.                               |
| `--warning-soft-foreground` | User attention required: approvals, pending reviews and proposals.    |
| `--danger-soft-foreground`  | Error: the run error banner, a failed tool call, destructive actions. |
| `--accent-soft-foreground`  | Informational notes and info badges.                                  |

The status colors are HeroUI's `--success`, `--warning` and `--danger` with their
derived soft tints and soft inks; Flame's palette does not reseed them. A status
chip, alert or callout pairs a soft tint with its soft ink, so the hue stays
readable on every host surface.

## 3. Typography

### Font families

The interface uses the operating system's own face; code uses one bundled mono:

- **Sans** (`--font-sans`) — the native stack: `-apple-system` / `BlinkMacSystemFont`, **PingFang SC** / Hiragino for CJK, then `system-ui` / Segoe UI / Microsoft YaHei. No face is bundled for language. Display and body share it; weight does the hierarchy.
- **Mono** (`--font-mono`) — **JetBrains Mono**, then `ui-monospace` / SF Mono / Menlo. Genuine data only: code, IDs, timestamps, file paths, tool signatures.
- A single `--font-sans` / `--font-mono` token (no `--font-ui` split); the user can override either in Settings → Appearance, and code has its own size preference that moves only `--fs-code`.

Same shape as the reference, which bundles `OpenAI Sans` in front of
`-apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`. It bundles **no**
mono, though: its code voice is `ui-monospace, SFMono-Regular, SF Mono, Menlo,
Consolas, monospace`, and Flame's is JetBrains Mono.

### Scale

The scale has nine roles: four UI steps, prose, code, and three display steps.
Prose takes one reading step above the interface text, while code retains its
independent preference. Display steps remain above prose across the supported
font-size range. The appearance-owned ladder supplies every size; the default
reading step is 16 px alongside a 14 px interface.
Appearance labels font-size choices in pixels, including the default interface
size and the code size that follows the interface's type scale.

Sizes, weights and tracking are the `--fs-*`, `--fw-*` and `--tracking-*` tokens
in `globals.css`; `check:tokens` fails the build on a per-callsite pixel value.

### Principles

1. **Use sans for the interface and mono for data.** Labels, headings, navigation,
   speaker names, and view titles use sans. `caption-mono` and `code` are for
   IDs, durations, timestamps, file paths, and Tool signatures.

2. **Use weight for hierarchy without making every control bold.** Regular body
   and action labels use 400, resource names use 500, and page titles use 600.
   Supporting descriptions use the 13 px step, not micro text.

3. **Keep display restrained.** Plugin page headings use the 24 px step; section
   and resource headings use the UI ladder with distinct weights. Sizes derive from the single appearance-owned ladder and
   retain the user's font-size preference.

4. **Sentence-case headlines.** Never ALL-CAPS. Welcome screen, settings sections, view headers — all sentence-case. Optional period termination is allowed (Vercel signature) but not required.

5. **Tabular numerals everywhere numeric.** `font-feature-settings: "tnum"` is set on `body`, so it inherits everywhere rather than being asked for per call site, and the reset re-inherits it for `button`/`input`/`textarea` because the `font` shorthand resets it. Measured on the bundled face: swapping every digit in a numeric run changes no width anywhere (26 runs across five routes; with the feature forced off, 17 of them move by up to 10.7px).

   **This holds for the face the product ships, not for every face it offers.** A font can only do tabular figures if it has them, and the UI-font picker offers one that does not: on a ten-digit run at 32px, `Arial` moves 21.4px while `Helvetica Neue` is exact. Asking through `font-variant-numeric: tabular-nums` or `lining-nums tabular-nums` instead changes that number by nothing — there is no CSS answer, only the font's own glyph widths. Every code candidate measured is exact, which monospace guarantees by construction. (Only families installed on the measuring machine can be judged; the rest of the curated list is unverified rather than known good.) The promise above is therefore a property of the default and of any chosen family that provides the feature.

6. **CJK safety.** Letter-spacing > 0.02em should be scoped to `:lang(en)` — CJK characters are pulled visually apart by positive tracking.

## 4. Layout

### App shell

A drawer and toolbar on the window floor with rounded reading islands below.

```
  window controls   project / title · state · actions         Dock tabs
┌─────────────┐ ╭────────────────────────────────────────╮ ╭──────────╮
│ Projects    │ │                                        │ │          │
│ Sessions    │ │            Message stream              │ │  Views   │
│             │ │                                        │ │          │
│ Settings    │ │            Composer                    │ │          │
└─────────────┘ ╰────────────────────────────────────────╯ ╰──────────╯
```

Islands keep `--app-island-gap` of floor to the window edges and to each other.
The drawer's own inset supplies that gap beside an expanded drawer. In wide
windows the system controls, session actions and Dock tabs share one toolbar
line. The conversation and Dock each have their own work surface when both
are open. A full-pane view uses one surface, and Settings places its
navigation and editor together below the title. In a compact detail view, the
same title bar carries the category, the return to Settings navigation, and the
window close command. A fill change marks the edge
between them, and a raised selection marks the current category. Settings
starts the editor near the search baseline at the content gutter and limits
its measure so labels, fields and actions stay close on wide windows.
The editor is a single Surface. Inputs and selects inherit its neutral
secondary fill, reserving rings for focus and validation.
Search results lead with the matched setting and show its location at
the trailing edge. A search can combine the name of a setting with its page or
group. Visible choices such as Typewriter and Compact match the field that
contains them. When a Chinese or Japanese query gives no literal matches, use the
interface language's word boundaries to find settings written without spaces.
An input method's marked text remains visible in the search field. Results
update when the text is committed, and input method keys keep their editing
behavior while composition is active.
Arrow keys highlight a result from the search field, and Enter opens it
and focuses the matched control when present. The opened result uses the same
raised selection as the current category. An exact page name stays available
alongside matching controls. Appearance uses the control gap for row padding
and wider spacing between sections. The default desktop window fits the
texture strength row and leaves space below the motion control.
Appearance keeps each font picker next to its size. A font picker shows the
family first and its default state beside it. The menu shows each family in its
own typeface and lists the bundled code font once as the default. Both size
pickers lead with the effective pixel value and show its default or inherited
state beside it. They share a column that keeps its width when the selected
value changes. Language belongs in the same text section.
Connection keeps the observed status above the editable endpoint and shows the
active address beside it when the draft points elsewhere. Connection details
hold the active address, server, protocol and diagnostics. The token field
identifies an app-supplied credential for the current address and explains the
lifetime of manually entered tokens.
The connection form selects Direct or Remote Runtime above the address. Remote
registration adds name and known ID to the same form. Enter submits the selected
mode. Settings search reveals the registration fields before focusing them.
During registration the draft stays read-only until the attempt settles. Refused
edits keep their input and focus the field that needs correction if the person is
still at the submission. The installed plugin list
keeps its search and install action visible while the rows scroll. Each row
leads with the localized name and aligns the version and enablement in columns
before the trailing actions. Open and Configure use named icons with tooltips.
The filter accepts the displayed name, the original title, or the package ID.
A search with no matches uses the search field's clear action.
The expanded row shows the package description when available, together with
release information. The full source, digest, and manifest open
from a second disclosure so the list stays scannable. The package installation
receipt leads back to the exact installed row. It keeps the current filter when
that row already matches and reveals the row when review needs a new query.
Plugin configuration presents the selected release's declared inputs, servers,
and skills. Saved secrets show their presence and offer replacement or removal.
The dialog names the Runtime that owns the installation. Advanced JSON edits
the pending changes from the same draft. Returning to the form validates the
changed fields against the captured release and focuses the form. Save applies
edits to that release and returns focus to the installed row’s actions. A new
Runtime connection retires the previous connection's open plugin editor.

Provider setup leads with the directory. Once a provider is configured, its
group and the model roles appear ahead of the providers available to add.
Search narrows the view to providers while retaining their open editors and
drafts. The pane states where the settings are saved and when new model
connections use them.

Approval choices mark the last policy read from Runtime and show an in-flight
change on the requested row until the policy is read again. Each tool gate
keeps its label and consequence together as the choices wrap.

The Classic layout keeps the same regions without gaps or corners: the content
card fills the window beside the drawer, the Dock attaches at a seam, and Settings
covers the window. `html[data-layout]` selects the shared shell rules for each layout.

Both rails are container-query gated on the width of the reading column — not the
window — because the drawer and the dock change it without the window changing at
all. Banners and composer take the same gutters, so the three stay on one axis.

### Sidebar

- **Wide default: expanded** (275px, user-resizable by dragging
  the resize rail in its gap; floor 240px, ceiling 520px). Both flanks clamp against one reading
  floor, `CONVERSATION_READING_MIN_PX` (440px): the sidebar never widens past it,
  and a dock that cannot fit beside it opens its material full width instead.
- Keep Search workbench and New session in the drawer header with their
  configured shortcuts in tooltips. The conversation header names the working
  folder. Tools & plugins stays with Settings in the footer. Resources appears
  there when client-scoped views are available.
  Section labels align with top-level session titles. Each heading toggles
  only its own list. The trailing add action has its own hit target.
  Search workbench and Mod+K open one palette with Sessions, actions,
  and workspace files. It names the connected Runtime and the folder that supplies
  file matches. Each Session shows its Project and workspace. Mod+Shift+P opens
  the actions scope of the same palette. Text search belongs to the active reader.
  Tools & plugins opens the Plugins settings pane.
  Projects, Folders, Recent, and Pinned are sections of the same index. Recent
  follows committed Session changes and root Run activity across Projects and
  folders. Pinned reads the existing pin. Idle Sessions can be hidden from daily
  sections on this client.
  The collapsed Hidden section and typed search still open them, and their
  Session menu can move them back. A new Run also brings a hidden Session back.
  History, materials, and pending reviews keep their existing lifecycles. The
  footer keeps Settings, notifications, and appearance in reach at the bottom.
- **Needs attention** shows open questions, approvals, unread Run failures,
  and delivered versions awaiting an explicit viewed mark.
  A child failure in the latest Run tree also appears in the task overview with
  its delegation label. Opening an entry focuses the corresponding card in
  the conversation or the reason in the subagent reader.
  Operation notices remain in notification history. The Runtime supplies the
  current outcome and the client remembers the result read in that Session.
  A deliverable opens the exact retained version from the Session that produced
  it. The review reader and the Work Index read the same viewed mark. A collapsed
  section counts the items it can show. If the questions and approvals read fails,
  the section shows a retry alongside the available failures and reviews.
- **Single-line session rows** use one trailing status. A new result is read
  when its conversation is at the end in the active window. A failure is read
  when its details are brought into focus. The review reader keeps its own
  file-level progress. The trailing status stays visible beside the action
  slot. A "…" button on hover or focus opens the same
  Session actions as the context menu and conversation title. Copy actions
  sit in a submenu. Each menu and its dialogs belong to the selected Session
  identity. A collapsed project or folder reports how many Sessions need
  attention.
  Navigation labels keep their beginning in view and truncate at the end.
  Repeated Session titles in the same list carry one inline qualifier. Use a
  distinct Project or working folder when available, or the last activity
  time. The qualifier shares the title line and leaves the status and action
  slots available.
  A Session row displays the full title, Project, working path and last activity
  on hover or keyboard focus. A clipped Project title shows its full text in
  the same interaction.
- An empty Project or Folder section offers one full-row creation action.
  A populated section reveals its compact add action on hover or focus and
  keeps it visible on touch screens.
  The new Project dialog keeps its name and focus when the sidebar switches
  between a docked panel and a compact drawer. Opening a Project home reveals
  it in Projects. The section can be collapsed again while that home is open.
  The Session and its folder show selection only while the conversation is the
  main view. Opening a Dock panel keeps that selection.
- Resources lists installed client-scoped workspace views even with no Session
  selected. Choosing a resource opens the main pane, and the existing Dock keeps
  its material address. Tools & plugins opens its fixed Settings page.
- Project and folder names share the text edge of their Session rows. Their
  new-session button shares the trailing action slot and appears on hover or
  keyboard focus. A Project's name opens its home. The chevron in the leading
  icon slot controls the Session list. Moving a Session to a Project shows
  the working folder that it keeps. The dialog focuses the current project
  and exposes every destination as a button.
  A selected session expands its group when it first appears in the index.
  The list's Show more control stays after the recent sessions. The additional
  rows follow it in tab order, and the current session remains visible on collapse.
  When activity reorders a session that remains visible, its open menu and
  keyboard focus stay with that session.
- The sidebar, folder picker, and Session search use the shortest distinct
  directory suffix from the loaded catalog. The sidebar and picker lead with
  the folder name and show the qualifying directory on the same line when
  needed. The qualifier keeps its distinguishing ancestor visible when the
  rest clips. The closed composer picker keeps the same qualifier as the
  selected menu item. Folder choices preserve the complete path for inspection
  and use.
- Choosing a working folder keeps the current surface visible until the Session
  is created. The folder dialog offers native browsing when Runtime shares the
  desktop filesystem. Its description shows the Project and working location.
  A rejected path stays in the field with its error. An unconfirmed creation
  hands recovery to the notification for the original submission.
- **Collapsed** (`⌘B`) slides the drawer fully off-canvas under the islands — there
  is no icon rail. The islands keep their gap to the window edge, and the top-row
  header widens its leading inset to clear the macOS traffic lights.
- **One visible collapse control.** Expanded, the toggle lives in the drawer's
  46px header after the traffic-light gutter; collapsed, ownership moves to the
  content header. The browser uses the reading gutter for the toggle. The header
  and toggle share the same inset, and keyboard focus follows the toggle.
  The left and right panel controls keep their partition in place. On hover
  and keyboard focus, a chevron points in the direction the edge will move.
  Reserve the close glyph for dismissing individual tabs and dialogs.
- The resize rail is a focusable vertical separator: pointer movement writes only
  `--sidebar-width`, pointer release commits once, and Arrow/Home/End provide the
  same bounded resize path for keyboard users.
- The drawer is the opaque window floor (`--app-drawer-surface`), never a
  translucent sheet. The islands outrank it on z-index so it can slide underneath.
  Their edge and gaps follow [Boundary roles](#boundary-roles).
- The index switches between By time and By group. By time starts with Pinned
  and Recent expanded. By group shows Projects and Folders with pinned sessions
  first inside each group. Other sessions keeps history reachable while a
  catalog is unavailable. Needs attention and Hidden work in either view.
  Opening a Project home selects By group. A selected session reveals its
  group without changing the browsing mode. Section and group choices survive
  switching between the docked sidebar and the compact drawer. Session titles
  keep a stable trailing inset as actions appear. Running and waiting states
  stay visible on their session rows.
  Use the same pin for pinned rows, files and actions. Unpin and Hide use the
  crossed pin and eye. Show restores the open eye. Keep Archive for archival actions.
- At widths up to 760px the same index opens in a full-height modal drawer.
  The conversation keeps its reading viewport when the drawer opens.
  Choosing a session dismisses the drawer, and Escape or the close control
  returns focus to the window toggle. A wide window restores its sidebar
  size and expansion preference.

### Chat measure

- The conversation toolbar shows the session title, its menu, the working
  folder name and status for active execution or an outcome with details.
  Keep status on the title line while the available space allows, including
  beside the Dock. Reserve the full target for each window and Session action.
  Under pressure, omit the folder name, then show message navigation as an
  icon and let the title use two lines. The folder name uses the last path
  segment. Expand the environment row in the task overview for the full directory.
  Pending actions appear first in the overview, followed by the latest
  terminal outcome. The toolbar and the overview open the same transcript
  entry for an outcome with details. Opening a request or outcome in the
  visible conversation keeps the adjacent Dock and its reading position.
- The task overview control sits beside the Dock toggle and opens and closes the
  overview. The control and Escape restore the prior panel and focus the opener.
  A previously closed Dock stays closed and remembers its prior selection. The
  overview control marks a run waiting for input. Material navigation controls
  belong to the readers. The overview puts the plan, changes, sources and
  active work before the environment. Change rows open their contributed
  review view. Source rows open captured references and images. The environment
  row shows the folder name and working location. Expand it to inspect the full
  path, Runtime address and Git checkout. Context usage pairs its label and
  value on one line when they fit, with the token counts beside the percentage.
  A missing folder remains visible.
  The Finder action opens the captured directory for a connected local Runtime.
  After connection loss the overview labels the last loaded information.
  Pending requests remain readable there and return to the attention list once
  the current connection confirms them.
- **Copy handoff summary** follows the overview content and captures a
  timestamped text snapshot of the latest run, current plan and pending
  requests. It marks pending requests as unconfirmed until their read matches
  the current connection. The snapshot identifies when the loaded history may omit earlier
  messages from that run. Transcript
  links open the exact messages and tool results in the connected Runtime.
  The overview offers earlier history beside its sources and outputs
  while more messages are available.
- Turn results summarize the recorded files and tool issues beneath the reply.
  Expanding them brings the results into view. File rows lead with the name
  and add the shortest distinguishing directory for duplicate names. They
  open the original tool record. The labeled diff icon beside a file reads its
  current working-tree diff. The files heading opens the workspace comparison,
  which can include other changes.
  Commands use their recorded purpose when available. A failed or refused
  operation shows its action, recorded target when available, and individual
  status on the same line. These rows open the original invocation and outcome.
- Start parallel task lives in the shared session menu. It shows the confirmed
  directory before creating a fork or starting a session in an existing
  worktree. A new worktree can carry the reviewed patch and completed history.
  The regular new-session flow does not require a directory choice when the
  current working directory is already known.
- Message stream + composer both cap at **`--content-max`**, centered between the
  rails, with a `--reading-gutter` inset.
- Paragraphs, lists and quotations cap their reading measure at `65ch` within
  that column. Use 1.75 line spacing for prose. Code, tables and media
  retain the full available width.
  In replies use a short, leading-aligned thematic break. Keep consecutive
  headings together, and tighten section spacing when the conversation
  narrows without changing body size or line height.
- A turn is a caption line over a full-width body, not an avatar gutter beside a
  narrowed one: who is speaking is read once, the measure is inhabited for the
  whole turn, and a 38px gutter was taking it from every code block and table.
- While the Markdown renderer loads, a compact text skeleton occupies the reading
  edge. Raw source syntax does not appear as prose. The renderer stays lazy, and
  the existing visible-material owner keeps message actions pending until it settles.
- Long code blocks and tables can exceed the measure — they scroll horizontally
  inside their own wrapper; the prose column does not move.
- Plain fenced output uses a quiet fill with copy and wrap controls beside the
  first line. Hover and keyboard focus reveal the controls. Highlighted code
  uses its language caption when it helps identify the snippet.
- Prose tables use alternating row fills. Inline cells take the interface body
  step and wrap long descriptions within the conversation. Use the natural
  column widths on small screens where wrapping would leave only a few words
  on each line. The expanded reader uses the prose step. Actions sit beside
  the header when both fit at their natural widths. Otherwise, share the
  preceding heading's line when available. Overflow on either axis keeps the
  full-table action visible above the table. A fading edge shows which side
  has more columns to read.
  Long inline tables keep a bounded reading viewport with pinned column headings.
  The entire table remains scrollable. Keyboard focus enters the reader only while it overflows.
  Vertical wheel input continues through the conversation at the reader's limits.

File preview headers align the tree control and icon with the filename. The
directory starts at the filename's edge and stays on one line, keeping its last
components visible when clipped. Clipped names and directories reveal the full
path on hover or keyboard focus. Line and read status stay below the directory.
Reading mode and contextual actions share a control row that wraps within the
pane. When the window or a single Dock tab already names the file and there
is no directory, range or read status to show, move tree navigation onto that
row and omit the repeated filename. A folder visit keeps the file identity
because the window identifies the folder. Markdown starts at the control row’s
leading edge in both the Dock and the main pane. File tree hover, selection
and focus share the directory’s row
inset. Opening a file from the tree moves focus to its return action. Returning
restores the tree cursor. Selection changes preserve focus already placed in
another region. Copy feedback appears only after the clipboard accepts the
current path and resets when that path changes.
When the file reader has room for two columns, the existing Files tree sits
beside it with an independent scroll position and a quiet show or hide control.
Selecting a file from the adjacent tree updates the reader in place and keeps
keyboard focus in the tree. With less room the reader uses the Files view as a
separate step. Both layouts keep the same expanded folders and selected path.
The reader keeps its scrollport when moving between the Dock and the main pane.
The visible passage stays in view as the text wraps to fit the new width.
Quoting a selection from a Session's Markdown preview adds the selected text to
its draft with the file version and source blocks that contain it. Quoting from
the source reader uses the served line range. From the main pane, quoting makes
the Composer available and keeps the reader beside it when space permits.
Each Session has one reusable file preview. Pin file in its Dock tab menu keeps
that file in the same tab and gives the next file a new preview. A plain open
of a pinned path selects its original tab and resumes its range, reading mode
and position. A file reference with a line or version opens its specific target
in that reader. Pins retain reading state for paths in the Session's workspace.
Source uses the file preview's reading plane. The pinned gutter uses the same
plane and muted ink so line numbers stay readable during horizontal scrolling.
Paging through source starts at the edge nearest the previous view. An earlier
page opens at its end, and a later page opens at its start.
Returning to a session restores the scroll position for the same file version,
line range and reading mode. When the file has changed, the reader opens the
updated content at its entry point and names the change in the header.

File references, tool material actions and the worktree summary carry their
explicit source into the existing Workspace navigation owner. The transient
inspection record is never persisted or carried across Sessions. Entry focuses
the named Dock region only if the user has not moved focus during navigation.
The Dock's return action and unhandled Escape restore the source view and its
keyboard anchor; file-to-tree navigation keeps its separate meaning. Returning
reveals the anchor if resizing moved it out of view. Background file updates
retain their existing outside-focus guard. Resuming an unchanged subagent reader
does not replay its initial focus handoff.
An opened Dock reader fills the available work area when its content minimum
and the conversation reading floor cannot fit together. It returns beside the
conversation when space allows. The host reserves 560px for document editing
and 600px for the diff reader. Compact panels such as live usage share the
320px Dock minimum. Archived usage reports open in the main pane by default.
The toolbar's full-width action keeps the reader in the main pane until the
user closes it or moves it back to the Dock. Closing the main reader returns
to the conversation in one step. An open Dock stays beside it where space
allows and keeps its tab for reopening in a narrow window.
Reader toolbars wrap their groups
within the pane. Comparison details, workbook changes, and comments stay in
their respective disclosures.

Mod+W closes the focused conversation, Dock tab, full-width view, or Settings.
Focus in the Dock directory closes the directory. The command menu captures the
same target before moving focus into search. Open menus and dialogs use their
own dismissal behavior, including Escape and their visible close controls.
This includes a Composer suggestion list while focus stays in the input.

The empty Dock presents a named panel directory with a persistent search field
above its scrolling results. Opening it with the Dock button or shortcut focuses
that search field. Closing the last focused tab also moves focus to search.
Escape clears the query, then returns to the opener or the conversation when
the field is empty. Panel tabs and a search button appear while reading a panel,
including Task Overview. Find a panel stays at the trailing edge of the panel
toolbar. Material-specific actions come before it.
One panel uses the available title space without a selection fill. Keep the
tab's close action, keyboard support and context menu. Multiple tabs use
bounded labels, an active fill and overflow fades. The tab and directory share
the panel icon, including the file type for previews. Keep Close visible on the
active tab. Keyboard reordering temporarily uses the same space for the grip.
Both ways to browse put a switch-to group above overview and outputs, files
and changes, task activity, and environment and diagnostics. The switch-to group
includes file previews and retained tabs whose plugin is unavailable. Both
surfaces keep each panel's leading icon when it moves into that group. File
previews use their file type. The header picker marks the panel on screen.
Same-name panels carry their source on the same
line in the directory and tabs. Same-name file tabs use the shortest distinguishing
directory suffix and reveal the full path on hover or focus. Search also matches
the full path of each open file. Both surfaces share keyboard selection. The picker
fits the built-in destinations at the default desktop size and scrolls longer lists
beneath the search field. Groups have more space between them than between
their options. Search matches words from the panel's name, group, and purpose
in any order and puts exact matches first in one list. Chinese and Japanese
queries can join words without spaces.
Catalog popovers use the shared menu inset around their search and option
fills. The list scrolls within the viewport allowance beneath the search.
Returning from inspection preserves the directory's query and search focus.
Selecting a panel dismisses the picker and focuses the destination.
Dismissing the picker or choosing the current panel returns focus to its trigger.
Moving a full workspace view beside the conversation uses this same inspection
and return contract.
Adding a reference from a full-width material brings back the Composer and
keeps the original material in the Session's Dock. The Dock shows it beside
the conversation when it fits and retains it for reopening when it does not.

Prose uses one paragraph gap, unitless heading leading and a visible gap between
every heading and its following content. Deeper heading levels retain the body
size and step down through weight and supporting ink. Conversation and captured
documents consume this same grammar. Activity disclosures keep their quiet
chevron visible before hover, so the route from summary to evidence is clear.

Shared panels grow with their content inside the host scroller. The Dock
toolbar remains on the window floor while its work surface clips the reader
to the corners described in [Boundary roles](#boundary-roles).
The tab strip and directory share the leading text edge with the compact
panels. A return control sits with the trailing controls so it cannot shift
that edge. Directory search, compact panel controls and the file tree start
at the same inset below the top of the work surface.
The file reader keeps its identity on that leading edge and places its layout
control at the trailing edge.

Subagent detail keeps the selected task's identity, status, way back and stop
action above its scrolling narrative. Overview counts belong to the list. The
task name takes the available width while the controls remain reachable in a
narrow Dock. Names take at most two lines; the complete label remains in its
native title hint, the keyboard-reachable list entry and the transcript's accessible name.
Detail headers use the reading plane, without a second window-chrome divider.
Task navigation moves keyboard focus into the selected detail and back to the
corresponding list entry, including history traversal. Live material does not
move focus, and a later choice to focus another region takes precedence. Terminal
tasks share a Finished group while retaining each outcome's own status; rows
without a stop command return its space to their reading measure.

Main and delegated narratives use one `MessageTranscript`, which owns ordered
turns, date separators, reading gutters and per-turn failure recovery. It uses
the same `MessageTurn` and `MessageBlock` for spacing, streaming preference,
long-input folding, tools, Markdown, media, selection and message actions.
A failed turn preserves the selected task and its other messages. Its inline
Alert pairs the reason with recovery when the original input is available.
Runtime details expand below the reason. Unconfirmed operations keep their
own disclosure. Retry hands
focused error controls to the surviving reader before recovery; outside focus
and recovered content's own focus take precedence. Delegated rows project their
own Run and referenced facts; another task's activity cannot keep a finished
answer's actions pending. Regeneration is available only for messages in the
main conversation, where its preceding input can actually be replayed.
The overview retains its scroll position while detail is open. Each narrative
owns its scroll following independently and shares the reading-focus guard and
latest-content control. That control returns focus to its reading region before
scrolling, so a hidden floating action never keeps keyboard focus.
The focused conversation or Dock surface marks its leading gutter. The marker
sits outside the scrolling mask, clear of filled controls that hang into the
gutter. Actions inside each surface show their own focus feedback.
In the main conversation, scrolling up pauses follow. The circular jump control
sits above the composer. Finish the fade at its top edge so it never covers
visible text. Reserve the same space for keyboard scrolling while keeping
the reading viewport and composer gap steady. If the focused control hides,
focus returns to the reading region. Returning from Settings or a full-width
material preserves a paused reading position and catches up when following
the latest output.
Message navigation sits with the conversation title once there are multiple
turns. It marks the current reading position and stays available beside the
Dock, where the conversation has less reading width.

Copy stays on every settled message while a later turn runs, revealed by hover,
focus or touch; edit and regenerate wait for the run to settle. Copy is one
action: a message copies as its own source, Markdown for a reply and the typed
text for a prompt. Code, table and diagram actions copy only their block, and a
selection copies the rendered text.
On a pointer device the latest settled reply keeps Copy visible. Other actions
appear in the same reserved space on hover or keyboard focus. Keep selected
feedback visible. Touch users see the complete row.
Prompt actions sit at the leading edge of the bubble when the reading column
has room. They reveal in place on hover or focus, with their hints aligned
away from the text. The reply can then follow the bubble directly without an
action row between them. Prompt paragraphs keep authored line breaks and use
the bubble's available width before wrapping again.
Long prompt text folds within each uninterrupted stretch of text. Attachments
stay visible in authored order, and consecutive images share a thumbnail row.
Edit in composer focuses the existing draft when it already contains the
message's ordered text and attachments. Replacing a different unsent draft
requires confirmation.
Pasted text attachments use a preview of their first nonblank line as the chip
label and editor title. When previews match, their occurrence appears before the
text so it stays visible when clipped. Blank text uses its size as a label.
Attachment chips use a quiet fill. Their rows grow to contain the review and
remove targets, including the full touch height when attachments wrap.
The entire image thumbnail opens the preview. Its remove button sits beside the
image on the chip's neutral fill, keeping both actions clear on any image.
The add menu names local images and workspace file references by source. A local
image becomes ready when the client can display it. An unreadable image has its
own row in the scrollable attachment tray. Its recovery message wraps and its
Remove action stays visible at the trailing edge. Removing the image returns
focus to the draft and retains its other contents.
An explicit `@` file reference retains its authored text and is one inline
control, even when the path wraps. It opens the full path in the file reader.

Authorship shows where it changes, not on every turn. A conversation's role
headings stay for assistive technology only, so a short exchange stays compact.
A delegation row names the task and each subagent with its status, and a
subagent's detail keeps that identity pinned above a region named after it. A
delegated Run carries no user input of its own: its instructions are the
delegation's arguments, so every user bubble is something the person wrote.

An empty conversation keeps its welcome heading separate from controls. In a
short pane the companion sits beside the heading, leaving room for the editor
and its context. Start the composer with the writing surface. Below it, the
working folder and any assigned Project lead a separate row of ghost buttons.
Align the folder icon with the draft and reserve the accent for choosing an
initial folder. The Session menu can assign a Project. The working location
and Git checkout follow at the trailing edge or wrap below the controls when
space is tight. Pair each value with an icon and an accessible label. Keep
worktree and detached checkout states explicit. Wrap long addresses and
branches within the value column. A Runtime sharing the desktop
filesystem reads "This computer". A named remote Runtime appears
under its verified registration. Other connections show the host and any route
prefix. Connection settings show the full address. The folder control chooses
an initial folder or changes the current Session's working directory. Moving a
Session to a Project keeps its working directory. The current folder stays
marked in the picker and a draft without a Session follows its first folder.
For a draft without a Session, the trailing action chooses a folder. Submitting
a message opens the same folder dialog. Choosing a folder brings the draft
back into focus and leaves sending to the user.
List available folders first and explain any missing folder in its row.

New session on the Project home uses that Project, including the sidebar and
keyboard actions. It opens the folder dialog when the target has no available
folder. The folder dialog names the Project and the Runtime that owns the path.

A new Session with a folder may offer a file reference and up to two commands
that work without prior conversation, such as `/goal` and `/explain`.
Group starters in the add menu while the draft is empty and the configured
provider can accept a message. Match the installed plugins and available files.
On selection, focus the original editor and insert the prompt or command with
the caret at its end. Dismiss the add menu immediately so typing can resume.
Discard the insertion if the draft changed during the focus handoff.
The person completes and sends the draft.

### Tabs

- **No session tab strip.** One active session at a time (ChatGPT-style);
  switching is via the sidebar session list. A main workspace view opens
  full-pane, and closes by clicking its sidebar nav row again, pressing `Esc`
  (which yields to palette/dialog/input first), or the split-view control.
- **The dock has one.** Views opened beside the conversation share a strip of
  tabs: drag to reorder, a fade at each end that says the strip runs on, and
  close with the ×, with `Delete`/`Backspace` on the focused tab, or with a
  middle click. The × is not in the tab order — a focusable sibling inside a
  `tablist` is an unallowed child, and Delete on the focused tab is the ARIA
  practice for a closable tab.
  Keyboard focus outlines the whole tab, including the space reserved for its
  actions. The reorder control describes its keys and announces the panel's
  display title and resulting position. Keyboard reordering keeps focus on
  the panel's reorder control through movement, drop and cancellation.

An open workspace view has one mounted instance per exact Session and view ID.
Dock tabs, the main view, the full-width source of an open Settings visit and
distinct main sources on the current inspection path retain it.
Selection, collapse and presentation change visibility and layout while
preserving its query, draft and original command observation. A same-view return
shortcut does not retain a closed tab. Session and captured-target replacement,
resource retirement and actual removal retain their cancellation contracts.
Panel density changes through context without moving or duplicating the tree.
A Dock tab recalls its exact material address and any task source when selected
again. This address belongs to the tab in its Session and Runtime store and is
discarded when the tab closes. An unavailable plugin panel keeps the tab and
its address. After re-enabling a plugin, reload the window if Frame reports
that its previous module has retired. The tab still addresses the original
material. Reloading from a material returns focus to that panel once the same
Runtime store and address are presented. The retained draft stays available
in Composer. A withdrawn panel or unavailable release with an identified
installation opens that plugin's row in Settings. A missing installation
opens the plugin list. Closing the material remains available in both cases.

The main conversation and retained delegated readers follow the same rule.
Hidden open trees keep their business subscriptions. A read-only inherited
visibility projection disconnects scrolling/follow measurement and Composer
geometry observation while hidden; it does not end a component context. Activity
suspension would retire those contexts and composed descendants. A removed layout
trigger hands focus to the presented region only if focus has fallen to the
document body; explicit inspection returns and later outside focus keep priority.
Opening Settings without a pane target focuses its search. Activating a result
focuses the named pane or the matched control. When the pane itself has focus,
it uses the same short edge mark as the conversation and Dock readers.
Closing Settings returns focus to its opener. When a compact reflow hides that
opener, an interrupted Composer resumes at the retained selection in the same draft.

Behavior settings describe their effect on this client's conversations. The
connection status shows the current Runtime above the address and registration
form. Its details expose the complete address. Connection controls use the
form's leading edge. Model and approval scope use the same local, verified
remote, or address label as the conversation's working environment.

### Spacing rhythm

Flame is a **product UI**, not a marketing site. Spacing comes from the `space` steps in
`tokens.stylex.ts` — every one a multiple of `--spacing` — and the `--density-*` tokens, but:

- Section breaks inside a panel: 16px to 24px.
- Card interior padding: 16px, 24px where the card is the point of the view.
- Inline gaps: 8px to 12px.
- Nothing reaches marketing-band spacing — no 96px section break, no 192px band —
  outside the welcome screen, where the page IS the band.
- Density controls navigation row heights, gaps and gutters only. Reading gutters
  and composer insets have independent static tokens. Conversation container
  queries determine reading insets, including when the dock narrows a wide window.
  Use 16px below 640px and 24px from 640px up. Code, tables, diagrams and media
  stay within the same column at every pane width. Wide content scrolls locally.
- Use 24px between turns, 16px from a prompt to its first response in the same
  Run, and 8px between consecutive parts of that response.
- The automatic dock starts at 36% of the workspace, subject to the reading
  floor and the active material's minimum. It never persists a preference.
  Only user resizing stores a ratio. When the window cannot hold the dock beside
  the reading floor, the dock toggle opens the current material full width;
  navigation retains its target and the dock returns when space does.
- The composer prioritizes input, model and send. The model control shows the
  Session's model preference or the current selection recorded by Runtime. A
  choice made before creating a Session follows the draft into the new Session.
  The model catalog supplies display names and capabilities. While it loads, the
  trigger stays available with its action label. An unlisted model keeps its
  recorded ID, and opening the picker explains its absence from the catalog.
  The picker lists each model once. A single provider uses one list without
  repeated provider labels or icons. With multiple providers, recent choices
  appear before provider groups. The search field and rows keep their inset
  when filtering. Search matches words in any order across model names, IDs,
  and providers, and puts an exact model name or ID before partial matches.
  The current model has a check and is identified to assistive technology.
  Hover or keyboard focus reveals an information icon at the end of the row
  without shifting the name or check. Keep it visible on touch screens.
  Up and Down move between models. Tab reaches the named information button
  so users can inspect any model without selecting it.
  Details show the provider, model ID, limits, and supported inputs and
  outputs in the same panel. Back and Escape preserve the query and return
  focus to the details button. The search field stays in place as a query
  narrows the results. Clearing a query is an action on the search field.
  The provider setup label aligns with the model names. The footer keeps its
  actions and focus rings inside the popup inset and leaves extra space below
  the controls. Provider settings use the same names as the picker and show
  credential information in the provider's form.
  When the model offers at least two reasoning levels, show the current effort
  inside the model trigger and the choices in the same picker. Use the current
  model's levels even when a search narrows the catalog.
  Toolbar menus open along the outer edge of the composer so the draft stays
  readable. On short screens the picker body can scroll to keep the model list
  usable above its footer. Apply model and effort choices immediately in either
  order. Keep the picker open with its query and row order unchanged. A new
  model keeps a supported effort or uses its own default. Update recent order
  on the next opening. Dismiss with Escape, a second trigger press or an outside
  click. Escape in a populated search field clears it first. Return to the
  existing draft selection after changes unless focus has moved elsewhere.
  An approval choice resumes the draft after Runtime acknowledges the change.
  The approval menu groups tool classes with the same gate and names its
  Runtime-wide scope. It shows the current Session's effective mode, including
  read-only Plan mode. Escape returns to the trigger. The add menu keeps action
  names on single rows and explains any unavailable action below the list.
  Reference a file begins at the retained editor selection and uses the same
  caret-anchored suggestions as typing `@`. Undo starts with the loaded draft,
  including an empty draft.
  With images in the draft, a model that cannot accept images has a note in
  its row. If the delivery model explicitly excludes
  images, the Composer explains how to proceed at the point of sending and
  holds the draft through keyboard and button submission. Steering uses the
  running model's capabilities. Each image's view and remove actions name
  that image. Keep one toolbar below the text. Lead with Add and a single
  model and effort picker. Show the provider in the picker and trigger title.
  The Add menu shows the current approval default and opens its choices.
  Outside balanced mode, keep a named shortcut beside send or stop. Full access
  also uses a warning icon and color. Switching back to balanced returns focus
  to the draft as the shortcut disappears. The title, accessible name and menu
  identify the Runtime default. The task overview always shows available context usage.
  From half a context window, a gauge opens the counts by keyboard or touch.
  In a narrow composer, hide effort before shortening the model name. Additional
  actions such as Goal or Steer can wrap when they need more room.
  Text editing deepens the composer's neutral fill. Toolbar actions show
  focus on the active control. A file drag shows the drop cue only over the
  composer. Leaving the target reveals the draft immediately. Place the
  tooltips of the leading and trailing actions beside the toolbar to keep
  the draft visible.
  When focus moves to the conversation, the reading budget reserves the wrapped
  toolbar and a visible editor line. A long draft scrolls inside the composer.
  Label length never controls a JavaScript layout mode.
- While a run is going, the primary action reads **Steer**: it joins that run,
  and Stop stays a separate control.
- Stop remains available while a turn awaits input. The action names the turn
  and its subagents. A subagent's own cancellation names the selected subtree.
  The pending status follows the captured cancellation until the Runtime
  result and session refresh settle. Dock close actions name the view.
- Composer suggestions accept an option with Enter and dismiss with Escape.
  Every file option shows its name and the shortest distinct parent location
  among the results, with an explicit label for the workspace root. The complete
  relative path names the accessible option and identifies the inserted reference.
  Draft and sent references display the filename. Hover reveals the complete
  path, and copying or sending a reference preserves it.
  Installed command hints can match a slash prefix already in the draft as they load.
  Without a suggestion menu, Enter submits and Escape stops the running reply.
  Shift+Enter inserts a line break. Holding Escape dismisses the menu once.
  A separate press can stop the Run.

## 5. Elevation & Depth

[Boundary roles](#boundary-roles) defines which surfaces receive an edge or
shadow. Floating overlays (menus, popovers, tooltips, command palette, lightbox)
need greater depth because they can land over any surface.

| Level | Treatment                                | Use                                                                          |
| ----- | ---------------------------------------- | ---------------------------------------------------------------------------- |
| 0     | Region fill only                         | The reading plane, prose, a message body, composer and its tray              |
| 1     | `--overlay` with `--surface-shadow`      | Message card, tool card, plan card, table                                    |
| 2     | `--surface-tertiary`                     | Code body, terminal, diff hunk, progress track                               |
| 3     | `--default`                              | Chips, badges, kbd, the current navigation row — on chrome, not on the plane |
| 4     | `--overlay` with `--overlay-shadow`      | Floating overlays only: menus, popovers, tooltips and dialogs (HeroUI)       |

Each role owns exactly ONE edge mechanism. A border and a shadow ring on the same
surface is a double edge; two 1px semi-transparent lines sharing a pixel double
their alpha and read as a bright dot.

In dark mode, modal backdrops dim the underlying workbench with 60% black so
bright transcript and navigation text stay behind the active panel. Light mode
retains its shallower scrim. The panel surface, edge and shadow do not change.

**Row state.** Navigation (the drawer's rows and Settings' sections) marks where
you are with `--wash-nav-current` and lights a hovered neighbour with
`--wash-nav-hover`. With islands these are a neutral `surface-2` fill and half of
the ordinary hover, so the current row stays legible while the pointer sits on its
neighbour, on the floor and on an island alike; Classic keeps the accent selection
and the ordinary hover.
Menus, pickers and choice lists keep `--wash-hover` for the highlight and the
accent `--wash-selected` for the chosen value, because there the highlight is
the keyboard cursor and must not be confused with the choice.
Tabs and toggle groups lift the chosen item from the neutral track with
HeroUI's `--segment` indicator. Keyboard focus keeps its own outline.

This holds identically in **both schemes**; the edge takes the scheme's
`border-strong`, while elevation uses the scheme's `--shadow-cast`.
Resource lists use one shared surface with separators. Forms and metric summaries
use bounded cards with a quiet contact shadow; workbench regions are islands on the floor.

## 6. Shapes

### Radius scale

The visual style owns the ladder (`style-shape-*`); the user's radius preference
multiplies through.

| Semantic role           | Default                       | Use                                                     |
| ----------------------- | ----------------------------- | ------------------------------------------------------- |
| `button-radius`         | 8px                           | Buttons and text chips                                  |
| `field-radius`          | 8px                           | Text, search and select controls at every size          |
| `mark-radius`           | 6px                           | Choice-list marks                                       |
| `row-radius`            | 8px                           | Navigation rows and Dock tabs                           |
| `surface-card-radius`   | 12px                          | Settings groups, resource lists, cards and inline forms |
| `app-island-radius`     | 12px                          | Conversation, Dock and Settings work surfaces           |
| `shape-composer`        | 20px                          | Composer surface                                        |
| `floating-panel-radius` | 12px                          | Floating panels                                         |
| `floating-tip-radius`   | 6px                           | Tips                                                    |
| `menu-item-radius`      | Panel radius minus menu inset | Inline directory rows and search                        |

The app sets HeroUI's base `--radius` to the 4px shape step. HeroUI's derived
radii follow the same preference scale, including the 12px popover and dialog
radius.

Components consume semantic roles. The visual style maps those roles to the
shape ladder; resizing a field does not choose another radius. Card padding,
page gutters and grouping use the shared layout tokens. Where two visible
perimeters share an even inset, the inner radius subtracts the padding and any
outer border width from the outer radius. Popup rows and search fields take the
panel radius minus the shared menu inset. The model and Dock catalogs use six
pixels at default density so the search focus ring fits inside that edge.
Option popups cap the panel radius at the inset plus half the shortest menu
row's height so the row can keep that curve.
The Dock directory keeps the same curve on its search field and option rows
when shown inline. Dock tabs cap their radius at half the tab height. Their
corner actions take the tab radius minus the even inset.
The Settings rail caps the shared field radius at half a navigation row's
height so its taller search field and shorter navigation fills show the same
curve. The conversation, Dock, and Settings detail use one island radius.

Composer corner actions subtract the footer inset from the Composer radius and
follow its curve. The even footer inset grows when the preferred corner would
outgrow a control. The editor and transcript retain their alignment as that
inset changes.

### Corner curve

Circular arcs give nested corners the same center when the inner radius
subtracts the inset. The radius preference applies one scale to the entire
ladder. Avatars, status dots and other geometric circles use the `pill` role.

### NEVER

- **No call-site corner values.** Buttons, fields, and resource groups use their shared roles. All ordinary roles follow the user's radius scale.
- **No mixed scales on one screen.** One corner language, one ladder, no step
  invented at a call site.

## 7. Motion

Durations and easings are the `--dur-*` / `--ease-*` tokens, all scaled by
`--motion-scale` so the Motion setting and `prefers-reduced-motion` reach every one.

One curve for everything that eases, `ease-out`, plus the sampled spring the
structural panels travel on. Two curves that nothing read were deleted: a ladder
rung a visual style must fill and no surface consumes is a rung that can only
ever be wrong.

- **Colour only** (hover wash, ink): `dur-color` 100ms.
- **Hover / press feedback, and most transitions**: `dur-fast` 150ms with `ease-out`.
- **A surface opening, closing or arriving** (modal, toast, palette, disclosure):
  `dur-med` 200ms. There is no separate disclosure rung — it sat 20ms from this
  one, a fifth of a frame, which is a distinction the ladder cannot express.
- **An exit**, which should be quicker than the enter that earned it: `dur-instant` 80ms.
- **Heavy transitions** (panel slide): `dur-slow` 300ms, and the drawer itself
  `dur-drawer` 500ms on `ease-drawer`.
- **Active press scale**: `active:scale-[var(--press-scale)]`. One value for the
  whole app — a control that sinks 0.90 next to one that sinks 0.98 reads as two
  different apps. Per-element amounts were tried and drifted to four of them.
- **`prefers-reduced-motion`**: all transitions degrade to ≤80ms, all scale animations disabled.

## 8. Components

A component's canonical spec is its own file in `ui/atoms` / `ui/agent`; the visual
vocabulary they share is what follows.

### Tool-call row — one line on the work narrative

A tool call is **a line, not a card**. It renders through
`AgentActivityDisclosure` at `shell="line"`: an identity glyph, the intent, an
optional detail, the disclosure chevron, and trailing meta — a diff stat, a
duration, a running dot. The row reads as one sentence: the chevron trails the
detail instead of separating verb from object, and the detail truncates before
the verb. The detail takes the voice of its source — mono for paths, commands
and identifiers, the body face for task summaries and questions. No fill, no
hairline, no radius, because it has no surface of its own; expanded rows are
grouped by indentation, without a rail.

Keyboard focus marks the leading glyph on a narrative disclosure or settled
approval. Actions beside the disclosure show their own focus.

A partial file read keeps its recorded range and file length in one label,
using the same wording as the file preview. A whole-file read shows its length.
When a read returns no lines, the row states that outcome and opens the file
from the start. The expanded result explains when the request was past the end.
An actual blank line keeps its recorded line number.
File names and actions stay in the summary when a result opens. A path clipped
in that line appears in full above the expanded result.
A single tool with adjacent reasoning keeps its individual row when the answer
arrives. Its action, target, and result remain available from that row.
Batches of tools can fold into an activity summary.

Settings → Behavior controls whether activity summaries open by default and
how live replies appear. Readers can open or close each summary independently.
The reply starts with a small Thinking indicator if the wait exceeds 300 ms.
Smooth reveals whole words in prose, or individual CJK characters with closing
punctuation. Typewriter advances by grapheme. Both soften the arrival of new
text and adjust the pace to the amount waiting to be read. Code, table data
and live tool output reveal individual characters with a short decoding trail.
The underlying text stays selectable throughout. When delivery finishes, the
remaining text appears within about 300 ms. Reduced motion skips the effects
and pacing. Opening a transcript shows existing text immediately.

The last reply of a finished turn can disclose its recorded outputs, file
changes, and command outcomes. The work narrative and the copied handoff
identify the same paths from confirmed edits and patches. The line uses the
same edge and disclosure as other transcript activity. Deliverables open the saved
revision. File and command records lead to the original invocation. The
workspace review action reads the current worktree. Opening a source in the visible
conversation keeps the adjacent Dock and its reader in place. The Runtime's
exit receipts and unresolved effects supply the evidence for the turn.

Every invocation takes the neutral tone whatever its safety class or outcome. The
material result earns a surface only once the row is opened; colouring the
identity glyph would turn a failure or a refusal back into a status card, which is
the thing this shape exists to avoid.

Tool groups, narrative waves and turn results use the same summary rhythm.
Process lines use the same gap to neighbouring prose as two prose blocks.
Operation counts and folded status read together beside the disclosure mark,
wrapping only when the available measure needs it. The open rows show their
own status and evidence. Each settled call counts
as one problem if it failed or returned a nonzero exit; refusal stays distinct.
These counts describe recorded outcomes without changing the existing expansion policy. Individual
failure marks come from the call status, even when no explanatory text exists.

Keep the mounted result that received focus in its current activity layout
when a neighboring call starts or the answer arrives. The result reader carries
its selection, internal scroll and controls through the update. Untouched
activity can fold into its summary.

An earlier revision spelled this as an RPC log entry inside card chrome. The
narrative line is what replaced it.

### Select values, run actions, and read records

Project Home groups pending requests, active sessions, recent results and other
sessions on one reading edge below the project name. Installed tools occupy a
separate column that wraps below activity in narrow views. Matching tool names
show their sources. Pending rows open the exact request or
deliverable. A result row opens the latest completed run for that session and
reveals its reply or tool result. Installed Project tools link to their own
views. New session stays beside the project name, and Manage project holds the
instructions editor, rename, and archival actions.

Browse files opens the installed file tree for the directory explicitly chosen
on Project Home. The full-width header uses the folder name. Hovering the title
or focusing New session here reveals the full path. The action opens a session
in that exact directory and Project. File reads and their navigation are scoped
to the visit until the user creates a session.

Use Select for a field value. Use Dropdown for commands on the current object.
Theme and font settings use a radio menu so each value can show its own swatch or
font specimen. Keep keyboard focus, checked state, current location, and disclosure
expansion independently visible.
Keep command labels readable at the popup's width. In icon menus, align the glyph
with the first label line. Menu row presets respect the theme's minimum touch
target.

Use RecordHeading for a record's title and supporting text. Put RecordSummary
inside the navigation control that opens a record. Keep secondary actions beside
that control. A hosted PanelHeader keeps the visible title in the shell and
preserves the accessible title in the content.

Use FormField for one named input and FormGroup or FormSection for related
controls. Keep field feedback with its input as the container narrows.
Compact preference and shortcut rows keep the label and control together when
their content fits. A wider control wraps inside the row and stays aligned with
the trailing edge.
Keep each chord on one line and use add or edit controls for editable shortcuts.
Match shortcut filters against action labels, printed keycaps, and typed key names.
Show a shortcut with its active command. If an edit or reset would take an
assigned shortcut, name its current command and ask before moving it.
A focused invalid field in a reader reveals its inline error when both fit.
A routine editor starts on its field. A destructive confirmation starts on Cancel and
identifies the exact object affected. Use the Button hierarchy that matches the
action's scope, and reserve a danger tone for the action's consequence.

### Read quantities and evidence

Place the main Stats on the reading plane before coverage and use Facts for
accounting details. Use a share bar when the visible groups have spend to compare.
Keep the observed period with its values and name incomplete usage and pricing
separately. Show stable values during refresh, with feedback in their own scope.
Keep comparison units with the column headers and align quantities at the inline
end. Keep the row identity in view during horizontal scrolling when the table
has room for both the identity and its values. In a narrower reader, pan the
whole row so amounts can use the full width. Long prose and excerpts wrap where
they are read and can be selected. Put a source's identity, revision and position
before its excerpt, followed by an explicit action to open it.

The [Lab comparisons](lab/README.md#design-comparisons) link these choices to the
production surfaces.

### No bottom status bar

There is no dense bottom data row. Context usage lives in the **task overview**. Global status and notifications live in the **sidebar footer**. A persistent mono data strip read as "console" — the chrome stays calm.

The notification bell opens the in-app history. Marking an entry as read keeps
it in place. Clearing the history is a separate action available when it has
entries. The settings shortcut opens the installed pane for background alerts
and returns to the bell.

### Reasoning block — one quiet activity line

Reasoning uses the same activity line for a live reply and its history.
`Thinking` signals live activity. A finished block reads `Thought`, and an
unfinished block reads `Interrupted`. Opening the row reveals the live or
recorded Markdown in a bounded reader. The prompt, its activity and the final
answer sit closer together within the same Run.

### Answer sources, receipts and waiting input

An answer's citations gather once at the end of the text block they came with,
because the protocol attributes them to the whole block. One source is a single
row named by its title or target; several become one `N sources` row whose
preview lists their names. Opened, each source shows its title, its target in mono
and its excerpt. Targets stay text: the source kind is provider-defined and does
not say what can be opened.

A pending file edit shows its target path and the captured before and after
text above the decision actions. A patch shows its captured patch. Other
arguments remain available to inspect, and the argument editor is available
only for tools whose approval card supports editing them. When the Runtime
provides a reason, the card localizes built-in explanations and displays custom
explanations as recorded.

A pending shell request shows the captured purpose, exact command and explicit
timing before the decision. Its additional arguments stay in a disclosure.

A decided approval with a matching visible Tool Item becomes that tool's
activity line at the approval's position. The summary shows the decision
beside the tool's intent and detail. If a tool fails after approval, the line
shows that execution failure alongside the approval. Opening a declined call
reveals its proposed arguments and the person's reason when they supplied one.
Opening an executed call reveals its arguments and recorded output. A decision
without a visible Tool Item has its own disclosure for the request.

Steered input waits in the composer tray, one row per input with its receipt.
A narrow tray puts the receipt below the text preview. Composer notices and
queued input scroll above the draft within the room left by its editor and
toolbar. Scrolling receipts leaves the run controls in place. Input that enters
model context becomes a user message. Settled unapplied input appears after its
Run's last transcript row, with the receipt and the existing message-edit action.
When the original Run material is unavailable, its receipt appears at the end
of the loaded transcript. The goal row shares the tray surface.

When a Run awaits a decision, installed progress surfaces yield their space
above the composer. The task overview still shows the current plan, and
connection notices and recovery actions remain available.

A question never takes the cursor when it arrives; the composer keeps focus and
offers an answer button. Opening a question gives its prompt and actions space
before the draft. The prompt and footer share the same inline inset at the
default window size. In a short window the body scrolls within the form and the
draft remains reachable below it. Collapsing the form keeps answers in progress,
returns focus to the answer button, and brings back the full composer toolbar.
On the last question, the footer counts the questions still unanswered before
either submit action.

### Shortcuts pane — auto-derived

Settings lists Composer shortcuts in their own group from the editor's binding
registry. Plain Enter sends and Shift+Enter uses the editor's line break. App
commands and fixed workspace bindings use their own registries and share the
same search. The compact shortcut rows scroll beneath a pinned filter so it
stays visible while scanning the list. Reviewing a conflict releases key
capture so the replacement, record-again, and cancel buttons work with normal
keyboard navigation.

## 9. Accent Usage Policy

Accent comes from one generated scale and appears only through its roles:

1. **Interactive state** — selected navigation and dock tabs, checked and on
   controls, progress, primary actions (`--accent`).
2. **Focus ring** — `:focus-visible`, a single thin stroke (**no halo / glow**, and never on plain mouse-focus of inputs). One global rule in globals.css draws it; mark `data-focus-inset` where it would land outside the box, `data-chrome-focus` where a row fills instead. The palette derives `--focus`. Never drawn at a callsite.
3. **Live indicator** — the running `StatusDot`, the live status pill, the reasoning pulse.
   Sidebar sessions and collapsed project and folder summaries use a static neutral ring.
   Pending action labels take precedence in the same space.
   A mark drawn on a plane takes `--accent-soft-foreground`, which is searched to read on
   every plane; the solid `--accent` is a fill and may be too light to stand alone
   (Flame Orange is 2.6:1 on the light canvas). Ink on an accent fill comes from the
   palette's on-fill rule for that exact fill, as the accent picker's selection check does.
4. **Content** — links, list markers, quote rules, inline code and the user bubble (see §2 Accent in content).

Accent does **not** appear as avatar backgrounds, ordinary affordance icons,
tool-call success (use `success`), input focus rings, or decorative fills.

Ordinary empty states use neutral icons to keep the next action prominent.
Explicit warning and failure tones carry their usual feedback colors.

## 10. Do's and Don'ts

### Do

- Render IDs / durations / file paths / tool signatures in mono; labels, headings + names in **sans**.
- Cap chat content (message stream + composer) at `chat-measure: 760px`, centered.
- Use semantic border and divider tokens; resource separators stay quieter than control boundaries.
- Set every interactive element with `:hover`, `:active`, `:focus-visible`.
- Use `font-feature-settings: "tnum"` on every numeric display.
- Default the Work Index to **expanded** (275px); collapse it fully off-canvas on
  demand (⌘B), while keeping one recovery control in the content header.
- Compose tool calls with the [tool-call row](#tool-call-row--one-line-on-the-work-narrative).
- Pair display weight 600 with body weight 400. Hierarchy via size + weight contrast, never weight 700+.

### Don't

- **Don't use ALL-CAPS labels with letter-spacing.** Section labels / eyebrows / table heads are **sentence-case** (mono for dense technical labels like `args` / `attrs`); the ALL-CAPS + wide-tracking eyebrow is the rejected Sonance vocabulary.
- **Don't assign button geometry at call sites.** Shared controls consume the scaled `--button-radius` role; an explicit round shape is reserved for geometric controls.
- **Don't use weight 700+ for display.** 600 is the ceiling, Linear and Vercel both forbid this.
- **Don't add call-site shadows.** Workbench regions stay flush. Resource groups and forms use the shared contact-shadow token; overlays use their elevation role.
- **Don't hardcode canvas colors at call sites.** The default achromatic canvas reaches call sites only through `--surface`.
- **Don't flash a bright accent ring or halo on focus or click.** Keyboard focus uses the control's focus cue.
- **Don't introduce a second chromatic accent.** Flame has one accent scale + four status scales. No more.
- **Don't use accent decoratively, or a raw step in a component.** Use the role tokens §2 names; a missing role is added to the palette, not mixed at a call site.
- **Don't set body paragraphs in mono.** Mono is for the technical layer only.
- **Don't apply atmospheric gradients, mesh backdrops, or dot grids** (the latter was discussed and rejected — Linear explicitly forbids "atmospheric gradients or spotlight cards").
- **Use blur with translucent composer surfaces.** The composer and its tray own the backdrop tokens. Floating overlays use the opaque overlay color and the shared elevation.

## 11. Light theme

Light is full parity, not second-class — and the **default theme follows the OS**
(`prefers-color-scheme`, live). It runs the same region algorithm mirrored: the
floor is off-white under near-white islands; cards, fields and resource groups on an
island keep its near-white and separate by their quiet semantic boundaries. Dark
islands lift above a deep neutral floor, and dark cards lift once more above the island. Values are generated by `kit/palette.ts`.

Two places where light is not a mechanical inversion, both for the same reason —
ink cannot be:

- **Readable steps are searched, not assumed.** Status and accent inks (step 11)
  move in lightness until each clears 4.5:1 on the darkest surface it can sit on.
- **The solid fill may be deeper than the chosen accent.** A mid-tone seed that
  cannot carry a white label is deepened in lightness, hue held, in both schemes; a
  light seed keeps its colour and takes dark ink instead.

## 12. References

- **ZCode** — plugin page composition, grouped resource rows, control proportions,
  supporting text hierarchy and desktop resource density.
- **Radix Colors** — the twelve-step role scale, separate light and dark ramps, natural gray pairing and step-9 solids.
- **HeroUI 3.2.6** — semantic color roles (canvas, surface, overlay, field, separator, status), blue primary actions, scalable rounded buttons and fields, layered fills and contact shadows. Adaptations retain 24/28/32/36px desktop control roles, native cursors, 3:1 field boundaries and AA text contrast. The application theme owns token values; `@flame/ui` owns their rendering.
- **ChatGPT / Codex** — conversation reading measure and tool disclosure behavior.
- **JetBrains tool windows** — the surrounding workbench region model.
- Flame Runtime Protocol — [`sdk/go/protocol`](../../sdk/go/protocol) — drives the shape of the data this UI
  renders.

## 13. Iteration guide

Build new surfaces from the shared UI. Use the
[Desktop polish checklist](DESKTOP_UI_POLISH.md) to verify themes, narrow
viewports, text scaling, and native interaction.

## Responsive document and shared renderers

Native window geometry belongs to the Wails host. On macOS, the standard Wails
View menu changes `WKWebView.pageZoom` so the content reflows within its viewport.
WebKit owns that scale; the host converts native window-button geometry from
AppKit points to CSS pixels using the same value. Native fullscreen supplies
zero button clearance.

The Context Dock derives its pixel width from the observed row and the saved
ratio through `shellGeometry`. The same measure positions its content and resize
handle. It consumes that flex basis while open and zero while collapsed, with
visibility retiring after the closing transition. The conversation takes the
released space. Pointer and keyboard
resizing apply immediately. A new committed width retires an active preview and
preserves the current layout projection.

The HTML document does not enforce those physical minimum dimensions: browser resizing and text zoom can
reflow content independently. At narrow widths, work navigation precedes the
reading pane and Settings navigation precedes its content; each scroll region
retains keyboard access. A focused Settings control stays visible in its pane as
the split layout reflows into the compact detail view. Setting rows and toggle
groups reflow inside their actual container without changing saved appearance or
navigation preferences.

First-party Tool results and Markdown renderer controls are compiled from
`@flame/ui`, including document styles and the Host's appearance projection.
Recorded-content and Markdown grammar remain local renderer responsibilities.
Hover icon changes use a short opacity crossfade; they do not blur or shrink
on routine pointer movement. Reduced motion removes control and overlay movement.

Known gaps in a rendered workspace diff use a compact, localized count on the
code surface. The source gutter gives the original line numbers. The patch
copy action carries the raw Git headers.

Shared field, menu, card, and choice surfaces are authored in `@flame/ui`; host
atoms consume those skins instead of restating colors, radii, and edges. The
visual-style owner supplies semantic `layout-*` tokens for page measure, gutters,
card padding, and grouping. Segments and navigation hover tracks use the same
shared spring backplate, with current timing and motion scale projected from
the theme owner.
