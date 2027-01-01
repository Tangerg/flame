import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ReactElement } from "react";
import { Icon, type IconGlyph } from "./font-scale";
import { Input, type InputProps } from "./text-field";
import { color, layout, space } from "../tokens.stylex";

const styles = stylex.create({
  group: {
    "@layer components": {
      position: "relative",
      display: "flex",
      alignItems: "center",
      minWidth: 0,
    },
  },
  glyph: {
    position: "absolute",
    insetInlineStart: space.s3,
    pointerEvents: "none",
    color: color.muted,
  },
  action: { position: "absolute", insetInlineEnd: space.s1, display: "flex" },
  afterGlyph: { paddingInlineStart: space.s9 },
  beforeAction: {
    paddingInlineEnd: `calc(${layout.controlHeightXs} + 2 * ${space.s1})`,
  },
});

export interface InputGroupProps extends Omit<
  InputProps,
  "face" | "fullWidth" | "hang" | "numeric"
> {
  /** Says at its start what the field takes. */
  glyph?: IconGlyph;
  /** An `xs` button at its end that acts on the value. */
  action?: ReactElement;
}

/**
 * A text field with an icon or a button inside its edge. `className` and `style`
 * place the whole field; everything else is the input's.
 */
export function InputGroup({
  glyph,
  action,
  className,
  style,
  ...input
}: InputGroupProps) {
  return (
    <div
      data-slot="input-group"
      style={style}
      className={clsx(stylex.props(styles.group).className, className)}
    >
      <Input
        {...input}
        fullWidth
        {...stylex.props(
          glyph && styles.afterGlyph,
          action && styles.beforeAction,
        )}
      />
      {glyph && (
        <Icon glyph={glyph} size="sm" {...stylex.props(styles.glyph)} />
      )}
      {action && <span {...stylex.props(styles.action)}>{action}</span>}
    </div>
  );
}
