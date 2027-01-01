import { captureJSONInput } from "@frame/sdk/json";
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

/** Isolate each renderer without losing exact JSON numbers to the structured clone algorithm. */
export function RecordedToolComponent({
  tool,
  fallback,
  entry: Entry,
}: ToolPreviewProps & {
  fallback: ReactNode;
  entry: ComponentType<{ toolResult: CapturedToolResult; fallback: ReactNode }>;
}) {
  const toolResult = useMemo<CapturedToolResult>(() => {
    const { attachments: _, ...recorded } = tool;
    const value = captureJSONInput(recorded) as CapturedToolResult;
    freezeResult(value);
    return value;
  }, [tool]);
  if (tool.status === "running" || tool.result === undefined) return fallback;
  return <Entry toolResult={toolResult} fallback={fallback} />;
}
