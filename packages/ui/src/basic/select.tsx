import { ChevronDown } from "@flame/icons/react";
import { Select as BaseSelect } from "@base-ui/react/select";
import { use } from "react";
import { composeClassName } from "../class-name";
import { overlayMark } from "../overlays";
import { Icon } from "./font-scale";
import type { SelectChoiceProps, SelectOption } from "./select-option";
import { useSelectOption, useSelectPopup } from "./select-popup";
import { SearchedSelect, type SelectSearch } from "./select-search";
import { selectClasses, selectListClasses } from "./select.styles";
import { useSharedRef } from "../shared-ref";
import { SurfaceContext } from "../surface-context";

export type { SelectOption } from "./select-option";
export type { SelectSearch } from "./select-search";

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
  ...props
}: SelectChoiceProps<Value>) {
  const raised = use(SurfaceContext);
  const { root, trigger, portalRef, positioner, finalFocus } = useSelectPopup();
  return (
    <BaseSelect.Root
      {...root}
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
            selectClasses.trigger({
              raised,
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
          className={(state) => selectClasses.value(state.placeholder)}
        />
        <BaseSelect.Icon
          className={(state) => selectClasses.indicator(state.open)}
        >
          <Icon glyph={ChevronDown} size="sm" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <BaseSelect.Portal ref={portalRef}>
        <BaseSelect.Positioner {...positioner} alignItemWithTrigger={false}>
          <BaseSelect.Popup
            data-slot="select-popover"
            {...overlayMark("menu")}
            finalFocus={finalFocus}
            className={(state) => selectListClasses.popup(state)}
          >
            <BaseSelect.List className={selectListClasses.list}>
              {options.map((option) => (
                <Option key={option.value} {...option} />
              ))}
            </BaseSelect.List>
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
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
