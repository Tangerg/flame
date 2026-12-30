import {
  useLayoutEffect,
  useMemo,
  useState,
  type ChangeEvent,
  type KeyboardEvent,
} from "react";
import { isImeKey } from "../keyboard";
import { useInputValidity } from "./use-input-validity";

export interface RangeFieldOptions {
  scale: {
    min: number;
    max: number;
    step: number;
    at(index: number): number;
    index(value: number): number;
  };
  value: number | undefined;
  onValueChange(value: number): void;
  locale: string;
  disabled?: boolean;
  continuous?: boolean;
  invalidRange(min: string, max: string): string;
  invalidStep(lower: string, upper: string): string;
}

export function useRangeField({
  scale,
  value,
  onValueChange,
  locale,
  disabled,
  continuous,
  invalidRange,
  invalidStep,
}: RangeFieldOptions) {
  const { min, max, step } = scale;
  const format = useMemo(
    () =>
      new Intl.NumberFormat(locale, { maximumSignificantDigits: 17 }).format,
    [locale],
  );
  const [edit, setEdit] = useState<string>();
  useLayoutEffect(
    () => setEdit(undefined),
    [value, min, max, step, continuous],
  );
  const {
    input,
    issue,
    check,
    discard: clear,
  } = useInputValidity((input) => {
    const typed = input.valueAsNumber;
    if (input.validity.stepMismatch && typed > min && typed < max) {
      const nearest = scale.index(typed);
      const lower = scale.at(nearest) > typed ? nearest - 1 : nearest;
      return invalidStep(format(scale.at(lower)), format(scale.at(lower + 1)));
    }
    return invalidRange(format(min), format(max));
  });

  function discard() {
    clear();
    setEdit(undefined);
  }
  function move(next: number) {
    if (!Number.isFinite(next)) return;
    discard();
    onValueChange(scale.at(scale.index(next)));
  }

  return {
    invalid: issue !== undefined,
    issue,
    discard,
    move,
    value,
    min,
    max,
    step,
    disabled,
    format,
    input: {
      ...input,
      step: continuous ? "any" : step,
      value: edit ?? value ?? "",
      onChange(event: ChangeEvent<HTMLInputElement>) {
        const target = event.currentTarget;
        if (!check(target)) {
          setEdit(target.value);
          return;
        }
        if (continuous) {
          setEdit(undefined);
          onValueChange(target.valueAsNumber);
        } else {
          move(target.valueAsNumber);
        }
      },
      onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
        if (edit === undefined) return input.onKeyDown(event);
        if (
          event.defaultPrevented ||
          event.key !== "Escape" ||
          isImeKey(event.nativeEvent)
        ) {
          return;
        }
        event.preventDefault();
        event.stopPropagation();
        discard();
      },
    },
  };
}
