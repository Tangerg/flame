import * as stylex from "@stylexjs/stylex";
import { type KeyboardEvent, type ReactNode, type Ref } from "react";
import {
  color,
  corner,
  motion,
  radius,
  space,
  surface,
  type,
} from "./tokens.stylex";
import { Check } from "@flame/icons/react";
import { CHOICE_SURFACE } from "./control-surface";
import { ButtonPrimitive } from "./button-primitive";
import { Icon } from "./font-scale";
import { CheckboxGroup as CheckboxGroupPrimitive } from "@base-ui/react/checkbox-group";
import { RadioGroup as RadioGroupPrimitive } from "@base-ui/react/radio-group";
import { Radio as RadioPrimitive } from "@base-ui/react/radio";
import { Checkbox as CheckboxPrimitive } from "@base-ui/react/checkbox";

const activeChoice =
  ':where(:not(:disabled, [aria-disabled="true"], [data-disabled])):active';
const motionOff =
  ':is([data-motion="off"], [data-motion="off"] *, [data-reduce-motion="true"], [data-reduce-motion="true"] *)';
const reducedMotion = "@media (prefers-reduced-motion: reduce)";

const styles = stylex.create({
  // Rows bleed by their inset so the mark starts on the column edge.
  list: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1,
    marginInline: `calc(-1 * ${space.s2})`,
  },
  row: {
    display: "flex",
    minHeight: space.s8,
    width: "100%",
    alignItems: "flex-start",
    gap: space.s2,
    borderRadius: radius.row,
    paddingInline: space.s2,
    paddingBlock: space.s1_5,
    textAlign: "start",
    transitionProperty: "color, background-color, border-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
    cursor: {
      default: null,
      ':is(:disabled, [aria-disabled="true"], [data-disabled])': "not-allowed",
    },
    opacity: {
      default: null,
      ':is(:disabled, [aria-disabled="true"], [data-disabled])':
        "var(--control-disabled-opacity)",
    },
  },
  rowChosen: {
    backgroundColor: {
      default: surface.selected,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])":
        surface.selectedHover,
    },
  },
  rowOpen: {
    backgroundColor: {
      default: null,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])":
        surface.hover,
    },
  },
  radioRow: {
    "--choice-radio-press": { default: 1, [activeChoice]: 0.95 },
    "--choice-radio-dot": { default: 1, [activeChoice]: 8 / 6 },
    "--choice-radio-fill": {
      default: color.accent,
      [activeChoice]: "var(--accent-hover)",
    },
  },

  // The mark centers on the label's first line, not on a wrapped label or its description.
  markLine: {
    display: "flex",
    height: "1lh",
    flexShrink: 0,
    alignItems: "center",
  },
  markMotion: {
    transition:
      "background-color 200ms var(--ease-out), border-color 200ms var(--ease-out), scale 100ms var(--ease-out)",
  },
  radioMark: {
    scale: {
      default: "var(--choice-radio-press)",
      [motionOff]: 1,
      [reducedMotion]: 1,
    },
  },
  radioMarkChecked: { backgroundColor: "var(--choice-radio-fill)" },
  markLayer: { gridArea: "1 / 1" },
  ordinal: { transition: "opacity 200ms var(--ease-out)" },
  ordinalHidden: { opacity: 0 },
  dot: {
    display: "block",
    height: space.s1_5,
    width: space.s1_5,
    backgroundColor: "currentColor",
    opacity: 0,
    scale: 14 / 6,
    transition: "scale 200ms var(--ease-out), opacity 200ms var(--ease-out)",
  },
  dotChecked: {
    opacity: 1,
    scale: {
      default: "var(--choice-radio-dot)",
      [motionOff]: 1,
      [reducedMotion]: 1,
    },
  },
  checkmark: {
    clipPath: "inset(0 100% 0 0)",
    transition: "clip-path 200ms cubic-bezier(0.4, 0, 0.2, 1)",
  },
  checkmarkChecked: {
    clipPath: "inset(0)",
    transition: "clip-path 150ms linear 15ms",
  },
  reduceTransition: {
    transitionProperty: { [motionOff]: "none", [reducedMotion]: "none" },
  },
});

interface ChoiceListProps {
  multiple: boolean;
  value: string[];
  values: readonly string[];
  labelledBy: string;
  describedBy?: string;
  disabled?: boolean;
  numbered?: boolean;
  pending?: boolean;
  onValueChange: (value: string[]) => void;
  children: ReactNode;
}

export function ChoiceList({
  multiple,
  value,
  values,
  labelledBy,
  describedBy,
  disabled,
  numbered,
  pending,
  onValueChange,
  children,
}: ChoiceListProps) {
  const selectNumberedChoice = (event: KeyboardEvent<HTMLDivElement>) => {
    if (
      multiple ||
      !numbered ||
      disabled ||
      event.defaultPrevented ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey ||
      event.shiftKey ||
      event.nativeEvent.isComposing ||
      event.nativeEvent.keyCode === 229 ||
      !/^[1-9]$/.test(event.key)
    )
      return;
    const index = Number(event.key) - 1;
    const selected = values[index];
    if (selected === undefined) return;
    event.preventDefault();
    onValueChange([selected]);
    event.currentTarget
      .querySelectorAll<HTMLElement>('[role="radio"]')
      [index]?.focus();
  };

  const shared = {
    "aria-labelledby": labelledBy,
    "aria-describedby": describedBy,
    className: stylex.props(styles.list).className,
    disabled,
    "aria-disabled": pending ? true : undefined,
    onKeyDown: pending ? undefined : selectNumberedChoice,
  };

  return multiple ? (
    <CheckboxGroupPrimitive
      {...shared}
      value={value}
      onValueChange={pending ? undefined : onValueChange}
    >
      {children}
    </CheckboxGroupPrimitive>
  ) : (
    <RadioGroupPrimitive
      {...shared}
      value={value[0] ?? null}
      onValueChange={
        pending
          ? undefined
          : (selected) => onValueChange(selected === null ? [] : [selected])
      }
    >
      {children}
    </RadioGroupPrimitive>
  );
}

interface ChoiceOptionProps {
  ref?: Ref<HTMLButtonElement>;
  multiple: boolean;
  value: string;
  selected: boolean;
  ordinal?: number;
  label: string;
  description?: string;
  disabled?: boolean;
  pending?: boolean;
  busy?: boolean;
  children: ReactNode;
}

export function ChoiceOption({
  ref,
  multiple,
  value,
  selected,
  ordinal,
  label,
  description,
  disabled,
  pending,
  busy,
  children,
}: ChoiceOptionProps) {
  const className = ({ checked }: { checked: boolean }) =>
    stylex.props(
      styles.row,
      checked ? styles.rowChosen : styles.rowOpen,
      !multiple && styles.radioRow,
    ).className ?? "";

  const common = {
    value,
    disabled,
    "aria-disabled": pending ? true : undefined,
    "aria-busy": busy ? true : undefined,
    nativeButton: true,
    "aria-label": label,
    "aria-description": description || undefined,
    render: <ButtonPrimitive ref={ref} />,
  };

  const content = (
    <>
      <span aria-hidden {...stylex.props(styles.markLine)}>
        <span
          {...stylex.props(
            CHOICE_SURFACE.mark,
            type.uiXs,
            multiple ? CHOICE_SURFACE.square : corner.pill,
            selected && CHOICE_SURFACE.selected,
            styles.markMotion,
            styles.reduceTransition,
            !multiple && [
              styles.radioMark,
              selected && styles.radioMarkChecked,
            ],
          )}
        >
          {multiple ? (
            <CheckboxPrimitive.Indicator
              keepMounted
              className={({ checked }) =>
                stylex.props(
                  styles.checkmark,
                  checked && styles.checkmarkChecked,
                  styles.reduceTransition,
                ).className ?? ""
              }
            >
              <Icon glyph={Check} size="xs" />
            </CheckboxPrimitive.Indicator>
          ) : (
            <>
              {ordinal !== undefined && (
                <span
                  {...stylex.props(
                    styles.markLayer,
                    styles.ordinal,
                    selected && styles.ordinalHidden,
                    styles.reduceTransition,
                  )}
                >
                  {ordinal}
                </span>
              )}
              <RadioPrimitive.Indicator
                keepMounted
                className={({ checked }) =>
                  stylex.props(
                    styles.markLayer,
                    styles.dot,
                    corner.pill,
                    checked && styles.dotChecked,
                    styles.reduceTransition,
                  ).className ?? ""
                }
              />
            </>
          )}
        </span>
      </span>
      {children}
    </>
  );

  return multiple ? (
    <CheckboxPrimitive.Root {...common} className={className}>
      {content}
    </CheckboxPrimitive.Root>
  ) : (
    <RadioPrimitive.Root {...common} className={className}>
      {content}
    </RadioPrimitive.Root>
  );
}
