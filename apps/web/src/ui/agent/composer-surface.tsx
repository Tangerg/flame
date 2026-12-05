import * as stylex from "@stylexjs/stylex";
import { motion, radius, space } from "@flame/ui/tokens.stylex";
import { type ComponentPropsWithoutRef, type ReactNode, type Ref } from "react";
import { clsx } from "clsx";
const styles = stylex.create({
  surface: {
    position: "relative",
    display: "flex",
    minHeight: 0,
    flexDirection: "column",
    containerType: "inline-size",
    containerName: "composer",
    overflow: "hidden",
    borderRadius: radius.composer,
    transitionProperty: "box-shadow",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeState,
  },
  footer: {
    display: "grid",
    gridTemplateColumns: {
      default: "minmax(0, 1fr) auto",
      ":has([data-composer-steer])": {
        default: "minmax(0, 1fr) auto",
        "@container composer (max-width: 540px)": "minmax(0, 1fr)",
      },
    },
    flexShrink: 0,
    gap: space.s1_5,
    paddingRight: "var(--composer-footer-end)",
    paddingBottom: "var(--composer-footer)",
    paddingLeft: "var(--composer-footer)",
  },
  controls: {
    display: "flex",
    minWidth: 0,
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s1_5,
  },
  actions: {
    display: "flex",
    maxWidth: "100%",
    alignItems: "end",
    alignSelf: "end",
    justifySelf: "end",
    gap: space.s1_5,
  },
});

export function AgentComposerSurface({
  className,
  children,
  ref,
  ...props
}: ComponentPropsWithoutRef<"div"> & { ref?: Ref<HTMLDivElement> }) {
  return (
    <div
      {...props}
      ref={ref}
      className={clsx("agent-composer-glass", stylex.props(styles.surface).className, className)}
    >
      {children}
    </div>
  );
}

export function AgentComposerFooter({
  controls,
  actions,
}: {
  controls: ReactNode;
  actions: ReactNode;
}) {
  return (
    <div
      data-slot="composer-footer"
      className={clsx("agent-composer-footer", stylex.props(styles.footer).className)}
    >
      <div {...stylex.props(styles.controls)}>{controls}</div>
      <div {...stylex.props(styles.actions)}>{actions}</div>
    </div>
  );
}
