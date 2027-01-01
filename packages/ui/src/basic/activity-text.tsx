import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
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
  wrap = false,
  className,
}: {
  ref?: Ref<HTMLSpanElement>;
  value: string | ActivityValue;
  wrap?: boolean;
  className?: string;
}) {
  const value =
    typeof input === "string" ? { kind: "prose", value: input } : input;
  if (value.kind === "path") {
    return (
      <FilePath
        ref={ref}
        path={value.value}
        className={className}
        variant={wrap ? "wrap" : "compact"}
      />
    );
  }
  const styled = stylex.props(
    wrap ? [vocab.min, vocab.wrapText] : vocab.truncate,
    value.kind === "machine" && [face.mono, typeStep.code],
  );
  return (
    <span ref={ref} className={clsx(styled.className, className)}>
      {value.value}
    </span>
  );
}
