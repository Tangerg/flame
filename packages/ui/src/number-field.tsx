import { NumberField as BaseNumberField } from "@base-ui/react/number-field";
import { Minus, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  type Ref,
  useState,
  type ComponentPropsWithRef,
  type ReactNode,
} from "react";
import { composeClassName } from "./class-name";
import { controlStyles } from "./control.styles";
import type { InputVariants } from "./field-control.styles";
import { fieldGroupStyles as field } from "./field-group.styles";
import { FormField } from "./form";
import { isImeKey } from "./keyboard";
import { useFieldVariant } from "./surface-context";

const styles = stylex.create({
  input: {
    "@layer components": {
      textAlign: "center",
      fontVariantNumeric: "tabular-nums",
    },
  },
  step: {
    "@layer components": {
      display: "inline-flex",
      justifyContent: "center",
      alignItems: "center",
      height: "100%",
      flexShrink: 0,
      width: "max(var(--control-target-min, 0px), 2.5rem)",
      borderColor:
        "color-mix(in srgb, var(--field-placeholder) 15%, transparent)",
      borderStyle: "solid",
      color: "inherit",
      backgroundColor: {
        default: "transparent",
        "@media (hover: hover)": {
          ":hover": "color-mix(in srgb, currentColor 5%, transparent)",
        },
        ":active": "color-mix(in srgb, currentColor 10%, transparent)",
      },
      outlineOffset: -2,
      transition: "background-color 150ms var(--ease-out)",
    },
  },
  decrease: { "@layer components": { borderInlineEndWidth: 1 } },
  increase: { "@layer components": { borderInlineStartWidth: 1 } },
});

type FieldProps = Pick<
  BaseNumberField.Root.Props,
  | "allowOutOfRange"
  | "className"
  | "disabled"
  | "format"
  | "locale"
  | "max"
  | "min"
  | "required"
  | "smallStep"
  | "snapOnStep"
  | "step"
  | "style"
>;

export interface NumberFieldProps
  extends
    Omit<
      ComponentPropsWithRef<typeof BaseNumberField.Input>,
      keyof FieldProps | "defaultValue" | "render" | "value"
    >,
    FieldProps,
    Pick<InputVariants, "variant"> {
  value: number | null;
  inputValue?: string;
  onValueChange(value: number | null): void;
  decreaseLabel: string;
  increaseLabel: string;
}

const stepClass =
  (side: "decrease" | "increase") =>
  ({ disabled }: { disabled: boolean }) =>
    stylex.props(
      styles.step,
      styles[side],
      disabled && controlStyles.disabled,
      controlStyles.reduceTransition,
    ).className;

/** `className` and `style` place the whole field; everything else is the input's. */
export function NumberField({
  inputValue,
  allowOutOfRange,
  className,
  decreaseLabel,
  disabled,
  format,
  increaseLabel,
  locale,
  max,
  min,
  onValueChange,
  required,
  smallStep,
  snapOnStep,
  step,
  style,
  value,
  variant,
  ...props
}: NumberFieldProps) {
  const fill = useFieldVariant(variant);
  return (
    <BaseNumberField.Root
      data-slot="number-field"
      allowOutOfRange={allowOutOfRange}
      disabled={disabled}
      format={format}
      locale={locale}
      max={max}
      min={min}
      onValueChange={(next) => onValueChange(next)}
      required={required}
      smallStep={smallStep}
      snapOnStep={snapOnStep}
      step={step}
      style={style}
      value={value}
      className={composeClassName(
        (state) =>
          stylex.props(
            field.group,
            fill === "secondary" && field.secondary,
            state.valid === false && field.invalidGroup,
            state.disabled && controlStyles.disabled,
            controlStyles.reduceTransition,
          ).className,
        className,
      )}
    >
      <BaseNumberField.Decrement
        aria-label={decreaseLabel}
        className={stepClass("decrease")}
      >
        <Minus size={16} aria-hidden="true" />
      </BaseNumberField.Decrement>
      <BaseNumberField.Input
        {...props}
        {...(inputValue !== undefined && { value: inputValue })}
        {...stylex.props(field.input, styles.input)}
      />
      <BaseNumberField.Increment
        aria-label={increaseLabel}
        className={stepClass("increase")}
      >
        <Plus size={16} aria-hidden="true" />
      </BaseNumberField.Increment>
    </BaseNumberField.Root>
  );
}

interface QuantityInputOptions extends Pick<
  NumberFieldProps,
  "value" | "onValueChange" | "min" | "max" | "disabled" | "locale"
> {
  decimalPlaces?: number;
}

interface QuantityLabels extends Pick<
  NumberFieldProps,
  "decreaseLabel" | "increaseLabel" | "aria-label" | "ref"
> {
  label: string;
  invalidMessage: string;
  hint?: ReactNode;
  error?: ReactNode;
  errorRef?: Ref<HTMLDivElement>;
}

export type QuantityFieldProps = QuantityInputOptions & QuantityLabels;

export interface LiveCountOptions extends Omit<
  QuantityInputOptions,
  "decimalPlaces"
> {
  min: number;
  max: number;
}

function parseQuantity(text: string, decimal: string, places: number) {
  const source = text
    .replace(/[０-９．，－]/gu, (char) => char.normalize("NFKC"))
    .replace("−", "-");
  const [whole = "", fraction, extra] = source.split(decimal);
  if (extra !== undefined || !/^-?\d*$/.test(whole)) return null;
  if (
    fraction === undefined
      ? !/\d/.test(whole)
      : !/^\d+$/.test(fraction) || fraction.length > places
  ) {
    return null;
  }
  const value = Number(source.replace(decimal, "."));
  return Number.isSafeInteger(Math.round(value * 10 ** places)) ? value : null;
}

function useQuantityInput(
  {
    value,
    onValueChange,
    min,
    max,
    disabled,
    locale,
    decimalPlaces = 0,
  }: QuantityInputOptions,
  mode: "form" | "live",
) {
  const live = mode === "live";
  const [draft, setDraft] = useState<{ text: string; before: number | null }>();
  const decimal = decimalPlaces
    ? (new Intl.NumberFormat(locale)
        .formatToParts(1.5)
        .find((part) => part.type === "decimal")?.value ?? ".")
    : ".";
  const accept = (n: number | null) =>
    n !== null &&
    (!live || Number.isSafeInteger(n)) &&
    (min === undefined || n >= min) &&
    (max === undefined || n <= max)
      ? n
      : null;
  function read(text: string) {
    const parsed = parseQuantity(text, decimal, decimalPlaces);
    const next = accept(parsed);
    return { parsed, next, pending: live && text !== "" && next === null };
  }
  const edit = draft && read(draft.text);
  if (draft && edit) {
    const expected = edit.pending ? draft.before : edit.next;
    if (value !== expected) setDraft(undefined);
  }
  const invalid = live
    ? !disabled && (edit?.pending === true || accept(value) === null)
    : draft !== undefined && value === null;
  const undoable = live ? edit?.pending : invalid;
  function discard() {
    setDraft(undefined);
  }
  function replace(next: number | null) {
    discard();
    const accepted = accept(next);
    if (!live || next === null || accepted !== null) onValueChange(accepted);
  }
  const input: Omit<NumberFieldProps, "decreaseLabel" | "increaseLabel"> = {
    min,
    max,
    disabled,
    locale,
    format: {
      useGrouping: false,
      maximumFractionDigits: decimalPlaces,
      numberingSystem: "latn",
    },
    smallStep: decimalPlaces ? 0.1 : 1,
    inputMode: decimalPlaces ? "decimal" : "numeric",
    allowOutOfRange: true,
    required: live,
    snapOnStep: live || undefined,
    inputValue: draft?.text,
    value: live ? value : (edit?.parsed ?? value),
    onValueChange: replace,
    onPaste: (event) => event.preventBaseUIHandler(),
    onChange(event) {
      event.preventBaseUIHandler();
      const text = event.currentTarget.value;
      const { next, pending } = read(text);
      setDraft({ text, before: !live && draft ? draft.before : value });
      if (!pending) onValueChange(next);
    },
    onBlur() {
      if (!invalid) discard();
    },
    onKeyDown(event) {
      if (event.key.length === 1) event.preventBaseUIHandler();
      if (
        event.key !== "Escape" ||
        event.defaultPrevented ||
        !draft ||
        !undoable ||
        isImeKey(event.nativeEvent)
      ) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      if (live) {
        discard();
      } else {
        replace(draft.before);
      }
    },
  };
  return { input, invalid, discard };
}

export function useLiveCount(options: LiveCountOptions) {
  return useQuantityInput(options, "live");
}

function BoundQuantity({
  field,
  ref,
  label,
  "aria-label": name,
  invalidMessage,
  error,
  errorRef,
  hint,
  decreaseLabel,
  increaseLabel,
}: QuantityLabels & {
  field: ReturnType<typeof useQuantityInput>;
}) {
  return (
    <FormField
      label={label}
      error={field.invalid ? invalidMessage : error}
      errorRef={errorRef}
      hint={hint}
    >
      <NumberField
        {...field.input}
        ref={ref}
        decreaseLabel={decreaseLabel}
        increaseLabel={increaseLabel}
        {...(name && { "aria-label": name, "aria-labelledby": undefined })}
      />
    </FormField>
  );
}

function Quantity(props: QuantityFieldProps) {
  const field = useQuantityInput(props, "form");
  return <BoundQuantity {...props} field={field} />;
}

export const QuantityField = Object.assign(Quantity, { Bound: BoundQuantity });
