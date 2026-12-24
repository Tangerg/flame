import { Fragment, type KeyboardEvent, type ReactElement, type Ref, useRef } from "react";
import * as stylex from "@stylexjs/stylex";
import { Dropdown, Icon, Label, Separator, vocab } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { activeDockTab } from "@/ui/agent/context-dock";
import { AgentRow } from "@/ui/agent/navigation-row";
import { iconGlyph, type IconName } from "@/ui/icons/index";

const styles = stylex.create({
  root: {
    display: "grid",
    height: "100%",
    // The list rests above the middle, where an otherwise empty pane is read first.
    gridTemplateRows: "minmax(0, 2fr) auto minmax(0, 3fr)",
    justifyItems: "center",
    paddingInline: "var(--dock-content-edge)",
    paddingBlock: space.s4,
    overflowY: "auto",
  },
  list: {
    display: "grid",
    gap: space.s0_5,
    gridRowStart: 2,
    width: "min(100%, calc(var(--spacing) * 72))",
  },
});

export interface DockLauncherItem {
  id: string;
  title: string;
  icon?: IconName;
}

type DockLauncherItems = readonly DockLauncherItem[];

/** The views the Dock can open, in a menu that hands the focus to the opened tab. */
export function AgentDockMenu({
  label,
  groups,
  onOpen,
  trigger,
}: {
  label: string;
  groups: readonly DockLauncherItems[];
  onOpen(id: string): void;
  trigger(ref: Ref<HTMLButtonElement>): ReactElement;
}) {
  const triggerRef = useRef<HTMLButtonElement>(null);
  const opened = useRef(false);
  return (
    <Dropdown
      onOpenChange={(open) => {
        if (open) opened.current = false;
      }}
    >
      {trigger(triggerRef)}
      <Dropdown.Popover
        placement="bottom start"
        aria-label={label}
        finalFocus={() => (opened.current && activeDockTab(triggerRef.current)) || true}
      >
        <Dropdown.Menu>
          {groups.map((items, group) => (
            <Fragment key={items[0]?.id}>
              {group > 0 && <Separator />}
              {items.map(({ id, title, icon = "panel-r" }) => (
                <Dropdown.Item
                  key={id}
                  textValue={title}
                  onClick={() => {
                    opened.current = true;
                    onOpen(id);
                  }}
                >
                  <Icon glyph={iconGlyph(icon)} {...stylex.props(vocab.muted)} />
                  <Label>{title}</Label>
                </Dropdown.Item>
              ))}
            </Fragment>
          ))}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}

function moveFocus(event: KeyboardEvent<HTMLElement>) {
  const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
  const list = event.currentTarget;
  // The menu's own keys arrive here through its portal.
  if (!step || !(event.target instanceof Node && list.contains(event.target))) return;
  const rows = [...list.querySelectorAll("button")];
  const next = rows.findIndex((row) => row === event.target) + step;
  rows[(next + rows.length) % rows.length]?.focus();
  event.preventDefault();
  event.stopPropagation();
}

/** What an empty Dock shows: the views people open every day, and the others behind one row. */
export function AgentDockLauncher({
  label,
  items,
  more,
  firstRef,
  onOpen,
}: {
  label: string;
  items: DockLauncherItems;
  more?: { label: string; items: DockLauncherItems };
  firstRef?: Ref<HTMLButtonElement>;
  onOpen(id: string): void;
}) {
  return (
    <div {...stylex.props(styles.root)}>
      <nav aria-label={label} onKeyDownCapture={moveFocus} {...stylex.props(styles.list)}>
        {items.map(({ id, title, icon = "panel-r" }, index) => (
          <AgentRow
            key={id}
            ref={index === 0 ? firstRef : undefined}
            icon={icon}
            onClick={() => onOpen(id)}
          >
            {title}
          </AgentRow>
        ))}
        {more && (
          <AgentDockMenu
            label={more.label}
            groups={[more.items]}
            onOpen={onOpen}
            trigger={(ref) => (
              <AgentRow ref={ref} icon="more">
                {more.label}
              </AgentRow>
            )}
          />
        )}
      </nav>
    </div>
  );
}
