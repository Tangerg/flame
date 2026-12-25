import * as stylex from "@stylexjs/stylex";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import {
  TOOL_RESULT_RENDERER,
  type ToolPreviewProps,
  type ToolResultRendererSpec,
} from "@/features/chat/public/tools/types";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { ToolInspector, ToolResultLayout } from "@/features/chat/tools/ui/ToolInspector";
import { useCallback, type ReactNode } from "react";
import { useContentVisible, vocab } from "@flame/ui";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { ToolText } from "@/ui/agent/index";
import {
  builtinToolName,
  requestedFileChanges,
  toolArguments,
} from "@/features/agent/public/messagePresentation";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { searchToolResult } from "@/features/chat/public/tools/toolResult";
import { ToolFileChanges } from "@/features/chat/tools/ui/ToolFileChanges";
import { ToolMatches } from "@/features/chat/tools/ui/ToolMatches";
import { ToolReadLines } from "@/features/chat/tools/ui/ToolReadLines";
import { ToolReply } from "@/features/chat/tools/ui/ToolReply";
import {
  useRendererChoice,
  useRendererResolver,
  useRendererTitle,
} from "@/features/plugins/public/renderers";
import { toolRenderers } from "@/features/chat/tools/application/toolResultRenderer";

const styles = stylex.create({
  path: { display: "block", marginBlockEnd: space.s1_5 },
  reason: {
    margin: 0,
    marginBlockEnd: space.s2,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  controls: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s2,
  },
});

export interface StandaloneToolResult {
  renderer?: ToolResultRendererSpec;
}

export type StandaloneToolResultFor = (tool: ToolCall) => StandaloneToolResult | undefined;

export function useStandaloneToolResult(): StandaloneToolResultFor {
  const renderers = useExtensionPoint(TOOL_RESULT_RENDERER);
  const resolve = useRendererResolver("tool");
  const hasInline = renderers.some((renderer) => renderer.inlineResult);
  return useCallback(
    (tool) => {
      if (!hasInline || tool.status !== "ok") return undefined;
      const match = toolRenderers(renderers, tool);
      if (!match?.candidates.some((candidate) => candidate.inlineResult)) return undefined;
      // Keep the disclosure and its picker in place when the renderer preference changes.
      const renderer = resolve(match.target, match.candidates);
      return { renderer: renderer?.inlineResult ? renderer : undefined };
    },
    [hasInline, renderers, resolve],
  );
}

function RenderToolResult({
  tool,
  renderer,
  fallback,
}: ToolPreviewProps & { renderer: ToolResultRendererSpec; fallback: ReactNode }) {
  const titleFor = useRendererTitle();
  const Result = renderer.component;
  return (
    <PluginBoundary
      key={renderer.id}
      plugin={renderer.id}
      label={titleFor(renderer)}
      fallback={fallback}
    >
      <Result tool={tool} fallback={fallback} />
    </PluginBoundary>
  );
}

export function InlineToolResult({
  tool,
  renderer,
}: ToolPreviewProps & { renderer: ToolResultRendererSpec }) {
  const titleFor = useRendererTitle();
  const visible = useContentVisible();
  return (
    <ToolResultLayout tool={tool} label={titleFor(renderer)} visible={visible}>
      <RenderToolResult tool={tool} renderer={renderer} fallback={null} />
    </ToolResultLayout>
  );
}

/** How Flame shows the results it can tell more about than their text. */
function ownResult(tool: ToolCall): ReactNode {
  const changes = requestedFileChanges(tool);
  if (changes.length > 0 && changes.every(({ patch }) => patch !== undefined))
    return <ToolFileChanges changes={changes} />;
  const name = builtinToolName(tool);
  if (name === "delegate_task") {
    const text = tool.status === "ok" ? tool.result : toolArguments(tool)?.instructions;
    return typeof text === "string" && text ? <ToolReply text={text} /> : undefined;
  }
  if (tool.status !== "ok" || !tool.result) return undefined;
  if (name === "read" && tool.lines && !tool.readWithoutLines)
    return <ToolReadLines path={tool.fn} source={tool.result} start={tool.range?.start ?? 1} />;
  const found = tool.resultShape === "search" ? searchToolResult(tool.result) : undefined;
  return (
    found && <ToolMatches label={tool.fn} pattern={toolArguments(tool)?.pattern} result={found} />
  );
}

export function ToolPreview({
  tool,
  reason,
  raw,
  expandedPath,
}: ToolPreviewProps & { reason?: string; raw?: boolean; expandedPath?: string }) {
  const declined = tool.status === "denied";
  const inspected = declined ? { ...tool, result: undefined } : tool;
  const renderers = useExtensionPoint(TOOL_RESULT_RENDERER);
  const match = toolRenderers(renderers, inspected);
  const { renderer, control } = useRendererChoice("tool", match?.target, match?.candidates ?? []);
  const own = raw || renderer ? undefined : ownResult(tool);
  const stopped = tool.status === "canceled";
  const broken = tool.status === "err" || tool.status === "unknown";
  // Some failures return the same diagnostic as both the error and the copyable result.
  const showReason =
    declined || ((stopped || broken) && (own || renderer || reason !== tool.result));
  return (
    <>
      {expandedPath !== undefined && (
        <ToolText
          value={{ kind: "path", value: expandedPath }}
          styles={[styles.path, vocab.faint]}
          wrap
        />
      )}
      {(raw || control) && (
        <div {...stylex.props(styles.controls)}>
          {raw && <ToolText value={{ kind: "machine", value: tool.name }} wrap />}
          {control}
        </div>
      )}
      {showReason && reason && (
        <p
          data-copyable=""
          {...stylex.props(styles.reason, (declined || stopped) && vocab.muted, typeStep.uiSm)}
        >
          {reason}
        </p>
      )}
      {own ?? (
        <ToolInspector tool={inspected} collapseResult={raw}>
          {renderer && !raw
            ? (fallback) => <RenderToolResult tool={tool} renderer={renderer} fallback={fallback} />
            : undefined}
        </ToolInspector>
      )}
    </>
  );
}
