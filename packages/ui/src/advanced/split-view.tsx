import { Columns, Plus, RectangleHorizontal, Rows } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { createContext, use, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { ContentVisibility } from "../content-visibility";
import { Icon } from "../basic/font-scale";
import { Tabs } from "../basic/tabs";
import { space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";
import { ViewTabs, type ViewTab } from "./view-tabs";

// Two panes of the least width and the gap between them. The bar asks for the
// same width as the panes, which are no container themselves.
const LEAST = "310px";
const WIDE = "@container split-bar (min-width: 636px)";

const styles = stylex.create({
  root: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minWidth: 0,
    minHeight: 0,
    gap: space.s2,
  },
  bar: {
    containerName: "split-bar",
    containerType: "inline-size",
    display: "flex",
    alignItems: "center",
    gap: space.s1,
  },
  // The icon of the first tab stands on the edge of the panes.
  tabs: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    minWidth: 0,
    marginInlineStart: `calc(-1 * ${space.s2})`,
  },
  end: {
    "--ghost-hang-end": 1,
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s1,
    marginInlineStart: "auto",
  },
  actions: { display: "contents", "--ghost-hang-end": "inherit" },
  rows: { display: { default: "block", [WIDE]: "none" } },
  columns: { display: { default: "none", [WIDE]: "block" } },
  panes: {
    display: "grid",
    flex: 1,
    minHeight: 0,
    gap: space.s4,
    gridTemplateColumns: `repeat(auto-fit, minmax(min(100%, ${LEAST}), 1fr))`,
    gridAutoRows: "minmax(0, 1fr)",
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

export interface SplitViewProps<Item extends ViewTab> {
  items: readonly Item[];
  selection: SplitSelection;
  onSelectionChange(selection: SplitSelection): void;
  label: string;
  allLabel: string;
  splitLabel: string;
  singleLabel: string;
  closeLabel(title: string): string;
  onClose(id: string): void;
  /** The reader wants to work in a view, as in `ViewTabs.List`. */
  onOpen?(id: string): void;
  /** Opens another view and selects it, next to the one that stays in sight. */
  add: { label: string; onAdd(beside: string | undefined): void };
  children(item: Item): ReactNode;
}

const ActionsPlace = createContext<HTMLElement | null>(null);

function SplitViewRoot<Item extends ViewTab>({
  items,
  selection: { active, beside },
  onSelectionChange,
  label,
  allLabel,
  splitLabel,
  singleLabel,
  closeLabel,
  onClose,
  onOpen,
  add,
  children,
}: SplitViewProps<Item>) {
  const [actions, setActions] = useState<HTMLElement | null>(null);
  const index = items.findIndex(({ id }) => id === active);
  const neighbor = items[index + 1] ?? items[index - 1];
  const isSplit = beside !== undefined;
  function activate(id: string | null) {
    if (id !== null && id !== active) {
      onSelectionChange({
        active: id,
        beside: id === beside ? active : beside,
      });
    }
  }
  function toggle() {
    if (isSplit) {
      onSelectionChange({ active });
    } else if (neighbor) {
      onSelectionChange({ active, beside: neighbor.id });
    } else {
      add.onAdd(active);
    }
  }
  return (
    <ViewTabs
      value={active}
      onValueChange={activate}
      className={stylex.props(styles.root).className}
    >
      <div data-slot="split-view-bar" {...stylex.props(styles.bar)}>
        <div {...stylex.props(styles.tabs)}>
          <ViewTabs.List
            tabs={items.map((item) => ({
              ...item,
              isBeside: item.id === beside,
            }))}
            label={label}
            allLabel={allLabel}
            closeLabel={closeLabel}
            onClose={onClose}
            onOpen={onOpen}
          />
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={add.label}
            onClick={() => add.onAdd(beside)}
          >
            <Icon glyph={Plus} />
          </Tooltip.Button>
        </div>
        <div {...stylex.props(styles.end)}>
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={isSplit ? singleLabel : splitLabel}
            // The caret stays in its pane.
            onMouseDown={(event) => event.preventDefault()}
            onClick={toggle}
          >
            {isSplit ? (
              <Icon glyph={RectangleHorizontal} />
            ) : (
              <>
                <Icon glyph={Rows} {...stylex.props(styles.rows)} />
                <Icon glyph={Columns} {...stylex.props(styles.columns)} />
              </>
            )}
          </Tooltip.Button>
          <div ref={setActions} {...stylex.props(styles.actions)} />
        </div>
      </div>
      <div {...stylex.props(styles.panes)}>
        {items.map((item) => {
          const visible = item.id === active || item.id === beside;
          return (
            <Tabs.Panel
              key={item.id}
              value={item.id}
              data-slot="split-view-pane"
              keepMounted
              hidden={!visible}
              inert={!visible}
              tabIndex={-1}
              onFocusCapture={() => activate(item.id)}
              {...stylex.props(visible && styles.pane)}
            >
              <ActionsPlace value={item.id === active ? actions : null}>
                <ContentVisibility visible={visible}>
                  {children(item)}
                </ContentVisibility>
              </ActionsPlace>
            </Tabs.Panel>
          );
        })}
      </div>
    </ViewTabs>
  );
}

/** Commands of the view around them, which stand in the bar while it is active. */
function SplitViewActions({ children }: { children: ReactNode }) {
  const place = use(ActionsPlace);
  return place && createPortal(children, place);
}

export const SplitView = Object.assign(SplitViewRoot, {
  Actions: SplitViewActions,
});
