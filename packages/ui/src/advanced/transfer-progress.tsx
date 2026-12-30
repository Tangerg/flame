import * as stylex from "@stylexjs/stylex";
import { formatBytes } from "../byte-size";
import { FileResult } from "../basic/file-name";
import { type NoticeAction, NoticeControl } from "./notice";
import { ProgressBar } from "../basic/progress-bar";
import { color, space, type } from "../tokens.stylex";

const styles = stylex.create({
  root: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    minWidth: 0,
    gap: space.s2,
  },
  row: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s2,
    minWidth: 0,
    overflowWrap: "anywhere",
  },
  info: { flex: "1 1 14rem" },
  name: { display: "flex", minWidth: 0, flex: "1 1 10rem" },
  amount: {
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
    whiteSpace: "nowrap",
  },
});

export interface TransferProgressProps {
  label: string;
  locale: string;
  received: number;
  total: number;
  formatAmount(values: { received: string; total: string }): string;
  filename?: string;
  cancel?: {
    label: string;
    onClick(): void;
    finalFocus?: NoticeAction["finalFocus"];
  };
}

export function TransferProgress({
  label,
  locale,
  received,
  total,
  formatAmount,
  filename,
  cancel,
}: TransferProgressProps) {
  const amount = formatAmount({
    received: formatBytes(
      locale,
      received,
      received < total ? "floor" : undefined,
    ),
    total: formatBytes(locale, total),
  });
  return (
    <div
      data-slot="transfer-progress"
      aria-live="off"
      {...stylex.props(styles.root, type.uiSm)}
    >
      <div {...stylex.props(styles.row)}>
        <div {...stylex.props(styles.row, styles.info)}>
          <span {...stylex.props(styles.name)}>
            {filename ? <FileResult path={filename} /> : label}
          </span>
          <span aria-hidden="true" {...stylex.props(styles.amount)}>
            {amount}
          </span>
        </div>
        {cancel && received < total && <NoticeControl {...cancel} />}
      </div>
      <ProgressBar
        aria-label={filename ?? label}
        aria-valuetext={amount}
        locale={locale}
        size="sm"
        value={received}
        max={total}
      />
    </div>
  );
}
