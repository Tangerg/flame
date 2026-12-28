import * as stylex from "@stylexjs/stylex";
import type { Ref } from "react";
import { Button, LatestButton, type ReadingState } from "@flame/ui";
import { corner, layout, space, surface } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/icons/index";
import { focusedDraft } from "./composer-surface";

type JumpDockPlacement = "above-composer" | "reader-footer";

const styles = stylex.create({
  dock: { pointerEvents: "none" },
  aboveComposer: {
    "--latest-shadow": "var(--surface-shadow), 0 0 6px 3px var(--app-content-surface)",
    position: "absolute",
    left: "50%",
    translate: "-50% 0",
    zIndex: 3,
    bottom: "calc(100% + var(--transcript-jump-gap))",
  },
  readerFooter: {
    display: "flex",
    justifyContent: "center",
    alignItems: "center",
    flexShrink: 0,
    paddingBlockStart: layout.controlGap,
    paddingBlockEnd: "var(--transcript-jump-gap)",
  },
  controls: { position: "relative", display: "flex", alignItems: "center" },
  besideRequest: { position: "absolute", insetInlineStart: `calc(100% + ${space.s2})` },
  button: {
    "--button-bg": surface.floating,
    boxShadow: { ":not(:focus-visible)": "var(--surface-shadow)" },
  },
  shown: { pointerEvents: "auto" },
  request: { gap: space.s1_5, paddingInline: space.s3 },
  requestOrigin: {
    position: "absolute",
    visibility: "hidden",
    pointerEvents: "none",
  },
});

export function AgentJumpToBottom({
  reader,
  placement,
  dockRef,
  pending,
  inspectingRequest = false,
}: {
  reader: ReadingState | null;
  placement: JumpDockPlacement;
  dockRef?: Ref<HTMLDivElement>;
  pending?: { label: string; childRunId: string | null; open: (origin: HTMLElement) => void };
  inspectingRequest?: boolean;
}) {
  const t = useT();
  const aboveComposer = placement === "above-composer";
  const child = aboveComposer && pending?.childRunId ? pending : undefined;
  const request = child ? undefined : pending;
  const floating = aboveComposer && (!child || inspectingRequest);
  return (
    <div
      ref={dockRef}
      data-slot={aboveComposer ? "composer-jump" : undefined}
      {...stylex.props(styles.dock, floating ? styles.aboveComposer : styles.readerFooter)}
    >
      <div {...stylex.props(styles.controls)}>
        {/* Keep the inspection origin mounted for keyboard return. */}
        {child && (
          <Button
            variant="tertiary"
            size="md"
            type="button"
            onClick={({ currentTarget }) => child.open(currentTarget)}
            {...stylex.props(
              corner.pill,
              styles.button,
              styles.request,
              inspectingRequest ? styles.requestOrigin : styles.shown,
            )}
          >
            <Icon name="bot" full />
            {child.label}
          </Button>
        )}
        <div {...stylex.props(child && !inspectingRequest && styles.besideRequest)}>
          <LatestButton
            inline
            reader={reader}
            label={t("chat.jumpToBottom")}
            action={request}
            preserveFocus={(trigger) => !!focusedDraft(trigger)}
          />
        </div>
      </div>
    </div>
  );
}
