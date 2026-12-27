import { useCallback, useRef, type ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { ExternalLink } from "@flame/icons/react";
import { Alert, type AlertProps } from "./alert";
import { Button, buttonVariants, type ButtonProps } from "./button";
import { handoffFocus } from "./focus";
import { Icon } from "./font-scale";
import { color, rowInset, space } from "./tokens.stylex";

const UNDER_ITS_RECORD = ":is([data-slot='record-list'] > *)";

// One line of text and the action both center on the icon. An action that has
// no room beside the text goes under it, not under the icon.
const styles = stylex.create({
  root: {
    width: { default: null, [UNDER_ITS_RECORD]: "auto" },
    marginInline: { default: null, [UNDER_ITS_RECORD]: rowInset.inline },
    marginBlock: { default: null, [UNDER_ITS_RECORD]: space.s2 },
  },
  body: {
    display: "flex",
    flex: "1 1 0",
    flexWrap: "wrap",
    alignItems: "flex-start",
    columnGap: space.s4,
    rowGap: space.s2,
    minWidth: 0,
  },
  message: { color: color.foreground, paddingBlock: "0.125rem" },
  action: { marginBlock: "calc((1.5rem - var(--control-height-sm)) / 2)" },
});

export type NoticeAction = { label: string } & (
  | {
      onClick: NonNullable<ButtonProps["onClick"]>;
      isPending?: boolean;
      disabled?: boolean;
      href?: undefined;
    }
  /** Goes on in the browser. */
  | { href: string }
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
      <Alert.Indicator />
      <div {...stylex.props(styles.body)}>
        <Alert.Content>
          {title && <Alert.Title>{title}</Alert.Title>}
          {children && (
            <Alert.Description {...stylex.props(!title && styles.message)}>
              {children}
            </Alert.Description>
          )}
        </Alert.Content>
        {action && <WayForward {...action} />}
      </div>
    </Alert>
  );
}

/** The focus goes on with the action when it changes its kind, and else to the surface around. */
function useFocusedAction() {
  const hadFocus = useRef(false);
  return useCallback((action: HTMLElement | null) => {
    if (!action) return;
    if (hadFocus.current) action.focus({ preventScroll: true });
    return () => {
      hadFocus.current = action.contains(action.ownerDocument.activeElement);
      handoffFocus(
        action,
        action.parentElement?.closest<HTMLElement>("[tabindex]"),
      );
    };
  }, []);
}

function WayForward({ label, ...action }: NoticeAction) {
  const ref = useFocusedAction();
  const placement = stylex.props(styles.action);
  if (action.href === undefined)
    return (
      <Button ref={ref} variant="tertiary" size="sm" {...action} {...placement}>
        {label}
      </Button>
    );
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
