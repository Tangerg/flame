import * as stylex from "@stylexjs/stylex";
import { type StyleXArray, type StyleXStyles } from "@stylexjs/stylex";
import { type Ref } from "react";
import { face, type as typeStep } from "@flame/ui/tokens.stylex";
import { FilePath } from "@flame/ui";
import { vocab } from "@flame/ui/vocabulary";
interface ToolTextValue {
  kind: "path" | "machine" | "prose";
  value: string;
}

export function ToolText({
  ref,
  value,
  styles,
  wrap = false,
}: {
  ref?: Ref<HTMLSpanElement>;
  value: ToolTextValue;
  styles?: StyleXArray<StyleXStyles | null | false>;
  wrap?: boolean;
}) {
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
