import { X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { Ref, RefObject } from "react";
import { Button } from "../basic/button";
import { FLOATING_SURFACE } from "../control-surface";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { isImeKey } from "../keyboard";
import { motion, radius, space, type, weight } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const appear = stylex.keyframes({
  from: { opacity: 0, translate: `0 ${space.s2}` },
});

const styles = stylex.create({
  bar: {
    position: "sticky",
    // As far from the edge while the body scrolls as at its end.
    insetBlockEnd: "var(--panel-block, 0px)",
    zIndex: 5,
    alignSelf: "center",
    flexShrink: 0,
    marginBlockStart: "auto",
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s1,
    maxWidth: "100%",
    paddingBlock: space.s1,
    paddingInlineStart: space.s3,
    paddingInlineEnd: space.s1,
    borderRadius: radius.floatingPanel,
    animationName: appear,
    animationDuration: motion.fast,
    animationTimingFunction: motion.easeOut,
  },
  label: {
    paddingInlineEnd: space.s2,
    fontWeight: weight.medium,
    fontVariantNumeric: "tabular-nums",
  },
});

export interface SelectionAction {
  label: string;
  icon?: IconGlyph;
  disabledReason?: string;
  onClick(opener: HTMLButtonElement): void;
}

export interface SelectionBarProps {
  ref?: Ref<HTMLDivElement>;
  label: string;
  clearLabel: string;
  onClear(): void;
  returnFocus: RefObject<HTMLElement | null>;
  actions: readonly (SelectionAction | false | undefined)[];
}

export function SelectionBar({
  ref,
  label,
  clearLabel,
  onClear,
  returnFocus,
  actions,
}: SelectionBarProps) {
  function clear() {
    onClear();
    returnFocus.current?.focus();
  }
  return (
    <div
      ref={ref}
      role="group"
      data-slot="selection-bar"
      aria-label={label}
      onKeyDown={(event) => {
        if (
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          !event.currentTarget.contains(event.target as Node)
        ) {
          return;
        }
        event.preventDefault();
        event.stopPropagation();
        if (!event.repeat) clear();
      }}
      {...stylex.props(FLOATING_SURFACE.face, styles.bar, type.uiSm)}
    >
      <span {...stylex.props(styles.label)}>{label}</span>
      {actions
        .filter((action) => !!action)
        .map(({ label, icon, disabledReason, onClick }, i) => (
          <Tooltip key={label} disabled={!disabledReason}>
            <Button
              variant={i === 0 ? "tertiary" : "ghost"}
              size="sm"
              disabled={!!disabledReason}
              focusableWhenDisabled
              onClick={(event) => onClick(event.currentTarget)}
            >
              {icon && <Icon glyph={icon} size="sm" />}
              {label}
            </Button>
            <Tooltip.Content>{disabledReason}</Tooltip.Content>
          </Tooltip>
        ))}
      <Tooltip.Button
        aria-label={clearLabel}
        shortcut="Esc"
        variant="ghost"
        size="sm"
        isIconOnly
        onClick={clear}
      >
        <Icon glyph={X} />
      </Tooltip.Button>
    </div>
  );
}
