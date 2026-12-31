import type { ComponentProps } from "react";
import type { ContentBlock, DraftFile } from "@/features/agent/public/contentBlock";
import { useMessageSave } from "@/features/chat/public/messageSave";
import { MESSAGE_CONTENT_CLASS } from "./messageContent";
import { ImageBlock } from "@/features/chat/message/ui/cards/index";
import { useCommandAction } from "@/features/command/public/commandAction";
import { ReferenceChip } from "@/features/composer/public/ReferenceChip";
import { useT } from "@/lib/i18n/index";
import { fileIconName } from "@/ui/index";
import { iconGlyph } from "@/ui/icons/index";
import { AttachmentChip, AttachmentTray } from "@flame/ui";

export type AttachedBlock = Extract<
  ContentBlock,
  { kind: "image" | "reference" | "attachment" | "restricted" }
>;

export function isAttached(block: ContentBlock): block is AttachedBlock {
  switch (block.kind) {
    case "image":
    case "reference":
    case "attachment":
    case "restricted":
      return true;
    default:
      return false;
  }
}

export interface AttachedItem {
  readonly id: string;
  readonly block: AttachedBlock;
}

type PictureSize = "small" | "tile";

export function AttachedRows({
  items,
  pictures: size,
  align,
}: {
  items: readonly AttachedItem[];
  pictures?: PictureSize;
  align?: "end";
}) {
  const t = useT();
  const pictures = items.filter(({ block }) => block.kind === "image");
  const parts = items.map((item) => {
    const { id, block } = item;
    if (block.kind !== "image") return { id, content: <AttachedChip block={block} /> };
    return {
      id,
      picture: true,
      content: (
        <ImageBlock
          mime={block.mime}
          data={block.data}
          name={block.label || t("message.image.numbered", { index: pictures.indexOf(item) + 1 })}
          size={size}
        />
      ),
    };
  });
  return <AttachmentTray items={parts} align={align} />;
}

/** Attachments that stand on their own, so their pictures browse as one gallery. */
export function MessageAttachments(props: ComponentProps<typeof AttachedRows>) {
  return (
    <div className={MESSAGE_CONTENT_CLASS}>
      <AttachedRows {...props} />
    </div>
  );
}

function AttachedChip({ block }: { block: Exclude<AttachedBlock, { kind: "image" }> }) {
  const t = useT();
  switch (block.kind) {
    case "reference":
      return <ReferenceChip label={block.label} text={block.text} />;
    case "attachment":
      return <FileChip file={block} />;
    case "restricted":
      return (
        <AttachmentChip icon={iconGlyph("alert")}>
          {t(`message.restricted.${block.part}`)}
        </AttachmentChip>
      );
    default:
      return block satisfies never;
  }
}

function FileChip({ file }: { file: DraftFile }) {
  const t = useT();
  const save = useMessageSave();
  const download = useCommandAction({ fallback: t("message.attachment.downloadFailed") });
  return (
    <AttachmentChip
      icon={iconGlyph(fileIconName(file.label))}
      hint={t("message.attachment.download")}
      isPending={download.busy}
      onOpen={() => download.run(() => save.attachment(file))}
    >
      {file.label}
    </AttachmentChip>
  );
}
