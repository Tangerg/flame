import { Combobox } from "@base-ui/react/combobox";
import { ChevronDown } from "@flame/icons/react";
import { useRef, useState } from "react";
import { composeClassName } from "./class-name";
import { guardComboboxEnter } from "./combobox-enter";
import { Icon } from "./font-scale";
import { useHiddenRootRetirement } from "./popup-visibility";
import { SearchBox } from "./search-field";
import { rankedMatches } from "./search-words";
import type { SelectChoiceProps } from "./select";
import {
  useSelectOption,
  useSelectPopup,
  type SelectOption,
} from "./select-popup";
import { selectListClasses, selectVariants } from "./select.styles";
import { useSharedRef } from "./shared-ref";
import { useFieldVariant } from "./surface-context";

/** What the search above a long list says. */
export interface SelectSearch {
  /** Names the field by what it looks through. */
  label: string;
  /** Stands in place of the list when nothing matches. */
  empty: string;
}

type Choice = SelectOption<string | number>;

/** A `Select` whose list is searched where it opens. */
export function SearchedSelect<Value extends string | number>({
  className,
  disabled,
  onValueChange,
  options,
  placeholder,
  ref,
  search,
  value,
  variant,
  ...props
}: SelectChoiceProps<Value> & { search: SelectSearch }) {
  const slots = selectVariants({ variant: useFieldVariant(variant) });
  const matcher = Combobox.useFilter();
  const [query, setQuery] = useState("");
  const [height, setHeight] = useState<number>();
  const retirement = useHiddenRootRetirement<
    Combobox.Root.Actions,
    Combobox.Root.OpenChangeEventDetails
  >({});
  const trigger = useRef<HTMLButtonElement>(null);
  const popup = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const { portalRef, positioner, finalFocus } = useSelectPopup(
    trigger,
    retirement.actionsRef,
  );
  function seek(next: string) {
    // Above its trigger, the list would move the search as matches leave.
    if (!next) setHeight(undefined);
    else if (!query) setHeight(popup.current?.offsetHeight);
    setQuery(next);
  }
  const chosen = options.find((option) => option.value === value);
  return (
    <Combobox.Root<Choice>
      {...retirement}
      items={options}
      filteredItems={
        query.trim() ? rankedMatches(options, query, matcher) : options
      }
      autoHighlight
      disabled={disabled}
      inputValue={query}
      onInputValueChange={seek}
      isItemEqualToValue={(option, chosen) => option.value === chosen.value}
      value={chosen ?? null}
      onValueChange={(option) => {
        if (option) onValueChange(option.value as Value);
      }}
    >
      <Combobox.Trigger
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
          <button
            {...button}
            disabled={undefined}
            aria-disabled={state.disabled || undefined}
          >
            {chosen?.preview}
            <span className={slots.value(state.placeholder)}>
              <Combobox.Value placeholder={placeholder} />
            </span>
            <span aria-hidden="true" className={slots.indicator(state.open)}>
              <Icon glyph={ChevronDown} size="sm" />
            </span>
          </button>
        )}
      />
      <Combobox.Portal ref={portalRef}>
        <Combobox.Positioner {...positioner}>
          <Combobox.Popup
            ref={popup}
            data-slot="select-popover"
            aria-label={search.label}
            finalFocus={finalFocus}
            style={({ side }) => ({
              height: side === "top" ? height : undefined,
            })}
            className={(state) => selectListClasses.popup(state, "searched")}
          >
            <Combobox.Input
              onKeyDown={(event) => guardComboboxEnter(event, list.current)}
              render={({ defaultValue: _defaultValue, ...input }) => (
                <SearchBox
                  variant="secondary"
                  input={{
                    ...input,
                    placeholder: search.label,
                    "aria-label": search.label,
                    "aria-labelledby": undefined,
                  }}
                  className={selectListClasses.search}
                />
              )}
            />
            <Combobox.Empty className={selectListClasses.empty}>
              {search.empty}
            </Combobox.Empty>
            <Combobox.List
              ref={list}
              className={selectListClasses.searchedList}
            >
              {(option: Choice) => (
                <Option key={option.value} choice={option} />
              )}
            </Combobox.List>
          </Combobox.Popup>
        </Combobox.Positioner>
      </Combobox.Portal>
    </Combobox.Root>
  );
}

function Option({ choice }: { choice: Choice }) {
  return <Combobox.Item value={choice} {...useSelectOption(choice)} />;
}
