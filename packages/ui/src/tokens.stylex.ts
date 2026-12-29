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
  riseIn: "var(--animate-rise-in)",
  color: "var(--dur-color)",
  easeOut: "var(--ease-out)",
  easeState: "var(--ease-state)",
  shimmer: "var(--animate-shimmer)",
  sweep: "var(--animate-sweep)",
  pulseDot: "var(--animate-pulse-dot)",
  spin: "var(--animate-spin)",
  breathe: "var(--animate-breathe)",
});

export const surface = stylex.defineVars({
  texture: "var(--surface-texture, none)",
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
  backdrop: "var(--backdrop)",
  accent: "var(--accent)",
  accentHover: "var(--accent-hover)",
  accentSoft: "var(--accent-soft)",
  match: "var(--accent-match)",
  dangerSoft: "var(--danger-soft)",
  warningSoft: "var(--warning-soft)",
  successSoft: "var(--success-soft)",
  hover: "var(--wash-hover)",
  selected: "var(--wash-selected)",
  selectedHover: "var(--wash-selected-hover)",
  navHover: "var(--wash-nav-hover)",
  navCurrent: "var(--wash-nav-current)",
  navCurrentHover: "var(--wash-nav-current-hover)",
  floating: "var(--app-floating-surface)",
  card: "var(--app-card-surface)",
  emphasis: "var(--surface-emphasis)",
  joinSeam: "var(--button-join-seam)",
  lineSoft: "var(--color-line-soft)",
  mediaScrim: "var(--color-media-scrim)",
  mediaField: "var(--color-media-preview)",
});

// Nested controls may resolve a smaller radius within their own surface.
export const radius = stylex.defineConsts({
  step2xs: "var(--shape-2xs)",
  xs: "var(--shape-xs)",
  card: "var(--surface-card-radius)",
  bubble: "var(--shape-bubble)",
  sm: "var(--shape-sm)",
  lg: "var(--shape-lg)",
  field: "var(--field-radius)",
  mark: "var(--mark-radius)",
  menu: "var(--menu-item-radius)",
  row: "var(--row-radius)",
  button: "var(--button-radius)",
  floatingPanel: "var(--floating-panel-radius)",
  floatingTip: "var(--floating-tip-radius)",
  composer: "var(--shape-composer, var(--radius-3xl))",
  xl: "var(--shape-xl)",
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
  s4_5: "calc(var(--spacing) * 4.5)",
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
  focusInset: "var(--focus-inset-edge)",
});

export const corner = stylex.create({
  pill: { borderRadius: "var(--shape-pill)", "corner-shape": "round" },
  bubble: { borderRadius: "var(--shape-bubble)", "corner-shape": "round" },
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

// Row padding reads this so a list without a visible card can narrow it (see RecordGroup).
export const rowInset = stylex.defineConsts({
  inline: "var(--layout-row-inset, var(--layout-card-padding))",
});

const controlHeight =
  "max(var(--control-target-min, 0px), var(--control-height-md, 2.25rem))";

// Resolve layout at the control so a panel can override its spacing locally.
export const layout = stylex.defineConsts({
  readingWidth: "45rem",
  controlHeight,
  labeledFieldHeight: `calc(var(--fs-ui-sm) * var(--leading-body) + var(--layout-label-gap) + ${controlHeight})`,
  pageWidth: "var(--layout-page-width)",
  pageGutter: "var(--layout-page-gutter)",
  pageBlock: "var(--layout-page-block)",
  compactGutter: "var(--layout-compact-gutter)",
  // Where text starts in a panel without gutters, in line with the panels that have them.
  edgeGutter: "calc(var(--layout-compact-gutter) + var(--focus-inset-edge))",
  contentGap: "var(--layout-content-gap)",
  labelGap: "var(--layout-label-gap)",
  rowPadding: "var(--layout-row-padding)",
  sectionGap: "var(--layout-section-gap)",
  cardPadding: "var(--layout-card-padding)",
  fieldGap: "var(--layout-field-gap)",
  controlGap: "var(--layout-control-gap)",
  menuInset: "var(--layout-menu-inset)",
});
