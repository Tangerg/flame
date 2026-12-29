import * as stylex from "@stylexjs/stylex";
import { formatBytes } from "./byte-size";
import { FileResult } from "./file-name";
import { type NoticeAction, NoticeControl } from "./notice";
import { ProgressBar } from "./progress-bar";
import { color, space, type } from "./tokens.stylex";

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
  amount: { color: color.muted, fontVariantNumeric: "tabular-nums" },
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

function amounts(locale: string, received: number, total: number) {
  const done = formatBytes(locale, received);
  const size = formatBytes(locale, total);
  if (received === total || done !== size)
    return { received: done, total: size };
  const bytes = new Intl.NumberFormat(locale, {
    style: "unit",
    unit: "byte",
    unitDisplay: "long",
  });
  return { received: bytes.format(received), total: bytes.format(total) };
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
  const amount = formatAmount(amounts(locale, received, total));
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
