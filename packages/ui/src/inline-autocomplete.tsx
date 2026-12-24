import { Autocomplete } from "@base-ui/react/autocomplete";
import { useRef, type ReactElement, type ReactNode, type Ref } from "react";
import { guardComboboxEnter } from "./combobox-enter";
import { SearchField } from "./search-field";

interface InlineAutocompleteProps<T> {
  inputRef?: Ref<HTMLInputElement>;
  label: string;
  placeholder: string;
  clearLabel: string;
  value: string;
  onValueChange(value: string): void;
  /** Undefined keeps the default content visible while the search is idle. */
  results: readonly T[] | undefined;
  renderItem(item: T): ReactElement;
  emptyContent: ReactNode;
  children?: ReactNode;
  classNames?: {
    header?: string;
    group?: string;
    icon?: string;
    list?: string;
  };
}

export function InlineAutocomplete<T extends { id: string }>({
  inputRef,
  label,
  placeholder,
  clearLabel,
  value,
  onValueChange,
  results,
  renderItem,
  emptyContent,
  children,
  classNames,
}: InlineAutocompleteProps<T>) {
  const listRef = useRef<HTMLDivElement>(null);
  const hasMatches = Boolean(results?.length);
  return (
    <Autocomplete.Root
      inline={hasMatches}
      open={hasMatches}
      mode="none"
      items={results}
      autoHighlight="always"
      value={value}
      onValueChange={onValueChange}
      itemToStringValue={(result) => result.id}
    >
      <div className={classNames?.header}>
        <Autocomplete.Input
          ref={inputRef}
          onKeyDown={(event) => guardComboboxEnter(event, listRef.current)}
          render={({ defaultValue: _defaultValue, ...input }) => (
            <SearchField
              variant="secondary"
              value={
                "value" in input && typeof input.value === "string"
                  ? input.value
                  : value
              }
              onClear={() => onValueChange("")}
            >
              <SearchField.Group className={classNames?.group}>
                <SearchField.SearchIcon className={classNames?.icon} />
                <SearchField.Input
                  {...input}
                  placeholder={placeholder}
                  aria-label={placeholder}
                />
                <SearchField.ClearButton aria-label={clearLabel} />
              </SearchField.Group>
            </SearchField>
          )}
        />
      </div>
      {results === undefined ? (
        children
      ) : hasMatches ? (
        <Autocomplete.List
          ref={listRef}
          aria-label={label}
          className={classNames?.list}
        >
          {(item: T, index: number) => (
            <Autocomplete.Item
              key={item.id}
              value={item}
              index={index}
              tabIndex={-1}
              render={renderItem(item)}
            />
          )}
        </Autocomplete.List>
      ) : (
        <div className={classNames?.list}>{emptyContent}</div>
      )}
    </Autocomplete.Root>
  );
}
