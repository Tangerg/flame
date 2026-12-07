import * as stylex from "@stylexjs/stylex";
import {
  readReferenceSource,
  readViewSource,
  type InstalledViewTarget,
} from "@flame/component-sdk/view-reference";
import { Button, Metadata, copyText } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useAgent } from "@/features/agent/public/agent";
import { useOpenTranscriptSource } from "@/features/chat/public/message/rendering";
import { readTranscriptSource, type TranscriptSource } from "@/ui/agent/transcript-source";
import { readFileReference, type FileReference } from "@/features/workspace/public/fileReference";

const sourceLabel = {
  file: "reference.openFile",
  message: "reference.openMessage",
  tool: "reference.openToolOutput",
} as const;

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
  source: InstalledViewTarget | TranscriptSource | FileReference;
  text: string;
  onNavigate?: (open: () => void) => void;
}) {
  const workspace = useWorkspace();
  const { navigation } = workspace;
  const agent = useAgent();
  const openTranscriptSource = useOpenTranscriptSource();
  const { messages } = useNotifications();
  const t = useT();
  const label = t("kind" in source ? sourceLabel[source.kind] : "reference.openSource");

  const openFileSource = async (target: FileReference, origin?: HTMLElement) => {
    if (target.sessionId && agent.getActiveSessionId() !== target.sessionId) {
      const opened = await agent.openExistingAgentSession(target.sessionId, new AbortController().signal);
      if (opened === "missing") messages.notify("info", t("reference.sourceUnavailable"));
      if (opened !== "opened") return;
    }
    navigation.openFile(target.path, target.startLine, { origin, expectedSha256: target.sha256 });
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
              const open = source.kind === "file" ? openFileSource(source, origin) : openTranscriptSource(source, origin);
              void open.catch(() =>
                messages.notify("error", t("reference.sourceUnavailable")),
              );
            } else {
              navigation.openView(source.view, { target: source.target, origin, source: source.source ?? null });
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
  const t = useT();
  const reference = readReferenceSource(text);
  if (!reference) return text;
  const source = readFileReference(reference.link) ?? readTranscriptSource(reference.link) ??
    readViewSource(reference.link, new URL(window.location.href));
  if (!source) return text;
  return (
    <>
      <SourceActions source={source} text={text} onNavigate={onNavigate} />
      {"kind" in source && source.kind === "file" && (
        <div>
          <Metadata>{t("reference.fileVersion", { version: source.sha256.slice(0, 12) })}</Metadata>
        </div>
      )}
      {reference.text}
    </>
  );
}
