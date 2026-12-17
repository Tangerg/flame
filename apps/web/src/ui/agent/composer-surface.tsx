import * as stylex from "@stylexjs/stylex";
import { motion, radius, space } from "@flame/ui/tokens.stylex";
import { type ComponentPropsWithoutRef, type ReactNode, type Ref } from "react";
import { clsx } from "clsx";

const compactComposer = "@container composer (width < 480px)";

const styles = stylex.create({
  surface: {
    position: "relative",
    display: "flex",
    minHeight: "var(--composer-surface-min, 0px)",
    flexDirection: "column",
    containerType: "inline-size",
    containerName: "composer",
    overflow: "hidden",
    borderRadius: radius.composer,
    transitionProperty: "background-color, box-shadow",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  footer: {
    display: "flex",
    flexWrap: {
      default: "nowrap",
      [compactComposer]: { ":has([data-composer-goal], [data-slot=permission-label])": "wrap" },
      "@container composer (max-width: 540px)": { ":has([data-composer-steer])": "wrap" },
    },
    alignItems: "center",
    flexShrink: 0,
    rowGap: space.s2,
    columnGap: { default: space.s2, [compactComposer]: space.s1 },
    paddingInline: "var(--composer-footer)",
    paddingBlockEnd: "var(--composer-footer)",
  },
  actions: {
    display: "flex",
    flexShrink: 0,
    marginInlineStart: "auto",
    maxWidth: "100%",
    alignItems: "center",
    justifyContent: "end",
    gap: space.s2,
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
      className={clsx("agent-composer-surface", stylex.props(styles.surface).className, className)}
    >
      {children}
    </div>
  );
}

export function AgentComposerFooter({
  controls,
  actions,
  ref,
}: {
  controls: ReactNode;
  actions: ReactNode;
  ref?: Ref<HTMLDivElement>;
}) {
  return (
    <div
      ref={ref}
      data-slot="composer-footer"
      className={clsx("agent-composer-footer", stylex.props(styles.footer).className)}
    >
      {controls}
      <div {...stylex.props(styles.actions)}>{actions}</div>
    </div>
  );
}
