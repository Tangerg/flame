import * as stylex from "@stylexjs/stylex";
import {
  useMemo,
  type ComponentProps,
  type KeyboardEvent,
  type ReactNode,
  type Ref,
} from "react";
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
import { checkmarkClass } from "./control.styles";
import { CHOICE_SURFACE } from "./control-surface";
import { ButtonPrimitive } from "./button-primitive";
import { FieldOption, FormField } from "./form";
import { allowRadioSubmit } from "./form-attempt";
import { RecordSummary } from "./records";
import { wordDiff } from "./word-diff";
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
  list: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1,
  },
  // In a padded panel, align the mark with the text column.
  bleed: {
    marginInline: `calc(-1 * ${space.s2})`,
  },
  text: { minWidth: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  difference: {
    backgroundColor: surface.match,
    color: color.foreground,
    textDecorationLine: "underline",
    textUnderlineOffset: "0.18em",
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
        "var(--disabled-opacity)",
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
  reduceTransition: {
    transitionProperty: { [motionOff]: "none", [reducedMotion]: "none" },
  },
});

interface ChoiceListProps extends Pick<
  ComponentProps<"div">,
  "aria-describedby" | "aria-label" | "aria-labelledby"
> {
  multiple: boolean;
  value: string[];
  values: readonly string[];
  bleed?: boolean;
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
  bleed = true,
  disabled,
  numbered,
  pending,
  onValueChange,
  children,
  ...aria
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
    ...aria,
    className: stylex.props(styles.list, bleed && styles.bleed).className,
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
  autoFocus?: boolean;
  multiple: boolean;
  value: string;
  selected: boolean;
  ordinal?: number;
  label: string;
  description?: string;
  disabled?: boolean;
  pending?: boolean;
  busy?: boolean;
  children?: ReactNode;
}

export function ChoiceOption({
  ref,
  autoFocus,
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
    render: <ButtonPrimitive ref={ref} autoFocus={autoFocus} />,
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
              className={({ checked }) => checkmarkClass(checked) ?? ""}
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
      {children ??
        (description ? (
          <RecordSummary
            title={label}
            description={
              <span {...stylex.props(styles.text)}>{description}</span>
            }
          />
        ) : (
          <span {...stylex.props(styles.text)}>{label}</span>
        ))}
    </>
  );

  return (
    <FieldOption>
      {multiple ? (
        <CheckboxPrimitive.Root {...common} className={className}>
          {content}
        </CheckboxPrimitive.Root>
      ) : (
        <RadioPrimitive.Root
          {...common}
          className={className}
          onKeyDown={allowRadioSubmit}
        >
          {content}
        </RadioPrimitive.Root>
      )}
    </FieldOption>
  );
}

export type RevisionSide = "mine" | "theirs";

type Revision = { label: string; text: string };

export function RevisionChoice({
  autoFocus,
  label,
  mine,
  theirs,
  value,
  onValueChange,
  disabled,
}: {
  autoFocus?: boolean;
  label: string;
  mine: Revision;
  theirs: Revision;
  value?: RevisionSide;
  onValueChange(value: RevisionSide): void;
  disabled?: boolean;
}) {
  const sides = { mine, theirs };
  const values = ["mine", "theirs"] as const;
  const locale = globalThis.document?.documentElement.lang || undefined;
  const parts = useMemo(
    () => wordDiff(theirs.text, mine.text, locale),
    [theirs.text, mine.text, locale],
  );
  function revision(side: RevisionSide) {
    if (!parts || parts.length === 1) return;
    return (
      <RecordSummary
        title={sides[side].label}
        description={
          <span dir="auto" {...stylex.props(styles.text)}>
            {parts.map((part, index) => {
              if (typeof part === "string") return part;
              const text = side === "mine" ? part.revised : part.original;
              return (
                text && (
                  <mark key={index} {...stylex.props(styles.difference)}>
                    {text}
                  </mark>
                )
              );
            })}
          </span>
        }
      />
    );
  }
  return (
    <FormField label={label}>
      <ChoiceList
        aria-label={label}
        multiple={false}
        value={value ? [value] : []}
        values={values}
        disabled={disabled}
        onValueChange={([next]) => {
          if (next === "mine" || next === "theirs") onValueChange(next);
        }}
      >
        {values.map((side) => (
          <ChoiceOption
            key={side}
            autoFocus={autoFocus && side === (value ?? "mine")}
            multiple={false}
            value={side}
            selected={value === side}
            label={sides[side].label}
            description={sides[side].text}
          >
            {revision(side)}
          </ChoiceOption>
        ))}
      </ChoiceList>
    </FormField>
  );
}
