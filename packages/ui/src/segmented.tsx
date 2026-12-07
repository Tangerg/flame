import { useId, type AriaAttributes, type Ref } from "react";
import { motion as anim } from "motion/react";
import { ItemHighlight } from "./item-highlight";
import * as stylex from "@stylexjs/stylex";
import { clsx as cn } from "clsx";
import {
  color,
  layout,
  motion,
  radius,
  space,
  surface,
  type as typeStep,
  weight,
} from "./tokens.stylex";
import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";

export interface SegmentedOption<T> {
  value: T;
  label: string;
}

const styles = stylex.create({
  root: {
    display: "inline-flex",
    width: "fit-content",
    maxWidth: "100%",
    // Under a form label it hangs like a boxed field (FormField sets --field-hang).
    marginInlineStart: {
      default: 0,
      ":first-child": "calc(-1 * var(--field-hang, 0px))",
    },
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s0_5,
    borderRadius: radius.segmented,
    padding: layout.segmentInset,
    backgroundColor: surface.sunken,
    boxShadow: "var(--shadow-well)",
  },
  option: {
    position: "relative",
    isolation: "isolate",
    // With the root padding the whole control is one md control tall, like a Select.
    minHeight: `calc(max(var(--control-height-md), var(--control-target-min)) - 2 * ${layout.segmentInset})`,
    borderRadius: radius.segment,
    borderWidth: 0,
    backgroundColor: "transparent",
    paddingInline: space.s3,
    fontWeight: weight.medium,
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
    color: {
      default: color.fgMuted,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        "@media (hover: hover)": color.fg,
      },
      ":is([data-checked])": color.fg,
    },
    opacity: {
      default: null,
      ':is(:disabled, [aria-disabled="true"], [data-disabled])':
        "var(--control-disabled-opacity)",
    },
  },
  label: { position: "relative" },
});

export function Segmented<T extends string | number>({
  value,
  options,
  onChange,
  ariaLabel,
  className,
  disabled,
  ref,
  selectedRef,
  ...aria
}: Pick<
  AriaAttributes,
  "aria-invalid" | "aria-describedby" | "aria-labelledby"
> & {
  value: T;
  options: readonly SegmentedOption<T>[];
  onChange: (value: T) => void;
  ariaLabel: string;
  className?: string;
  disabled?: boolean;
  ref?: Ref<HTMLDivElement>;
  selectedRef?: Ref<HTMLElement>;
}) {
  const chipId = useId();
  const root = stylex.props(styles.root);
  return (
    <RadioGroup
      {...aria}
      ref={ref}
      data-slot="segmented"
      aria-label={ariaLabel}
      value={value}
      disabled={disabled}
      onValueChange={(v) => {
        const opt = options.find((o) => o.value === v);
        if (opt) onChange(opt.value);
      }}
      {...root}
      className={cn(root.className, className)}
    >
      {options.map((opt) => (
        <Radio.Root
          key={String(opt.value)}
          value={opt.value}
          nativeButton
          ref={opt.value === value ? selectedRef : undefined}
          // Keep the current backplate in its item's native layout coordinates.
          render={<anim.button type="button" layout layoutRoot />}
          {...stylex.props(styles.option, typeStep.uiMd)}
        >
          {opt.value === value && (
            <ItemHighlight layoutId={chipId} variant="segment" />
          )}
          <span {...stylex.props(styles.label)}>{opt.label}</span>
        </Radio.Root>
      ))}
    </RadioGroup>
  );
}
