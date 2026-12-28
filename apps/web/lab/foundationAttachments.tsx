import { CircleAlert, FileSpreadsheet, FileText, Quote } from "@flame/icons/react";
import { AttachmentChip, Button, ReaderDialog } from "@flame/ui";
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
