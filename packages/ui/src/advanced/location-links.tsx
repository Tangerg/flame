import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef } from "react";
import { Button } from "../basic/button";
import { Dropdown } from "../basic/dropdown";
import { Icon } from "../basic/font-scale";
import { space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  links: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s0_5,
    flexWrap: "wrap",
    minWidth: 0,
    verticalAlign: "middle",
    fontVariantNumeric: "tabular-nums",
  },
  target: {
    fontVariantNumeric: "tabular-nums",
    overflowWrap: "anywhere",
    paddingInline: space.s1_5,
    minWidth: "var(--control-height-sm)",
  },
});

export interface LocationLinksProps<Id extends string | number> {
  items: readonly {
    id: Id;
    label: string;
    shortLabel?: string;
    current?: "page" | "location";
  }[];
  label: string;
  summary?: string;
  disabled?: boolean;
  onOpen(id: Id, opener: HTMLButtonElement): void;
}

export function LocationLinks<Id extends string | number>({
  items,
  label,
  summary,
  disabled,
  onOpen,
}: LocationLinksProps<Id>) {
  const trigger = useRef<HTMLButtonElement>(null);
  if (!items.length) return null;
  if (items.length <= 3) {
    return (
      <span role="group" aria-label={label} {...stylex.props(styles.links)}>
        {items.map((item) => (
          <Tooltip.Button
            key={item.id}
            size="sm"
            variant={item.current ? "tertiary" : "ghost"}
            aria-label={item.label}
            aria-current={item.current}
            disabled={disabled}
            onClick={(event) => {
              if (!item.current) onOpen(item.id, event.currentTarget);
            }}
            {...stylex.props(styles.target)}
          >
            <bdi>{item.shortLabel ?? item.label}</bdi>
          </Tooltip.Button>
        ))}
      </span>
    );
  }
  return (
    <Dropdown disabled={disabled}>
      <Button
        ref={trigger}
        variant="ghost"
        size="sm"
        aria-label={label}
        {...stylex.props(styles.target)}
      >
        {summary ?? label}
        <Icon glyph={ChevronDown} size="xs" />
      </Button>
      <Dropdown.Popover placement="bottom start">
        <Dropdown.Menu aria-label={label}>
          {items.map((item) => (
            <Dropdown.Item
              key={item.id}
              textValue={item.shortLabel ?? item.label}
              aria-current={item.current}
              onAfterClose={() => {
                const opener = trigger.current;
                if (!opener) return;
                opener.focus({ preventScroll: true });
                if (!item.current) onOpen(item.id, opener);
              }}
            >
              <bdi>{item.label}</bdi>
            </Dropdown.Item>
          ))}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
