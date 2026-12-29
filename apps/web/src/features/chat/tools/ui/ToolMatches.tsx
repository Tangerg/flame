import { useMemo } from "react";
import { FileMatches } from "@flame/ui";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { searchHighlight } from "@/features/chat/tools/application/searchMatches";
import { openWorkspaceFile } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";

/** Display the hits retained in the transcript and link them to workspace lines. */
export function ToolMatches({
  label,
  pattern,
  result,
}: {
  label: string;
  pattern?: unknown;
  result: NonNullable<ToolCall["search"]>;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const highlight = useMemo(() => searchHighlight(pattern), [pattern]);
  return (
    <FileMatches
      label={label}
      hits={result.hits.map(({ path, lineNumber, snippet }) => ({
        path,
        line: lineNumber,
        text: snippet,
      }))}
      highlight={highlight}
      more={
        result.total > result.hits.length
          ? t("tool.matches.more", { count: result.hits.length })
          : undefined
      }
      onOpen={(path, line, origin) => void openWorkspaceFile(workspace, path, line, origin)}
    />
  );
}
