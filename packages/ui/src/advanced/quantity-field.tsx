import { useState, type ReactNode, type Ref } from "react";
import { FormField } from "./form";
import { isImeKey } from "../keyboard";
import { NumberField, type NumberFieldProps } from "../basic/number-field";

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
