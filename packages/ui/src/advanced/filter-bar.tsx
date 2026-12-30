import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { SearchField, type SearchFieldProps } from "../basic/search-field";
import { SurfaceContext } from "../surface-context";
import { layout, space } from "../tokens.stylex";

const styles = stylex.create({
  // The whole bar hangs by the row bleed: whichever control starts a line,
  // after any wrap, puts its fill on the panel fill line and its glyph or text
  // on the column edge (see RecordGroup).
  root: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    gap: layout.controlGap,
    minWidth: 0,
    marginInlineStart: `calc(-1 * ${space.s3})`,
  },
  // Sized by its search and actions, so the filters wrap to the next line before
  // the actions break away from the search, keeping reading and focus order.
  lead: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    flex: "1 1 auto",
    minWidth: 0,
  },
  search: { flex: "1 1 12rem", width: "12rem", minWidth: 0 },
  actions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: layout.controlGap,
    flexShrink: 0,
    maxWidth: "100%",
  },
  options: {
    display: "flex",
    flexWrap: "wrap",
    // In the Dock a longer selection must not push the results down a row.
    flexBasis: { default: "auto", "@container (max-width: 600px)": "100%" },
    minHeight: "var(--control-height-md)",
    gap: layout.controlGap,
    alignItems: "center",
    minWidth: 0,
  },
});

export interface FilterBarProps {
  label: string;
  /** Chooses among several lists. It comes first, as it decides what is searched. */
  lists?: ReactNode;
  search: Pick<
    SearchFieldProps,
    | "id"
    | "ref"
    | "disabled"
    | "placeholder"
    | "value"
    | "onValueChange"
    | "onKeyDown"
  > & { label: string; clearLabel: string };
  actions?: ReactNode;
  /** What narrows the list further. */
  children?: ReactNode;
}

export function FilterBar({
  label,
  lists,
  search: { label: searchLabel, ...query },
  actions,
  children,
}: FilterBarProps) {
  return (
    <SurfaceContext value>
      <div role="group" aria-label={label} {...stylex.props(styles.root)}>
        {lists}
        <div {...stylex.props(styles.lead)}>
          <div {...stylex.props(styles.search)}>
            <SearchField {...query} aria-label={searchLabel} />
          </div>
          {actions && <div {...stylex.props(styles.actions)}>{actions}</div>}
        </div>
        {children && <div {...stylex.props(styles.options)}>{children}</div>}
      </div>
    </SurfaceContext>
  );
}
