import { Combobox } from "@base-ui/react/combobox";
import * as stylex from "@stylexjs/stylex";
import { useState, type ReactNode, type Ref } from "react";
import { ChoiceList } from "./choice-list";
import { FormField, FormGroup } from "./form";
import { Metadata } from "./panel";
import { SearchField } from "./search-field";
import { rankedMatches } from "./search-words";
import { SegmentedControl } from "./segmented-control";
import type { SelectSearch } from "./select-search";
import { ToggleButton, ToggleButtonGroup } from "./toggle-button";

const styles = stylex.create({
  group: {
    flexWrap: "wrap",
    justifyContent: "start",
    maxWidth: "100%",
  },
  option: {
    maxWidth: "100%",
    minWidth: 0,
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    height: "auto",
    minHeight: "var(--button-size)",
    paddingBlock: "calc((var(--button-size) - 1lh) / 2)",
  },
});

export interface ChoiceFieldProps {
  ref?: Ref<HTMLDivElement>;
  errorRef?: Ref<HTMLDivElement>;
  "aria-label"?: string;
  label: string;
  options: readonly { value: string; label: string }[];
  value: string[];
  empty: string;
  onValueChange(value: string[]): void;
  multiple?: boolean;
  compact?: boolean;
  disabled?: boolean;
  error?: ReactNode;
  search?: SelectSearch & {
    clearLabel: string;
    hiddenSelection(labels: string[]): string;
  };
}

export function ChoiceField({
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
  error,
  search,
  empty,
}: ChoiceFieldProps) {
  const matcher = Combobox.useFilter();
  const [query, setQuery] = useState("");
  const filtering = search && query.trim();
  const matches = filtering ? rankedMatches(options, query, matcher) : options;
  const visible = new Set(matches.map((option) => option.value));
  const hidden = filtering
    ? options.filter(
        (option) => value.includes(option.value) && !visible.has(option.value),
      )
    : [];
  const selected = multiple ? value : value.filter((key) => visible.has(key));
  const Field = multiple || search ? FormGroup : FormField;
  const group = {
    ref,
    "aria-label": name || label,
    ...(name && { "aria-labelledby": undefined }),
  };
  return (
    <Field label={label} error={error} errorRef={errorRef}>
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
        <Metadata role="status">{filtering ? search.empty : empty}</Metadata>
      ) : compact && !multiple ? (
        <SegmentedControl
          {...group}
          value={selected[0] ?? null}
          onValueChange={(next) => onValueChange(next === null ? [] : [next])}
          disabled={disabled}
          size="sm"
        >
          {matches.map((option) => (
            <SegmentedControl.Item key={option.value} value={option.value}>
              {option.label}
            </SegmentedControl.Item>
          ))}
        </SegmentedControl>
      ) : compact ? (
        <ToggleButtonGroup
          {...group}
          value={value}
          multiple
          onValueChange={onValueChange}
          disabled={disabled}
          isDetached
          size="sm"
          {...stylex.props(styles.group)}
        >
          {matches.map((option) => (
            <ToggleButton
              key={option.value}
              value={option.value}
              {...stylex.props(styles.option)}
            >
              {option.label}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      ) : (
        <ChoiceList
          bleed={false}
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
