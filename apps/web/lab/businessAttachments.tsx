import { useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { TextArea } from "@flame/ui";
import type {
  ComposerAttachment,
  ComposerDraftReference,
} from "@/features/composer/public/attachments";
import { formatWorkspaceFileMention } from "@/features/agent/public/fileRefs";
import { ComposerAttachments, draftAttachmentNames } from "@/features/composer/ui/ComposerAttachments";
import {
  COMPUTER_IMAGE_SAMPLES,
  createComputerFixtureImage,
} from "./scenarios/computerFixtureImages";
import { composerStyles } from "@/features/composer/ui/composerStyles";
import { AgentComposerSurface } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import { businessMessages as messages } from "./businessMessages";
import { attachmentVariants, businessVariant } from "./businessVariants";
import { localize, type LabExampleProps } from "./story";

const LONG_IMAGE_NAME =
  "workspace-review-panel-screenshot-with-annotated-attachment-tray-2026-11-07.png";
const LONG_REFERENCE =
  "apps/web/src/features/composer/ui/composer-attachment-tray-layout-with-a-long-referenced-file-name.tsx";
const SLIDE_REFERENCE: ComposerDraftReference = {
  id: "sample-reference",
  label: "Quarterly business review · Slide 4 · Revenue by region and quarter",
  text: [
    "Flame deliverable selection",
    'Document: "Quarterly business review" (doc_1)',
    "Revision: rev_12",
    "Slide 4: slide_4",
    'Element "Revenue by region and quarter" (chart): slide4:7',
  ].join("\n"),
};

function ignoreText() {}

function readyImage(id: string, name: string | undefined, sample: number): ComposerAttachment {
  const data = createComputerFixtureImage(COMPUTER_IMAGE_SAMPLES[sample]!);
  return { kind: "image", id, status: "ready", mime: "image/png", data, ...(name ? { name } : {}) };
}

function initialParts(
  variant: (typeof attachmentVariants)[number]["id"],
): readonly ComposerAttachment[] {
  switch (variant) {
    case "reference":
      return [{ ...SLIDE_REFERENCE, kind: "reference" }];
    case "mixed":
      return [
        readyImage("sample-named", "revenue-summary.png", 0),
        readyImage("sample-pasted", undefined, 1),
        { ...SLIDE_REFERENCE, kind: "reference" },
      ];
    default:
      return [{ kind: "image", id: "sample-image", status: variant, name: LONG_IMAGE_NAME }];
  }
}

export function AttachmentsExample({ variant, locale, observe }: LabExampleProps) {
  const scenario = businessVariant(attachmentVariants, variant);
  const t = useT();
  const input = useRef<HTMLTextAreaElement>(null);
  const [value, setValue] = useState(() => {
    const draft = localize(messages.samples.attachmentDraft, locale);
    return scenario.id === "reference"
      ? `${draft} ${formatWorkspaceFileMention(LONG_REFERENCE)}`
      : draft;
  });
  const [parts, setParts] = useState(() => initialParts(scenario.id));
  const changeValue = (next: string) => {
    setValue(next);
    observe("composer.draft.length", next.length);
  };
  return (
    <AgentComposerSurface>
      <div {...stylex.props(composerStyles.editorInset)}>
        <ComposerAttachments
          parts={parts}
          attachmentNames={draftAttachmentNames(parts, t)}
          onRemove={(id) => {
            setParts((current) => current.filter((part) => part.id !== id));
            observe(
              "composer.attachment.remove",
              scenario.id === "reference" ? "reference" : "image",
            );
          }}
          onEditText={() => false}
          onMoveTextToEditor={ignoreText}
          composerInput={input}
        />
        <TextArea
          variant="bare"
          data-chrome-focus=""
          size="prose"
          ref={input}
          aria-label={t("composer.input.label")}
          value={value}
          onChange={(event) => changeValue(event.target.value)}
          rows={1}
          autosize
          className={stylex.props(composerStyles.editor).className}
        />
      </div>
    </AgentComposerSurface>
  );
}
