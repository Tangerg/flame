import { companion, mark, plush } from "@flame/brand-assets";
import { createTranslator, imageLabels } from "@flame/component-sdk";
import { CircleAlert, FileSpreadsheet, FileText, Quote } from "@flame/icons/react";
import {
  AttachmentChip,
  AttachmentImage,
  AttachmentTray,
  type AttachmentEntry,
  Button,
  caretToEnd,
  DraftBox,
  ImagePreview,
  ReaderDialog,
  TextAttachment,
} from "@flame/ui";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { flushSync } from "react-dom";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function AttachmentChipExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const trigger = useRef<HTMLElement>(null);
  const photo = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [removed, setRemoved] = useState(false);
  if (variant === views.states.id) {
    return (
      <div {...stylex.props(styles.row)}>
        <AttachmentChip icon={FileText}>notes.txt</AttachmentChip>
        <AttachmentChip icon={FileSpreadsheet} isPending onOpen={() => observe("download")}>
          {copy.sampleFile}
        </AttachmentChip>
        <div ref={photo}>
          {removed ? (
            <Button
              size="sm"
              variant="ghost"
              autoFocus
              onClick={() => {
                flushSync(() => setRemoved(false));
                photo.current?.querySelector("button")?.focus();
                observe("restore");
              }}
            >
              {copy.attachAgain}
            </Button>
          ) : (
            <AttachmentChip
              icon={CircleAlert}
              failed
              remove={{
                label: copy.removeFile,
                onClick: () => {
                  setRemoved(true);
                  observe("remove");
                },
              }}
            >
              {copy.unreadablePhoto}
            </AttachmentChip>
          )}
        </div>
      </div>
    );
  }
  if (variant === views.snippet.id) {
    return (
      <AttachmentChip
        icon={FileText}
        detail={copy.twoLines}
        preview={{
          origin: "src/observations.ts",
          code: true,
          text: "const latest = observations.at(-1);\nreturn latest?.time;",
        }}
      >
        observations.ts
      </AttachmentChip>
    );
  }
  return (
    <>
      <AttachmentChip
        icon={Quote}
        hint={copy.previewKeys}
        onOpen={(opener) => {
          trigger.current = opener;
          setOpen(true);
          observe("open");
        }}
        preview={{
          origin: copy.fieldOrigin,
          text: copy.readerBody,
          details: { label: copy.observationDetails, text: copy.fieldDetail },
        }}
      >
        {copy.readerTitle}
      </AttachmentChip>
      <ReaderDialog
        open={open}
        title={copy.readerTitle}
        closeLabel={copy.close}
        finalFocus={trigger}
        onClose={() => {
          setOpen(false);
          observe("close");
        }}
      >
        {copy.readerJournal}
      </ReaderDialog>
    </>
  );
}

export function AttachmentImageExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const labels = imageLabels(createTranslator({}, locale));
  const image = { src: plush, alt: copy.plush };
  return (
    <ImagePreview
      {...image}
      labels={labels}
      label={image.alt}
      trigger={
        <AttachmentImage
          image={image}
          aria-label={image.alt}
          size={
            variant === views.tile.id ? "tile" : variant === views.compact.id ? "small" : undefined
          }
          onClick={() => observe("open")}
        />
      }
    />
  );
}

export function TextAttachmentExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const initial = variant === views.singleLine.id ? copy.pierNote : copy.readerJournal;
  const [text, setText] = useState<string | null>(initial);
  const [draft, setDraft] = useState<string>(copy.beaconQuestion);
  const field = useRef<HTMLTextAreaElement>(null);
  function focus() {
    field.current?.focus({ preventScroll: true });
  }
  const attachment = text !== null && (
    <TextAttachment
      text={text}
      labels={{
        title: copy.editAttachment,
        hint: copy.editAttachmentKeys,
        save: copy.saveText,
        cancel: copy.cancel,
        move: copy.moveAttachment,
        remove: copy.removeText,
        lines: (count) => copy.textLines.replace("{count}", String(count)),
        characters: (count) =>
          count === 1 ? copy.textCharacter : copy.textCharacters.replace("{count}", String(count)),
      }}
      captureFocusReturn={() => (document.activeElement === field.current ? focus : null)}
      onSave={(value) => {
        setText(value);
        observe("save", value.length);
      }}
      onRemove={() => {
        setText(null);
        focus();
        observe("remove");
      }}
      onMove={(value) => {
        flushSync(() => {
          setDraft([draft, value].filter(Boolean).join("\n"));
          setText(null);
        });
        focus();
        caretToEnd(field.current);
        observe("move");
      }}
    />
  );
  return (
    <DraftBox
      onFocusEditor={focus}
      before={attachment && <AttachmentTray draft items={[{ id: "notes", content: attachment }]} />}
      controls={
        text === null && (
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              setText(initial);
              focus();
              observe("restore");
            }}
          >
            {copy.restoreAttachments}
          </Button>
        )
      }
    >
      <DraftBox.Input ref={field} label={copy.composeText} value={draft} onValueChange={setDraft} />
    </DraftBox>
  );
}

export function AttachmentTrayExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const labels = imageLabels(createTranslator({}, locale));
  const draft = variant !== views.sent.id;
  const overflow = variant === views.scrolling.id;
  const [restore, setRestore] = useState<HTMLElement | null>(null);
  const [removed, setRemoved] = useState<string[]>([]);
  function remove(id: string, name?: string) {
    if (!draft) return;
    return {
      label: name ? copy.removeItem + " " + name : copy.removeItem,
      onClick: () => {
        flushSync(() => setRemoved((ids) => [...ids, id]));
        restore?.focus({ preventScroll: true });
        observe("remove", id);
      },
    };
  }
  const items: AttachmentEntry[] = [
    {
      id: "notes",
      announcement: copy.readerTitle,
      content: (
        <AttachmentChip
          icon={FileText}
          detail={copy.twoLines}
          preview={{ text: copy.readerBody }}
          remove={remove("notes")}
        >
          {copy.readerTitle}
        </AttachmentChip>
      ),
    },
    {
      id: "companion",
      label: copy.image,
      announcement: copy.image,
      image: { src: companion, alt: copy.image },
      remove: remove("companion", copy.image),
    },
    {
      id: "pier",
      label: copy.readingPhoto,
      announcement: copy.readingPhoto,
      image: undefined,
      remove: remove("pier", "pier.jpg"),
    },
    {
      id: "plush",
      label: copy.plush,
      announcement: copy.plush,
      image: { src: plush, alt: copy.plush },
      remove: remove("plush", copy.plush),
    },
    {
      id: "mark",
      label: copy.mark,
      announcement: copy.mark,
      image: { src: mark, alt: copy.mark },
      remove: remove("mark", copy.mark),
    },
  ];
  if (overflow) {
    for (let i = 1; i <= 6; i++) {
      const name = "2026-0" + i + " · " + copy.sampleFile;
      items.push({
        id: name,
        announcement: name,
        content: (
          <AttachmentChip icon={FileSpreadsheet} remove={remove(name)}>
            {name}
          </AttachmentChip>
        ),
      });
    }
  }
  return (
    <>
      <AttachmentTray
        items={items.filter((item) => (draft || item.id !== "pier") && !removed.includes(item.id))}
        labels={{ ...labels, previous: copy.previousImage, next: copy.nextImage }}
        draft={draft}
        align={draft ? undefined : "end"}
      />
      {draft && (
        <Button
          size="sm"
          variant="ghost"
          ref={setRestore}
          disabled={removed.length === 0}
          onClick={() => {
            setRemoved([]);
            observe("restore");
          }}
        >
          {copy.restoreAttachments}
        </Button>
      )}
    </>
  );
}
