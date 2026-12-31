import { Input as BaseInput } from "@base-ui/react/input";
import { Search } from "@flame/icons/react";
import {
  use,
  useRef,
  type ComponentPropsWithRef,
  type CSSProperties,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { CloseButton } from "./close-button";
import { Icon } from "./font-scale";
import { isImeKey } from "../keyboard";
import { useRetainedFocus } from "./retained-focus";
import { searchFieldClasses, type SearchLook } from "./search-field.styles";
import { useSharedRef } from "../shared-ref";
import { SurfaceContext } from "../surface-context";

interface SearchBoxProps extends SearchLook {
  /** The props of whichever input owns the text. */
  input: ComponentPropsWithRef<"input">;
  /** Empties the field on Escape and by the button `clearLabel` names. */
  onClear?(): void;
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
  size,
  leadsList = false,
  invalid = false,
  disabled = false,
  className,
  style,
}: SearchBoxProps) {
  const raised = use(SurfaceContext) || leadsList;
  const look = { size, leadsList };
  const field = useRef<HTMLInputElement>(null);
  const attach = useSharedRef(field, ref);
  const empty = !input.value;
  return (
    <div
      data-slot="search-field"
      style={style}
      className={clsx(
        searchFieldClasses.group(look, { raised, invalid, disabled }),
        className,
      )}
    >
      <Icon
        glyph={Search}
        className={searchFieldClasses.icon(look, { raised, invalid })}
      />
      <input
        {...input}
        ref={attach}
        onKeyDown={(event) => {
          onKeyDown?.(event);
          // As in a native search field, Escape empties it and an empty one lets Escape pass.
          if (
            !onClear ||
            event.defaultPrevented ||
            event.key !== "Escape" ||
            empty ||
            input.readOnly ||
            isImeKey(event.nativeEvent)
          ) {
            return;
          }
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
          disabled={empty || disabled || input.readOnly}
          onClick={() => {
            onClear?.();
            field.current?.focus();
          }}
          className={searchFieldClasses.clear(empty)}
        />
      )}
    </div>
  );
}

export interface SearchFieldProps
  extends
    Omit<
      ComponentPropsWithRef<"input">,
      "children" | "defaultValue" | "onChange" | "size" | "type" | "value"
    >,
    SearchLook {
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
  leadsList,
  onValueChange,
  placeholder,
  size,
  style,
  value,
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
          size={size}
          leadsList={leadsList}
          invalid={state.valid === false}
          disabled={state.disabled || disabled}
          className={className}
          style={style}
        >
          {children}
        </SearchBox>
      )}
    />
  );
}
