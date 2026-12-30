import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, useState } from "react";
import { ChoiceMenu, type ChoiceMenuOption } from "./choice-menu";
import { Dropdown } from "../basic/dropdown";
import { Icon } from "../basic/font-scale";
import { horizontalPlacement } from "../basic/scroll-region";
import { ScrollShadow } from "../basic/scroll-shadow";
import { ToggleButton, ToggleButtonGroup } from "../basic/toggle-button";
import { color, space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  root: {
    display: "flex",
    flex: 1,
    minWidth: 0,
    alignItems: "center",
    containerType: "inline-size",
  },
  viewport: { minWidth: 0, flex: 1, scrollPaddingInline: space.s4 },
  strip: { width: "max-content", padding: space.s1, display: "flex" },
  tab: {
    maxWidth: `calc(100cqi - var(--button-size) - 2 * ${space.s4})`,
    "--toggle-ink": {
      default: color.muted,
      "@media (hover: hover)": { ":hover": color.foreground },
    },
  },
  // Marked as a tab is: it says where the reader is, not what was chosen.
  current: {
    "--toggle-bg": "var(--default)",
    "--toggle-hover": "var(--default)",
    "--toggle-ink": color.foreground,
  },
  title: {
    minWidth: 0,
    maxWidth: "16ch",
    overflow: "hidden",
    whiteSpace: "nowrap",
    textOverflow: "ellipsis",
  },
  fits: {
    display: {
      default: null,
      ':not(:focus):not([aria-expanded="true"])': "none",
    },
  },
});

export function ViewSwitcher({
  label,
  allLabel,
  items,
  value,
  onValueChange,
}: {
  label: string;
  allLabel: string;
  items: readonly ChoiceMenuOption<string>[];
  value: string;
  onValueChange(value: string): void;
}) {
  const root = useRef<HTMLDivElement>(null);
  const viewport = useRef<HTMLDivElement>(null);
  const strip = useRef<HTMLDivElement>(null);
  const selected = useRef<HTMLButtonElement>(null);
  const [overflow, setOverflow] = useState(false);

  function choose([next]: Iterable<string>) {
    if (next !== undefined) onValueChange(next);
  }

  useLayoutEffect(() => {
    const container = root.current!;
    const content = strip.current!;
    const scroller = viewport.current!;
    const measure = () => {
      if (!container.clientWidth) return;
      setOverflow(content.offsetWidth > container.clientWidth);
      const focused = content.ownerDocument.activeElement;
      const target =
        focused && content.contains(focused) ? focused : selected.current;
      if (!target) return;
      const padding = parseFloat(
        getComputedStyle(scroller).scrollPaddingInlineStart,
      );
      const { displacement } = horizontalPlacement(scroller, target, padding);
      if (displacement) scroller.scrollLeft += displacement;
    };
    const observer = new ResizeObserver(measure);
    observer.observe(container);
    observer.observe(content);
    observer.observe(scroller);
    measure();
    return () => observer.disconnect();
  }, [value]);

  return (
    <div ref={root} {...stylex.props(styles.root)}>
      <ScrollShadow
        ref={viewport}
        hideScrollBar
        data-scroll-shadow-mode="controlled"
        orientation="horizontal"
        size={14}
        {...stylex.props(styles.viewport)}
      >
        <div ref={strip} {...stylex.props(styles.strip)}>
          <ToggleButtonGroup
            aria-label={label}
            disallowEmptySelection
            size="sm"
            value={[value]}
            onValueChange={choose}
          >
            {items.map((item) => (
              <ToggleButton
                key={item.value}
                ref={item.value === value ? selected : undefined}
                variant="ghost"
                value={item.value}
                title={item.label}
                {...stylex.props(
                  styles.tab,
                  item.value === value && styles.current,
                )}
              >
                <bdi {...stylex.props(styles.title)}>{item.label}</bdi>
                {item.detail}
              </ToggleButton>
            ))}
          </ToggleButtonGroup>
        </div>
      </ScrollShadow>
      <Dropdown>
        <Tooltip.Button
          aria-label={allLabel}
          size="sm"
          variant="ghost"
          isIconOnly
          {...stylex.props(!overflow && styles.fits)}
        >
          <Icon glyph={ChevronDown} />
        </Tooltip.Button>
        <Dropdown.Popover
          placement="bottom end"
          offset={6}
          finalFocus={() => (overflow ? true : selected.current)}
        >
          <Dropdown.Menu aria-label={allLabel}>
            <ChoiceMenu.Group
              label={allLabel}
              value={value}
              options={items}
              onValueChange={onValueChange}
              onAfterClose={() => selected.current?.focus()}
            />
          </Dropdown.Menu>
        </Dropdown.Popover>
      </Dropdown>
    </div>
  );
}
