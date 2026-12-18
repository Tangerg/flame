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
import { type ToolCall } from "@/features/agent/public/sessionView";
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

export function ToolPreview({
  tool,
  raw,
  expandedPath,
}: ToolPreviewProps & { raw?: boolean; expandedPath?: string }) {
  const declined = tool.status === "denied";
  const inspected = declined ? { ...tool, result: undefined } : tool;
  const renderers = useExtensionPoint(TOOL_RESULT_RENDERER);
  const match = toolRenderers(renderers, inspected);
  const { renderer, control } = useRendererChoice("tool", match?.target, match?.candidates ?? []);
  // Some failures return the same diagnostic as both the error and the copyable result.
  const showReason =
    declined || (tool.status === "err" && (renderer || tool.error !== tool.result));
  return (
    <>
      {expandedPath !== undefined && (
        <ToolText
          value={{ kind: "path", value: expandedPath }}
          styles={[styles.path, vocab.faint]}
          wrap
          nativeTitle={false}
        />
      )}
      {(raw || control) && (
        <div {...stylex.props(styles.controls)}>
          {raw && <ToolText value={{ kind: "machine", value: tool.name }} wrap />}
          {control}
        </div>
      )}
      {showReason && tool.error && (
        <p
          data-copyable=""
          {...stylex.props(styles.reason, declined && vocab.muted, typeStep.uiSm)}
        >
          {tool.error}
        </p>
      )}
      <ToolInspector tool={inspected} collapseResult={raw}>
        {renderer && !raw
          ? (fallback) => <RenderToolResult tool={tool} renderer={renderer} fallback={fallback} />
          : undefined}
      </ToolInspector>
    </>
  );
}
