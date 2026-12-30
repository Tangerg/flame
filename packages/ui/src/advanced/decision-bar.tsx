import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ReactNode } from "react";
import { Button, type ButtonProps } from "../basic/button";
import { composeClassName } from "../class-name";
import { Spinner } from "../basic/spinner";
import { motion, space } from "../tokens.stylex";

const stepBack = stylex.keyframes({
  to: { opacity: "var(--disabled-opacity)" },
});

const styles = stylex.create({
  row: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "flex-end",
    gap: space.s2,
    minWidth: 0,
    maxWidth: "100%",
  },
  bar: { flexShrink: 0 },
  leading: {
    "--ghost-hang": 1,
    marginInlineEnd: "auto",
    justifyContent: "flex-start",
  },
  // Once the wait shows, the answers step back with it.
  waiting: {
    animationName: stepBack,
    animationDuration: motion.med,
    animationDelay: "250ms",
    animationFillMode: "forwards",
  },
  action: {
    minWidth: 0,
    maxWidth: "calc(100% + var(--hang-start, 0px) + var(--hang-end, 0px))",
    flexShrink: 1,
    textAlign: "center",
    overflowWrap: "anywhere",
  },
});

export interface DecisionBarProps {
  label?: string;
  leading?: ReactNode;
  pendingLabel?: string;
  children: ReactNode;
  className?: string;
}

function DecisionBarRoot({
  label,
  leading,
  pendingLabel,
  children,
  className,
}: DecisionBarProps) {
  return (
    <div
      role={label ? "group" : undefined}
      aria-label={label}
      data-slot="decision-bar"
      className={clsx(
        stylex.props(styles.row, styles.bar).className,
        className,
      )}
    >
      {leading && (
        <div {...stylex.props(styles.row, styles.leading)}>{leading}</div>
      )}
      <div
        {...stylex.props(styles.row)}
        onClickCapture={(event) => {
          // A second click can land on the next request in the same place.
          if (
            event.detail > 1 &&
            event.currentTarget.contains(event.target as Node)
          ) {
            event.preventDefault();
            event.stopPropagation();
          }
        }}
      >
        {pendingLabel && (
          <Spinner isDelayed size="sm" aria-label={pendingLabel} />
        )}
        <div {...stylex.props(styles.row, !!pendingLabel && styles.waiting)}>
          {children}
        </div>
      </div>
    </div>
  );
}

function DecisionAction({ className, ...props }: ButtonProps) {
  return (
    <Button
      size="sm"
      {...props}
      className={composeClassName(
        stylex.props(styles.action).className,
        className,
      )}
    />
  );
}

export const DecisionBar = Object.assign(DecisionBarRoot, {
  Action: DecisionAction,
});
