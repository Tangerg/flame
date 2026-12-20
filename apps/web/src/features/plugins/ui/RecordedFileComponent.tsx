import { useMemo, type ComponentType, type ReactNode } from "react";
import { type CapturedFile } from "@flame/component-sdk";
import { type WorkspaceFileRendererProps } from "@/features/workspace/public/views";
export function RecordedFileComponent({
  source,
  path,
  content,
  startLine,
  totalLines,
  truncated,
  fallback,
  entry: Entry,
}: WorkspaceFileRendererProps & {
  entry: ComponentType<{ file: CapturedFile; fallback: ReactNode }>;
}) {
  const file = useMemo<CapturedFile>(
    () =>
      Object.freeze({
        source: Object.freeze({ ...source }),
        path,
        content,
        startLine,
        totalLines,
        truncated: truncated === true,
      }),
    [source, path, content, startLine, totalLines, truncated],
  );
  if (startLine !== 1 || truncated) return fallback;
  return <Entry file={file} fallback={fallback} />;
}
