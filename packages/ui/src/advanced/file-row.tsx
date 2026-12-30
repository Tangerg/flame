import * as stylex from "@stylexjs/stylex";
import type { RefCallback } from "react";
import { ButtonPrimitive } from "../basic/button-primitive";
import { DiffFileTooltip } from "./diff-files";
import { FileIcon } from "../basic/file-icon";
import { ReviewCounts, ReviewPath, type ReviewFile } from "./review";
import { color, motion, radius, space, surface } from "../tokens.stylex";
import { vocab } from "../vocabulary";

export const fileRow = stylex.create({
  row: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    width: "100%",
    minWidth: 0,
    minHeight: "max(var(--control-height-md), var(--control-target-min))",
    paddingInline: space.s2_5,
    borderWidth: 0,
    borderRadius: radius.row,
    color: color.foreground,
    textAlign: "start",
    backgroundColor: "transparent",
  },
  action: {
    backgroundColor: {
      default: "transparent",
      ":hover": { default: null, "@media (hover: hover)": surface.hover },
    },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  // A row with controls of its own: the button covers the row and they lie above it.
  host: { position: "relative", isolation: "isolate" },
  cover: {
    "--row-ring": {
      default: "none",
      ":focus-visible": "var(--focus-ring)",
    },
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    width: "100%",
    minWidth: 0,
    padding: 0,
    borderWidth: 0,
    color: "inherit",
    backgroundColor: "transparent",
    font: "inherit",
    textAlign: "start",
    outline: "none",
    "::after": {
      content: '""',
      position: "absolute",
      inset: 0,
      borderRadius: "inherit",
      outline: "var(--row-ring)",
      outlineOffset: "var(--focus-inset-offset)",
    },
  },
});

export type FileSummary = Pick<
  ReviewFile,
  "path" | "previous" | "status" | "added" | "removed"
>;

export function FileTitle({ file }: { file: FileSummary }) {
  return (
    <>
      <FileIcon
        path={file.path}
        size="md"
        {...stylex.props(vocab.muted, vocab.hold)}
      />
      <ReviewPath {...file} />
    </>
  );
}

export function FileLabel({ file }: { file: FileSummary }) {
  return (
    <>
      <FileTitle file={file} />
      <ReviewCounts {...file} />
    </>
  );
}

export function FileRow({
  file,
  onOpen,
  tabIndex = 0,
  ref,
}: {
  file: FileSummary;
  onOpen?(origin: HTMLButtonElement): void;
  tabIndex?: number;
  ref?: RefCallback<HTMLElement>;
}) {
  return (
    <DiffFileTooltip file={file}>
      {onOpen ? (
        <ButtonPrimitive
          ref={ref}
          tabIndex={tabIndex}
          onClick={({ currentTarget }) => onOpen(currentTarget)}
          {...stylex.props(fileRow.row, fileRow.action)}
        >
          <FileLabel file={file} />
        </ButtonPrimitive>
      ) : (
        <div
          ref={ref}
          tabIndex={file.previous ? 0 : ref ? -1 : undefined}
          data-focus-inset=""
          {...stylex.props(fileRow.row)}
        >
          <FileLabel file={file} />
        </div>
      )}
    </DiffFileTooltip>
  );
}
