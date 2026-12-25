import { ChevronDown } from "@flame/icons/react";
import { Select as BaseSelect } from "@base-ui/react/select";
import {
  useRef,
  type ComponentPropsWithRef,
  type ReactNode,
  type RefObject,
} from "react";
import { composeClassName } from "./class-name";
import { Icon } from "./font-scale";
import { useHiddenRootRetirement } from "./popup-visibility";
import {
  useSelectOption,
  useSelectPopup,
  type SelectOption,
} from "./select-popup";
import { SearchedSelect, type SelectSearch } from "./select-search";
import {
  selectListClasses,
  selectVariants,
  type SelectVariants,
} from "./select.styles";
import { useSharedRef } from "./shared-ref";
import { useFieldVariant } from "./surface-context";

export type { SelectOption } from "./select-popup";
export type { SelectSearch } from "./select-search";

export interface SelectChoiceProps<Value extends string | number>
  extends
    Omit<
      ComponentPropsWithRef<"button">,
      "children" | "onChange" | "type" | "value"
    >,
    SelectVariants {
  options: readonly SelectOption<Value>[];
  /** `null` shows the placeholder. */
  value: Value | null;
  onValueChange(value: NoInfer<Value>): void;
  placeholder?: string;
}

export interface SelectProps<
  Value extends string | number,
> extends SelectChoiceProps<Value> {
  /** For a list that grows with what the user has: it is searched once it is long. */
  search?: SelectSearch;
}

// More options than this do not read at a glance.
const SHORT_LIST = 10;

/** One choice from a list that is too long, or too rarely changed, to keep in view. */
export function Select<Value extends string | number>({
  search,
  ...props
}: SelectProps<Value>) {
  return search && props.options.length > SHORT_LIST ? (
    <SearchedSelect {...props} search={search} />
  ) : (
    <PlainSelect {...props} />
  );
}

function PlainSelect<Value extends string | number>({
  className,
  disabled,
  onValueChange,
  options,
  placeholder,
  ref,
  value,
  variant,
  ...props
}: SelectChoiceProps<Value>) {
  const slots = selectVariants({ variant: useFieldVariant(variant) });
  const retirement = useHiddenRootRetirement<
    BaseSelect.Root.Actions,
    BaseSelect.Root.ChangeEventDetails
  >({});
  const trigger = useRef<HTMLButtonElement>(null);
  return (
    <BaseSelect.Root
      {...retirement}
      disabled={disabled}
      items={options}
      value={value}
      onValueChange={(next) => {
        if (next !== null) onValueChange(next);
      }}
    >
      <BaseSelect.Trigger
        data-slot="select-trigger"
        {...props}
        ref={useSharedRef(trigger, ref)}
        className={composeClassName(
          (state) =>
            slots.trigger({
              disabled: state.disabled,
              invalid: state.valid === false,
            }),
          className,
        )}
        render={(button, state) => (
          // A native `disabled` would drop the focus a choice returns here when
          // the choice itself is what disables the select.
          <button
            {...button}
            disabled={undefined}
            aria-disabled={state.disabled || undefined}
          />
        )}
      >
        {options.find((option) => option.value === value)?.preview}
        <BaseSelect.Value
          placeholder={placeholder}
          className={(state) => slots.value(state.placeholder)}
        />
        <BaseSelect.Icon className={(state) => slots.indicator(state.open)}>
          <Icon glyph={ChevronDown} size="sm" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <SelectPopup trigger={trigger} actions={retirement.actionsRef}>
        {options.map((option) => (
          <Option key={option.value} {...option} />
        ))}
      </SelectPopup>
    </BaseSelect.Root>
  );
}

function Option(option: SelectOption<string | number>) {
  return (
    <BaseSelect.Item
      value={option.value}
      label={option.label}
      {...useSelectOption(option)}
    />
  );
}

function SelectPopup({
  trigger,
  actions,
  children,
}: {
  trigger: RefObject<HTMLButtonElement | null>;
  actions: RefObject<BaseSelect.Root.Actions | null>;
  children: ReactNode;
}) {
  const { portalRef, positioner, finalFocus } = useSelectPopup(
    trigger,
    actions,
  );
  return (
    <BaseSelect.Portal ref={portalRef}>
      <BaseSelect.Positioner {...positioner} alignItemWithTrigger={false}>
        <BaseSelect.Popup
          data-slot="select-popover"
          finalFocus={finalFocus}
          className={(state) => selectListClasses.popup(state)}
        >
          <BaseSelect.List className={selectListClasses.list}>
            {children}
          </BaseSelect.List>
        </BaseSelect.Popup>
      </BaseSelect.Positioner>
    </BaseSelect.Portal>
  );
}
