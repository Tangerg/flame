import { ChevronDown, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, type ReactElement, type Ref } from "react";
import { Dropdown } from "./dropdown";
import { Icon, type IconGlyph } from "./font-scale";
import { Label } from "./menu-text";
import { space, type } from "./tokens.stylex";
import { Tooltip } from "./tooltip";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  menu: { maxWidth: "min(24rem, var(--available-width))" },
  start: { marginBlockStart: space.s2 },
  title: {
    minWidth: 0,
    overflowWrap: "anywhere",
    whiteSpace: "normal",
  },
  detail: { display: "block" },
});

export interface ViewOption {
  id: string;
  title: string;
  icon: IconGlyph;
  display?: { name: string; detail: string };
}

export type ViewGroup = readonly ViewOption[];

export interface ViewMenuProps {
  label: string;
  groups: readonly ViewGroup[];
  currentId?: string | null;
  onOpen(id: string, opener: HTMLButtonElement): void;
  finalFocus?(
    opener: HTMLButtonElement,
    opened: boolean,
  ): HTMLElement | boolean;
  trigger?(ref: Ref<HTMLButtonElement>): ReactElement;
}

export function ViewMenu({
  label,
  groups,
  currentId,
  onOpen,
  finalFocus,
  trigger,
}: ViewMenuProps) {
  const opener = useRef<HTMLButtonElement>(null);
  const popup = useRef<HTMLDivElement>(null);
  const opened = useRef(false);
  const switching = currentId !== undefined;
  const available = groups.filter((items) => items.length);
  if (!available.length) return null;
  return (
    <Dropdown
      onOpenChange={(open) => {
        if (open) opened.current = false;
      }}
    >
      {trigger ? (
        trigger(opener)
      ) : (
        <Tooltip.Button
          ref={opener}
          data-view-menu={switching ? "switch" : "open"}
          aria-label={label}
          placement="bottom"
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon
            glyph={switching ? ChevronDown : Plus}
            size={switching ? "sm" : "md"}
          />
        </Tooltip.Button>
      )}
      <Dropdown.Popover
        ref={popup}
        placement={switching ? "bottom end" : "bottom start"}
        aria-label={label}
        {...stylex.props(styles.menu)}
        finalFocus={() => {
          const button = opener.current;
          if (!button) return false;
          const { activeElement, body } = button.ownerDocument;
          if (
            activeElement !== button &&
            activeElement !== body &&
            !popup.current?.contains(activeElement)
          )
            return false;
          return finalFocus?.(button, opened.current) ?? true;
        }}
      >
        <Dropdown.Menu
          selectionMode={switching ? "single" : "none"}
          selectedKeys={
            switching ? (currentId == null ? [] : [currentId]) : undefined
          }
        >
          {available.flatMap((items, group) =>
            items.map(({ id, title, icon, display }, index) => (
              <Dropdown.Item
                key={id}
                id={id}
                {...stylex.props(group > 0 && index === 0 && styles.start)}
                textValue={title}
                aria-label={display ? title : undefined}
                onClick={() => {
                  if (!opener.current) return;
                  opened.current = true;
                  onOpen(id, opener.current);
                }}
              >
                <Icon glyph={icon} {...stylex.props(vocab.muted)} />
                <Label {...stylex.props(styles.title)}>
                  <bdi>{display?.name ?? title}</bdi>
                  {display && (
                    <bdi
                      {...stylex.props(styles.detail, type.uiSm, vocab.muted)}
                    >
                      {display.detail}
                    </bdi>
                  )}
                </Label>
                {switching && <Dropdown.ItemIndicator placement="end" />}
              </Dropdown.Item>
            )),
          )}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
