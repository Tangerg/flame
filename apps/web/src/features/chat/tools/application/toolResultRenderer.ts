import { type ToolResultRendererSpec } from "@/features/chat/public/tools/types";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { tupleKey } from "@/lib/tupleKey";

export function toolRenderers(
  renderers: readonly ToolResultRendererSpec[],
  tool: ToolCall,
): { target: string; candidates: ToolResultRendererSpec[] } | undefined {
  if (tool.status === "running" || tool.result === undefined || tool.readWithoutLines) return;
  const ref = tool.source;
  if (!ref) return;
  if (ref.origin === "mcp") {
    return {
      target: tupleKey(ref.origin, ref.serverId, ref.name, ref.fingerprint),
      candidates: renderers.filter(
        ({ installationId, selector }) =>
          selector.type === "mcpTool" &&
          ref.serverId === `installation:${installationId}:${selector.server}` &&
          selector.name === ref.name,
      ),
    };
  }
  if (ref.origin !== "builtin") return;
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
