import * as stylex from "@stylexjs/stylex";
import type { ComponentProps } from "react";
import type { ContentBlock, DraftFile } from "@/features/agent/public/contentBlock";
import { useMessageSave } from "@/features/chat/public/messageSave";
import { MESSAGE_CONTENT_CLASS } from "@/features/chat/message/ui/messageContent";
import { ImageBlock } from "@/features/chat/message/ui/cards/index";
import { useCommandAction } from "@/features/command/public/commandAction";
import { ReferenceChip } from "@/features/composer/public/ReferenceChip";
import { useT } from "@/lib/i18n/index";
import { fileIconName } from "@/ui/index";
import { iconGlyph } from "@/ui/icons/index";
import { AttachmentChip } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";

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

const styles = stylex.create({
  root: { display: "flex", flexDirection: "column", gap: space.s2, minWidth: 0, maxWidth: "100%" },
  row: { display: "flex", flexWrap: "wrap", gap: space.s1_5, minWidth: 0 },
  end: { justifyContent: "flex-end" },
});

type PictureSize = "small" | "tile";

/** Pictures first, then everything that has a name. */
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
  const pictures = items.flatMap(({ id, block }) =>
    block.kind === "image" ? [{ id, block }] : [],
  );
  const named = items.flatMap(({ id, block }) => (block.kind === "image" ? [] : [{ id, block }]));
  const row = stylex.props(styles.row, align === "end" && styles.end);
  return (
    <div {...stylex.props(styles.root)}>
      {pictures.length > 0 && (
        <div {...row}>
          {pictures.map(({ id, block }, index) => (
            <ImageBlock
              key={id}
              mime={block.mime}
              data={block.data}
              name={block.label || t("message.image.numbered", { index: index + 1 })}
              size={size}
            />
          ))}
        </div>
      )}
      {named.length > 0 && (
        <div {...row}>
          {named.map(({ id, block }) => (
            <AttachedChip key={id} block={block} />
          ))}
        </div>
      )}
    </div>
  );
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
      onOpen={() => download.run(() => save.attachment(file.content))}
    >
      {file.label}
    </AttachmentChip>
  );
}
