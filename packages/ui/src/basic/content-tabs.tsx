import * as stylex from "@stylexjs/stylex";
import type { CSSProperties, ReactNode } from "react";
import { Tabs, type TabsListProps } from "./tabs";

const styles = stylex.create({
  root: { minWidth: 0, maxWidth: "100%" },
  tab: { whiteSpace: "nowrap" },
  panel: { minWidth: 0, marginBlockStart: 0, padding: 0 },
});

export interface ContentTabsProps<Value extends string | number> {
  label: string;
  value: Value;
  onValueChange(value: NoInfer<Value>): void;
  items: readonly {
    value: Value;
    label: string;
    disabled?: boolean;
    content: ReactNode;
  }[];
  pending?: ReactNode;
  style?: CSSProperties;
}

const skipWaiting: TabsListProps["onKeyDown"] = (event) => {
  const { key, currentTarget, target } = event;
  if (
    event.defaultPrevented ||
    event.shiftKey ||
    event.ctrlKey ||
    event.altKey ||
    event.metaKey ||
    !(target instanceof HTMLButtonElement) ||
    !["ArrowLeft", "ArrowRight", "Home", "End"].includes(key)
  ) {
    return;
  }
  const tabs = Array.from(
    currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]'),
  );
  const rtl = getComputedStyle(currentTarget).direction === "rtl";
  const step =
    key === "End" || key === (rtl ? "ArrowRight" : "ArrowLeft") ? -1 : 1;
  let index =
    key === "Home" ? -1 : key === "End" ? tabs.length : tabs.indexOf(target);
  for (let i = 0; i < tabs.length; i++) {
    index = (index + step + tabs.length) % tabs.length;
    const tab = tabs[index]!;
    if (tab.matches(':disabled,[aria-disabled="true"]')) continue;
    if (i === 0) return;
    event.preventDefault();
    event.preventBaseUIHandler();
    tab.focus();
    return;
  }
};

export function ContentTabs<Value extends string | number>({
  label,
  value,
  onValueChange,
  items,
  pending,
  style,
}: ContentTabsProps<Value>) {
  const active =
    items.find((item) => item.value === value && !item.disabled) ??
    items.find((item) => !item.disabled);
  return (
    <Tabs
      {...stylex.props(styles.root)}
      style={style}
      value={active?.value ?? null}
      onValueChange={(next) => {
        const item = items.find(
          (item) => item.value === next && !item.disabled,
        );
        if (item) onValueChange(item.value);
      }}
    >
      <Tabs.ListContainer>
        <Tabs.List
          aria-label={label}
          onKeyDown={
            items.some((item) => item.disabled) ? skipWaiting : undefined
          }
        >
          {items.map((item) => (
            <Tabs.Tab
              key={item.value}
              value={item.value}
              disabled={item.disabled}
              {...stylex.props(styles.tab)}
            >
              {item.label}
              <Tabs.Indicator />
            </Tabs.Tab>
          ))}
        </Tabs.List>
      </Tabs.ListContainer>
      {active
        ? items.map((item) => (
            <Tabs.Panel
              key={item.value}
              value={item.value}
              {...stylex.props(styles.panel)}
            >
              {item.content}
            </Tabs.Panel>
          ))
        : pending}
    </Tabs>
  );
}
