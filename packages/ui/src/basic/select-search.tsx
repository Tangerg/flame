import { Combobox } from "@base-ui/react/combobox";
import { ChevronDown } from "@flame/icons/react";
import { use, useRef, useState } from "react";
import { composeClassName } from "../class-name";
import { overlayMark } from "../overlays";
import { guardComboboxEnter } from "./combobox-enter";
import { Icon } from "./font-scale";
import { SearchBox } from "./search-field";
import { useMatches } from "./search-words";
import type { SelectChoiceProps, SelectOption } from "./select-option";
import { useSelectOption, useSelectPopup } from "./select-popup";
import { selectClasses, selectListClasses } from "./select.styles";
import { useSharedRef } from "../shared-ref";
import { SurfaceContext } from "../surface-context";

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
  ...props
}: SelectChoiceProps<Value> & { search: SelectSearch }) {
  const raised = use(SurfaceContext);
  const find = useMatches();
  const [query, setQuery] = useState("");
  const [height, setHeight] = useState<number>();
  const { root, trigger, portalRef, positioner, finalFocus } = useSelectPopup();
  const popup = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  function seek(next: string) {
    // Above its trigger, the list would move the search as matches leave.
    if (!next) {
      setHeight(undefined);
    } else if (!query) {
      setHeight(popup.current?.offsetHeight);
    }
    setQuery(next);
  }
  const chosen = options.find((option) => option.value === value);
  return (
    <Combobox.Root<Choice>
      {...root}
      items={options}
      filteredItems={find(options, query)}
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
            selectClasses.trigger({
              raised,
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
            <span className={selectClasses.value(state.placeholder)}>
              <Combobox.Value placeholder={placeholder} />
            </span>
            <span
              aria-hidden="true"
              className={selectClasses.indicator(state.open)}
            >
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
            {...overlayMark("menu")}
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
                  leadsList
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
