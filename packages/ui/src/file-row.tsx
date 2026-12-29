import * as stylex from "@stylexjs/stylex";
import type { RefCallback } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { DiffFileTooltip } from "./diff-files";
import { FileIcon } from "./file-icon";
import { ReviewCounts, ReviewPath, type ReviewFile } from "./review";
import { color, motion, radius, space, surface } from "./tokens.stylex";
import { vocab } from "./vocabulary";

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
});

export type FileSummary = Pick<
  ReviewFile,
  "path" | "previous" | "status" | "added" | "removed"
>;

export function FileLabel({ file }: { file: FileSummary }) {
  return (
    <>
      <FileIcon
        path={file.path}
        size="md"
        {...stylex.props(vocab.muted, vocab.hold)}
      />
      <ReviewPath {...file} />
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
