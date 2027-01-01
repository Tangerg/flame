import { Combobox } from "@base-ui/react/combobox";
import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  use,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type ReactNode,
} from "react";
import { composeClassName } from "../class-name";
import { overlayMark } from "../overlays";
import { guardComboboxEnter } from "./combobox-enter";
import { fieldGroup, groupInput } from "./field-group.styles";
import { Icon } from "./font-scale";
import { useHiddenRootRetirement } from "./popup-visibility";
import { useRetainedFocus } from "./retained-focus";
import { useMatches } from "./search-words";
import type { SelectOption } from "./select-option";
import { useOptionPopup, useSelectOption } from "./select-popup";
import { selectClasses, selectListClasses } from "./select.styles";
import { SurfaceContext } from "../surface-context";
import { conditionOf, exactText } from "./text-field";
import { space } from "../tokens.stylex";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  field: { "@layer components": { cursor: "text" } },
  input: { "@layer components": { paddingInlineEnd: space.s7 } },
});

/** A text the field can write for the reader. */
export interface Suggestion extends Omit<
  SelectOption<string>,
  "disabled" | "label"
> {
  content?: ReactNode;
}

type Choice = Suggestion & { label: string };

export interface SuggestFieldProps extends Omit<
  ComponentPropsWithRef<"input">,
  "children" | "defaultValue" | "onChange" | "type" | "value"
> {
  value: string;
  onValueChange(value: string): void;
  suggestions: readonly Suggestion[];
  /** Holds an exact text, such as a path. */
  literal?: boolean;
}

/**
 * A text field that offers what is already known and takes any text.
 * `className` and `style` place the whole field; everything else is the input's.
 */
export function SuggestField({
  className,
  disabled = false,
  literal,
  onKeyDown,
  onValueChange,
  style,
  suggestions,
  value,
  ...props
}: SuggestFieldProps) {
  const { onBlur, readOnly, ...input } = useRetainedFocus({
    ...props,
    disabled,
  });
  const raised = use(SurfaceContext);
  const find = useMatches();
  const [open, setOpen] = useState(false);
  // What stands in the field already is no search for something else.
  const [typed, setTyped] = useState(false);
  const list = useRef<HTMLDivElement>(null);
  const choices: Choice[] = suggestions.map((suggestion) => ({
    ...suggestion,
    label: suggestion.value,
  }));
  const offered = typed ? find(choices, value) : choices;
  const shown = open && !readOnly && offered.length > 0;
  const retirement = useHiddenRootRetirement<
    Combobox.Root.Actions,
    Combobox.Root.OpenChangeEventDetails
  >({
    open: shown,
    onOpenChange(next, { reason }) {
      setOpen(next);
      if (next) setTyped(reason === "input-change");
    },
  });
  const { portalRef, positioner } = useOptionPopup(retirement.actionsRef);
  return (
    <Combobox.Root<Choice>
      {...retirement}
      open={shown}
      disabled={input.disabled}
      readOnly={readOnly}
      items={choices}
      filteredItems={offered}
      isItemEqualToValue={(choice, chosen) => choice.value === chosen.value}
      value={choices.find((choice) => choice.value === value) ?? null}
      onValueChange={(choice) => {
        if (choice) onValueChange(choice.value);
      }}
      inputValue={value}
      onInputValueChange={(next, details) => {
        // Base UI empties a combobox on Escape and once a text is no choice of it.
        if (details.reason === "escape-key") details.allowPropagation();
        if (details.reason !== "input-change") return;
        setTyped(true);
        onValueChange(next);
      }}
    >
      <Combobox.InputGroup
        data-slot="suggest-field"
        role={undefined}
        style={style}
        className={composeClassName(
          (state) =>
            stylex.props(
              fieldGroup({ raised, ...conditionOf(state, input) }),
              styles.field,
            ).className,
          className,
        )}
      >
        <Combobox.Input
          {...(literal && exactText)}
          {...input}
          onKeyDown={(event) => {
            onKeyDown?.(event);
            guardComboboxEnter(event, list.current);
          }}
          onBlur={(event) => {
            setOpen(false);
            onBlur(event);
          }}
          {...stylex.props(groupInput, styles.input, literal && vocab.mono)}
        />
        {choices.length > 0 && (
          <span aria-hidden="true" className={selectClasses.indicator(shown)}>
            <Icon glyph={ChevronDown} size="sm" />
          </span>
        )}
      </Combobox.InputGroup>
      <Combobox.Portal ref={portalRef}>
        <Combobox.Positioner {...positioner}>
          <Combobox.Popup
            data-slot="select-popover"
            {...overlayMark("menu")}
            className={(state) => selectListClasses.popup(state, "short")}
          >
            <Combobox.List ref={list} className={selectListClasses.shortList}>
              {(choice: Choice) => (
                <Option key={choice.value} choice={choice} />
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
