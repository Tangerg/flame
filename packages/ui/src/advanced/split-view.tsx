import { Columns, Plus, RectangleHorizontal, Rows } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import type { ChoiceMenuOption } from "./choice-menu";
import { ContentVisibility } from "../content-visibility";
import { Icon } from "../basic/font-scale";
import { space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";
import { ViewSwitcher } from "./view-switcher";

const WIDE = "@container split-view (min-width: 628px)";

const styles = stylex.create({
  root: {
    containerName: "split-view",
    containerType: "inline-size",
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minWidth: 0,
    minHeight: 0,
    gap: space.s2,
  },
  controls: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
  },
  rows: { display: { default: "block", [WIDE]: "none" } },
  columns: { display: { default: "none", [WIDE]: "block" } },
  panes: {
    display: "grid",
    flex: 1,
    minHeight: 0,
    gap: space.s2,
    gridAutoColumns: "minmax(0, 1fr)",
    gridAutoRows: "minmax(0, 1fr)",
  },
  pair: {
    gridTemplateColumns: { default: null, [WIDE]: "repeat(2, minmax(0, 1fr))" },
  },
  pane: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
  },
});

export interface SplitSelection {
  active: string;
  beside?: string;
}

export interface SplitViewProps<Item extends ChoiceMenuOption<string>> {
  items: readonly Item[];
  selection: SplitSelection;
  onSelectionChange(selection: SplitSelection): void;
  label: string;
  allLabel: string;
  splitLabel: string;
  singleLabel: string;
  add?: { label: string; create(): string };
  actions?: ReactNode;
  children(item: Item): ReactNode;
}

export function SplitView<Item extends ChoiceMenuOption<string>>({
  items,
  selection: { active, beside },
  onSelectionChange,
  label,
  allLabel,
  splitLabel,
  singleLabel,
  add,
  actions,
  children,
}: SplitViewProps<Item>) {
  const index = items.findIndex((item) => item.value === active);
  const neighbor = items[index + 1] ?? items[index - 1];
  const split = beside !== undefined;
  function activate(value: string) {
    if (value !== active) {
      onSelectionChange({
        active: value,
        beside: value === beside ? active : beside,
      });
    }
  }
  function toggle() {
    if (split) {
      onSelectionChange({ active });
    } else if (neighbor) {
      onSelectionChange({ active, beside: neighbor.value });
    } else if (add) {
      onSelectionChange({ active: add.create(), beside: active });
    }
  }
  return (
    <div data-slot="split-view" {...stylex.props(styles.root)}>
      <div {...stylex.props(styles.controls)}>
        <ViewSwitcher
          label={label}
          allLabel={allLabel}
          items={items}
          value={active}
          onValueChange={activate}
        />
        {add && (
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={add.label}
            onClick={() => onSelectionChange({ active: add.create() })}
          >
            <Icon glyph={Plus} />
          </Tooltip.Button>
        )}
        {(split || neighbor || add) && (
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={split ? singleLabel : splitLabel}
            onClick={toggle}
          >
            {split ? (
              <Icon glyph={RectangleHorizontal} />
            ) : (
              <>
                <Icon glyph={Rows} {...stylex.props(styles.rows)} />
                <Icon glyph={Columns} {...stylex.props(styles.columns)} />
              </>
            )}
          </Tooltip.Button>
        )}
        {actions}
      </div>
      <div {...stylex.props(styles.panes, split && styles.pair)}>
        {items.map((item) => {
          const visible = item.value === active || item.value === beside;
          return (
            <div
              key={item.value}
              data-slot="split-view-pane"
              hidden={!visible}
              onFocusCapture={() => {
                if (visible) activate(item.value);
              }}
              {...stylex.props(visible && styles.pane)}
            >
              <ContentVisibility visible={visible}>
                {children(item)}
              </ContentVisibility>
            </div>
          );
        })}
      </div>
    </div>
  );
}
