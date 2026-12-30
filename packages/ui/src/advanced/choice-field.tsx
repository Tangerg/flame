import { useState, type ReactNode, type Ref } from "react";
import { ChoiceList, type ChoiceOption } from "./choice-list";
import { FormField, FormGroup } from "./form";
import { Metadata } from "../basic/metadata";
import { SearchField } from "../basic/search-field";
import { useMatches } from "../basic/search-words";
import { SegmentedControl } from "../basic/segmented-control";
import type { SelectSearch } from "../basic/select-search";
import { ToggleButton, ToggleButtonGroup } from "../basic/toggle-button";

export interface ChoiceFieldProps<Value extends string = string> {
  ref?: Ref<HTMLDivElement>;
  errorRef?: Ref<HTMLDivElement>;
  "aria-label"?: string;
  label: string;
  options: readonly Pick<
    ChoiceOption<Value>,
    "value" | "label" | "description" | "disabled"
  >[];
  value: Value[];
  empty?: string;
  onValueChange(value: Value[]): void;
  multiple?: boolean;
  compact?: boolean;
  disabled?: boolean;
  hint?: ReactNode;
  error?: ReactNode;
  search?: SelectSearch & {
    clearLabel: string;
    hiddenSelection(labels: string[]): string;
  };
}

/** Labels a choice and keeps filtered selections in the answer. */
export function ChoiceField<Value extends string>({
  ref,
  errorRef,
  "aria-label": name,
  label,
  options,
  value,
  onValueChange,
  multiple = false,
  compact,
  disabled,
  hint,
  error,
  search,
  empty,
}: ChoiceFieldProps<Value>) {
  const find = useMatches();
  const [query, setQuery] = useState("");
  const filtering = search && query.trim();
  const matches = search ? find(options, query) : options;
  const visible = new Set(matches.map((option) => option.value));
  const hidden = filtering
    ? options.filter(
        (option) => value.includes(option.value) && !visible.has(option.value),
      )
    : [];
  const selected = multiple ? value : value.filter((key) => visible.has(key));
  const buttons =
    compact && !options.some((option) => option.description || option.disabled);
  const emptyMessage = filtering ? search.empty : empty;
  const Field = multiple || search ? FormGroup : FormField;
  const group = { ref, "aria-label": name || label };
  return (
    <Field label={label} hint={hint} error={error} errorRef={errorRef}>
      {search && (
        <SearchField
          aria-label={search.label}
          clearLabel={search.clearLabel}
          disabled={disabled}
          value={query}
          onValueChange={setQuery}
        />
      )}
      {search && hidden.length > 0 && (
        <Metadata role="status">
          {search.hiddenSelection(hidden.map((option) => option.label))}
        </Metadata>
      )}
      {!matches.length ? (
        emptyMessage && <Metadata role="status">{emptyMessage}</Metadata>
      ) : buttons && !multiple ? (
        <SegmentedControl
          {...group}
          options={matches}
          value={selected[0] ?? null}
          onValueChange={(next) => onValueChange([next])}
          disabled={disabled}
          size="sm"
        />
      ) : buttons ? (
        <ToggleButtonGroup
          {...group}
          value={value}
          multiple
          onValueChange={onValueChange}
          disabled={disabled}
          size="sm"
        >
          {matches.map((option) => (
            <ToggleButton key={option.value} value={option.value}>
              {option.label}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      ) : (
        <ChoiceList
          {...group}
          value={selected}
          options={matches}
          multiple={multiple}
          onValueChange={onValueChange}
          disabled={disabled}
        />
      )}
    </Field>
  );
}
