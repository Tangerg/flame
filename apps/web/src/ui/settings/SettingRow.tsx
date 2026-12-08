import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import { type as typeStep, rowInset } from "@flame/ui/tokens.stylex";
import { color, layout, weight } from "@flame/ui/tokens.stylex";
import { settingStyles as ss } from "@/ui/settings/settingStyles";

const compact = "@container (max-width: 35rem)";
const blockPadding = `var(--setting-row-padding, ${layout.rowPadding})`;
const styles = stylex.create({
  row: {
    display: { default: "grid", [compact]: "flex" },
    gridTemplateColumns: "var(--setting-row-columns, minmax(0, 1fr) auto)",
    flexWrap: "wrap",
    columnGap: layout.sectionGap,
    rowGap: layout.contentGap,
    paddingInline: rowInset.inline,
    paddingBlock: blockPadding,
    // Rows with a switch or slider keep the pitch of rows holding an md field.
    minHeight: `calc(2 * ${blockPadding} + max(var(--control-height-md), var(--control-target-min)))`,
    minWidth: 0,
  },
  top: { alignItems: "flex-start" },
  centre: { alignContent: "center", alignItems: "center" },
  copy: { flex: "1 1 auto", minWidth: 0, overflowWrap: "anywhere" },
  name: { color: color.foreground, fontWeight: weight.medium },
  control: {
    minWidth: 0,
    maxWidth: "100%",
    justifySelf: "var(--setting-row-control-align, end)",
    marginInlineStart: { default: null, [compact]: "auto" },
  },
});

export function SettingRow({
  label,
  labelId,
  sub,
  align = "center",
  children,
}: {
  label: string;
  labelId?: string;
  sub?: ReactNode;
  align?: "start" | "center";
  children?: ReactNode;
}) {
  return (
    <div
      data-focus-unit=""
      {...stylex.props(
        styles.row,
        align === "center" && styles.centre,
        align === "start" && styles.top,
      )}
    >
      <div {...stylex.props(styles.copy)}>
        <div id={labelId} {...stylex.props(styles.name, typeStep.uiMd)}>
          {label}
        </div>
        {sub != null && <div {...stylex.props(ss.hintSpaced, typeStep.uiSm)}>{sub}</div>}
      </div>
      {children != null && <div {...stylex.props(styles.control)}>{children}</div>}
    </div>
  );
}
