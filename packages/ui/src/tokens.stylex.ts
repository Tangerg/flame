import * as stylex from "@stylexjs/stylex";

export const color = stylex.defineVars({
  foreground: "var(--foreground)",
  foregroundSoft: "var(--foreground-soft)",
  muted: "var(--muted)",
  foregroundFaint: "var(--foreground-faint)",
  accent: "var(--accent)",
  accentForeground: "var(--accent-foreground)",
  accentSoftForeground: "var(--accent-soft-foreground)",
  dangerSoftForeground: "var(--danger-soft-foreground)",
  warningSoftForeground: "var(--warning-soft-foreground)",
  successSoftForeground: "var(--success-soft-foreground)",
  onMedia: "var(--color-on-media)",
});

export const motion = stylex.defineVars({
  fast: "var(--dur-fast)",
  instant: "var(--dur-instant)",
  med: "var(--dur-med)",
  color: "var(--dur-color)",
  // What slides at an edge, and all that moves along with it.
  drawer: "var(--dur-drawer)",
  easeDrawer: "var(--ease-drawer)",
  // Most waits end sooner than a word or a spinner about them can be read.
  wait: "250ms",
  easeOut: "var(--ease-out)",
  easeState: "var(--ease-state)",
  // How far a control gives way while it is pressed, and the thumb of one that slides.
  press: "scale(0.98)",
  pressThumb: "0.9",
});

export const surface = stylex.defineVars({
  texture: "var(--surface-texture)",
  // Beneath the planes of a window.
  floor: "var(--background)",
  canvas: "var(--color-canvas)",
  surfaceSecondary: "var(--surface-secondary)",
  surfaceTertiary: "var(--surface-tertiary)",
  surfaceTertiaryHover: "var(--surface-tertiary-hover)",
  overlay: "var(--overlay)",
  segment: "var(--segment)",
  default: "var(--default)",
  defaultHover: "var(--default-hover)",
  separator: "var(--separator)",
  border: "var(--border)",
  borderStrong: "var(--border-strong)",
  controlEdge: "var(--color-control-edge)",
  accent: "var(--accent)",
  accentSoft: "var(--accent-soft)",
  match: "var(--accent-match)",
  selection: "var(--accent-selection)",
  dangerSoft: "var(--danger-soft)",
  warningSoft: "var(--warning-soft)",
  successSoft: "var(--success-soft)",
  hover: "var(--wash-hover)",
  selected: "var(--wash-selected)",
  selectedHover: "var(--wash-selected-hover)",
  current: "var(--wash-current)",
  card: "var(--surface)",
  mediaScrim: "var(--color-media-scrim)",
  mediaField: "var(--color-media-preview)",
  scrollThumb: "var(--scrollbar-thumb)",
});

/** What lifts a part off its ground. */
export const shadow = stylex.defineVars({
  card: "var(--surface-shadow)",
  field: "var(--field-shadow)",
  overlay: "var(--overlay-shadow)",
});

// Nested controls may resolve a smaller radius within their own surface.
export const radius = stylex.defineConsts({
  step2xs: "var(--shape-2xs)",
  xs: "var(--shape-xs)",
  card: "var(--surface-card-radius)",
  sm: "var(--shape-sm)",
  md: "var(--shape-md)",
  lg: "var(--shape-lg)",
  field: "var(--field-radius)",
  mark: "var(--mark-radius)",
  // A row of a list keeps the corners of the popup around it.
  menu: "max(0px, calc(var(--floating-panel-radius) - var(--layout-menu-inset)))",
  row: "var(--row-radius)",
  button: "var(--button-radius)",
  floatingPanel: "var(--floating-panel-radius)",
  draft: "var(--shape-draft)",
  xl: "var(--shape-xl)",
  pill: "var(--shape-pill)",
});

export const space = stylex.defineVars({
  s0_5: "calc(var(--spacing) * 0.5)",
  s1: "calc(var(--spacing) * 1)",
  s1_5: "calc(var(--spacing) * 1.5)",
  s2: "calc(var(--spacing) * 2)",
  s2_5: "calc(var(--spacing) * 2.5)",
  s3: "calc(var(--spacing) * 3)",
  s3_5: "calc(var(--spacing) * 3.5)",
  s4: "calc(var(--spacing) * 4)",
  s5: "calc(var(--spacing) * 5)",
  s6: "calc(var(--spacing) * 6)",
  s7: "calc(var(--spacing) * 7)",
  s8: "calc(var(--spacing) * 8)",
  s9: "calc(var(--spacing) * 9)",
  s10: "calc(var(--spacing) * 10)",
  s12: "calc(var(--spacing) * 12)",
  s14: "calc(var(--spacing) * 14)",
  s16: "calc(var(--spacing) * 16)",
  s24: "calc(var(--spacing) * 24)",
});

export const weight = stylex.defineVars({
  regular: "var(--fw-regular)",
  medium: "var(--fw-medium)",
  semibold: "var(--fw-semibold)",
});

export const leading = stylex.defineVars({
  body: "var(--leading-body)",
  relaxed: "var(--leading-relaxed)",
  relaxedHan: "var(--leading-relaxed-han)",
  prose: "var(--leading-prose)",
  snug: "var(--leading-snug)",
  tight: "var(--leading-tight)",
});

export const font = stylex.defineVars({
  sans: "var(--font-sans)",
  mono: "var(--font-mono)",
});

export const fontSize = stylex.defineVars({
  ui2xs: "var(--fs-ui-2xs)",
  uiXs: "var(--fs-ui-xs)",
  uiSm: "var(--fs-ui-sm)",
  uiMd: "var(--fs-ui-md)",
  code: "var(--fs-code)",
  prose: "var(--fs-prose)",
});

export const edge = stylex.defineVars({
  control: "var(--control-edge-width)",
  // The ring of the keyboard, for a part that shows it in place of another one.
  // The document draws every other. Inside a part it stands at an offset, and
  // takes this much of the edge.
  focusRing: "var(--focus-ring)",
  focusRingInside: "var(--focus-inset-offset)",
  focusInset: "var(--focus-inset-edge)",
});

/** What a text gives to a figure that stands in it. */
export const prose = stylex.defineConsts({
  // The step of its rhythm, a quarter of the size of its type. Outside a text
  // it is that of the page.
  step: "var(--prose-space, var(--spacing))",
});

/** What a place gives to the parts in it. */
export const room = stylex.defineVars({
  // How near a figure or a table that does not fit the text may come to the edge of the list it
  // is read in. By default it stays in line with the text.
  wideMargin: "100vw",
  // The plane that content stands on, for a part that covers what passes beneath it.
  ground: "var(--color-canvas)",
  // How round the corners of that plane are, for a part that fills it.
  groundCorner: "0px",
  // How high source may get before it scrolls, and the shade that sets it apart from its ground.
  source: "min(24rem, 60dvh)",
  sourceFill: "var(--surface-secondary)",
  // The shadow of a bar that floats. Among the controls of a header it is that of a field.
  barShadow: "var(--overlay-shadow)",
  // Where the bar between two panes stands, measured from their edge.
  paneGrip: "0px",
  // What a panel keeps free above and below its content.
  panelBlock: "0px",
  // From the edge of a row to its words. A list without a card of its own narrows it.
  rowInset: "var(--layout-card-padding)",
  // The rows of a navigation at rest.
  rowInk: "var(--foreground)",
  rowFill: "transparent",
  // The words of a borderless button, and its fill under the pointer.
  ghostInk: "var(--foreground)",
  ghostFill: "var(--default)",
  // The folder in front of the name of a file.
  folderInk: "var(--muted)",
});

export const corner = stylex.create({
  pill: { borderRadius: "var(--shape-pill)" },
});

export const type = stylex.create({
  ui2xs: {
    fontSize: "var(--fs-ui-2xs)",
    letterSpacing: "var(--tracking-ui)",
  },
  uiXs: { fontSize: "var(--fs-ui-xs)", letterSpacing: "var(--tracking-ui)" },
  uiSm: { fontSize: "var(--fs-ui-sm)", letterSpacing: "var(--tracking-ui)" },
  uiMd: { fontSize: "var(--fs-ui-md)", letterSpacing: "var(--tracking-ui)" },
  displaySm: {
    fontSize: "var(--fs-display-sm)",
    letterSpacing: "var(--tracking-display)",
    lineHeight: "var(--leading-snug)",
  },
  displayMd: {
    fontSize: "var(--fs-display-md)",
    letterSpacing: "var(--tracking-display)",
    lineHeight: "var(--leading-snug)",
  },
  displayLg: {
    fontSize: "var(--fs-display-lg)",
    letterSpacing: "var(--tracking-display)",
    lineHeight: "var(--leading-snug)",
  },
  code: {
    fontSize: "var(--fs-code)",
    letterSpacing: "var(--tracking-ui)",
  },
  prose: { fontSize: "var(--fs-prose)", letterSpacing: "var(--tracking-ui)" },
});

export const face = stylex.create({
  text: { fontFamily: "var(--font-sans)" },
  mono: {
    fontFamily: "var(--font-mono)",
    letterSpacing: 0,
    fontVariantLigatures: "none",
    textAutospace: "no-autospace",
  },
});

const controlHeight =
  "max(var(--control-target-min), var(--control-height-md))";
const controlHeightSm =
  "max(var(--control-target-min), var(--control-height-sm))";
const controlHeightXs =
  "max(var(--control-target-min), var(--control-height-xs))";

const toastMinHeight = `calc(${controlHeight} + var(--spacing) * 8)`;

/** The messages over the window. */
export const toast = stylex.defineConsts({
  gutter: "calc(var(--spacing) * 4)",
  padding: "calc(var(--spacing) * 4)",
  listPadding: "calc(var(--spacing) * 2)",
  minHeight: toastMinHeight,
  // The least height in which a message can be read.
  room: `calc(${toastMinHeight} + var(--spacing) * 8)`,
});

// The draft keeps clear of its round corners. A button in one of them can only take a radius of
// half its own height.
const draftEdge = `max(calc(var(--spacing) * 2), calc(var(--shape-draft) - ${controlHeight} / 2))`;

/** The draft of a message. What stands above it starts where its text does. */
export const draft = stylex.defineConsts({
  edge: draftEdge,
  textStart: `calc(${draftEdge} + var(--spacing) * 2)`,
  above: "calc(var(--spacing) * 3.5)",
  below: "calc(var(--spacing) * 2)",
});

/** What stands over what in a window. */
export const layer = stylex.defineConsts({
  drawer: "var(--layer-drawer)",
});

// Resolve layout at the control so a panel can override its spacing locally.
export const layout = stylex.defineConsts({
  readingWidth: "45rem",
  controlHeight,
  controlHeightSm,
  controlHeightXs,
  labeledFieldHeight: `calc(var(--fs-ui-sm) * var(--leading-body) + var(--layout-label-gap) + ${controlHeight})`,
  pageWidth: "var(--layout-page-width)",
  pageGutter: "var(--layout-page-gutter)",
  pageBlock: "var(--layout-page-block)",
  compactGutter: "var(--layout-compact-gutter)",
  // Where text starts in a panel without gutters, in line with the panels that have them.
  edgeGutter: "calc(var(--layout-compact-gutter) + var(--focus-inset-edge))",
  contentGap: "var(--layout-content-gap)",
  // How far what scrolls out of a reading list fades.
  readingFade: "var(--layout-reading-fade)",
  labelGap: "var(--layout-label-gap)",
  rowPadding: "var(--layout-row-padding)",
  sectionGap: "var(--layout-section-gap)",
  cardPadding: "var(--layout-card-padding)",
  fieldGap: "var(--layout-field-gap)",
  controlGap: "var(--layout-control-gap)",
  menuInset: "var(--layout-menu-inset)",
  // The start of the top edge that the window's own buttons take.
  windowControlsGutter: "var(--window-controls-gutter)",
  // From the edge of a navigation to its rows.
  navigationGutter: "var(--density-navigation-gutter)",
  // The least size of what a finger presses. A mouse needs none.
  targetMin: "var(--control-target-min)",
  menuRowHeight: "max(var(--control-target-min), var(--menu-row-height))",
  // Where the words of its rows start, for what stands beside them.
  menuTextStart: "calc(var(--layout-menu-inset) + var(--spacing) * 2)",
  // A row of a navigation or of what was found.
  rowHeight: "max(var(--control-target-min), var(--density-row-height))",
});
