import * as stylex from "@stylexjs/stylex";
import { type StyleXArray, type StyleXStyles } from "@stylexjs/stylex";
import { type Ref } from "react";
import { face, type as typeStep } from "@flame/ui/tokens.stylex";
import { FilePath } from "@/ui/atoms/file-path";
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
  nativeTitle = true,
}: {
  ref?: Ref<HTMLSpanElement>;
  value: ToolTextValue;
  styles?: StyleXArray<StyleXStyles | null | false>;
  wrap?: boolean;
  nativeTitle?: boolean;
}) {
  const machine = value.kind !== "prose";
  if (value.kind === "path") {
    return (
      <FilePath
        ref={ref}
        path={value.value}
        className={stylex.props(face.mono, typeStep.code, styles).className}
        wrap={wrap}
        nativeTitle={nativeTitle}
      />
    );
  }
  return (
    <span
      ref={ref}
      {...stylex.props(
        wrap ? [vocab.min, vocab.wrapText] : vocab.truncate,
        machine && [face.mono, typeStep.code],
        styles,
      )}
      title={nativeTitle ? value.value : undefined}
    >
      {value.value}
    </span>
  );
}
