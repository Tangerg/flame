import * as stylex from "@stylexjs/stylex";
import { useId, type ReactNode, type Ref } from "react";
import { controlStyles } from "../control.styles";
import { type } from "../tokens.stylex";
import {
  RadioGroupPrimitive,
  RadioPrimitive,
  type RadioGroupPrimitiveProps,
} from "./choice-primitive";
import { ItemHighlight } from "./item-highlight";
import { segmentStyles } from "./segment.styles";

const styles = stylex.create({
  // The thumb slides between the track and every label, so the segments share this
  // stacking context instead of opening their own.
  track: { isolation: "isolate", flexWrap: "wrap" },
  segment: { overflowWrap: "anywhere" },
  unavailable: { opacity: "var(--disabled-opacity)" },
  // The track already dims; fading each segment too would lift its thumb over the labels.
  inTrack: { opacity: 1 },
});

type SegmentValue = string | number | boolean;

export interface SegmentOption<Value extends SegmentValue> {
  value: Value;
  label: string;
  detail?: ReactNode;
  "aria-label"?: string;
}

export interface SegmentedControlProps<Value extends SegmentValue> extends Pick<
  RadioGroupPrimitiveProps<Value>,
  "ref" | "aria-label" | "aria-labelledby" | "aria-describedby" | "disabled"
> {
  options: readonly SegmentOption<Value>[];
  value: Value | null;
  onValueChange(value: NoInfer<Value>): void;
  selectedRef?: Ref<HTMLButtonElement>;
  size?: "sm" | "md";
}

export function SegmentedControl<Value extends SegmentValue>({
  options,
  value,
  onValueChange,
  selectedRef,
  size = "md",
  disabled = false,
  ...group
}: SegmentedControlProps<Value>) {
  const layoutId = useId();
  return (
    <RadioGroupPrimitive
      data-slot="segmented-control"
      {...group}
      value={value}
      onValueChange={onValueChange}
      disabled={disabled}
      {...stylex.props(
        segmentStyles.track,
        styles.track,
        size === "sm" && segmentStyles.small,
        disabled && styles.unavailable,
      )}
    >
      {options.map((option) => {
        const selected = option.value === value;
        return (
          <RadioPrimitive
            key={`${typeof option.value}:${option.value}`}
            ref={selected ? selectedRef : undefined}
            data-slot="segmented-control-item"
            aria-label={option["aria-label"]}
            value={option.value}
            {...stylex.props(
              segmentStyles.segment,
              styles.segment,
              controlStyles.ringInside,
              size === "sm" ? type.uiSm : type.uiMd,
              disabled && [segmentStyles.disabled, styles.inTrack],
              selected && segmentStyles.chosen,
            )}
          >
            {selected && (
              <ItemHighlight layoutId={layoutId} styles={segmentStyles.thumb} />
            )}
            {option.label}
            {option.detail}
          </RadioPrimitive>
        );
      })}
    </RadioGroupPrimitive>
  );
}
