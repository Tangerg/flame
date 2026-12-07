import * as stylex from "@stylexjs/stylex";
import { motion, radius, space } from "@flame/ui/tokens.stylex";
import { type ComponentPropsWithoutRef, type ReactNode, type Ref } from "react";
import { clsx } from "clsx";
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
    rowGap: space.s1_5,
    columnGap: { default: space.s1_5, "@container composer (width < 480px)": space.s1 },
    paddingInlineEnd: "var(--composer-footer-end)",
    paddingBottom: "var(--composer-footer)",
    paddingInlineStart: "var(--composer-footer)",
  },
  controls: {
    display: "flex",
    minWidth: 0,
    flexWrap: "wrap",
    alignItems: { default: "center", "@container composer (width < 480px)": "flex-end" },
    rowGap: space.s1_5,
    columnGap: { default: space.s1_5, "@container composer (width < 480px)": space.s1 },
  },
  actions: {
    display: "flex",
    maxWidth: "100%",
    alignItems: "end",
    alignSelf: "end",
    justifySelf: "end",
    justifyContent: "end",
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
      <div {...stylex.props(styles.controls)}>{controls}</div>
      <div {...stylex.props(styles.actions)}>{actions}</div>
    </div>
  );
}
