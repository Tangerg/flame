import { ArrowLeft, ArrowRight, ExternalLink, Pin } from "@flame/icons/react";
import { ConfirmDialog, DialogPresence, ToolStrip } from "@flame/ui";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function ToolStripExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const limited = variant === views.disabled.id;
  const [page, setPage] = useState(limited ? 1 : 2);
  const [pinned, pin] = useState<number>();
  const [shared, setShared] = useState(variant === views.sharing.id);
  const [asking, setAsking] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  function visit(next: number) {
    setPage(next);
    observe("page", next);
  }
  function share(enabled: boolean) {
    setAsking(false);
    setShared(enabled);
    observe("shared", enabled);
  }
  return (
    <ToolStrip label={copy.previewTools}>
      <ToolStrip.Action
        icon={ArrowLeft}
        label={copy.previousPage}
        disabled={page === 1}
        onClick={() => visit(page - 1)}
      />
      <output aria-label={copy.page} {...stylex.props(styles.value)}>
        {page} / 4
      </output>
      <ToolStrip.Action
        icon={ArrowRight}
        label={copy.nextPage}
        disabled={page === 4}
        onClick={() => visit(page + 1)}
      />
      <ToolStrip.Toggle
        label={copy.pinPage}
        icon={Pin}
        pressed={pinned === page}
        disabled={limited}
        onPressedChange={(value) => {
          pin(value ? page : undefined);
          observe("pin", value ? page : null);
        }}
      />
      <ToolStrip.Link
        icon={ExternalLink}
        label={copy.openPage}
        href={`./preview.html?panel=foundation&story=page-overview&locale=${locale}`}
      />
      <ToolStrip.Toggle
        ref={trigger}
        label={copy.sharePreview}
        pressedLabel={copy.unshare}
        aria-haspopup={shared ? undefined : "dialog"}
        disabled={limited}
        pressed={shared}
        onPressedChange={(enabled) => (enabled ? setAsking(true) : share(false))}
      />
      <DialogPresence>
        {asking && (
          <ConfirmDialog
            open
            title={copy.sharePreview}
            description={copy.shareAudience}
            confirmLabel={copy.shareAction}
            cancelLabel={copy.cancel}
            finalFocus={trigger}
            onCancel={() => setAsking(false)}
            onConfirm={() => share(true)}
          />
        )}
      </DialogPresence>
    </ToolStrip>
  );
}
