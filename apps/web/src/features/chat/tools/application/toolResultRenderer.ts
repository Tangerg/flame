import { type ToolResultRendererSpec } from "@/features/chat/public/tools/types";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { tupleKey } from "@/lib/tupleKey";

export function toolRendererTarget(tool: ToolCall): string {
  const ref = tool.source?.ref;
  return ref?.type === "mcp"
    ? tupleKey(ref.type, ref.installationId ?? "", ref.serverName, ref.name)
    : (ref?.name ?? tool.name);
}

export function toolRendererCandidates(
  renderers: readonly ToolResultRendererSpec[],
  tool: ToolCall,
): ToolResultRendererSpec[] {
  if (tool.status === "running" || tool.result === undefined || tool.readWithoutLines) return [];
  const ref = tool.source?.ref;
  if (!ref) return [];
  if (ref.type === "mcp")
    return renderers.filter(
      ({ installationId, selector }) =>
        installationId === ref.installationId &&
        selector.type === "mcpTool" &&
        selector.server === ref.serverName &&
        selector.name === ref.name,
    );
  const exact = renderers.filter(
    ({ selector }) => selector.type === "builtInTool" && selector.name === ref.name,
  );
  if (exact.length || !tool.resultShape) return exact;
  return renderers.filter(
    ({ selector }) => selector.type === "resultShape" && selector.shape === tool.resultShape,
  );
}
