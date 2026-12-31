import { Autocomplete as BaseAutocomplete } from "@base-ui/react/autocomplete";
import type { ComponentPropsWithRef, ReactNode, RefObject } from "react";
import { guardComboboxEnter } from "./combobox-enter";
import { SearchBox } from "./search-field";

export interface AutocompleteProps<Item> {
  /** Results in one list or in groups. */
  items: readonly Item[] | undefined;
  /** Whether they stand below the field. */
  open: boolean;
  value: string;
  onValueChange(value: string): void;
  children: ReactNode;
}

/**
 * A field above its results. The field keeps the focus, the arrow keys walk the
 * results, and Enter takes the first one until they do.
 */
function AutocompleteRoot<Item extends { id: string }>({
  open,
  ...props
}: AutocompleteProps<Item>) {
  return (
    <BaseAutocomplete.Root<Item>
      {...props}
      inline={open}
      open={open}
      mode="none"
      autoHighlight="always"
      itemToStringValue={(item) => item.id}
    />
  );
}

interface Results {
  /** What scrolls them. Enter first brings a result back that was scrolled away. */
  viewport: RefObject<HTMLDivElement | null>;
}

function AutocompleteInput({
  viewport,
  ...props
}: Results & Omit<BaseAutocomplete.Input.Props, "onKeyDown">) {
  return (
    <BaseAutocomplete.Input
      {...props}
      onKeyDown={(event) => guardComboboxEnter(event, viewport.current)}
    />
  );
}

/** The input in the look of a `SearchField`. */
function AutocompleteSearch({
  viewport,
  ref,
  label,
  placeholder = label,
  onClear,
  clearLabel,
  size,
  ...place
}: Results &
  Pick<ComponentPropsWithRef<"input">, "ref" | "className" | "style"> & {
    label: string;
    size?: "sm" | "md";
    placeholder?: string;
    onClear(): void;
    clearLabel: string;
  }) {
  return (
    <AutocompleteInput
      ref={ref}
      viewport={viewport}
      render={({ defaultValue: _defaultValue, ...input }) => (
        <SearchBox
          {...place}
          size={size}
          leadsList
          input={{ ...input, placeholder, "aria-label": label }}
          onClear={onClear}
          clearLabel={clearLabel}
        />
      )}
    />
  );
}

export const Autocomplete = Object.assign(AutocompleteRoot, {
  Input: AutocompleteInput,
  Search: AutocompleteSearch,
  List: BaseAutocomplete.List,
  Group: BaseAutocomplete.Group,
  GroupLabel: BaseAutocomplete.GroupLabel,
  Collection: BaseAutocomplete.Collection,
  Item: BaseAutocomplete.Item,
});
