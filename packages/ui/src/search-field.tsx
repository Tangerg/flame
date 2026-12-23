import { Search, X } from "@flame/icons/react";
import { Field as BaseField } from "@base-ui/react/field";
import { Input as BaseInput } from "@base-ui/react/input";
import {
  createContext,
  use,
  useCallback,
  useMemo,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type RefObject,
} from "react";
import { clsx } from "clsx";
import { CloseButton, type CloseButtonProps } from "./close-button";
import { composeClassName } from "./class-name";
import { BASE_FIELD, FieldContext } from "./field-text";
import { isImeKey } from "./keyboard";
import { useFieldVariant } from "./surface-context";
import {
  searchFieldVariants,
  type SearchFieldVariants,
} from "./search-field.styles";

interface SearchState {
  slots: ReturnType<typeof searchFieldVariants>;
  value: string;
  setValue(value: string, event: Event): void;
  clear(event: Event): void;
  input: RefObject<HTMLInputElement | null>;
  invalid?: boolean;
  disabled?: boolean;
}

const SearchContext = createContext<SearchState | null>(null);

function useSearch(): SearchState {
  const state = use(SearchContext);
  if (!state)
    throw new Error("SearchField parts must render inside SearchField");
  return state;
}

export interface SearchFieldProps
  extends
    Omit<ComponentPropsWithRef<typeof BaseField.Root>, "onChange">,
    SearchFieldVariants {
  value?: string;
  defaultValue?: string;
  onValueChange?(value: string, event: Event): void;
  /** Runs after the clear button or Escape empties the field. */
  onClear?(): void;
}

function SearchFieldRoot({
  className,
  fullWidth,
  variant,
  value,
  defaultValue = "",
  onValueChange,
  onClear,
  invalid,
  disabled,
  ...props
}: SearchFieldProps) {
  const [uncontrolled, setUncontrolled] = useState(defaultValue);
  const current = value ?? uncontrolled;
  const input = useRef<HTMLInputElement>(null);
  const resolvedVariant = useFieldVariant(variant);
  const slots = useMemo(
    () => searchFieldVariants({ fullWidth, variant: resolvedVariant }),
    [fullWidth, resolvedVariant],
  );
  const state = useMemo<SearchState>(() => {
    const setValue = (next: string, event: Event) => {
      if (value === undefined) setUncontrolled(next);
      onValueChange?.(next, event);
    };
    return {
      slots,
      value: current,
      setValue,
      clear(event) {
        setValue("", event);
        onClear?.();
      },
      input,
      invalid,
      disabled,
    };
  }, [slots, current, value, onValueChange, onClear, invalid, disabled]);
  return (
    <SearchContext value={state}>
      <FieldContext value={BASE_FIELD}>
        <BaseField.Root
          data-slot="search-field"
          data-empty={current === "" ? "" : undefined}
          invalid={invalid}
          disabled={disabled}
          {...props}
          className={composeClassName(
            (state) => slots.base(state.valid === false),
            className,
          )}
        />
      </FieldContext>
    </SearchContext>
  );
}

function SearchFieldGroup({
  className,
  ...props
}: ComponentPropsWithRef<"div">) {
  const { slots, invalid, disabled } = useSearch();
  return (
    <div
      role="group"
      data-slot="search-field-group"
      data-invalid={invalid ? "" : undefined}
      data-disabled={disabled ? "" : undefined}
      {...props}
      className={clsx(slots.group(invalid, disabled), className)}
    />
  );
}

function SearchFieldInput({
  className,
  onKeyDown,
  ref,
  ...props
}: Omit<ComponentPropsWithRef<typeof BaseInput>, "value" | "defaultValue">) {
  const search = useSearch();
  const { slots, value, setValue, input } = search;
  // An inline ref detaches on every render, so a dialog closing in that commit would find
  // the caller's ref empty and lose focus.
  const attach = useCallback(
    (node: HTMLInputElement | null) => {
      input.current = node;
      if (typeof ref === "function") return ref(node);
      if (ref) ref.current = node;
    },
    [input, ref],
  );
  return (
    <BaseInput
      type="search"
      data-slot="search-field-input"
      autoCapitalize="none"
      autoCorrect="off"
      spellCheck={false}
      {...props}
      ref={attach}
      value={value}
      onValueChange={(next, details) => setValue(next, details.event)}
      onKeyDown={(event) => {
        onKeyDown?.(event);
        // React Aria's search field clears on Escape and lets an empty one pass Escape on.
        if (
          event.defaultPrevented ||
          event.key !== "Escape" ||
          value === "" ||
          isImeKey(event.nativeEvent)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        search.clear(event.nativeEvent);
      }}
      className={composeClassName(slots.input(), className)}
    />
  );
}

function SearchFieldSearchIcon({
  className,
  ...props
}: ComponentPropsWithRef<"svg">) {
  const { slots } = useSearch();
  return (
    <Search
      data-slot="search-field-search-icon"
      {...props}
      className={clsx(slots.searchIcon(), className)}
    />
  );
}

function SearchFieldClearButton({
  children,
  className,
  onClick,
  ...props
}: CloseButtonProps) {
  const search = useSearch();
  return (
    <CloseButton
      data-slot="search-field-clear-button"
      slot="clear"
      tabIndex={-1}
      disabled={search.value === ""}
      {...props}
      onClick={(event) => {
        onClick?.(event);
        if (event.defaultPrevented) return;
        search.clear(event.nativeEvent);
        search.input.current?.focus();
      }}
      className={composeClassName(
        search.slots.clearButton(search.value === ""),
        className,
      )}
    >
      {children ?? <X data-slot="close-button-icon" size={14} />}
    </CloseButton>
  );
}

export const SearchField = Object.assign(SearchFieldRoot, {
  Root: SearchFieldRoot,
  Group: SearchFieldGroup,
  Input: SearchFieldInput,
  SearchIcon: SearchFieldSearchIcon,
  ClearButton: SearchFieldClearButton,
});
