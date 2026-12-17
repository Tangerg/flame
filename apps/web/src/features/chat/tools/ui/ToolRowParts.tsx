import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { type ToolDetail } from "@/features/agent/public/messagePresentation";
import { knownIconName } from "@/ui/index";
import { reveal } from "@/ui/index";
import { StatusDot } from "@/ui/index";
import { compactFilePathOverflows } from "@/ui/atoms/file-path";
import { useClampedText, vocab, Button, Tooltip, Icon } from "@flame/ui";
import { useMemo, useRef, type ReactNode } from "react";
import { useT, labelText } from "@/lib/i18n/index";
import { type AsyncFeedback, useAsyncFeedback } from "@/lib/useAsyncFeedback";
import { failureText } from "@/lib/rpcErrors";
import {
  lookupToolActionOwner,
  lookupToolViewOpenerOwner,
  TOOL_ACTION,
  TOOL_VIEW_OPENER,
} from "@/features/chat/public/tools/types";
import { reportPluginError } from "@/extensions/errors";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import {
  type ToolCardModel,
  toolCardActions,
  toolCardViewOpener,
} from "@/features/chat/tools/application/toolCardModel";
import { color, font, space, type as typeStep } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  sans: { fontFamily: font.sans },
  failure: { flexShrink: 0, color: color.dangerSoftForeground },
  failureLine: {
    marginTop: space.s0_5,
    marginLeft: space.s6,
    overflowWrap: "anywhere",
    color: color.foreground,
  },
  preWrap: { whiteSpace: "pre-wrap" },
  actions: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    justifyContent: "flex-end",
    gap: space.s0_5,
    // Keep the copy and optional opener slots aligned across tool rows.
    minInlineSize: `calc(2 * max(var(--control-height-xs), var(--control-target-min)) + ${space.s0_5})`,
  },
});

export function ToolRowActions({ children }: { children: ReactNode }) {
  return <span {...stylex.props(styles.actions)}>{children}</span>;
}

export function useExpandedToolPath(detail: ToolDetail | undefined, expanded: boolean) {
  const pathRef = useRef<HTMLSpanElement>(null);
  const path = expanded && detail?.kind === "path" ? detail.value : undefined;
  const clipped = useClampedText(pathRef, path, undefined, compactFilePathOverflows);
  return { pathRef, expandedPath: clipped ? path : undefined };
}

export function ToolStatusMarks({ status }: { status: ToolCall["status"] }) {
  const t = useT();
  switch (status) {
    case "running":
      return <StatusDot tone="running" />;
    case "err":
      return (
        <span
          data-slot="tool-status"
          data-tone="danger"
          {...stylex.props(styles.sans, styles.failure, typeStep.uiSm)}
        >
          {t("tool.state.failed")}
        </span>
      );
    case "denied":
      return (
        <span data-slot="tool-status" {...stylex.props(styles.sans, vocab.muted, typeStep.uiSm)}>
          {t("tool.state.denied")}
        </span>
      );
    case "ok":
      return null;
  }
}

export function ToolFailureLine({ model }: { model: ToolCardModel }) {
  if (model.error === undefined) return null;
  return (
    <p
      data-slot="tool-error"
      data-copyable=""
      {...stylex.props(styles.failureLine, styles.preWrap, typeStep.uiSm)}
    >
      {model.error}
    </p>
  );
}

export function ToolActionFailureLine({
  feedback,
  summaryId,
}: {
  feedback: AsyncFeedback;
  summaryId: string;
}) {
  if (feedback.state !== "error") return null;
  return (
    <p
      data-slot="tool-action-error"
      data-copyable=""
      role="alert"
      aria-describedby={summaryId}
      {...stylex.props(styles.failureLine, styles.preWrap, typeStep.uiSm)}
    >
      {feedback.reason}
    </p>
  );
}

export function useToolRowActions(tool: ToolCall, summaryId: string) {
  const t = useT();
  const actions = toolCardActions(tool, useExtensionPoint(TOOL_ACTION));
  const opener = toolCardViewOpener(tool, useExtensionPoint(TOOL_VIEW_OPENER));
  // Keyed to the call's identity, not the snapshot object: a refreshed snapshot
  // of the same call keeps its outcome, a different call retires it.
  const identity = useMemo(() => ({ runId: tool.runId, id: tool.id }), [tool.runId, tool.id]);
  const { feedback, run } = useAsyncFeedback(identity);

  // The callback is invoked synchronously inside the activation, so a sync
  // throw and a rejection take the same path. The owner is read before the
  // call so a later failure stays attributed to the contributor that ran.
  const activate = (
    label: string,
    owner: string,
    log: string,
    detail: string,
    invoke: () => void | Promise<void>,
  ) => {
    void run(async () => {
      try {
        await invoke();
        return { ok: true };
      } catch (err) {
        console.error(log, err);
        reportPluginError(owner, "command", err, detail);
        return {
          ok: false,
          error: `${t("toolAction.failed", { action: label })} ${failureText(err, String(err))}`,
        };
      }
    }, label);
  };

  const controls = actions.map((action) => (
    <Tooltip>
      <Button
        key={action.id}
        data-reveal="hover"
        aria-label={labelText(action.title, t)}
        aria-describedby={summaryId}
        onClick={(event) => {
          event.stopPropagation();
          activate(
            labelText(action.title, t),
            lookupToolActionOwner(action.id) ?? "unknown",
            `[plugin] tool action ${action.id} threw:`,
            `tool action: ${action.id}`,
            () => action.run(tool),
          );
        }}
        className={stylex.props(reveal.shown).className}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon glyph={iconGlyph(knownIconName(action.icon) ?? "tool")} size="xs" />
      </Button>
      <Tooltip.Content>{labelText(action.title, t)}</Tooltip.Content>
    </Tooltip>
  ));
  if (opener) {
    controls.push(
      <Tooltip>
        <Button
          key="open-view"
          data-reveal="hover"
          data-slot="tool-open-view"
          aria-label={labelText(opener.label(tool), t)}
          aria-describedby={summaryId}
          onClick={(event) => {
            event.stopPropagation();
            const anchor = event.currentTarget;
            activate(
              labelText(opener.label(tool), t),
              lookupToolViewOpenerOwner(opener.id) ?? "unknown",
              `[plugin] tool view opener ${opener.id} threw:`,
              `tool view opener: ${opener.id}`,
              () => opener.open(tool, anchor),
            );
          }}
          className={stylex.props(reveal.shown).className}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={iconGlyph("open")} size="xs" />
        </Button>
        <Tooltip.Content>{labelText(opener.label(tool), t)}</Tooltip.Content>
      </Tooltip>,
    );
  }
  return { controls, feedback };
}
