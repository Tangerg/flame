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
import { PatchPreview, useContentVisible, vocab } from "@flame/ui";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { ToolText } from "@/ui/agent/index";
import {
  builtinToolName,
  reviewFileName,
  toolFileChanges,
  toolArguments,
} from "@/features/agent/public/messagePresentation";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { searchToolResult } from "@/features/chat/public/tools/toolResult";
import { useToolPathRoot } from "@/features/chat/tools/ui/toolPathRoot";
import { useT, type Translate } from "@/lib/i18n/index";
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
function ownResult(tool: ToolCall, t: Translate, root?: string): ReactNode {
  const name = builtinToolName(tool);
  const changes = toolFileChanges(tool);
  if (changes.length > 0 && (name === "apply_patch" || changes.some((file) => file.patch)))
    return (
      <PatchPreview
        omitSingleHeading
        files={changes.map((change) => ({
          ...reviewFileName(t, change, root),
          added: change.added,
          removed: change.removed,
          patch: change.patch,
          excerpt: change.excerpt,
        }))}
      />
    );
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
  raw,
  expandedPath,
}: ToolPreviewProps & { raw?: boolean; expandedPath?: string }) {
  const renderers = useExtensionPoint(TOOL_RESULT_RENDERER);
  const match = toolRenderers(renderers, tool);
  const { renderer, control } = useRendererChoice("tool", match?.target, match?.candidates ?? []);
  const t = useT();
  const root = useToolPathRoot();
  const own = raw || renderer ? undefined : ownResult(tool, t, root);
  const declined = tool.status === "denied" || tool.status === "canceled";
  // Flame's own view shows what a failed call was about, not what it returned.
  const reason =
    tool.reason ?? (own && (declined || tool.status === "err") ? tool.result : undefined);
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
      {tool.status !== "unknown" && reason && (
        <p
          data-copyable=""
          {...stylex.props(styles.reason, declined && vocab.muted, typeStep.uiSm)}
        >
          {reason}
        </p>
      )}
      <ToolInspector tool={tool} preview={own} collapseResult={raw}>
        {renderer && !raw
          ? (fallback) => <RenderToolResult tool={tool} renderer={renderer} fallback={fallback} />
          : undefined}
      </ToolInspector>
    </>
  );
}
