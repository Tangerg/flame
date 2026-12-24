import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { Button, DiffStat, ReviewCounts } from "@flame/ui";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { changedLines, type FileChange } from "@/features/agent/public/messagePresentation";
import { useAgentSessionSummary } from "@/features/agent/public/session";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { useRuntimeGeneration } from "@/features/connection/public/runtime";
import { openWorkspaceFile, openWorkspaceViewAtPath } from "@/features/workspace/public/navigation";
import { useWorkspaceCheckout } from "@/features/workspace/public/queries";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { AgentFileRow } from "@/ui/agent/index";
import { Icon, Surface, TextButton } from "@/ui/index";

const SHOWN = 4;

const styles = stylex.create({
  card: { display: "grid", padding: space.s1_5 },
  head: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    paddingInline: space.s2_5,
    paddingBlockEnd: space.s1,
  },
  title: { margin: 0, fontSize: "inherit", fontWeight: weight.medium, color: color.foreground },
  review: { marginInlineStart: "auto", marginInlineEnd: `calc(-1 * ${space.s1})` },
  files: { display: "grid", gridTemplateColumns: "minmax(0, 1fr)", margin: 0, padding: 0 },
  item: { listStyle: "none" },
  more: { justifySelf: "start", marginInlineStart: space.s2_5, marginBlock: space.s1 },
});

/** The files a finished turn leaves changed. */
export function TurnChanges({
  changes,
  sessionId,
}: {
  changes: readonly FileChange[];
  sessionId: string;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const { data: session } = useAgentSessionSummary(sessionId);
  const connection = useRuntimeGeneration();
  const canReadGit = useRuntimeCapability("git");
  const workspaceId = session?.workspace.id;
  const { data: checkout } = useWorkspaceCheckout(
    canReadGit && workspaceId && connection ? { workspaceId, connection } : undefined,
  );
  const diffViews = useWorkspaceViews().filter(({ material }) => material === "diff");
  const diffView = checkout !== null && diffViews.length === 1 ? diffViews[0] : undefined;
  const [all, setAll] = useState(false);
  const shown = all || changes.length <= SHOWN + 1 ? changes : changes.slice(0, SHOWN);
  const lines = changedLines(changes);

  const opener = ({ path, status }: FileChange) => {
    if (diffView && !path.startsWith("/"))
      return (origin: HTMLElement) => openWorkspaceViewAtPath(workspace, diffView.id, path, origin);
    if (status !== "deleted")
      return (origin: HTMLElement) => void openWorkspaceFile(workspace, path, undefined, origin);
  };

  return (
    <Surface inset="none" data-slot="turn-changes" className={stylex.props(styles.card).className}>
      {changes.length > 1 && (
        <div {...stylex.props(styles.head, typeStep.uiMd)}>
          <h3 {...stylex.props(styles.title)}>
            {t("turn.changes.title", { count: changes.length })}
          </h3>
          {lines && <DiffStat {...lines} styles={typeStep.uiSm} />}
          {diffView && (
            <Button
              variant="ghost"
              size="sm"
              className={stylex.props(styles.review).className}
              onClick={({ currentTarget }) =>
                openWorkspaceViewAtPath(workspace, diffView.id, "", currentTarget)
              }
            >
              {t("turn.changes.review")}
            </Button>
          )}
        </div>
      )}
      <ul {...stylex.props(styles.files, typeStep.uiMd)}>
        {shown.map((change) => {
          const { path, from, status, added, removed } = change;
          return (
            <li key={path} {...stylex.props(styles.item)}>
              <AgentFileRow
                file={{
                  path,
                  previous: from ? { path: from, label: t("fileChange.renamedFrom") } : undefined,
                  status:
                    status === "added"
                      ? t("fileChange.added")
                      : status === "deleted"
                        ? t("fileChange.deleted")
                        : undefined,
                }}
                onOpen={opener(change)}
              >
                <ReviewCounts path={path} added={added} removed={removed} />
              </AgentFileRow>
            </li>
          );
        })}
      </ul>
      {shown.length < changes.length && (
        <TextButton
          tone="muted"
          size="sm"
          className={stylex.props(styles.more).className}
          onClick={() => setAll(true)}
        >
          {t("turn.changes.more", { count: changes.length - shown.length })}
          <Icon name="chevron-down" size="xs" />
        </TextButton>
      )}
    </Surface>
  );
}
