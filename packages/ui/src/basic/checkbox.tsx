import { Check, Minus } from "@flame/icons/react";
import { Checkbox as BaseCheckbox } from "@base-ui/react/checkbox";
import * as stylex from "@stylexjs/stylex";
import type { ComponentPropsWithRef, ReactNode } from "react";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import { color, edge, layout, motion, radius, surface } from "../tokens.stylex";
import { checkbox } from "./markers.stylex";

const corner = `calc(${radius.xs} * 0.75)`;

const styles = stylex.create({
  root: {
    "@layer components": {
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
  box: {
    "--mark": surface.accent,
    "--mark-hover": "var(--accent-hover)",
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
    outline: {
      [stylex.when.ancestor(":focus-visible", checkbox)]: "var(--focus-ring)",
    },
    outlineOffset: "var(--focus-ring-offset)",
    transitionProperty: "background-color, border-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
    "::before": {
      content: '""',
      position: "absolute",
      inset: 0,
      borderRadius: `calc(${corner} - ${edge.control})`,
      backgroundColor: {
        default: "var(--mark)",
        [stylex.when.ancestor(":hover", checkbox)]: "var(--mark-hover)",
      },
      opacity: 0,
      scale: 0.7,
      transitionProperty: "opacity, scale, background-color",
      transitionDuration: `${motion.color}, ${motion.fast}, ${motion.color}`,
      transitionTimingFunction: `${motion.easeState}, ${motion.easeOut}, ${motion.easeState}`,
      pointerEvents: "none",
    },
  },
  marked: {
    borderColor: {
      default: "var(--mark)",
      [stylex.when.ancestor(":hover", checkbox)]: "var(--mark-hover)",
    },
    backgroundColor: {
      default: "var(--mark)",
      [stylex.when.ancestor(":hover", checkbox)]: "var(--mark-hover)",
    },
    color: color.accentForeground,
    "::before": { opacity: 1, scale: 1 },
  },
  invalid: { borderColor: "var(--danger)" },
  invalidMarked: {
    "--mark": "var(--danger)",
    "--mark-hover": "var(--danger)",
    color: "var(--danger-foreground)",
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
  ComponentPropsWithRef<typeof BaseCheckbox.Root>,
  "children" | "nativeButton" | "render"
> {
  /** Names the checkbox beside it. Otherwise its field or `aria-label` does. */
  children?: ReactNode;
}

export function Checkbox({ children, className, ...props }: CheckboxProps) {
  return (
    <BaseCheckbox.Root
      data-slot="checkbox"
      {...props}
      className={composeClassName(
        (state) =>
          stylex.props(
            checkbox,
            styles.root,
            controlStyles.label,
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
                marked && styles.marked,
                valid === false &&
                  (marked ? styles.invalidMarked : styles.invalid),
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
