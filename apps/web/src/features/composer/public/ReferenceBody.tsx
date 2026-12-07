import * as stylex from "@stylexjs/stylex";
import {
  readReferenceSource,
  readViewSource,
  type InstalledViewTarget,
} from "@flame/component-sdk/view-reference";
import { Button, copyText } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useAgent } from "@/features/agent/public/agent";
import {
  openWorkspaceSubagentRun,
  useSetWorkspaceToolExpanded,
} from "@/features/workspace/public/navigation";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { readTranscriptSource, type TranscriptSource } from "@/ui/agent/transcript-source";

const styles = stylex.create({
  actions: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s1,
    marginBlockEnd: space.s2,
  },
});

function SourceActions({
  source,
  text,
  onNavigate,
}: {
  source: InstalledViewTarget | TranscriptSource;
  text: string;
  onNavigate?: (open: () => void) => void;
}) {
  const workspace = useWorkspace();
  const { navigation } = workspace;
  const agent = useAgent();
  const [, setReveal] = useTranscriptReveal();
  const expandTool = useSetWorkspaceToolExpanded();
  const { messages } = useNotifications();
  const t = useT();
  const label = "kind" in source
    ? t(source.kind === "tool" ? "reference.openToolOutput" : "reference.openMessage")
    : t("reference.openSource");

  const openTranscript = async (target: TranscriptSource, origin?: HTMLElement) => {
    if (!setReveal) return;
    if (agent.getActiveSessionId() !== target.sessionId) {
      const opened = await agent.openExistingAgentSession(target.sessionId, new AbortController().signal);
      if (opened === "missing") messages.notify("info", t("reference.sourceUnavailable"));
      if (opened !== "opened") return;
    }
    if (target.childRunId) openWorkspaceSubagentRun(workspace, target.childRunId, origin);
    else navigation.selectChat("hide-dock");
    if (target.kind === "tool") expandTool(target.itemId, true);
    setReveal({ kind: "quote", sessionId: target.sessionId, source: target });
  };
  return (
    <div {...stylex.props(styles.actions)}>
      <Button
        size="sm"
        variant="ghost"
        onClick={(event) => {
          const origin = onNavigate ? undefined : event.currentTarget;
          const open = () => {
            if ("kind" in source) {
              void openTranscript(source, origin).catch(() =>
                messages.notify("error", t("reference.sourceUnavailable")),
              );
            } else {
              navigation.openView(source.view, { target: source.target, origin });
            }
          };
          if (onNavigate) onNavigate(open);
          else open();
        }}
      >
        {label}
      </Button>
      <Button
        size="sm"
        variant="ghost"
        onClick={() =>
          void copyText(text).then((copied) =>
            messages.notify(
              copied ? "info" : "error",
              t(copied ? "common.copied" : "common.copyFailed"),
            ),
          )
        }
      >
        {t("reference.copy")}
      </Button>
    </div>
  );
}

export function ReferenceBody({
  text,
  onNavigate,
}: {
  text: string;
  onNavigate?: (open: () => void) => void;
}) {
  const reference = readReferenceSource(text);
  if (!reference) return text;
  const source = readTranscriptSource(reference.link) ??
    readViewSource(reference.link, new URL(window.location.href));
  if (!source) return text;
  return (
    <>
      <SourceActions source={source} text={text} onNavigate={onNavigate} />
      {reference.text}
    </>
  );
}
