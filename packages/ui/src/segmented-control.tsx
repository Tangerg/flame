import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import * as stylex from "@stylexjs/stylex";
import { useId, type ReactNode, type Ref } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { FieldOption } from "./form";
import { allowRadioSubmit } from "./form-attempt";
import { ItemHighlight } from "./item-highlight";
import {
  color,
  leading,
  motion,
  radius,
  space,
  surface,
  type,
  weight,
} from "./tokens.stylex";

const thumbRadius = `max(0px, calc(${radius.button} - ${space.s0_5}))`;

const styles = stylex.create({
  track: {
    position: "relative",
    // The thumb slides between the track and every label, so the segments share this
    // stacking context instead of opening their own.
    isolation: "isolate",
    display: "inline-flex",
    flexWrap: "wrap",
    width: "fit-content",
    maxWidth: "100%",
    minWidth: 0,
    boxSizing: "border-box",
    gap: space.s0_5,
    padding: space.s0_5,
    borderRadius: radius.button,
    backgroundColor: surface.default,
  },
  sm: {
    "--segment-height":
      "max(var(--control-height-sm, 1.75rem), var(--control-target-min, 0px))",
  },
  md: {
    "--segment-height":
      "max(var(--control-height-md, 2rem), var(--control-target-min, 0px))",
  },
  fullWidth: { display: "flex", width: "100%" },
  unavailable: { opacity: "var(--disabled-opacity)" },
  segment: {
    position: "relative",
    display: "inline-flex",
    alignItems: "center",
    justifyContent: "center",
    gap: space.s1_5,
    minWidth: 0,
    maxWidth: "100%",
    minHeight: `calc(var(--segment-height) - 2 * ${space.s0_5})`,
    // With the track's own inset the first label starts where a field's text does.
    paddingInline: `calc(${space.s3} - ${space.s0_5})`,
    borderRadius: thumbRadius,
    color: {
      default: color.muted,
      ':is([aria-checked="true"])': color.foreground,
      ":hover:not([aria-disabled=true], :disabled)": {
        default: null,
        "@media (hover: hover)": color.foreground,
      },
    },
    fontWeight: weight.medium,
    lineHeight: leading.snug,
    textAlign: "center",
    overflowWrap: "anywhere",
    userSelect: "none",
    cursor: {
      default: "var(--cursor-interactive)",
      ":is([aria-disabled=true], :disabled)": "var(--cursor-disabled)",
    },
    outline: {
      default: "none",
      "@media (forced-colors: active)": "revert-layer",
    },
    boxShadow: { ":focus-visible": "inset 0 0 0 2px var(--focus)" },
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  stretch: { flex: "1 1 auto" },
  // The track already dims; fading each segment too would lift its thumb over the labels.
  inTrack: { opacity: 1 },
  thumb: {
    borderRadius: thumbRadius,
    backgroundColor: surface.segment,
    boxShadow: "var(--surface-shadow)",
    // Forced colors drop the fill and shadow, and draw this outline instead.
    outlineWidth: 2,
    outlineStyle: "solid",
    outlineColor: "transparent",
    outlineOffset: -2,
  },
});

type SegmentValue = string | number | boolean;

export interface SegmentOption<Value extends SegmentValue> {
  value: Value;
  label: string;
  detail?: ReactNode;
  "aria-label"?: string;
}

export interface SegmentedControlProps<Value extends SegmentValue> extends Pick<
  RadioGroup.Props<Value>,
  "ref" | "aria-label" | "aria-labelledby" | "aria-describedby" | "disabled"
> {
  options: readonly SegmentOption<Value>[];
  value: Value | null;
  onValueChange(value: NoInfer<Value>): void;
  selectedRef?: Ref<HTMLButtonElement>;
  size?: "sm" | "md";
  fullWidth?: boolean;
}

export function SegmentedControl<Value extends SegmentValue>({
  options,
  value,
  onValueChange,
  selectedRef,
  size = "md",
  fullWidth = false,
  disabled = false,
  ...group
}: SegmentedControlProps<Value>) {
  const layoutId = useId();
  return (
    <RadioGroup<Value | null>
      data-slot="segmented-control"
      {...group}
      value={value}
      onValueChange={(next) => {
        if (next !== null) onValueChange(next);
      }}
      disabled={disabled}
      {...stylex.props(
        styles.track,
        styles[size],
        fullWidth && styles.fullWidth,
        disabled && styles.unavailable,
      )}
    >
      {options.map((option) => {
        const selected = option.value === value;
        return (
          <FieldOption key={`${typeof option.value}:${option.value}`}>
            <Radio.Root
              data-slot="segmented-control-item"
              aria-label={option["aria-label"]}
              onKeyDown={allowRadioSubmit}
              value={option.value}
              nativeButton
              render={
                <ButtonPrimitive
                  ref={selected ? selectedRef : undefined}
                  aria-labelledby={undefined}
                />
              }
              {...stylex.props(
                styles.segment,
                size === "sm" ? type.uiSm : type.uiMd,
                fullWidth && styles.stretch,
                disabled && styles.inTrack,
              )}
            >
              {selected && (
                <ItemHighlight layoutId={layoutId} styles={styles.thumb} />
              )}
              {option.label}
              {option.detail}
            </Radio.Root>
          </FieldOption>
        );
      })}
    </RadioGroup>
  );
}
