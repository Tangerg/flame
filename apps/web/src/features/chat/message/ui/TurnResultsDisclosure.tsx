import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import {
  Button,
  ButtonPrimitive,
  Link,
  PanelSection,
  RecordButton,
  RecordGroup,
  RecordSummary,
  Tooltip,
  toneInk,
  vocab,
} from "@flame/ui";
import { radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { fileIconGlyph } from "@/ui/icons/fileIcon";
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
import { Icon } from "@/ui/icons/index";
import {
  InlineToolResult,
  ToolActivitySummary,
  ToolStatusMarks,
  useToolPathRoot,
} from "@/features/chat/public/tools/rendering";
import { type TurnResults } from "@/features/chat/message/application/turnResults";

const styles = stylex.create({
  disclosure: { marginBlockStart: space.s3 },
  sections: {
    display: "grid",
    gap: space.s4,
    "--layout-content-gap": space.s2,
    "--layout-row-padding": space.s1_5,
  },
  status: { flexShrink: 0, alignSelf: "center" },
  activityTitle: { display: "flex", alignItems: "baseline", gap: space.s2, minInlineSize: 0 },
  activityAction: { maxInlineSize: "50%" },
  fileRow: { display: "flex", alignItems: "center", gap: space.s1, minInlineSize: 0 },
  fileSource: {
    alignItems: "center",
    minBlockSize: "max(var(--control-height-sm), var(--control-target-min))",
    borderRadius: radius.row,
  },
  reviewFile: { flexShrink: 0, marginInlineEnd: space.s1_5 },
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
      label={
        <ToolActivitySummary
          label={t("agent.turnResults.title")}
          detail={files > 0 ? t("tool.done.changedFiles", { count: files }) : undefined}
          status={status}
        />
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
  const pathRoot = useToolPathRoot();
  const workspace = useWorkspace();
  const openSource = useOpenReferenceSource();
  const diffViews = useWorkspaceViews().filter(({ material }) => material === "diff");
  const diffView = diffViews.length === 1 ? diffViews[0] : undefined;
  const reviewFile = t("agent.turnResults.reviewFile");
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
              <div key={path} {...stylex.props(styles.fileRow)}>
                <RecordButton
                  title={path}
                  aria-label={`${path} · ${t("reference.openSource")}`}
                  onClick={({ currentTarget }) => reveal(tool, currentTarget)}
                  styles={styles.fileSource}
                >
                  <RecordSummary
                    size="sm"
                    icon={fileIconGlyph(path)}
                    title={<PathLabel suffix={fileLabels.get(`/${path}`) ?? path} />}
                  />
                </RecordButton>
                {diffView && !path.startsWith("/") && (
                  <Tooltip>
                    <Button
                      aria-label={`${path} · ${reviewFile}`}
                      onClick={({ currentTarget }) =>
                        openWorkspaceViewAtPath(workspace, diffView.id, path, currentTarget)
                      }
                      className={stylex.props(styles.reviewFile).className}
                      variant="ghost"
                      size="sm"
                      isIconOnly
                    >
                      <Icon name="file-diff" size="sm" />
                    </Button>
                    <Tooltip.Content>{reviewFile}</Tooltip.Content>
                  </Tooltip>
                )}
              </div>
            ))}
          </RecordGroup>
        </PanelSection>
      )}
      {results.activity.length > 0 && (
        <PanelSection title={t("agent.turnResults.activity")}>
          <RecordGroup variant="list">
            {results.activity.map((tool) => {
              const { label, detail } = toolIntent(t, tool, pathRoot);
              const subject = tool.command && tool.fnKind === "prose" ? undefined : detail;
              const exit = toolMetaItems(t, tool).find(({ id }) => id === "exit");
              return (
                <RecordButton
                  key={tool.id}
                  onClick={({ currentTarget }) => reveal(tool, currentTarget)}
                >
                  <RecordSummary
                    size="sm"
                    title={
                      <span {...stylex.props(styles.activityTitle)}>
                        <ToolText value={label} styles={subject && styles.activityAction} />
                        {subject && <ToolText value={subject} styles={vocab.muted} />}
                      </span>
                    }
                  />
                  {(exit || tool.status !== "ok") && (
                    <span {...stylex.props(styles.status, vocab.hold)}>
                      {exit ? (
                        <span {...stylex.props(toneInk.danger, typeStep.uiXs)}>{exit.label}</span>
                      ) : (
                        <ToolStatusMarks status={tool.status} />
                      )}
                    </span>
                  )}
                </RecordButton>
              );
            })}
          </RecordGroup>
        </PanelSection>
      )}
    </div>
  );
}
