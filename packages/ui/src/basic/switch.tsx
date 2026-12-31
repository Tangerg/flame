import { Switch as BaseSwitch } from "@base-ui/react/switch";
import * as stylex from "@stylexjs/stylex";
import { useState, type ComponentPropsWithRef, type ReactNode } from "react";
import { composeClassName } from "../class-name";
import { controlStyles } from "../control.styles";
import {
  color,
  layout,
  motion,
  radius,
  space,
  surface,
} from "../tokens.stylex";
import { usePressFeedback } from "./press-feedback";
import { Spinner } from "./spinner";

const trackHeight = "1.25rem";
const thumbWidth = "1.375rem";

const styles = stylex.create({
  root: {
    "@layer components": {
      "--switch-thumb-scale": {
        default: 1,
        ':not([aria-disabled="true"], [aria-readonly="true"]):active':
          motion.pressThumb,
      },
      // The track shows what the pointer and the keyboard do to the whole control.
      "--switch-track": {
        default: surface.default,
        ":is(:hover, :active)": `color-mix(in oklab, ${surface.default}, transparent 20%)`,
      },
      "--switch-ring": {
        default: "none",
        ":focus-visible": "var(--focus-ring)",
        "@media (forced-colors: active)": {
          default: "1px solid ButtonText",
          ":focus-visible": "var(--focus-ring)",
        },
      },
      "--switch-ring-offset": {
        default: "0px",
        ":focus-visible": "var(--focus-ring-offset)",
      },
      display: "flex",
      flexShrink: 0,
      alignItems: "center",
      gap: layout.contentGap,
      width: "fit-content",
      minWidth: 0,
      cursor: "var(--cursor-interactive)",
      userSelect: "none",
      outline: "none",
    },
  },
  labeled: { "@layer components": { flexShrink: 1 } },
  pressed: {
    "@layer components": { "--switch-thumb-scale": motion.pressThumb },
  },
  pending: { "@layer components": { cursor: "progress" } },
  checked: {
    "@layer components": {
      "--switch-track": {
        default: surface.accent,
        ":is(:hover, :active)": "var(--accent-hover)",
      },
    },
  },
  track: {
    position: "relative",
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    width: "2.5rem",
    height: trackHeight,
    borderRadius: radius.sm,
    backgroundColor: "var(--switch-track)",
    outline: "var(--switch-ring)",
    outlineOffset: "var(--switch-ring-offset)",
    transitionProperty: "background-color",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeState,
  },
  thumb: {
    position: "relative",
    insetInlineStart: space.s0_5,
    display: "grid",
    placeItems: "center",
    width: thumbWidth,
    height: `calc(${trackHeight} - 2 * ${space.s0_5})`,
    borderRadius: radius.xs,
    backgroundColor: "white",
    color: "black",
    boxShadow: "var(--field-shadow)",
    outline: { "@media (forced-colors: active)": "2px solid ButtonText" },
    outlineOffset: { "@media (forced-colors: active)": -2 },
    scale: "var(--switch-thumb-scale)",
    transitionProperty: "inset-inline-start, scale",
    transitionDuration: `${motion.med}, ${motion.fast}`,
    transitionTimingFunction: `${motion.easeOut}, ${motion.easeState}`,
  },
  checkedThumb: {
    insetInlineStart: `calc(100% - ${thumbWidth} - ${space.s0_5})`,
    color: color.accent,
    boxShadow: "0 0 1px rgb(0 0 0 / 30%), 0 2px 10px rgb(0 0 0 / 6%)",
  },
  disabledThumb: {
    backgroundColor: `color-mix(in oklab, ${color.foreground} 20%, transparent)`,
  },
  disabledCheckedThumb: { opacity: 0.4 },
});

export interface SwitchProps extends Omit<
  ComponentPropsWithRef<typeof BaseSwitch.Root>,
  "children" | "nativeButton" | "onCheckedChange" | "readOnly" | "render"
> {
  /** Names the switch beside it. Otherwise its field or `aria-label` does. */
  children?: ReactNode;
  /**
   * A change that waits for its owner returns a promise. Until it settles the
   * switch keeps its place and the user's focus, and takes no other change.
   */
  onCheckedChange?(checked: boolean): void | Promise<unknown>;
}

export function Switch({
  children,
  className,
  disabled = false,
  onCheckedChange,
  ...props
}: SwitchProps) {
  const press = usePressFeedback(props);
  const [pending, setPending] = useState(false);
  async function change(checked: boolean) {
    const settlement = onCheckedChange?.(checked);
    if (!(settlement instanceof Promise)) return;
    setPending(true);
    try {
      await settlement;
    } finally {
      setPending(false);
    }
  }
  return (
    <BaseSwitch.Root
      data-slot="switch"
      aria-busy={pending || undefined}
      {...props}
      {...press.events}
      disabled={disabled && !pending}
      readOnly={pending}
      onCheckedChange={(checked) => void change(checked)}
      className={composeClassName(
        (state) =>
          stylex.props(
            styles.root,
            state.checked && styles.checked,
            controlStyles.label,
            !!children && styles.labeled,
            press.pressed &&
              !state.disabled &&
              !state.readOnly &&
              styles.pressed,
            state.readOnly && styles.pending,
            state.disabled && controlStyles.disabled,
          ).className,
        className,
      )}
      render={(root, { checked, disabled: off }) => (
        <span {...root}>
          <span {...stylex.props(styles.track)}>
            <span
              {...stylex.props(
                styles.thumb,
                checked && styles.checkedThumb,
                off &&
                  (checked
                    ? styles.disabledCheckedThumb
                    : styles.disabledThumb),
              )}
            >
              {pending && <Spinner size="xs" isDelayed />}
            </span>
          </span>
          {children}
        </span>
      )}
    />
  );
}
