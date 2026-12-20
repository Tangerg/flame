import { RecordButton, RecordSummary } from "@flame/ui";
import { iconGlyph } from "@/ui/icons/index";
import { useT } from "@/lib/i18n/index";
import type { DraftFile } from "@/features/agent/public/contentBlock";
import { useMessageSave } from "@/features/chat/public/messageSave";
import { useCommandAction } from "@/features/command/public/commandAction";

export function AttachmentBlock({ file }: { file: DraftFile }) {
  const t = useT();
  const save = useMessageSave();
  const download = useCommandAction({ fallback: t("message.attachment.downloadFailed") });
  return (
    <RecordButton
      type="button"
      aria-busy={download.busy}
      disabled={download.busy}
      onClick={() => download.run(() => save.attachment(file.content))}
    >
      <RecordSummary
        icon={iconGlyph("download")}
        title={<bdi>{file.label}</bdi>}
        description={t("message.attachment.download", { type: file.content.mediaType })}
        size="sm"
      />
    </RecordButton>
  );
}
