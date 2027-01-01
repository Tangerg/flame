import { useRef, useState } from "react";
import type { Translate } from "@flame/component-sdk";
import { ConfirmDialog, DialogPresence, ToolStrip } from "@flame/ui";

/** Asks before what is on screen goes to the agent. Taking it back asks nothing. */
export function ShareToggle({
  label,
  description,
  document = 0,
  isShared,
  onShare,
  t,
}: {
  label: string;
  description: string;
  /** What is on screen. The question goes when something else takes its place. */
  document?: number;
  isShared: boolean;
  onShare(enabled: boolean): void;
  t: Translate;
}) {
  const trigger = useRef<HTMLButtonElement>(null);
  const [asked, ask] = useState<number>();
  return (
    <>
      <ToolStrip.Toggle
        ref={trigger}
        label={label}
        pressedLabel={t("unshare")}
        aria-haspopup={isShared ? undefined : "dialog"}
        pressed={isShared}
        onPressedChange={(share) => {
          if (share) {
            ask(document);
          } else {
            onShare(false);
          }
        }}
      />
      <DialogPresence>
        {asked === document && !isShared && (
          <ConfirmDialog
            open
            title={label}
            description={description}
            confirmLabel={t("share")}
            cancelLabel={t("common.cancel")}
            finalFocus={trigger}
            onCancel={() => ask(undefined)}
            onConfirm={() => {
              ask(undefined);
              onShare(true);
            }}
          />
        )}
      </DialogPresence>
    </>
  );
}
