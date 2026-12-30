import {
  createContext,
  useContext,
  useCallback,
  useLayoutEffect,
  useRef,
  type ReactNode,
  type RefObject,
} from "react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { ExternalLink } from "@flame/icons/react";
import { Alert, type AlertProps } from "./alert";
import { Button, buttonVariants, type ButtonProps } from "./button";
import { handoffFocus } from "./focus";
import { Icon } from "./font-scale";
import { color, rowInset, space } from "./tokens.stylex";

const UNDER_ITS_RECORD = ":is([data-slot='record-list'] > *)";
const INLINE =
  ":is([data-slot='conversation-dock'] > *, [data-slot='activity'] > *, [data-slot='alert-dialog-body'] > *, [data-slot='catalog-feedback'] > *, [data-slot='import-field'] > *)";
const IN_DOCK_NOTICE =
  ":is([data-slot='conversation-dock'] > [data-slot='notice'] *)";
const IN_DESTRUCTIVE_CONFIRMATION =
  ":is([data-slot='alert-dialog-body'][data-destructive] > [data-slot='notice'] *)";

// One line of text and the action both center on the icon. An action that has
// no room beside the text goes under it, not under the icon.
const styles = stylex.create({
  root: {
    width: { default: null, [UNDER_ITS_RECORD]: "auto" },
    marginInline: { default: null, [UNDER_ITS_RECORD]: rowInset.inline },
    marginBlock: { default: null, [UNDER_ITS_RECORD]: space.s2 },
    paddingBlock: { default: null, [INLINE]: space.s1 },
    paddingInline: { default: null, [INLINE]: 0 },
    boxShadow: { default: null, [INLINE]: "none" },
    backgroundColor: { default: null, [INLINE]: "transparent" },
  },
  dangerIcon: {
    display: { default: null, [IN_DESTRUCTIVE_CONFIRMATION]: "none" },
  },
  dangerMessage: {
    color: {
      default: color.foreground,
      [IN_DESTRUCTIVE_CONFIRMATION]: color.dangerSoftForeground,
    },
  },
  body: {
    display: "flex",
    flex: "1 1 0",
    flexWrap: "wrap",
    alignItems: "flex-start",
    columnGap: { default: space.s4, [IN_DOCK_NOTICE]: space.s2 },
    rowGap: space.s2,
    minWidth: 0,
  },
  content: {
    minWidth: { default: null, [IN_DOCK_NOTICE]: "min(8rem, 100%)" },
  },
  message: { color: color.foreground, paddingBlock: "0.125rem" },
  action: { marginBlock: "calc((1.5rem - var(--control-height-sm)) / 2)" },
});

export interface NoticeCommand {
  label: string;
  onClick: NonNullable<ButtonProps["onClick"]>;
  isPending?: boolean;
  disabled?: boolean;
}

export type NoticeAction = {
  finalFocus?: RefObject<HTMLElement | null> | (() => HTMLElement | null);
} & (
  | (NoticeCommand & { href?: undefined })
  /** Goes on in the browser. */
  | { label: string; href: string }
);

export interface NoticeProps extends Omit<AlertProps, "title"> {
  /** Names the situation when the text explains it further. */
  title?: ReactNode;
  /** The way forward. */
  action?: NoticeAction;
}

/** Says what happened in the place it concerns. Its status decides how it is announced. */
export function Notice({
  title,
  action,
  className,
  children,
  ...props
}: NoticeProps) {
  return (
    <Alert
      data-slot="notice"
      {...props}
      className={clsx(stylex.props(styles.root).className, className)}
    >
      <Alert.Indicator
        {...stylex.props(props.status === "danger" && styles.dangerIcon)}
      />
      <div {...stylex.props(styles.body)}>
        <Alert.Content {...stylex.props(styles.content)}>
          {title && <Alert.Title>{title}</Alert.Title>}
          {children && (
            <Alert.Description
              {...stylex.props(
                !title && styles.message,
                !title && props.status === "danger" && styles.dangerMessage,
              )}
            >
              {children}
            </Alert.Description>
          )}
        </Alert.Content>
        {action && <NoticeControl {...action} />}
      </div>
    </Alert>
  );
}

export const NoticeFocus = createContext<{
  previous?: RefObject<HTMLElement | null>;
  body: RefObject<HTMLElement | null>;
} | null>(null);

export function useNoticeActionFocus(finalFocus?: NoticeAction["finalFocus"]) {
  const hadFocus = useRef(false);
  const panel = useContext(NoticeFocus);
  const destination = useRef(finalFocus);
  useLayoutEffect(() => {
    destination.current = finalFocus;
  }, [finalFocus]);
  return useCallback(
    (action: HTMLElement | null) => {
      if (!action) return;
      if (hadFocus.current) action.focus({ preventScroll: true });
      return () => {
        hadFocus.current = action.contains(action.ownerDocument.activeElement);
        if (!hadFocus.current) return;
        const target = destination.current;
        if (
          handoffFocus(
            action,
            typeof target === "function" ? target() : target?.current,
          )
        ) {
          return;
        }
        if (handoffFocus(action, panel?.previous?.current)) return;
        if (handoffFocus(action, panel?.body.current)) return;
        handoffFocus(
          action,
          action.parentElement?.closest<HTMLElement>("[tabindex]"),
        );
      };
    },
    [panel],
  );
}

export function NoticeControl({ label, finalFocus, ...action }: NoticeAction) {
  const ref = useNoticeActionFocus(finalFocus);
  const placement = stylex.props(styles.action);
  if (action.href === undefined) {
    return (
      <Button ref={ref} variant="tertiary" size="sm" {...action} {...placement}>
        {label}
      </Button>
    );
  }
  return (
    <a
      ref={ref}
      href={action.href}
      target="_blank"
      rel="noopener noreferrer"
      className={buttonVariants({
        variant: "tertiary",
        size: "sm",
        className: placement.className,
      })}
    >
      {label}
      <Icon glyph={ExternalLink} size="sm" />
    </a>
  );
}
