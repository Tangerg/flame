import * as stylex from "@stylexjs/stylex";
import {
  useImperativeHandle,
  useMemo,
  useRef,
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
import { Check, Pencil } from "@flame/icons/react";
import { checkmarkClass } from "./control.styles";
import { CHOICE_SURFACE } from "./control-surface";
import { ButtonPrimitive } from "./button-primitive";
import { isConcealed } from "./focus";
import { FieldOption, FormField } from "./form";
import { allowRadioSubmit } from "./form-attempt";
import { RecordMeta, RecordSummary } from "./records";
import { Input } from "./text-field";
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

const appear = stylex.keyframes({ from: { opacity: 0 } });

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
  // Most choices are taken over sooner than this can be read.
  waiting: {
    animationName: appear,
    animationDuration: motion.med,
    animationDelay: "250ms",
    animationFillMode: "backwards",
  },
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
    transitionProperty: "color, background-color, border-color, opacity",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
    transitionDelay: {
      default: null,
      ':is(:disabled, [aria-disabled="true"], [data-disabled])': "150ms",
    },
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
  // The row is the field, so the words stand on the edge of the labels above them.
  own: { alignItems: "center", paddingBlock: 0, cursor: "text" },
  ownOpen: {
    backgroundColor: {
      default: null,
      ":hover:not([data-disabled])": surface.hover,
      ":focus-within": surface.hover,
    },
  },
  words: {
    "--field-fill": "transparent",
    "--field-hover-fill": "transparent",
    "--field-focus-fill": "transparent",
    "--field-control-shadow": "0 0 transparent",
    "--field-focus-shadow": "0 0 transparent",
    flex: 1,
    minWidth: 0,
    minHeight: space.s8,
    padding: 0,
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

export interface ChoiceOption<Value extends string = string> {
  value: Value;
  label: string;
  description?: string;
  note?: string;
  disabled?: boolean;
  busy?: boolean;
  content?: ReactNode;
}

/** An answer in the reader's own words, given in one more row. */
export interface OwnChoice {
  label: string;
  placeholder: string;
  value: string;
  onValueChange(value: string): void;
}

export interface ChoiceListHandle {
  /** Picks the choice with this number as its key does, and says whether there is one. */
  pick(number: number): boolean;
}

export interface ChoiceListProps<Value extends string = string> extends Pick<
  ComponentProps<"div">,
  "aria-describedby" | "aria-label" | "aria-labelledby"
> {
  multiple?: boolean;
  value: Value[];
  options: readonly ChoiceOption<Value>[];
  own?: OwnChoice;
  handle?: Ref<ChoiceListHandle>;
  selectedRef?: Ref<HTMLButtonElement>;
  autoFocus?: boolean;
  bleed?: boolean;
  disabled?: boolean;
  numbered?: boolean;
  pending?: boolean;
  onValueChange(value: Value[]): void;
}

export function ChoiceList<Value extends string>({
  multiple = false,
  value,
  options,
  own,
  handle,
  selectedRef,
  autoFocus,
  bleed = true,
  disabled,
  numbered,
  pending,
  onValueChange,
  ...aria
}: ChoiceListProps<Value>) {
  const group = useRef<HTMLDivElement>(null);
  function pick(number: number): boolean {
    const option = options[number - 1];
    const list = group.current;
    if (
      multiple ||
      !numbered ||
      disabled ||
      pending ||
      !option ||
      !list ||
      isConcealed(list)
    ) {
      return false;
    }
    if (!option.disabled) {
      onValueChange([option.value]);
      list.querySelectorAll<HTMLElement>('[role="radio"]')[number - 1]?.focus();
    }
    return true;
  }
  useImperativeHandle(handle, () => ({ pick }));

  function pickByKey(event: KeyboardEvent<HTMLDivElement>) {
    if (
      event.defaultPrevented ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey ||
      event.shiftKey ||
      event.nativeEvent.isComposing ||
      event.nativeEvent.keyCode === 229 ||
      !/^[1-9]$/.test(event.key)
    ) {
      return;
    }
    if (pick(Number(event.key))) event.preventDefault();
  }

  function changeMultiple(next: string[]) {
    const known = new Set<string>(value);
    for (const option of options) {
      known.add(option.value);
    }
    onValueChange(next.filter((item): item is Value => known.has(item)));
  }

  const shared = {
    ...aria,
    className: stylex.props(styles.list, bleed && !own && styles.bleed)
      .className,
    disabled,
    "aria-disabled": pending ? true : undefined,
    ref: group,
    onKeyDown: pickByKey,
  };

  const first =
    autoFocus && !disabled
      ? (options.find(
          (option) => option.value === value[0] && !option.disabled,
        ) ?? options.find((option) => !option.disabled))
      : undefined;
  const rows = options.map((option, index) => {
    const selected = multiple
      ? value.includes(option.value)
      : value[0] === option.value;
    return (
      <ChoiceRow
        key={option.value}
        ref={option.value === value[0] ? selectedRef : undefined}
        autoFocus={option === first}
        option={option}
        multiple={multiple}
        selected={selected}
        ordinal={numbered && !multiple ? index + 1 : undefined}
        disabled={disabled || option.disabled}
        pending={pending}
      />
    );
  });
  const choices = multiple ? (
    <CheckboxGroupPrimitive
      {...shared}
      value={value}
      onValueChange={pending ? undefined : changeMultiple}
    >
      {rows}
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
      {rows}
    </RadioGroupPrimitive>
  );
  if (!own) return choices;
  return (
    <div {...stylex.props(styles.list, bleed && styles.bleed)}>
      {choices}
      <OwnRow {...own} disabled={disabled} pending={pending} />
    </div>
  );
}

function OwnRow({
  label,
  placeholder,
  value,
  disabled,
  pending,
  onValueChange,
}: OwnChoice & { disabled?: boolean; pending?: boolean }) {
  const isWritten = value.trim() !== "";
  return (
    <label
      data-disabled={disabled || pending ? "" : undefined}
      {...stylex.props(
        styles.row,
        styles.own,
        isWritten ? styles.rowChosen : styles.ownOpen,
      )}
    >
      <span
        aria-hidden
        {...stylex.props(
          CHOICE_SURFACE.mark,
          corner.pill,
          isWritten && CHOICE_SURFACE.selected,
          styles.markMotion,
          styles.reduceTransition,
        )}
      >
        <Icon glyph={Pencil} size="xs" />
      </span>
      <Input
        autoComplete="off"
        aria-label={label}
        placeholder={placeholder}
        value={value}
        disabled={disabled}
        readOnly={pending}
        aria-disabled={pending || undefined}
        onChange={(event) => onValueChange(event.currentTarget.value)}
        {...stylex.props(styles.words)}
      />
    </label>
  );
}

function ChoiceRow({
  ref,
  autoFocus,
  option: { value, label, description, note, busy, content },
  multiple,
  selected,
  ordinal,
  disabled,
  pending,
}: {
  ref?: Ref<HTMLButtonElement>;
  autoFocus?: boolean;
  option: ChoiceOption;
  multiple: boolean;
  selected: boolean;
  ordinal?: number;
  disabled?: boolean;
  pending?: boolean;
}) {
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
    "aria-description":
      [note, description].filter(Boolean).join(" · ") || undefined,
    render: <ButtonPrimitive ref={ref} autoFocus={autoFocus} />,
  };

  const body = (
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
      {content ??
        (description || note ? (
          <RecordSummary
            title={label}
            status={
              note && (
                <RecordMeta>
                  <span {...stylex.props(busy && styles.waiting)}>{note}</span>
                </RecordMeta>
              )
            }
            description={
              description && (
                <span {...stylex.props(styles.text)}>{description}</span>
              )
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
          {body}
        </CheckboxPrimitive.Root>
      ) : (
        <RadioPrimitive.Root
          {...common}
          className={className}
          onKeyDown={allowRadioSubmit}
        >
          {body}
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
        value={value ? [value] : []}
        autoFocus={autoFocus}
        options={values.map((side) => ({
          value: side,
          label: sides[side].label,
          description: sides[side].text,
          content: revision(side),
        }))}
        disabled={disabled}
        onValueChange={([next]) => {
          if (next !== undefined) onValueChange(next);
        }}
      />
    </FormField>
  );
}
