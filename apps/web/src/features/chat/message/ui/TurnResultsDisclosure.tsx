import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import {
  ButtonPrimitive,
  Link,
  PanelSection,
  RecordButton,
  RecordGroup,
  RecordSummary,
  toneInk,
  vocab,
} from "@flame/ui";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useT } from "@/lib/i18n/index";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { openWorkspaceViewAtPath } from "@/features/workspace/public/navigation";
import { useOpenReferenceSource } from "@/features/workspace/public/useOpenReferenceSource";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import {
  toolActivityStatus,
  toolIntent,
  toolMetaItems,
} from "@/features/agent/public/messagePresentation";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { AgentActivityDisclosure, ToolText } from "@/ui/agent/index";
import { PathLabel } from "@/ui/atoms/path-label";
import { InlineToolResult, ToolActivityStatus } from "@/features/chat/public/tools/rendering";
import { type TurnResults } from "@/features/chat/message/application/turnResults";

const styles = stylex.create({
  disclosure: { marginBlockStart: space.s3 },
  sections: { display: "grid", gap: space.s3 },
  counts: { display: "flex", alignItems: "center", flexWrap: "wrap", gap: space.s2 },
  status: { flexShrink: 0, alignSelf: "center" },
});

export function TurnResultsDisclosure({
  results,
  runId,
  sessionId,
}: {
  results: TurnResults;
  runId: string;
  sessionId: string;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const files = results.files.size;
  const status = open ? null : toolActivityStatus(results.activity);
  return (
    <AgentActivityDisclosure
      className={stylex.props(styles.disclosure).className}
      icon="list"
      shell="line"
      contentInset="rows"
      label={t("agent.turnResults.title")}
      detail={
        files || status ? (
          <span {...stylex.props(styles.counts, typeStep.uiXs)}>
            {files > 0 && t("tool.meta.files", { count: files })}
            {status && <ToolActivityStatus status={status} />}
          </span>
        ) : undefined
      }
      open={open}
      onOpenChange={setOpen}
      revealOnOpen
    >
      <TurnResultsDetails results={results} runId={runId} sessionId={sessionId} />
    </AgentActivityDisclosure>
  );
}

function TurnResultsDetails({
  results,
  runId,
  sessionId,
}: {
  results: TurnResults;
  runId: string;
  sessionId: string;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const openSource = useOpenReferenceSource();
  const diffViews = useWorkspaceViews().filter(({ material }) => material === "diff");
  const diffView = diffViews.length === 1 ? diffViews[0] : undefined;
  // A root prefix preserves literal backslashes in POSIX file names.
  const fileLabels = workspaceLabels(Array.from(results.files.keys(), (path) => `/${path}`));
  const reveal = (tool: ToolCall, origin: HTMLElement) => {
    void openSource(
      {
        kind: "tool",
        sessionId,
        itemId: tool.id,
        childRunId: tool.runId === runId ? undefined : tool.runId,
      },
      origin,
    );
  };

  return (
    <div {...stylex.props(styles.sections)}>
      {results.outputs.length > 0 && (
        <PanelSection title={t("taskOverview.results")}>
          {results.outputs.map(({ tool, renderer }) => (
            <InlineToolResult key={tool.id} tool={tool} renderer={renderer} />
          ))}
        </PanelSection>
      )}
      {results.files.size > 0 && (
        <PanelSection
          title={t("agent.turnResults.files")}
          actions={
            diffView && (
              <Link
                onClick={({ currentTarget }) =>
                  openWorkspaceViewAtPath(workspace, diffView.id, "", currentTarget)
                }
                {...stylex.props(typeStep.uiSm)}
                render={<ButtonPrimitive />}
              >
                {t("agent.turnResults.review")}
              </Link>
            )
          }
        >
          <RecordGroup variant="list">
            {Array.from(results.files, ([path, tool]) => (
              <RecordButton
                key={path}
                title={path}
                aria-label={`${path} · ${t("reference.openSource")}`}
                onClick={({ currentTarget }) => reveal(tool, currentTarget)}
              >
                <RecordSummary
                  size="sm"
                  title={<PathLabel suffix={fileLabels.get(`/${path}`) ?? path} />}
                />
              </RecordButton>
            ))}
          </RecordGroup>
        </PanelSection>
      )}
      {results.activity.length > 0 && (
        <PanelSection title={t("agent.turnResults.activity")}>
          <RecordGroup variant="list">
            {results.activity.map((tool) => {
              const intent = toolIntent(t, tool);
              const primary =
                tool.command && tool.fnKind === "prose"
                  ? intent.label
                  : (intent.detail ?? intent.label);
              const exit = toolMetaItems(t, tool).find(({ id }) => id === "exit");
              const activity = toolActivityStatus([tool]);
              const status = exit ? (
                <span
                  {...stylex.props(
                    vocab.hold,
                    exit.tone === "danger" ? toneInk.danger : vocab.muted,
                    typeStep.uiXs,
                  )}
                >
                  {exit.label}
                </span>
              ) : activity ? (
                <ToolActivityStatus status={activity} />
              ) : null;
              return (
                <RecordButton
                  key={tool.id}
                  onClick={({ currentTarget }) => reveal(tool, currentTarget)}
                >
                  <RecordSummary size="sm" title={<ToolText value={primary} />} />
                  {status && <span {...stylex.props(styles.status)}>{status}</span>}
                </RecordButton>
              );
            })}
          </RecordGroup>
        </PanelSection>
      )}
    </div>
  );
}
