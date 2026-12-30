import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { face, type as typeStep } from "../tokens.stylex";
import { FilePath } from "./file-path";
import { vocab } from "../vocabulary";

export interface ActivityValue {
  kind: "path" | "machine" | "prose";
  value: string;
}

export function ActivityText({
  ref,
  value: input,
  styles,
  wrap = false,
}: {
  ref?: Ref<HTMLSpanElement>;
  value: string | ActivityValue;
  styles?: stylex.StyleXArray<stylex.StyleXStyles | null | false>;
  wrap?: boolean;
}) {
  const value =
    typeof input === "string" ? { kind: "prose", value: input } : input;
  if (value.kind === "path") {
    return (
      <FilePath
        ref={ref}
        path={value.value}
        className={stylex.props(styles).className}
        variant={wrap ? "wrap" : "compact"}
      />
    );
  }
  return (
    <span
      ref={ref}
      {...stylex.props(
        wrap ? [vocab.min, vocab.wrapText] : vocab.truncate,
        value.kind === "machine" && [face.mono, typeStep.code],
        styles,
      )}
    >
      {value.value}
    </span>
  );
}
