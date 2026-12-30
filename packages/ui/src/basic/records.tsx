import * as stylex from "@stylexjs/stylex";
import type { StyleXArray, StyleXStyles } from "@stylexjs/stylex";
import {
  use,
  type ComponentPropsWithRef,
  type CSSProperties,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import {
  color,
  layout,
  leading,
  motion,
  radius,
  rowInset,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { ChevronRight } from "@flame/icons/react";
import { useHeadingTag } from "../heading-level";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import { CARD_SURFACE } from "../control-surface";
import { Icon, type IconGlyph } from "./font-scale";
import { useSharedRef } from "../shared-ref";
import { bequeathFocus } from "../focus";
import { SurfaceContext } from "../surface-context";
import type { Tone } from "../tone";
import { toneInk } from "../tone-ink";
import { literalPhrase, MarkedPhrase } from "./text-match";

const narrowTiles = "@container tiles (width < 24rem)";

const styles = stylex.create({
  recordWithActions: {
    display: "flex",
    alignItems: "center",
    minWidth: 0,
  },
  recordActions: {
    "--ghost-hang-end": 1,
    flexShrink: 0,
    paddingInlineEnd: rowInset.inline,
  },
  recordButton: {
    display: "flex",
    width: "100%",
    minWidth: 0,
    textAlign: "start",
    justifyContent: "start",
    alignItems: "start",
    gap: layout.contentGap,
    paddingInline: rowInset.inline,
    paddingBlock: layout.rowPadding,
    borderRadius: radius.row,
    color: color.foreground,
    backgroundColor: {
      default: "transparent",
      ':is([aria-current]):not([aria-current="false"])': surface.default,
      ":hover": { default: null, "@media (hover: hover)": surface.default },
    },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  // The chevron's stroke ends 5/16 before its box; push it out so the stroke, like
  // the trailing values and fills, ends on the row's text edge.
  recordChevron: {
    color: color.muted,
    alignSelf: "center",
    marginInlineEnd: "calc(var(--icon-xs) * -0.3125)",
  },
  group: {
    // Callers hide a truly empty group from their read state; hiding on
    // :empty would collapse the frame while React replaces its children.
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    gap: layout.contentGap,
  },
  list: {
    // Native WebKit sized one-column grid rows far beyond long wrapping
    // records; a column flow keeps each record at its content height.
    display: "flex",
    flexDirection: "column",
    gap: 0,
    // The list has no visible card, so row text sits on the column's edge and
    // row fills (hover, current) bleed into the gutter instead of indenting it.
    "--layout-row-inset": space.s3,
    marginInline: `calc(-1 * ${space.s3})`,
  },
  cards: {
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%,20rem),1fr))",
  },
  underTitle: {
    paddingInlineStart: `calc(var(--icon-md) + ${layout.contentGap})`,
  },
  // Actions sit beside the title and description, so a tall control does not push
  // the description away from its title; in a narrow column they wrap below.
  heading: {
    display: "flex",
    alignItems: "center",
    gap: layout.contentGap,
    flexWrap: "wrap",
    minWidth: 0,
  },
  headingCopy: {
    display: "grid",
    flex: "1 1 12rem",
    gap: space.s1,
    minWidth: 0,
  },
  headingLine: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s2,
  },
  headingTitleRow: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    alignItems: "center",
    columnGap: layout.contentGap,
  },
  headingTitleLabels: { flexWrap: "nowrap" },
  // A heading holding a switch or small button keeps the pitch of one holding an md field.
  actions: {
    "--ghost-hang-end": 1,
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    columnGap: layout.contentGap,
    rowGap: space.s1,
    minWidth: 0,
    minHeight: layout.controlHeight,
  },
  meta: {
    display: "inline-flex",
    flexWrap: "wrap",
    alignItems: "center",
    columnGap: layout.contentGap,
    rowGap: space.s1,
    minWidth: 0,
    fontWeight: weight.regular,
    overflowWrap: "anywhere",
  },
  title: {
    margin: 0,
    minWidth: 0,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
    textWrap: "balance",
    lineHeight: leading.snug,
  },
  summary: {
    display: "flex",
    alignItems: "center",
    gap: layout.contentGap,
    width: "100%",
    minWidth: 0,
  },
  // A bare glyph, not an unfilled mark box, so it sits on the row's text edge.
  summaryGlyph: { flexShrink: 0, color: color.muted },
  summaryCopy: { display: "grid", gap: space.s1, flex: 1, minWidth: 0 },
  summaryLine: {
    display: "flex",
    alignItems: "baseline",
    flexWrap: "wrap",
    columnGap: layout.contentGap,
    rowGap: space.s1,
    minWidth: 0,
  },
  summaryHead: { flex: "1 1 9em", minWidth: 0 },
  summaryTime: {
    minWidth: 0,
    overflowWrap: "anywhere",
    color: color.muted,
    fontWeight: weight.regular,
    fontVariantNumeric: "tabular-nums",
  },
  summaryTitle: {
    flexGrow: { ":only-child": 1 },
    minInlineSize: 0,
    color: color.foreground,
    fontWeight: weight.medium,
    overflowWrap: "anywhere",
  },
  summaryDescription: {
    minWidth: 0,
    color: color.muted,
    overflowWrap: "anywhere",
    fontWeight: weight.regular,
  },
  excerpt: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 2,
    overflow: "hidden",
  },
  oneLineExcerpt: { WebkitLineClamp: 1 },
  body: {
    margin: 0,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    lineHeight: leading.body,
    maxWidth: "75ch",
    textWrapStyle: "pretty",
  },
  quotation: { color: color.muted },
  document: {
    minWidth: 0,
    width: "100%",
    maxWidth: "45em",
  },
  // A reading can live inside Markdown. Prose definition lists indent
  // definitions, but the record grid already positions each value.
  definition: { margin: 0, padding: 0 },
  facts: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%,12rem),1fr))",
    minWidth: 0,
    gap: layout.fieldGap,
    paddingBlock: space.s2,
  },
  rows: {
    gridTemplateColumns: "fit-content(clamp(32%, 8rem, 45%)) minmax(0, 1fr)",
    gap: space.s1,
    columnGap: space.s4,
  },
  pairs: {
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: space.s1,
    lineHeight: leading.body,
  },
  factPair: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    justifyContent: "space-between",
    columnGap: space.s3,
    rowGap: 0,
  },
  fact: {
    display: "grid",
    gap: space.s1,
    alignContent: "start",
    minWidth: 0,
  },
  factRow: {
    gridColumn: "1 / -1",
    gridTemplateColumns: "subgrid",
    columnGap: "inherit",
    alignItems: "baseline",
  },
  label: { color: color.muted, minWidth: 0, overflowWrap: "anywhere" },
  value: {
    minWidth: 0,
    overflowWrap: "anywhere",
    fontVariantNumeric: "tabular-nums",
  },
  stats: {
    containerType: "inline-size",
    containerName: "stats",
    display: "flex",
    flexWrap: "wrap",
    gap: layout.contentGap,
    paddingBlock: space.s2,
  },
  stat: {
    flex: "1 1 max-content",
    display: "flex",
    flexDirection: "column",
    gap: space.s1,
    minWidth: 0,
  },
  count: {
    minWidth: 0,
    overflowWrap: "anywhere",
    fontSize: {
      default: "var(--fs-display-sm)",
      "@container stats (width < 17rem)": "var(--fs-ui-md)",
    },
    fontWeight: weight.medium,
    fontVariantNumeric: "tabular-nums",
  },
  headline: {
    fontSize: {
      default: "var(--fs-display-md)",
      "@container stats (width < 17rem)": "var(--fs-display-sm)",
    },
  },
  grid: {
    containerType: "inline-size",
    containerName: "tiles",
    display: "grid",
    minWidth: 0,
    gridTemplateColumns:
      "repeat(auto-fill,minmax(min(100%,calc(10em + 2 * var(--layout-card-padding))),1fr))",
    gap: layout.fieldGap,
  },
  fittedGrid: {
    gridTemplateColumns:
      "repeat(auto-fit,minmax(min(100%,var(--tile-width)),1fr))",
    gap: "var(--tile-gap)",
  },
  tile: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    gridTemplateRows: "auto 1fr",
    minWidth: 0,
    gap: space.s2,
    paddingBlock: layout.cardPadding,
    paddingInline: layout.cardPadding,
    overflowWrap: "anywhere",
    textAlign: "center",
  },
  unframed: {
    paddingBlock: 0,
    paddingInline: 0,
    gridColumn: { default: null, [narrowTiles]: "1 / -1" },
    gridTemplateColumns: {
      default: "minmax(0,1fr)",
      [narrowTiles]: "min(30%,5rem) minmax(0,1fr)",
    },
    gridTemplateRows: { default: "auto 1fr", [narrowTiles]: "auto" },
    textAlign: { default: "center", [narrowTiles]: "start" },
  },
  unframedBody: {
    alignItems: { default: "center", [narrowTiles]: "flex-start" },
    alignSelf: { default: null, [narrowTiles]: "center" },
    justifyContent: "space-between",
  },
  visual: {
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    placeItems: "center",
    minHeight: space.s12,
    color: color.foreground,
    marginBlockEnd: { default: space.s2, [narrowTiles]: 0 },
  },
  tileBody: {
    display: "flex",
    flexDirection: "column",
    // The tile centers its text, so an action centers with it.
    alignItems: "center",
    minWidth: 0,
    gap: space.s2,
  },
});

export type Fact = readonly [label: string, value: ReactNode];
export function RecordGroup({
  children,
  variant = "sections",
  underTitle,
  styles: extra,
  className,
  ...props
}: ComponentPropsWithRef<"section"> & {
  variant?: "sections" | "list" | "cards";
  /** Starts under the title of the `RecordSummary` with an icon that opened it. */
  underTitle?: boolean;
  styles?: StyleXArray<StyleXStyles | null | false>;
}) {
  const styled = stylex.props(
    styles.group,
    variant === "list" && styles.list,
    variant === "cards" && styles.cards,
    underTitle && styles.underTitle,
    extra,
  );
  return (
    <section
      data-slot={variant === "list" ? "record-list" : undefined}
      {...props}
      {...styled}
      className={clsx(styled.className, className)}
    >
      {children}
    </section>
  );
}
export function RecordHeading({
  icon,
  title,
  description,
  status,
  titleActions,
  actions,
}: {
  icon?: IconGlyph;
  title: ReactNode;
  description?: ReactNode;
  status?: ReactNode;
  titleActions?: ReactNode;
  actions?: ReactNode;
}) {
  const Tag = useHeadingTag();
  const titleLine = (
    <div
      {...stylex.props(
        styles.headingLine,
        Boolean(titleActions) && styles.headingTitleLabels,
      )}
    >
      <Tag {...stylex.props(styles.title, type.uiMd)}>{title}</Tag>
      {status}
    </div>
  );
  return (
    <div {...stylex.props(styles.heading)}>
      {icon && <Icon glyph={icon} {...stylex.props(styles.summaryGlyph)} />}
      <div {...stylex.props(styles.headingCopy)}>
        {titleActions ? (
          <div {...stylex.props(styles.headingTitleRow)}>
            {titleLine}
            <div {...stylex.props(styles.actions)}>{titleActions}</div>
          </div>
        ) : (
          titleLine
        )}
        {description && (
          <p {...stylex.props(styles.summaryDescription, type.uiSm)}>
            {description}
          </p>
        )}
      </div>
      {actions && <div {...stylex.props(styles.actions)}>{actions}</div>}
    </div>
  );
}
/** A visually clamped summary that keeps all its words for assistive technology. */
export function RecordExcerpt({
  children,
  lines = 2,
  query,
}: {
  children: string;
  lines?: 1 | 2;
  query?: string;
}) {
  const text = children.replace(/\s+/gu, " ").trim();
  return (
    <span
      {...stylex.props(styles.excerpt, lines === 1 && styles.oneLineExcerpt)}
    >
      {query ? (
        <MarkedPhrase text={text} phrase={literalPhrase(query)} excerpt />
      ) : (
        text
      )}
    </span>
  );
}
/** Quiet words about a record. A tone marks the one that needs a look. */
export function MissingValue({ label }: { label: string }) {
  return (
    <>
      <span aria-hidden>—</span>
      <span className="sr-only">{label}</span>
    </>
  );
}

export function RecordMeta({
  tone = "default",
  children,
}: {
  tone?: Tone;
  children: ReactNode;
}) {
  return (
    <span {...stylex.props(styles.meta, type.uiSm, toneInk[tone])}>
      {children}
    </span>
  );
}
export function RecordTitle({ children }: { children: ReactNode }) {
  const Tag = useHeadingTag();
  return (
    <Tag data-copyable="" {...stylex.props(styles.title, type.displaySm)}>
      {children}
    </Tag>
  );
}
const SUMMARY_TYPE = {
  sm: { line: type.uiSm, description: type.uiXs },
  md: { line: type.uiMd, description: type.uiSm },
} as const;
export function RecordSummary({
  title,
  description,
  status,
  time,
  icon,
  size = "md",
}: {
  title: ReactNode;
  description?: ReactNode;
  status?: ReactNode;
  /** When it happened, beside the title when space permits. */
  time?: ReactNode;
  icon?: IconGlyph;
  size?: "sm" | "md";
}) {
  const step = SUMMARY_TYPE[size];
  // The line owns the step so a plain-text status matches the title.
  const head = (
    <span
      {...stylex.props(
        styles.headingLine,
        Boolean(time) && styles.summaryHead,
        step.line,
      )}
    >
      <span {...stylex.props(styles.summaryTitle)}>{title}</span>
      {status}
    </span>
  );
  return (
    <span {...stylex.props(styles.summary)}>
      {icon && (
        <Icon glyph={icon} size="md" {...stylex.props(styles.summaryGlyph)} />
      )}
      <span {...stylex.props(styles.summaryCopy)}>
        {time ? (
          <span {...stylex.props(styles.summaryLine)}>
            {head}
            <span {...stylex.props(styles.summaryTime, step.description)}>
              {time}
            </span>
          </span>
        ) : (
          head
        )}
        {description && (
          <span {...stylex.props(styles.summaryDescription, step.description)}>
            {description}
          </span>
        )}
      </span>
    </span>
  );
}
export function RecordButton({
  ref,
  children,
  recordId,
  actions,
  styles: extra,
  ...props
}: Omit<ButtonPrimitiveProps, "className" | "style"> & {
  recordId?: string;
  actions?: ReactNode;
  styles?: StyleXStyles;
}) {
  const row = useSharedRef<HTMLElement>(
    actions === undefined ? bequeathFocus : null,
    ref,
  );
  const button = (
    <ButtonPrimitive
      {...props}
      ref={row}
      data-slot="record-button"
      data-record-id={recordId}
      data-focus-inset=""
      {...stylex.props(styles.recordButton, extra)}
    >
      {children}
      {!actions && (
        <Icon
          glyph={ChevronRight}
          size="xs"
          {...stylex.props(styles.recordChevron)}
        />
      )}
    </ButtonPrimitive>
  );
  if (actions === undefined) return button;
  return (
    <div ref={bequeathFocus} {...stylex.props(styles.recordWithActions)}>
      {button}
      {actions && <div {...stylex.props(styles.recordActions)}>{actions}</div>}
    </div>
  );
}
export function RecordBody({
  as: Tag = "p",
  children,
}: {
  as?: "p" | "blockquote";
  children: ReactNode;
}) {
  return (
    <Tag
      data-copyable=""
      {...stylex.props(styles.body, Tag === "blockquote" && styles.quotation)}
    >
      {children}
    </Tag>
  );
}
export function DocumentBody({
  han,
  size = "md",
  children,
}: {
  han?: boolean;
  /** `sm` is for a text within a record, `md` for a page to read. */
  size?: "sm" | "md";
  children: ReactNode;
}) {
  return (
    <article
      data-slot="document-body"
      data-prose=""
      data-prose-size={size === "sm" ? "sm" : undefined}
      data-han={han ? "" : undefined}
      {...stylex.props(styles.document, type.prose)}
    >
      {children}
    </article>
  );
}
function visibleFact([, value]: Fact) {
  return value != null && typeof value !== "boolean" && value !== "";
}

export function Facts({
  values,
  layout = "columns",
}: {
  values: readonly Fact[];
  layout?: "columns" | "rows" | "pairs";
}) {
  const items = values.filter(visibleFact);
  if (!items.length) return null;
  const rows = layout === "rows";
  const pairs = layout === "pairs";
  return (
    <dl
      {...stylex.props(
        styles.facts,
        rows && styles.rows,
        pairs && styles.pairs,
        type.uiSm,
      )}
    >
      {items.map(([label, value], index) => (
        <div
          key={index}
          {...stylex.props(
            styles.fact,
            rows && styles.factRow,
            pairs && styles.factPair,
          )}
        >
          <dt {...stylex.props(styles.label, type.uiXs)}>{label}</dt>
          <dd {...stylex.props(styles.definition, styles.value)}>
            <bdi>{value}</bdi>
          </dd>
        </div>
      ))}
    </dl>
  );
}
export function Stats({
  values,
  className,
  ...props
}: { values: readonly Fact[] } & ComponentPropsWithRef<"dl">) {
  const items = values.filter(visibleFact);
  if (!items.length) return null;
  const styled = stylex.props(styles.stats);
  return (
    <dl {...props} {...styled} className={clsx(styled.className, className)}>
      {items.map(([label, value], index) => (
        <div key={index} {...stylex.props(styles.stat)}>
          <dt {...stylex.props(styles.label, type.uiSm)}>{label}</dt>
          <dd
            {...stylex.props(
              styles.definition,
              type.displaySm,
              styles.count,
              items.length === 1 && styles.headline,
            )}
          >
            <bdi>{value}</bdi>
          </dd>
        </div>
      ))}
    </dl>
  );
}
export interface TileGridProps extends ComponentPropsWithRef<"section"> {
  fit?: { minWidth: string; maxColumns?: number; gap?: string };
}

function tileSizing({
  minWidth,
  maxColumns,
  gap = layout.fieldGap,
}: NonNullable<TileGridProps["fit"]>) {
  return {
    "--tile-gap": gap,
    "--tile-width": maxColumns
      ? `max(${minWidth}, calc((100% + var(--tile-gap)) / ${maxColumns} - var(--tile-gap)))`
      : minWidth,
  } as CSSProperties;
}

export function TileGrid({
  children,
  className,
  fit,
  style,
  ...props
}: TileGridProps) {
  const styled = stylex.props(styles.grid, fit && styles.fittedGrid, type.uiSm);
  return (
    <section
      data-slot="tile-grid"
      {...props}
      {...styled}
      style={fit ? { ...style, ...tileSizing(fit) } : style}
      className={clsx(styled.className, className)}
    >
      {children}
    </section>
  );
}
export function Tile({
  visual,
  unframed = false,
  children,
  className,
  ...props
}: ComponentPropsWithRef<"article"> & {
  visual: ReactNode;
  unframed?: boolean;
}) {
  const onSurface = use(SurfaceContext) || !unframed;
  const styled = stylex.props(
    !unframed && CARD_SURFACE.face,
    styles.tile,
    unframed && styles.unframed,
    type.uiSm,
  );
  return (
    <SurfaceContext value={onSurface}>
      <article
        {...props}
        {...styled}
        className={clsx(styled.className, className)}
      >
        <div {...stylex.props(styles.visual)}>{visual}</div>
        {/* A tall visual must not make the text and action too tall to reveal. */}
        <div
          {...stylex.props(styles.tileBody, unframed && styles.unframedBody)}
        >
          {children}
        </div>
      </article>
    </SurfaceContext>
  );
}
