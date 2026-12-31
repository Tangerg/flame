import { Ellipsis } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { KeyboardEvent, Ref } from "react";
import { rowByKey } from "../keyboard";
import { NavRow } from "../basic/nav-row";
import { layout, space } from "../tokens.stylex";
import { vocab } from "../vocabulary";
import { ViewMenu, type ViewGroup } from "./view-menu";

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
  },
});

function moveFocus(event: KeyboardEvent<HTMLElement>) {
  const rows = Array.from(
    event.currentTarget.querySelectorAll<HTMLElement>('[data-slot="nav-row"]'),
  );
  const at = rows.findIndex((row) => row === event.target);
  const next = at < 0 ? undefined : rowByKey(event, at, rows.length);
  if (next === undefined) return;
  event.preventDefault();
  event.stopPropagation();
  rows[next]!.focus();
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
        {...stylex.props(styles.list, vocab.appear)}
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
