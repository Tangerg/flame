import {
  GridList as AriaGridList,
  GridListHeader,
  GridListItem,
  GridListSection,
  type GridListItemProps,
  type GridListProps as AriaGridListProps,
} from "react-aria-components";
import type { ReactNode, Ref } from "react";
import { isImeKey } from "../keyboard";

export interface GridListProps extends Pick<
  AriaGridListProps<object>,
  "children" | "id" | "style"
> {
  ref?: Ref<HTMLDivElement>;
  className?: string;
  "aria-label": string;
  /** Stands in place of the rows. */
  empty?: ReactNode;
  /** The list keeps the keys pressed on a control of a row, this one too. */
  onEscape?(): void;
}

/**
 * Rows that hold their own controls. The up and down arrows walk the rows, the Tab
 * key the controls of one.
 */
function List({ empty, onEscape, ...props }: GridListProps) {
  return (
    <AriaGridList
      {...props}
      disallowTypeAhead
      keyboardNavigationBehavior="tab"
      renderEmptyState={() => empty}
      render={(list) => (
        <div
          {...list}
          onKeyDownCapture={(event) => {
            if (
              !onEscape ||
              event.key !== "Escape" ||
              isImeKey(event.nativeEvent)
            ) {
              return;
            }
            event.preventDefault();
            event.stopPropagation();
            onEscape();
          }}
        />
      )}
    />
  );
}

export interface GridListRowProps extends Pick<
  GridListItemProps,
  "onPointerMove" | "onPointerLeave" | "style"
> {
  id: string;
  /** Names the row by what it stands for. */
  text: string;
  className?: string;
  children: ReactNode;
}

function Row({ id, text, ...props }: GridListRowProps) {
  return (
    <GridListItem
      {...props}
      id={id}
      textValue={text}
      focusMode="child"
      allowsArrowNavigation
      render={(row, { state }) => (
        <div
          {...row}
          data-slot="grid-list-row"
          onFocus={(event) => {
            row.onFocus?.(event);
            // The arrows go on from the row whose control was pressed.
            state.selectionManager.setFocusedKey(id);
          }}
        />
      )}
    />
  );
}

/** Takes the focus from a field above the list into its first or its last row. */
export function focusGridListRow(
  list: HTMLElement | null,
  place: "first" | "last",
): boolean {
  const rows = list?.querySelectorAll<HTMLElement>(
    '[data-slot="grid-list-row"]',
  );
  // Through the row, so that the list knows which one the control belongs to.
  const row = rows?.[place === "first" ? 0 : rows.length - 1];
  row?.focus();
  return !!row;
}

export const GridList = Object.assign(List, {
  Row,
  Section: GridListSection,
  Label: GridListHeader,
});
