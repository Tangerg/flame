import { ArrowDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  Children,
  createContext,
  use,
  useState,
  type ComponentPropsWithRef,
  type CSSProperties,
  type ReactNode,
} from "react";
import { ButtonPrimitive } from "../basic/button-primitive";
import { Disclosure } from "../basic/disclosure";
import { Icon } from "../basic/font-scale";
import { ScrollFrame } from "../basic/scroll-frame";
import { ScrollRegion } from "../basic/scroll-region";
import {
  color,
  layout,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { useViewPlace } from "../view-places";

const scrolledInline = ":is([data-overflow-x-start])";
const scrolledBlock = ":is([data-overflow-y-start])";
// Narrower than this, a pinned column would leave too little room for the others.
const canPin = "@container table (min-width: 22rem)";
const stacked = "@container control-table (width < 25rem)";
const fields = ':is([data-table-layout="fields"] *)';

const styles = stylex.create({
  root: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
  },
  viewport: {
    containerName: "table",
    containerType: "inline-size",
    paddingBlockStart: 0,
    // Leaves the last row clear of the horizontal scrollbar.
    paddingBlockEnd: { default: 0, ":is([data-has-overflow-x])": space.s2 },
    // WebKit can paint past overflow at a fractional sticky-header edge.
    clipPath: "inset(0)",
    // The surface behind a table varies, so its sticky cells paint only while they cover others.
    "--cover": {
      default: "transparent",
      [scrolledInline]: surface.canvas,
      [scrolledBlock]: surface.canvas,
    },
    "--edge-inline": {
      default: "transparent",
      [scrolledInline]: surface.separator,
    },
    "--edge-block": {
      default: "transparent",
      [scrolledBlock]: surface.separator,
    },
  },
  controls: { containerName: "control-table" },
  fields: {
    "--field-column-width": "clamp(5.5rem, 33cqi, 7.5rem)",
    "--pinned-field-width": {
      default: "0px",
      [canPin]: "var(--field-column-width)",
    },
  },
  header: {
    position: { default: null, [stacked]: "absolute" },
    clipPath: { default: null, [stacked]: "inset(50%)" },
    width: { default: null, [stacked]: "1px" },
    height: { default: null, [stacked]: "1px" },
    overflow: { default: null, [stacked]: "hidden" },
  },
  block: { display: { default: null, [stacked]: "block" } },
  // Row text sits on the column's edge; fills and bars reach into the gutter.
  bleed: { marginInline: `calc(-1 * ${space.s3})` },
  table: {
    width: "100%",
    borderCollapse: "separate",
    borderSpacing: 0,
    color: color.foreground,
    lineHeight: leading.snug,
    fontVariantNumeric: "tabular-nums",
  },
  cell: {
    boxSizing: "border-box",
    minWidth: { default: "8ch", [fields]: "var(--field-column-width)" },
    maxWidth: "36ch",
    // The outer edges match the row bleed. Between columns, less keeps a narrow table whole.
    "--cell-start": { default: space.s2, ":first-child": space.s3 },
    "--cell-end": { default: space.s2, ":last-child": space.s3 },
    paddingBlock: { default: layout.controlGap, [fields]: space.s0_5 },
    paddingInlineStart: { default: "var(--cell-start)", [fields]: space.s1 },
    paddingInlineEnd: { default: "var(--cell-end)", [fields]: space.s1 },
    textAlign: "start",
    verticalAlign: { default: "baseline", [fields]: "top" },
    overflowWrap: "break-word",
    fontWeight: weight.regular,
  },
  numeric: { textAlign: "end", whiteSpace: "nowrap" },
  // Centered on the first line of the row's name.
  control: {
    verticalAlign: "top",
    minWidth: { default: "8ch", [stacked]: 0 },
    maxWidth: { default: "36ch", [stacked]: "100%" },
    paddingBlock: { default: layout.controlGap, [stacked]: space.s1 },
    paddingInlineStart: { default: "var(--cell-start)", [stacked]: space.s3 },
  },
  controlLine: {
    display: "flex",
    alignItems: "center",
    height: { default: "1lh", [stacked]: "auto" },
  },
  controlLabel: {
    display: { default: "none", [stacked]: "block" },
    overflowWrap: "anywhere",
  },
  column: {
    position: "sticky",
    insetBlockStart: 0,
    zIndex: 2,
    verticalAlign: { default: "bottom", [fields]: "middle" },
    // The width it is left with must not break a word that has no spaces.
    wordBreak: "keep-all",
    color: color.muted,
    fontWeight: weight.medium,
    backgroundColor: "var(--cover)",
    boxShadow: "0 1px 0 var(--edge-block)",
  },
  // The bar is placed against its cell, pinned or not.
  pinned: {
    position: {
      default: "relative",
      ":first-child": { default: null, [canPin]: "sticky" },
    },
    insetInlineStart: { default: "auto", [canPin]: 0 },
    zIndex: { default: null, [canPin]: 1 },
    backgroundColor: {
      default: null,
      ":first-child": { default: null, [canPin]: "var(--cover)" },
    },
    boxShadow: {
      default: null,
      ":first-child": {
        default: null,
        [canPin]: "1px 0 0 var(--edge-inline)",
      },
    },
  },
  pinnedColumn: {
    position: "sticky",
    zIndex: { default: 2, [canPin]: 3 },
    backgroundColor: "var(--cover)",
    boxShadow: {
      default: "0 1px 0 var(--edge-block)",
      ":first-child": {
        default: null,
        [canPin]: "0 1px 0 var(--edge-block), 1px 0 0 var(--edge-inline)",
      },
    },
  },
  rowHeader: { isolation: "isolate", maxWidth: "none" },
  // A model or path name breaks at every hyphen, so other columns must not squeeze it.
  name: {
    display: "block",
    width: { default: "max-content", [fields]: "auto" },
    maxWidth: { default: "min(36ch, 45cqi)", [fields]: "none" },
    overflowWrap: "anywhere",
  },
  fluidHeader: { width: "100%", minWidth: { default: "16ch", [stacked]: 0 } },
  fluidName: { flexGrow: 1, width: "auto", maxWidth: "none" },
  row: {
    "--row-fill": "transparent",
    display: { default: null, [stacked]: "flex" },
    flexWrap: { default: null, [stacked]: "wrap" },
    paddingBlockEnd: { default: null, [stacked]: space.s2 },
  },
  actionable: {
    "--row-fill": {
      default: "transparent",
      ":hover": { default: null, "@media (hover: hover)": surface.hover },
    },
  },
  selected: {
    "--row-fill": {
      default: surface.selected,
      ":hover": {
        default: null,
        "@media (hover: hover)": surface.selectedHover,
      },
    },
  },
  rowCell: {
    // Layered over the color a pinned cell needs while it covers the scrolled ones.
    backgroundImage: "linear-gradient(var(--row-fill), var(--row-fill))",
    borderStartStartRadius: { default: null, ":first-child": radius.row },
    borderEndStartRadius: { default: null, ":first-child": radius.row },
    borderStartEndRadius: { default: null, ":last-child": radius.row },
    borderEndEndRadius: { default: null, ":last-child": radius.row },
  },
  ring: {
    outline: {
      default: "none",
      "@media (forced-colors: active)": "revert-layer",
    },
    boxShadow: { ":focus-visible": "inset 0 0 0 2px var(--focus)" },
  },
  // Its button fills the cell, which leaves no dead edge around the text.
  holdsButton: {
    paddingBlock: 0,
    paddingInlineStart: 0,
    paddingInlineEnd: 0,
  },
  button: {
    boxSizing: "border-box",
    display: "flex",
    alignItems: "start",
    gap: space.s2,
    width: "100%",
    textAlign: "inherit",
    overflowWrap: "inherit",
    cursor: "var(--cursor-interactive)",
    paddingBlock: layout.controlGap,
    paddingInlineStart: "var(--cell-start)",
    paddingInlineEnd: "var(--cell-end)",
    borderRadius: radius.row,
    fontWeight: "inherit",
    lineHeight: "inherit",
  },
  cellButton: {
    display: "block",
    backgroundColor: {
      default: "transparent",
      ":hover": { default: null, "@media (hover: hover)": surface.hover },
    },
  },
  // On the first line of a wrapped name, where the row's numbers are.
  indicator: { width: "0.875rem", height: "1lh", color: color.muted },
  bar: {
    position: "absolute",
    zIndex: -1,
    insetBlock: space.s1,
    insetInlineStart: 0,
    minWidth: 2,
    borderRadius: radius.sm,
    backgroundColor: surface.accentSoft,
    transitionProperty: "width",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeOut,
  },
  // Base UI unmounts a closed panel; its row must not remain as a blank one.
  detailRow: { display: { default: null, ":has(> td:empty)": "none" } },
  detailCell: { padding: 0 },
  // Details stay in view and as wide as the viewport when the table scrolls sideways.
  detail: {
    position: "sticky",
    insetInlineStart: 0,
    boxSizing: "border-box",
    width: "100cqi",
    paddingInline: space.s3,
    paddingBlockEnd: layout.contentGap,
  },
  // The arrow and the ring stand in the cell's padding, so a column is no wider than its heading.
  sort: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s1,
    maxWidth: `calc(100% + ${space.s1} + var(--cell-end))`,
    verticalAlign: "bottom",
    marginBlock: `calc(-1 * ${space.s1})`,
    paddingBlock: space.s1,
    marginInlineStart: `calc(-1 * ${space.s1})`,
    paddingInlineStart: space.s1,
    marginInlineEnd: "calc(-1 * var(--cell-end))",
    paddingInlineEnd: space.s0_5,
    borderRadius: radius.sm,
    fontWeight: "inherit",
    lineHeight: "inherit",
    textAlign: "inherit",
    color: {
      default: "inherit",
      ":is([aria-sort] > *)": color.foreground,
      ":hover": { default: null, "@media (hover: hover)": color.foreground },
    },
    cursor: "var(--cursor-interactive)",
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  // The arrow leads a numeric heading, which keeps the heading over its numbers.
  sortNumeric: {
    flexDirection: "row-reverse",
    maxWidth: `calc(100% + ${space.s1} + var(--cell-start))`,
    marginInlineStart: "calc(-1 * var(--cell-start))",
    paddingInlineStart: space.s0_5,
    marginInlineEnd: `calc(-1 * ${space.s1})`,
    paddingInlineEnd: space.s1,
  },
  arrow: {
    flexShrink: 0,
    opacity: {
      default: 0,
      ":is([aria-sort] *)": 1,
      ":is(:focus-visible > *)": 1,
      ":is(:hover > *)": { default: null, "@media (hover: hover)": 1 },
    },
    rotate: { default: null, ':is([aria-sort="ascending"] *)': "180deg" },
    transitionProperty: "opacity, rotate",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
});

type RowAction =
  | { kind: "details" }
  | { kind: "select"; selected: boolean; toggle: () => void };

const RowActionContext = createContext<RowAction | null>(null);
const OPENS_DETAILS: RowAction = { kind: "details" };

export interface TableProps {
  label: string;
  /** Control columns move below each row heading when space is short. */
  layout?: "columns" | "controls" | "fields";
  /** Set to false where neighbors or a clipping edge leave no gutter for the row fills. */
  bleed?: boolean;
  /** Such as a height limit, which makes the rows scroll under their headings. */
  style?: CSSProperties;
  children: ReactNode;
}

function TableRoot({
  label,
  layout,
  bleed = true,
  style,
  children,
}: TableProps) {
  const { scroller, onScroll } = useViewPlace<HTMLDivElement>(label);
  return (
    <div {...stylex.props(styles.root, bleed && styles.bleed)} style={style}>
      <ScrollFrame
        ref={scroller}
        onScroll={onScroll}
        pinnedHeader
        pinnedStart
        render={
          <ScrollRegion
            label={label}
            styles={[styles.viewport, layout === "controls" && styles.controls]}
          />
        }
        contentElement={
          <table
            data-slot="table"
            data-table-layout={layout}
            role="table"
            {...stylex.props(
              styles.table,
              styles.block,
              layout === "fields" && styles.fields,
              type.uiMd,
            )}
          />
        }
      >
        <caption className="sr-only">{label}</caption>
        {children}
      </ScrollFrame>
    </div>
  );
}

function TableHeader({ children }: { children: ReactNode }) {
  return (
    <thead role="rowgroup" {...stylex.props(styles.header)}>
      <tr role="row">{children}</tr>
    </thead>
  );
}

export type SortDirection = "ascending" | "descending";

/**
 * Puts rows in the order of the column the reader picks, and of `fallback` until then.
 * Text starts from A and numbers from the largest. Missing values stay last either way.
 */
export function useTableSort<Row, Column extends string>(
  rows: readonly Row[],
  valueOf: (row: Row, column: Column) => string | number | undefined,
  {
    fallback,
    locale,
  }: {
    fallback: { column: Column; direction: SortDirection };
    locale: string;
  },
) {
  const [picked, setPicked] = useState<typeof fallback>();
  const sort = picked ?? fallback;
  const text = new Intl.Collator(locale, { numeric: true });
  const turn = sort.direction === "ascending" ? 1 : -1;
  return {
    rows: [...rows].sort((left, right) => {
      const a = valueOf(left, sort.column);
      const b = valueOf(right, sort.column);
      if (a === undefined || b === undefined) {
        return Number(a === undefined) - Number(b === undefined);
      }
      return (
        turn *
        (typeof a === "number" && typeof b === "number"
          ? a - b
          : text.compare(String(a), String(b)))
      );
    }),
    /** What makes a `Table.Column` sort by its values. */
    column: (name: Column) => ({
      id: name,
      sort: sort.column === name ? sort.direction : undefined,
      onSort: () => {
        const isText = rows.some(
          (row) => typeof valueOf(row, name) === "string",
        );
        const ascending =
          sort.column === name ? sort.direction === "descending" : isText;
        setPicked({
          column: name,
          direction: ascending ? "ascending" : "descending",
        });
      },
    }),
    reset: () => setPicked(undefined),
  };
}

export interface TableColumnProps {
  numeric?: boolean;
  /** Its cells name their rows, so it stays in view beside the scrolled columns. */
  isRowHeader?: boolean;
  /** The order the rows are in now, on the one column that decides it. */
  sort?: SortDirection;
  onSort?: () => void;
  children: ReactNode;
}

function TableColumn({
  numeric,
  isRowHeader,
  sort,
  onSort,
  children,
}: TableColumnProps) {
  return (
    <th
      scope="col"
      role="columnheader"
      aria-sort={sort}
      data-slot="table-column"
      {...stylex.props(
        styles.cell,
        numeric && styles.numeric,
        styles.column,
        isRowHeader && [styles.pinned, styles.pinnedColumn],
        type.uiSm,
      )}
    >
      {onSort ? (
        <ButtonPrimitive
          onClick={onSort}
          {...stylex.props(
            styles.sort,
            numeric && styles.sortNumeric,
            styles.ring,
          )}
        >
          {children}
          <Icon glyph={ArrowDown} size="xs" {...stylex.props(styles.arrow)} />
        </ButtonPrimitive>
      ) : (
        children
      )}
    </th>
  );
}

function TableBody({ children }: { children: ReactNode }) {
  return (
    <tbody role="rowgroup" {...stylex.props(styles.block)}>
      {children}
    </tbody>
  );
}

export type TableRowProps = Omit<
  ComponentPropsWithRef<"tr">,
  "className" | "style"
> &
  (
    | { details?: ReactNode; selected?: never; onSelectedChange?: never }
    | {
        details?: never;
        selected?: boolean;
        onSelectedChange?: (selected: boolean) => void;
      }
  );

/** Its `Table.RowHeader` opens the details, or selects the row. */
function TableRow({
  details,
  selected = false,
  onSelectedChange,
  children,
  ...props
}: TableRowProps) {
  const action: RowAction | null = onSelectedChange
    ? { kind: "select", selected, toggle: () => onSelectedChange(!selected) }
    : details
      ? OPENS_DETAILS
      : null;
  const row = (
    <tr
      data-slot="table-row"
      role="row"
      {...props}
      {...stylex.props(
        styles.row,
        action && styles.actionable,
        selected && styles.selected,
      )}
    >
      <RowActionContext value={action}>{children}</RowActionContext>
    </tr>
  );
  if (action?.kind !== "details") return row;
  return (
    <Disclosure render={({ children: rows }) => <>{rows}</>}>
      {row}
      <tr {...stylex.props(styles.detailRow)}>
        <td
          colSpan={Children.toArray(children).length}
          {...stylex.props(styles.detailCell)}
        >
          <Disclosure.Content>
            <div {...stylex.props(styles.detail)}>{details}</div>
          </Disclosure.Content>
        </td>
      </tr>
    </Disclosure>
  );
}

export interface TableRowHeaderProps {
  /** The row's value next to the largest one, 0 to 1, drawn behind its name. State it in a cell too. */
  bar?: number;
  /** Takes the width the other columns leave, for a sentence instead of a name. */
  fluid?: boolean;
  /** Names the row's button when its text cannot. */
  "aria-label"?: string;
  children: ReactNode;
}

function TableRowHeader({
  bar,
  fluid,
  children,
  "aria-label": label,
}: TableRowHeaderProps) {
  const action = use(RowActionContext);
  const button = {
    "aria-label": label,
    ...stylex.props(styles.button, styles.ring),
  };
  const name = (
    <span {...stylex.props(styles.name, fluid && styles.fluidName)}>
      {children}
    </span>
  );
  return (
    <th
      scope="row"
      role="rowheader"
      {...stylex.props(
        styles.cell,
        styles.rowHeader,
        fluid && styles.fluidHeader,
        styles.pinned,
        styles.rowCell,
        !!action && styles.holdsButton,
      )}
    >
      {bar !== undefined && bar > 0 && (
        <span
          aria-hidden
          style={{ width: `${Math.min(1, bar) * 100}%` }}
          {...stylex.props(styles.bar)}
        />
      )}
      {action?.kind === "details" ? (
        <Disclosure.Trigger render={<ButtonPrimitive />} {...button}>
          {name}
          <Disclosure.Indicator {...stylex.props(styles.indicator)} />
        </Disclosure.Trigger>
      ) : action ? (
        <ButtonPrimitive
          aria-pressed={action.selected}
          onClick={action.toggle}
          {...button}
        >
          {name}
        </ButtonPrimitive>
      ) : (
        name
      )}
    </th>
  );
}

export interface TableCellProps {
  numeric?: boolean;
  /** Holds a control instead of text. */
  control?: boolean;
  /** Makes the whole cell a button. */
  onClick?: () => void;
  /** Names that button when the value alone does not say what it does. */
  "aria-label"?: string;
  children?: ReactNode;
}

function TableCell({
  numeric,
  control,
  onClick,
  "aria-label": label,
  children,
}: TableCellProps) {
  return (
    <td
      role="cell"
      {...stylex.props(
        styles.cell,
        numeric && styles.numeric,
        control && styles.control,
        styles.rowCell,
        !!onClick && styles.holdsButton,
      )}
    >
      {control ? (
        <div {...stylex.props(styles.controlLine)}>{children}</div>
      ) : onClick ? (
        <ButtonPrimitive
          aria-label={label}
          onClick={onClick}
          {...stylex.props(styles.button, styles.cellButton, styles.ring)}
        >
          {children}
        </ButtonPrimitive>
      ) : (
        children
      )}
    </td>
  );
}

function ControlLabel({ children }: { children: ReactNode }) {
  return (
    <span aria-hidden {...stylex.props(styles.controlLabel, type.uiSm)}>
      {children}
    </span>
  );
}

/** Records compared column by column, with optional sorting, details and bars. */
export const Table = Object.assign(TableRoot, {
  Root: TableRoot,
  Header: TableHeader,
  Column: TableColumn,
  Body: TableBody,
  Row: TableRow,
  RowHeader: TableRowHeader,
  Cell: TableCell,
  ControlLabel,
});
