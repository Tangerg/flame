import * as stylex from "@stylexjs/stylex";
import {
  readReferenceSource,
  readViewSource,
  type InstalledViewTarget,
} from "@flame/component-sdk/view-reference";
import { Button, Metadata, copyText } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useOpenReferenceSource } from "@/features/workspace/public/useOpenReferenceSource";
import { useT } from "@/lib/i18n/index";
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
  const openSource = useOpenReferenceSource();
  const { messages } = useNotifications();
  const t = useT();
  const label = t("kind" in source ? sourceLabel[source.kind] : "reference.openSource");

  return (
    <div {...stylex.props(styles.actions)}>
      <Button
        size="sm"
        variant="ghost"
        onClick={(event) => {
          const origin = onNavigate ? undefined : event.currentTarget;
          const open = () => void openSource(source, origin);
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
  const source =
    reference &&
    (readFileReference(reference.link) ??
      readTranscriptSource(reference.link) ??
      readViewSource(reference.link, new URL(window.location.href)));
  if (!reference || !source) return <span data-copyable="">{text}</span>;
  return (
    <>
      <SourceActions source={source} text={text} onNavigate={onNavigate} />
      {"kind" in source && source.kind === "file" && (
        <div>
          <Metadata>{t("reference.fileVersion", { version: source.sha256.slice(0, 12) })}</Metadata>
        </div>
      )}
      <span data-copyable="">{reference.text}</span>
    </>
  );
}
