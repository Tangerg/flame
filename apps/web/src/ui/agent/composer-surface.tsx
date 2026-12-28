import * as stylex from "@stylexjs/stylex";
import { motion, radius, space } from "@flame/ui/tokens.stylex";
import { type ComponentPropsWithoutRef, type MouseEvent, type ReactNode, type Ref } from "react";
import { clsx } from "clsx";
import { Tooltip } from "@flame/ui";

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
      [compactComposer]: { ":has([data-composer-goal])": "wrap" },
      "@container composer (max-width: 540px)": {
        ":has([data-slot=draft-actions][data-follow-up])": "wrap",
      },
    },
    alignItems: "center",
    flexShrink: 0,
    rowGap: space.s2,
    columnGap: { default: space.s2, [compactComposer]: space.s1 },
    paddingBlockEnd: "var(--composer-footer)",
  },
  controls: {
    display: "flex",
    alignItems: "center",
    minWidth: 0,
    maxWidth: "100%",
    paddingInlineStart: "var(--composer-footer)",
    gap: { default: space.s2, [compactComposer]: space.s1 },
  },
  actions: {
    display: "flex",
    minWidth: 0,
    marginInlineStart: "auto",
    paddingInlineEnd: "var(--composer-footer)",
    maxWidth: "100%",
    alignItems: "center",
    justifyContent: "end",
    gap: { default: space.s2, [compactComposer]: space.s1 },
  },
});

export function focusedDraft(trigger: HTMLElement) {
  const active = trigger.ownerDocument.activeElement;
  return active instanceof HTMLElement && active.matches('[data-slot="composer-input"]')
    ? active
    : null;
}

// Keep the editor selection through a pointer action without changing keyboard navigation.
export function retainDraftFocus(event: MouseEvent<HTMLElement>) {
  if (event.button === 0 && focusedDraft(event.currentTarget)) event.preventDefault();
}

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
      <Tooltip.ButtonGroup
        data-slot="composer-controls"
        placement="top start"
        {...stylex.props(styles.controls)}
      >
        {controls}
      </Tooltip.ButtonGroup>
      <Tooltip.ButtonGroup placement="top end" {...stylex.props(styles.actions)}>
        {actions}
      </Tooltip.ButtonGroup>
    </div>
  );
}
