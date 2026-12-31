import * as stylex from "@stylexjs/stylex";
import { Children, useCallback, useId, useRef, type ReactNode } from "react";
import { actionVisibility } from "../action-visibility";
import { ButtonPrimitive } from "./button-primitive";
import { ContentVisibility } from "../content-visibility";
import { Disclosure } from "./disclosure";
import { availableFocusTarget } from "../focus";
import { useHeadingTag } from "../heading-level";
import { useHoverTrackItem } from "./item-highlight";
import { NavActionButton, type NavAction } from "./nav-controls";
import { NavRow } from "./nav-row";
import { useSharedRef } from "../shared-ref";
import {
  color,
  font,
  layout,
  motion,
  radius,
  space,
  type,
  weight,
} from "../tokens.stylex";
import { vocab } from "../vocabulary";

const SECTION =
  ':has(~ [data-nav-group]):not(:has(+ [data-nav-group="action"]))';

const styles = stylex.create({
  // Groups that are folded, or still a single action, read as one list.
  open: {
    marginBlockEnd: {
      default: 0,
      ":has(~ [data-nav-group])": "var(--density-navigation-section-gap)",
    },
  },
  action: {
    marginBlockEnd: {
      default: 0,
      [SECTION]: "var(--density-navigation-section-gap)",
    },
  },
  foldable: {
    transitionProperty: "margin-block-end",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeState,
  },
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
    minHeight: layout.controlHeightSm,
    paddingInline: space.s2,
    borderRadius: radius.row,
    fontWeight: "inherit",
    textAlign: "start",
    color: { default: color.foregroundFaint, ":hover": color.foreground },
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  standing: {
    paddingInline: space.s2,
    fontFamily: font.sans,
    color: color.foregroundFaint,
  },
  count: { fontVariantNumeric: "tabular-nums" },
});

interface FoldingGroupProps {
  label: string;
  open: boolean;
  onOpenChange(open: boolean): void;
  count?: number;
  action?: NavAction;
  children?: ReactNode;
}

export type NavGroupProps =
  FoldingGroupProps | { label: string; open?: never; children: ReactNode };

/**
 * Rows under a title, which folds them where `open` says whether they show. Before a later group
 * it keeps its distance.
 */
export function NavGroup(props: NavGroupProps) {
  if (props.open !== undefined) return <FoldingGroup {...props} />;
  return (
    <div data-nav-group="" {...stylex.props(vocab.column, styles.open)}>
      <div {...stylex.props(styles.heading, styles.standing, type.uiSm)}>
        <span {...stylex.props(vocab.truncate)}>{props.label}</span>
      </div>
      {props.children}
    </div>
  );
}

function FoldingGroup({
  label,
  open,
  onOpenChange,
  count,
  action,
  children,
}: FoldingGroupProps) {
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
      if (page.activeElement === node) {
        queueMicrotask(() => {
          if (
            page.activeElement === page.body &&
            availableFocusTarget(button.current)
          ) {
            button.current.focus({ preventScroll: true });
          }
        });
      }
    };
  }, []);
  const ref = useSharedRef(followAction, action?.ref);
  if (!Children.toArray(children).length) {
    return action ? (
      <NavRow
        ref={ref}
        data-nav-group="action"
        icon={action.icon}
        disabled={action.disabled}
        onClick={action.onClick}
        {...stylex.props(styles.action)}
      >
        {action.label}
      </NavRow>
    ) : null;
  }
  return (
    <Disclosure
      open={open}
      onOpenChange={onOpenChange}
      data-nav-group=""
      {...stylex.props(styles.foldable, open && styles.open)}
    >
      <div
        data-approach=""
        onPointerEnter={track?.onPointerEnter}
        {...stylex.props(styles.heading)}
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
            <span
              data-on-approach=""
              {...stylex.props(vocab.line, open && actionVisibility.shown)}
            >
              <Disclosure.Indicator />
            </span>
          </Disclosure.Trigger>
        </Tag>
        {action && (
          <span
            data-on-approach=""
            {...stylex.props(vocab.line, actionVisibility.shown)}
          >
            <NavActionButton action={{ ...action, ref }} />
          </span>
        )}
      </div>
      <Disclosure.Content id={id} keepMounted inert={!open}>
        <ContentVisibility visible={open}>{children}</ContentVisibility>
      </Disclosure.Content>
    </Disclosure>
  );
}
