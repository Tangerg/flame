import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { Children, useCallback, useId, useRef, type ReactNode } from "react";
import { actionVisibility } from "../action-visibility";
import { ButtonPrimitive } from "./button-primitive";
import { ContentVisibility } from "../content-visibility";
import { Disclosure } from "./disclosure";
import { availableFocusTarget } from "../focus";
import { Icon } from "./font-scale";
import { useHeadingTag } from "../heading-level";
import { useHoverTrackItem } from "./item-highlight";
import { navControls, NavActionButton, type NavAction } from "./nav-controls";
import { NavRow } from "./nav-row";
import { useSharedRef } from "../shared-ref";
import {
  color,
  font,
  motion,
  radius,
  space,
  type,
  weight,
} from "../tokens.stylex";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  heading: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    minHeight: "max(var(--density-row-height), var(--control-target-min))",
    paddingInlineEnd: space.s1,
  },
  title: {
    display: "flex",
    alignSelf: "stretch",
    minWidth: 0,
    flex: 1,
    margin: 0,
    fontFamily: font.sans,
    fontWeight: weight.regular,
  },
  fold: {
    display: "flex",
    minWidth: 0,
    flex: 1,
    alignItems: "center",
    gap: space.s1,
    minHeight: "max(var(--control-height-sm), var(--control-target-min))",
    paddingInline: space.s2,
    borderRadius: radius.row,
    fontWeight: "inherit",
    textAlign: "start",
    color: { default: color.foregroundFaint, ":hover": color.foreground },
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  count: { fontVariantNumeric: "tabular-nums" },
});

export interface NavGroupProps {
  label: string;
  open: boolean;
  onOpenChange(open: boolean): void;
  count?: number;
  action?: NavAction;
  children?: ReactNode;
}

export function NavGroup({
  label,
  open,
  onOpenChange,
  count,
  action,
  children,
}: NavGroupProps) {
  const track = useHoverTrackItem();
  const Tag = useHeadingTag();
  const id = useId();
  const button = useRef<HTMLButtonElement | null>(null);
  const followAction = useCallback((node: HTMLButtonElement | null) => {
    if (!node) return;
    button.current = node;
    return () => {
      button.current = null;
      const page = node.ownerDocument;
      if (page.activeElement === node)
        queueMicrotask(() => {
          if (
            page.activeElement === page.body &&
            availableFocusTarget(button.current)
          )
            button.current.focus({ preventScroll: true });
        });
    };
  }, []);
  const ref = useSharedRef(followAction, action?.ref);
  if (!Children.toArray(children).length)
    return action ? (
      <NavRow
        ref={ref}
        icon={action.icon}
        disabled={action.disabled}
        onClick={action.onClick}
      >
        {action.label}
      </NavRow>
    ) : null;
  return (
    <Disclosure.Root open={open} onOpenChange={onOpenChange}>
      <div
        onPointerEnter={track?.onPointerEnter}
        {...stylex.props(
          styles.heading,
          navControls.slot,
          actionVisibility.host,
        )}
      >
        <Tag {...stylex.props(styles.title, type.uiSm)}>
          <Disclosure.Trigger
            render={<ButtonPrimitive />}
            aria-controls={id}
            data-focus-inset=""
            {...stylex.props(styles.fold, type.uiSm)}
          >
            <span {...stylex.props(vocab.truncate)}>{label}</span>
            {!open && count !== undefined && count > 0 && (
              <span {...stylex.props(styles.count)}>{count}</span>
            )}
            <Icon
              glyph={ChevronDown}
              size="xs"
              {...stylex.props(
                navControls.chevron,
                open ? actionVisibility.shown : navControls.closed,
              )}
            />
          </Disclosure.Trigger>
        </Tag>
        {action && (
          <span
            data-reveal="hover"
            {...stylex.props(vocab.line, actionVisibility.shown)}
          >
            <NavActionButton action={{ ...action, ref }} />
          </span>
        )}
      </div>
      <Disclosure.Content id={id} keepMounted inert={!open}>
        <ContentVisibility visible={open}>{children}</ContentVisibility>
      </Disclosure.Content>
    </Disclosure.Root>
  );
}
