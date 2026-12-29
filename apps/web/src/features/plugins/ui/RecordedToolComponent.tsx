import { useMemo, type ComponentType, type ReactNode } from "react";
import type { CapturedToolResult } from "@flame/component-sdk";
import type { ToolPreviewProps } from "@/features/chat/public/tools/types";
function freezeResult(value: unknown) {
  if (value === null || typeof value !== "object" || Object.isFrozen(value)) return;
  Object.freeze(value);
  for (const field of Object.values(value)) {
    freezeResult(field);
  }
}

export function RecordedToolComponent({
  tool,
  fallback,
  entry: Entry,
}: ToolPreviewProps & {
  fallback: ReactNode;
  entry: ComponentType<{ toolResult: CapturedToolResult; fallback: ReactNode }>;
}) {
  const toolResult = useMemo<CapturedToolResult>(() => {
    const value = structuredClone(tool);
    freezeResult(value);
    return value;
  }, [tool]);
  if (tool.status === "running" || typeof tool.result !== "string") return fallback;
  return <Entry toolResult={toolResult} fallback={fallback} />;
}
