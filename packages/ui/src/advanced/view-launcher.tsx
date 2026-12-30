import { Ellipsis } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { KeyboardEvent, Ref } from "react";
import { isImeKey } from "../keyboard";
import { NavRow } from "../basic/nav-row";
import { layout, motion, space } from "../tokens.stylex";
import { ViewMenu, type ViewGroup } from "./view-menu";

const appear = stylex.keyframes({ from: { opacity: 0 } });

const styles = stylex.create({
  root: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    height: "100%",
    gridTemplateRows: "minmax(0, 2fr) auto minmax(0, 3fr)",
    justifyItems: "center",
    paddingInline: layout.edgeGutter,
    paddingBlock: space.s4,
    overflowY: "auto",
  },
  list: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: space.s0_5,
    gridRowStart: 2,
    // As wide as the longest row, for the rows start at the left.
    width: "max-content",
    maxWidth: "100%",
    animationName: appear,
    animationDuration: motion.med,
    animationTimingFunction: motion.easeState,
  },
});

function moveFocus(event: KeyboardEvent<HTMLElement>) {
  const { target, currentTarget: list, key } = event;
  if (
    event.altKey ||
    event.ctrlKey ||
    event.metaKey ||
    isImeKey(event.nativeEvent) ||
    !list.contains(target as Node)
  ) {
    return;
  }
  const rows = Array.from(
    list.querySelectorAll<HTMLButtonElement>('[data-slot="nav-row"]'),
  );
  const at = rows.findIndex((row) => row === target);
  if (at < 0) return;
  const next = {
    ArrowDown: at + 1,
    ArrowUp: at - 1,
    Home: 0,
    End: rows.length - 1,
  }[key];
  if (next === undefined) return;
  event.preventDefault();
  event.stopPropagation();
  rows[(next + rows.length) % rows.length]?.focus();
}

export interface ViewLauncherProps {
  label: string;
  moreLabel: string;
  groups: readonly ViewGroup[];
  ref?: Ref<HTMLButtonElement>;
  onOpen(id: string): void;
}

export function ViewLauncher({
  label,
  moreLabel,
  groups,
  ref,
  onOpen,
}: ViewLauncherProps) {
  const [first, ...more] = groups.filter((items) => items.length);
  if (!first) return null;
  return (
    <div {...stylex.props(styles.root)}>
      <nav
        aria-label={label}
        onKeyDownCapture={moveFocus}
        {...stylex.props(styles.list)}
      >
        {first.map(({ id, title, icon }, index) => (
          <NavRow
            key={id}
            ref={index === 0 ? ref : undefined}
            icon={icon}
            onClick={() => onOpen(id)}
          >
            {title}
          </NavRow>
        ))}
        {more.length > 0 && (
          <ViewMenu
            label={moreLabel}
            groups={more}
            onOpen={(id) => onOpen(id)}
            trigger={(button) => (
              <NavRow ref={button} icon={Ellipsis}>
                {moreLabel}
              </NavRow>
            )}
          />
        )}
      </nav>
    </div>
  );
}
