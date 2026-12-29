import { useMemo } from "react";
import { FileMatches } from "@flame/ui";
import type { SearchResult } from "@/features/chat/public/tools/toolResult";
import { searchHighlight } from "@/features/chat/tools/application/searchMatches";
import { openWorkspaceFile } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";

export function ToolMatches({
  label,
  pattern,
  result,
}: {
  label: string;
  pattern?: unknown;
  result: SearchResult;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const highlight = useMemo(() => searchHighlight(pattern), [pattern]);
  return (
    <FileMatches
      label={label}
      hits={result.hits}
      highlight={highlight}
      more={result.more ? t("tool.matches.more", { count: result.hits.length }) : undefined}
      onOpen={(path, line, origin) => void openWorkspaceFile(workspace, path, line, origin)}
    />
  );
}
