import { type ToolResultRendererSpec } from "@/features/chat/public/tools/types";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { tupleKey } from "@/lib/tupleKey";

export function toolRenderers(
  renderers: readonly ToolResultRendererSpec[],
  tool: ToolCall,
): { target: string; candidates: ToolResultRendererSpec[] } | undefined {
  if (tool.status === "running" || tool.result === undefined || tool.readWithoutLines) return;
  const ref = tool.source?.ref;
  if (!ref) return;
  if (ref.type === "mcp") {
    const { origin, name } = ref.server;
    if (origin.type !== "installation") return;
    return {
      target: tupleKey(ref.type, origin.installationId, name, ref.name),
      candidates: renderers.filter(
        ({ installationId, selector }) =>
          installationId === origin.installationId &&
          selector.type === "mcpTool" &&
          selector.server === name &&
          selector.name === ref.name,
      ),
    };
  }
  const exact = renderers.filter(
    ({ selector }) => selector.type === "builtInTool" && selector.name === ref.name,
  );
  return {
    target: ref.name,
    candidates:
      exact.length || !tool.resultShape
        ? exact
        : renderers.filter(
            ({ selector }) =>
              selector.type === "resultShape" && selector.shape === tool.resultShape,
          ),
  };
}
