import { Input as BaseInput } from "@base-ui/react/input";
import { Search, X } from "@flame/icons/react";
import {
  useCallback,
  useRef,
  type ComponentPropsWithRef,
  type CSSProperties,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { CloseButton } from "./close-button";
import { isImeKey } from "./keyboard";
import { useRetainedFocus } from "./retained-focus";
import {
  searchFieldClasses,
  type SearchFieldVariants,
} from "./search-field.styles";
import { useFieldVariant } from "./surface-context";

interface SearchBoxProps extends SearchFieldVariants {
  /** The props of whichever input owns the text. */
  input: ComponentPropsWithRef<"input">;
  onClear(): void;
  clearLabel?: string;
  children?: ReactNode;
  invalid?: boolean;
  disabled?: boolean;
  className?: string;
  style?: CSSProperties;
}

/** A search field around an input that a combobox or a field already drives. */
export function SearchBox({
  input: { ref, onKeyDown, ...input },
  onClear,
  clearLabel,
  children,
  invalid = false,
  disabled = false,
  variant,
  className,
  style,
}: SearchBoxProps) {
  const field = useRef<HTMLInputElement>(null);
  // An inline ref detaches on every render, so a dialog closing in that commit would find
  // the caller's ref empty and lose focus.
  const attach = useCallback(
    (element: HTMLInputElement | null) => {
      field.current = element;
      if (typeof ref === "function") return ref(element);
      if (ref) ref.current = element;
    },
    [ref],
  );
  const empty = !input.value;
  return (
    <div
      data-slot="search-field"
      style={style}
      className={clsx(
        searchFieldClasses.group({
          variant: useFieldVariant(variant),
          invalid,
          disabled,
        }),
        className,
      )}
    >
      <Search aria-hidden="true" className={searchFieldClasses.icon} />
      <input
        {...input}
        ref={attach}
        onKeyDown={(event) => {
          onKeyDown?.(event);
          // As in a native search field, Escape empties it and an empty one lets Escape pass.
          if (
            event.defaultPrevented ||
            event.key !== "Escape" ||
            empty ||
            input.readOnly ||
            isImeKey(event.nativeEvent)
          )
            return;
          event.preventDefault();
          event.stopPropagation();
          onClear();
        }}
        className={searchFieldClasses.input(Boolean(clearLabel))}
      />
      {children}
      {clearLabel && (
        <CloseButton
          aria-label={clearLabel}
          tabIndex={-1}
          disabled={empty}
          onClick={() => {
            onClear();
            field.current?.focus();
          }}
          className={searchFieldClasses.clear(empty)}
        >
          <X size={14} />
        </CloseButton>
      )}
    </div>
  );
}

export interface SearchFieldProps
  extends
    Omit<
      ComponentPropsWithRef<"input">,
      "children" | "defaultValue" | "onChange" | "type" | "value"
    >,
    SearchFieldVariants {
  value: string;
  onValueChange(value: string): void;
  /** Names the button that empties the field; without it only Escape does. */
  clearLabel?: string;
  /** What the search came to, at the end of the field. */
  children?: ReactNode;
}

/** `className` and `style` place the whole field; everything else is the input's. */
export function SearchField({
  children,
  className,
  clearLabel,
  disabled = false,
  onValueChange,
  placeholder,
  style,
  value,
  variant,
  ...props
}: SearchFieldProps) {
  const input = useRetainedFocus({ ...props, disabled });
  return (
    <BaseInput
      type="search"
      autoCapitalize="none"
      autoCorrect="off"
      spellCheck={false}
      {...input}
      placeholder={placeholder ?? props["aria-label"]}
      value={value}
      onValueChange={(next) => onValueChange(next)}
      render={(element, state) => (
        <SearchBox
          input={element}
          onClear={() => onValueChange("")}
          clearLabel={clearLabel}
          invalid={state.valid === false}
          disabled={state.disabled || disabled}
          variant={variant}
          className={className}
          style={style}
        >
          {children}
        </SearchBox>
      )}
    />
  );
}
