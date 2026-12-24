import { useLayoutEffect, useRef, type ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import { Alert, type AlertProps } from "./alert";
import { Button } from "./button";
import { handoffFocus } from "./focus";
import { color, space } from "./tokens.stylex";

// One line of text and the action both center on the icon. An action that has
// no room beside the text goes under it, not under the icon.
const styles = stylex.create({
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

export interface NoticeAction {
  label: string;
  onClick(): void;
  isPending?: boolean;
  disabled?: boolean;
}

export interface NoticeProps extends Omit<AlertProps, "title"> {
  /** Names the situation when the text explains it further. */
  title?: ReactNode;
  /** The way forward. */
  action?: NoticeAction;
}

/** Says what happened in the place it concerns. Its status decides how it is announced. */
export function Notice({ title, action, children, ...props }: NoticeProps) {
  return (
    <Alert data-slot="notice" {...props}>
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
        {action && <NoticeButton {...action} />}
      </div>
    </Alert>
  );
}

function NoticeButton({ label, ...props }: NoticeAction) {
  const button = useRef<HTMLButtonElement>(null);
  // A settled notice leaves with its button, so focus stays in the surface around it.
  useLayoutEffect(() => {
    const element = button.current;
    return () => {
      if (element)
        handoffFocus(
          element,
          element.parentElement?.closest<HTMLElement>("[tabindex]"),
        );
    };
  }, []);
  return (
    <Button
      ref={button}
      variant="tertiary"
      size="sm"
      {...props}
      {...stylex.props(styles.action)}
    >
      {label}
    </Button>
  );
}
