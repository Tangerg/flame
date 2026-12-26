import { Fragment, type KeyboardEvent, type ReactElement, type Ref, useRef } from "react";
import * as stylex from "@stylexjs/stylex";
import { Dropdown, Icon, Label, Separator, Tooltip, vocab } from "@flame/ui";
import { layout, space, type } from "@flame/ui/tokens.stylex";
import { activeDockTab, type AgentDockTab, revealActiveDockTab } from "@/ui/agent/dock-tab-strip";
import { AgentRow } from "@/ui/agent/navigation-row";
import { iconGlyph } from "@/ui/icons/index";

const styles = stylex.create({
  root: {
    display: "grid",
    height: "100%",
    // The list rests above the middle, where an otherwise empty pane is read first.
    gridTemplateRows: "minmax(0, 2fr) auto minmax(0, 3fr)",
    justifyItems: "center",
    paddingInline: layout.edgeGutter,
    paddingBlock: space.s4,
    overflowY: "auto",
  },
  list: {
    display: "grid",
    gap: space.s0_5,
    gridRowStart: 2,
    width: "min(100%, calc(var(--spacing) * 72))",
  },
  tabMenu: { maxWidth: "min(24rem, var(--available-width))" },
  tabLabel: {
    minWidth: 0,
    paddingInlineEnd: space.s3,
    overflowWrap: "anywhere",
    whiteSpace: "normal",
  },
  directory: { marginInlineStart: space.s2 },
});

type DockLauncherItems = readonly Pick<AgentDockTab, "id" | "title" | "icon" | "fileLabel">[];

type DockMenuProps = {
  label: string;
  onOpen(id: string): void;
  resumeDraft?(): boolean;
  trigger?(ref: Ref<HTMLButtonElement>): ReactElement;
} & ({ tabs: readonly AgentDockTab[] } | { groups: readonly DockLauncherItems[] });

export function AgentDockMenu(props: DockMenuProps) {
  const { label, onOpen, trigger, resumeDraft } = props;
  const tabs = "tabs" in props ? props.tabs : undefined;
  const groups = "groups" in props ? props.groups : [props.tabs];
  const selectedId = tabs?.find((tab) => tab.active)?.id;
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popupRef = useRef<HTMLDivElement>(null);
  const opened = useRef(false);
  return (
    <Dropdown
      onOpenChange={(open) => {
        if (open) opened.current = false;
      }}
    >
      {trigger ? (
        trigger(triggerRef)
      ) : (
        <Tooltip.Button
          ref={triggerRef}
          data-dock-tab-switcher={tabs ? "" : undefined}
          aria-label={label}
          placement="bottom"
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={iconGlyph(tabs ? "chevron-down" : "plus")} size={tabs ? "sm" : "md"} />
        </Tooltip.Button>
      )}
      <Dropdown.Popover
        ref={popupRef}
        placement={tabs ? "bottom end" : "bottom start"}
        aria-label={label}
        className={stylex.props(tabs && styles.tabMenu).className}
        finalFocus={() => {
          const button = triggerRef.current;
          if (!button) return false;
          const { activeElement, body } = button.ownerDocument;
          if (
            activeElement !== button &&
            activeElement !== body &&
            !popupRef.current?.contains(activeElement)
          )
            return false;
          if (resumeDraft?.()) return false;
          return (opened.current && activeDockTab(button)) || true;
        }}
      >
        <Dropdown.Menu
          selectionMode={tabs ? "single" : "none"}
          selectedKeys={selectedId ? [selectedId] : undefined}
        >
          {groups.map((items, group) => (
            <Fragment key={items[0]?.id}>
              {group > 0 && <Separator />}
              {items.map((item) => {
                const { id, title, icon = "panel-r", fileLabel: file } = item;
                return (
                  <Dropdown.Item
                    key={id}
                    id={id}
                    textValue={title}
                    aria-label={file ? title : undefined}
                    onClick={() => {
                      opened.current = true;
                      if (id === selectedId) revealActiveDockTab(triggerRef.current);
                      else onOpen(id);
                    }}
                  >
                    <Icon glyph={iconGlyph(icon)} {...stylex.props(vocab.muted)} />
                    <Label {...stylex.props(tabs && styles.tabLabel)}>
                      {file?.name ?? title}
                      {file?.directory && (
                        <bdi dir="ltr" {...stylex.props(styles.directory, type.uiSm, vocab.muted)}>
                          {file.directory}
                        </bdi>
                      )}
                    </Label>
                    {tabs && <Dropdown.ItemIndicator placement="end" />}
                  </Dropdown.Item>
                );
              })}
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
