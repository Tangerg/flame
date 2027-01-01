import { Check, Minus } from "@flame/icons/react";
import { Checkbox as BaseCheckbox } from "@base-ui/react/checkbox";
import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef, ReactNode } from "react";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import {
  color,
  edge,
  fontSize,
  layout,
  motion,
  radius,
  surface,
} from "../tokens.stylex";

const corner = `calc(${radius.xs} * 0.75)`;

const styles = stylex.create({
  root: {
    "@layer components": {
      // The box shows what the pointer and the keyboard do to the whole control.
      "--checkbox-fill": {
        default: surface.accent,
        ":hover": "var(--accent-hover)",
      },
      "--checkbox-ink": color.accentForeground,
      "--checkbox-ring": {
        default: "none",
        ":focus-visible": "var(--focus-ring)",
      },
      display: "flex",
      alignItems: "center",
      gap: layout.contentGap,
      width: "fit-content",
      minWidth: 0,
      cursor: "var(--cursor-interactive)",
      userSelect: "none",
      outline: "none",
    },
  },
  small: { "@layer components": { fontSize: fontSize.uiSm } },
  invalid: {
    "@layer components": {
      "--checkbox-fill": "var(--danger)",
      "--checkbox-ink": "var(--danger-foreground)",
    },
  },
  box: {
    position: "relative",
    display: "inline-grid",
    placeItems: "center",
    placeContent: "center",
    flexShrink: 0,
    width: "1rem",
    height: "1rem",
    borderRadius: corner,
    borderStyle: "solid",
    borderWidth: edge.control,
    borderColor: surface.controlEdge,
    backgroundColor: surface.canvas,
    outline: "var(--checkbox-ring)",
    outlineOffset: "var(--focus-ring-offset)",
    transitionProperty: "background-color, border-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
    "::before": {
      content: '""',
      position: "absolute",
      inset: 0,
      borderRadius: `calc(${corner} - ${edge.control})`,
      backgroundColor: "var(--checkbox-fill)",
      opacity: 0,
      scale: 0.7,
      transitionProperty: "opacity, scale, background-color",
      transitionDuration: `${motion.color}, ${motion.fast}, ${motion.color}`,
      transitionTimingFunction: `${motion.easeState}, ${motion.easeOut}, ${motion.easeState}`,
      pointerEvents: "none",
    },
  },
  edged: { borderColor: "var(--checkbox-fill)" },
  marked: {
    backgroundColor: "var(--checkbox-fill)",
    color: "var(--checkbox-ink)",
    "::before": { opacity: 1, scale: 1 },
  },
  // Both marks share the box, so one can take over from the other.
  glyph: { gridArea: "1 / 1", position: "relative" },
  partial: {
    opacity: 0,
    transitionProperty: "opacity",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  shown: { opacity: 1 },
});

export interface CheckboxProps extends Omit<
  ComponentPropsWithRef<"span">,
  "children" | "defaultValue"
> {
  checked?: boolean;
  onCheckedChange?(checked: boolean): void;
  /** Stands for several, of which only some are checked. */
  indeterminate?: boolean;
  /** That of the other controls in its row. */
  size?: "sm" | "md";
  disabled?: boolean;
  /** Names the checkbox beside it. Otherwise its field or `aria-label` does. */
  children?: ReactNode;
}

export function Checkbox({
  children,
  size = "md",
  className,
  onCheckedChange,
  ...props
}: CheckboxProps) {
  return (
    <BaseCheckbox.Root
      data-slot="checkbox"
      {...props}
      onCheckedChange={(checked) => onCheckedChange?.(checked)}
      className={composeClassName(
        (state) =>
          stylex.props(
            styles.root,
            state.valid === false && styles.invalid,
            controlStyles.label,
            size === "sm" && styles.small,
            state.disabled && controlStyles.disabled,
          ).className,
        className,
      )}
      render={(root, { checked, indeterminate, valid }) => {
        const marked = checked || indeterminate;
        return (
          <span {...root}>
            <span
              {...stylex.props(
                styles.box,
                (marked || valid === false) && styles.edged,
                marked && styles.marked,
              )}
            >
              <Check
                {...stylex.props(
                  styles.glyph,
                  controlStyles.checkmark,
                  checked && !indeterminate && controlStyles.checked,
                )}
              />
              <Minus
                size={14}
                {...stylex.props(
                  styles.glyph,
                  styles.partial,
                  indeterminate && styles.shown,
                )}
              />
            </span>
            {children}
          </span>
        );
      }}
    />
  );
}
