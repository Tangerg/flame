import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import {
  Button,
  PanelSection,
  RecordButton,
  RecordGroup,
  RecordSummary,
  toneInk,
  vocab,
  ButtonPrimitive,
  Link,
} from "@flame/ui";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { openWorkspaceViewAtPath } from "@/features/workspace/public/navigation";
import { useOpenReferenceSource } from "@/features/workspace/public/useOpenReferenceSource";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { toolActivityStatus, toolIntent } from "@/features/agent/public/messagePresentation";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { AgentActivityDisclosure, ToolText } from "@/ui/agent/index";
import { InlineToolResult, ToolActivityStatus } from "@/features/chat/public/tools/rendering";
import { type TurnResults } from "@/features/chat/message/application/turnResults";

const styles = stylex.create({
  disclosure: { marginBlockStart: space.s3 },
  sections: { display: "grid", gap: space.s3 },
  review: { alignSelf: "flex-start" },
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
  const status = toolActivityStatus(results.activity);
  return (
    <AgentActivityDisclosure
      className={stylex.props(styles.disclosure).className}
      icon="list"
      shell="line"
      contentInset="rows"
      label={t("agent.turnResults.title")}
      detail={!open && status ? <ToolActivityStatus status={status} /> : undefined}
      detailPlacement="below"
      open={open}
      onOpenChange={setOpen}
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
        <PanelSection title={t("agent.turnResults.files")}>
          <RecordGroup variant="list">
            {Array.from(results.files, ([path, tool]) => (
              <RecordButton key={path} onClick={({ currentTarget }) => reveal(tool, currentTarget)}>
                <RecordSummary
                  size="sm"
                  title={<ToolText value={{ kind: "path", value: path }} />}
                />
              </RecordButton>
            ))}
          </RecordGroup>
          {diffView && (
            <Link
              onClick={({ currentTarget }) =>
                openWorkspaceViewAtPath(workspace, diffView.id, "", currentTarget)
              }
              {...stylex.props(styles.review)}
              render={<ButtonPrimitive />}
            >
              {t("agent.turnResults.review")}
            </Link>
          )}
        </PanelSection>
      )}
      {results.activity.length > 0 && (
        <PanelSection title={t("agent.turnResults.activity")}>
          <RecordGroup variant="list">
            {results.activity.map((tool) => {
              const intent = toolIntent(t, tool);
              const status = toolActivityStatus([tool]);
              return (
                <RecordButton
                  key={tool.id}
                  onClick={({ currentTarget }) => reveal(tool, currentTarget)}
                >
                  <RecordSummary
                    size="sm"
                    title={<ToolText value={intent.detail ?? intent.label} />}
                    status={
                      tool.exitCode !== undefined ? (
                        <span
                          {...stylex.props(
                            vocab.hold,
                            tool.exitCode === 0 ? vocab.muted : toneInk.danger,
                            typeStep.uiXs,
                          )}
                        >
                          {t("tool.meta.exit", { code: tool.exitCode })}
                        </span>
                      ) : status ? (
                        <ToolActivityStatus status={status} />
                      ) : undefined
                    }
                  />
                </RecordButton>
              );
            })}
          </RecordGroup>
        </PanelSection>
      )}
    </div>
  );
}
