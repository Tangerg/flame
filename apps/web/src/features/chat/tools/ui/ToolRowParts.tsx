import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { builtinToolName, type ToolDetail } from "@/features/agent/public/messagePresentation";
import { reveal } from "@/ui/index";
import { StatusDot } from "@/ui/index";
import { compactFilePathOverflows } from "@/ui/atoms/file-path";
import { useClampedText, vocab, Button, CopyButton, Tooltip, Icon } from "@flame/ui";
import { useMemo, useRef, type ReactNode } from "react";
import { useT, labelText, type Translate } from "@/lib/i18n/index";
import { type AsyncFeedback, useAsyncFeedback } from "@/lib/useAsyncFeedback";
import { failureText } from "@/lib/rpcErrors";
import { lookupToolViewOpenerOwner, TOOL_VIEW_OPENER } from "@/features/chat/public/tools/types";
import { reportPluginError } from "@/extensions/errors";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { hasToolArguments } from "@/features/chat/tools/application/toolInspectorModel";
import { toolCardViewOpener } from "@/features/chat/tools/application/toolCardModel";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  failure: { flexShrink: 0, color: color.dangerSoftForeground },
  unknown: { flexShrink: 0, color: color.warningSoftForeground },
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
        <span data-slot="tool-status" data-tone="danger" {...stylex.props(styles.failure)}>
          {t("tool.state.failed")}
        </span>
      );
    case "unknown":
      return (
        <span data-slot="tool-status" data-tone="warning" {...stylex.props(styles.unknown)}>
          {t("tool.state.unknown")}
        </span>
      );
    case "canceled":
    case "denied":
      return (
        <span data-slot="tool-status" {...stylex.props(vocab.muted)}>
          {t(status === "denied" ? "tool.state.denied" : "tool.meta.stopped")}
        </span>
      );
    case "ok":
      return null;
  }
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

/** What the copy control of a row takes: the command, the file, or what another origin's tool was given. */
function rowMaterial(t: Translate, tool: ToolCall, detail: ToolDetail | undefined) {
  if (tool.command) return { label: t("toolAction.copyCommand"), material: tool.command };
  if (detail?.kind === "path") return { label: t("toolAction.copyPath"), material: detail.value };
  if (builtinToolName(tool) === undefined && hasToolArguments(tool))
    return { label: t("toolAction.copyArguments"), material: tool.args };
  return undefined;
}

export function useToolRowActions(
  tool: ToolCall,
  detail: ToolDetail | undefined,
  summaryId: string,
) {
  const t = useT();
  const opener = toolCardViewOpener(tool, useExtensionPoint(TOOL_VIEW_OPENER));
  // Keyed to the call's identity, not the snapshot object: a refreshed snapshot
  // of the same call keeps its outcome, a different call retires it.
  const identity = useMemo(() => ({ runId: tool.runId, id: tool.id }), [tool.runId, tool.id]);
  const { feedback, run } = useAsyncFeedback(identity);
  const copy = rowMaterial(t, tool, detail);
  const actions: ReactNode[] = [];

  if (opener) {
    const label = labelText(opener.label(tool), t);
    // A throw and a rejection take the same path. The owner is read before the
    // call so a later failure stays attributed to the contributor that ran.
    const open = (origin: HTMLElement) => {
      const owner = lookupToolViewOpenerOwner(opener.id) ?? "unknown";
      void run(async () => {
        try {
          await opener.open(tool, origin);
          return { ok: true };
        } catch (err) {
          console.error(`[plugin] tool view opener ${opener.id} threw:`, err);
          reportPluginError(owner, "command", err, `tool view opener: ${opener.id}`);
          return {
            ok: false,
            error: `${t("toolAction.failed", { action: label })} ${failureText(err, String(err))}`,
          };
        }
      }, label);
    };
    actions.push(
      <Tooltip key="open-view">
        <Button
          data-reveal="hover"
          data-slot="tool-open-view"
          aria-label={label}
          aria-describedby={summaryId}
          onClick={({ currentTarget }) => open(currentTarget)}
          className={stylex.props(reveal.shown).className}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={iconGlyph("panel-r")} />
        </Button>
        <Tooltip.Content>{label}</Tooltip.Content>
      </Tooltip>,
    );
  }
  if (copy)
    actions.push(
      <CopyButton
        key="copy"
        {...copy}
        data-reveal="hover"
        copiedLabel={t("common.copied")}
        className={stylex.props(reveal.shown).className}
      />,
    );
  return { actions, feedback };
}
