import { useState, type ReactNode } from "react";
import { createTranslator } from "@flame/component-sdk";
import { Copy } from "@flame/icons/react";
import {
  ClipboardReceiptProvider,
  CopyMenu,
  type CopyReceipt,
  Metadata,
  MoreMenu,
  RecordExcerpt,
  Toolbar,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function CopyFeedback({
  locale,
  observe,
  children,
}: Pick<LabExampleProps, "locale" | "observe"> & { children: ReactNode }) {
  const copy = foundationMessages[locale];
  const copied = createTranslator({}, locale)("common.copied");
  const [receipt, setReceipt] = useState<CopyReceipt>();
  return (
    <ClipboardReceiptProvider
      onReceipt={(result) => {
        setReceipt(result);
        observe(result.status, result.label);
      }}
    >
      {children}
      <Metadata role="status">
        {receipt && (
          <span key={receipt.id}>{receipt.status === "copied" ? copied : copy.copyFailed}</span>
        )}
      </Metadata>
    </ClipboardReceiptProvider>
  );
}

export function CopyMenuExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const copied = createTranslator({}, locale)("common.copied");
  const note = {
    label: copy.copyNote,
    material: () => copy.readerTitle + "\n\n" + copy.readerBody,
  };
  const title = { label: copy.copyTitle, material: copy.readerTitle };
  return (
    <CopyFeedback locale={locale} observe={observe}>
      <Toolbar
        label={copy.readerTitle}
        actions={
          variant === views.row.id ? (
            <MoreMenu label={copy.more}>
              <CopyMenu.Item icon={Copy} {...note} />
              <CopyMenu.Item icon={Copy} {...title} />
            </MoreMenu>
          ) : (
            <CopyMenu
              label={copy.copy}
              copiedLabel={copied}
              items={variant === views.inline.id ? [note] : [note, title]}
            />
          )
        }
      >
        {copy.readerTitle}
      </Toolbar>
      <RecordExcerpt>{copy.readerBody}</RecordExcerpt>
    </CopyFeedback>
  );
}
