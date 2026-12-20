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
        ({ selector }) =>
          selector.kind === "mcpTool" &&
          ref.serverId === selector.serverId &&
          selector.name === ref.name,
      ),
    };
  }
  if (ref.origin !== "builtin") return;
  const exact = renderers.filter(
    ({ selector }) => selector.kind === "builtInTool" && selector.name === ref.name,
  );
  return {
    target: ref.name,
    candidates:
      exact.length || !tool.resultShape
        ? exact
        : renderers.filter(
            ({ selector }) =>
              selector.kind === "resultShape" && selector.shape === tool.resultShape,
          ),
  };
}
