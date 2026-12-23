import { ArrowDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  Children,
  createContext,
  use,
  type ComponentPropsWithRef,
  type CSSProperties,
  type ReactNode,
} from "react";
import { ButtonPrimitive } from "./button-primitive";
import { Disclosure } from "./disclosure";
import { Icon } from "./font-scale";
import { ScrollRegion } from "./scroll-region";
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
} from "./tokens.stylex";

const scrolledInline = ":is([data-scrolled-inline])";
const scrolledBlock = ":is([data-scrolled-block])";
// Narrower than this, a pinned column would leave too little room for the others.
const canPin = "@container table (min-width: 22rem)";

const styles = stylex.create({
  viewport: {
    containerName: "table",
    containerType: "inline-size",
    paddingBlock: 0,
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
  // Row text sits on the column's edge; fills and the share bars reach into the gutter.
  bleed: { marginInline: `calc(-1 * ${space.s3})`, maxWidth: "none" },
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
    minWidth: "8ch",
    maxWidth: "36ch",
    paddingBlock: layout.controlGap,
    paddingInline: space.s3,
    textAlign: "start",
    verticalAlign: "baseline",
    overflowWrap: "break-word",
    fontWeight: weight.regular,
  },
  numeric: { textAlign: "end", whiteSpace: "nowrap" },
  column: {
    position: "sticky",
    insetBlockStart: 0,
    zIndex: 2,
    verticalAlign: "bottom",
    color: color.muted,
    fontWeight: weight.medium,
    backgroundColor: "var(--cover)",
    boxShadow: "0 1px 0 var(--edge-block)",
  },
  // The share bar is placed against its cell, pinned or not.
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
    width: "max-content",
    maxWidth: "min(36ch, 45cqi)",
    overflowWrap: "anywhere",
  },
  row: { "--row-fill": "transparent" },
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
  // Its button fills the cell, which leaves no dead edge around the text.
  holdsButton: { paddingBlock: 0, paddingInline: 0 },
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
    paddingInline: space.s3,
    borderRadius: radius.row,
    fontWeight: "inherit",
    lineHeight: "inherit",
    boxShadow: { ":focus-visible": "inset 0 0 0 2px var(--focus)" },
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
  share: {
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
  sort: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    maxWidth: "100%",
    marginBlock: `calc(-1 * ${space.s1})`,
    paddingBlock: space.s1,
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
    boxShadow: {
      ":focus-visible": `0 0 0 2px var(--focus)`,
    },
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  // The arrow leads a numeric heading, which keeps the heading over its numbers.
  sortNumeric: { flexDirection: "row-reverse", marginInlineStart: "auto" },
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
  /** Set to false where neighbors or a clipping edge leave no gutter for the row fills. */
  bleed?: boolean;
  /** Such as a height limit, which makes the rows scroll under their headings. */
  style?: CSSProperties;
  children: ReactNode;
}

function TableRoot({ label, bleed = true, style, children }: TableProps) {
  return (
    <ScrollRegion
      label={label}
      style={style}
      styles={[styles.viewport, bleed && styles.bleed]}
      onScroll={({ currentTarget: region }) => {
        region.toggleAttribute("data-scrolled-inline", region.scrollLeft !== 0);
        region.toggleAttribute("data-scrolled-block", region.scrollTop > 0);
      }}
    >
      <table data-slot="table" {...stylex.props(styles.table, type.uiMd)}>
        <caption className="sr-only">{label}</caption>
        {children}
      </table>
    </ScrollRegion>
  );
}

function TableHeader({ children }: { children: ReactNode }) {
  return (
    <thead>
      <tr>{children}</tr>
    </thead>
  );
}

export type SortDirection = "ascending" | "descending";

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
          {...stylex.props(styles.sort, numeric && styles.sortNumeric)}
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
  return <tbody>{children}</tbody>;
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
  /** The row's part of the whole, 0 to 1, drawn behind its name. State it in a cell too. */
  share?: number;
  /** Names the row's button when its text cannot. */
  "aria-label"?: string;
  children: ReactNode;
}

function TableRowHeader({
  share,
  children,
  "aria-label": label,
}: TableRowHeaderProps) {
  const action = use(RowActionContext);
  const button = {
    "aria-label": label,
    ...stylex.props(styles.button),
  };
  const name = <span {...stylex.props(styles.name)}>{children}</span>;
  return (
    <th
      scope="row"
      {...stylex.props(
        styles.cell,
        styles.rowHeader,
        styles.pinned,
        styles.rowCell,
        !!action && styles.holdsButton,
      )}
    >
      {share !== undefined && share > 0 && (
        <span
          aria-hidden
          style={{ width: `${Math.min(1, share) * 100}%` }}
          {...stylex.props(styles.share)}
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
  /** Makes the whole cell a button. */
  onClick?: () => void;
  /** Names that button when the value alone does not say what it does. */
  "aria-label"?: string;
  children?: ReactNode;
}

function TableCell({
  numeric,
  onClick,
  "aria-label": label,
  children,
}: TableCellProps) {
  return (
    <td
      {...stylex.props(
        styles.cell,
        numeric && styles.numeric,
        styles.rowCell,
        !!onClick && styles.holdsButton,
      )}
    >
      {onClick ? (
        <ButtonPrimitive
          aria-label={label}
          onClick={onClick}
          {...stylex.props(styles.button, styles.cellButton)}
        >
          {children}
        </ButtonPrimitive>
      ) : (
        children
      )}
    </td>
  );
}

/** Records compared column by column, with optional sorting, details and shares. */
export const Table = Object.assign(TableRoot, {
  Root: TableRoot,
  Header: TableHeader,
  Column: TableColumn,
  Body: TableBody,
  Row: TableRow,
  RowHeader: TableRowHeader,
  Cell: TableCell,
});
