import { BookOpen } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useRef, useState } from "react";
import { Button, ContentDialog, DialogPresence, DraftActions, Input, vocab } from "@flame/ui";
import { space, type } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  line: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    justifyContent: "end",
    minWidth: 0,
    gap: space.s2,
  },
  text: { flex: "1 1 12rem", minWidth: 0 },
});

export function DraftActionsExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const target = variant === views.chooseTarget.id;
  const held = variant === views.disabled.id;
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState(false);
  const [draft, setDraft] = useState<string>(
    variant === views.running.id
      ? ""
      : variant === views.followUp.id
        ? copy.draftHint
        : copy.beaconQuestion,
  );
  const [phase, setPhase] = useState<"ready" | "running" | "stopping">(
    variant === views.running.id || variant === views.followUp.id ? "running" : "ready",
  );
  const field = useRef<HTMLInputElement>(null);
  const reason = useId();
  const choose = target && !chosen;
  const stopping = phase === "stopping";
  const pending = variant === views.pending.id;
  const hasDraft = !!draft.trim();
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <div {...stylex.props(styles.line)}>
        <Input
          aria-label={copy.note}
          ref={field}
          readOnly={pending}
          value={draft}
          onChange={(event) => setDraft(event.currentTarget.value)}
          {...stylex.props(styles.text)}
        />
        <DraftActions
          focusableWhenDisabled
          onFocusExit={() => field.current?.focus()}
          send={{
            label: choose ? copy.draftChoose : copy.sendText,
            disabled: held || !hasDraft,
            isPending: pending,
            descriptionId: held ? reason : undefined,
            dialogIcon: choose ? BookOpen : undefined,
            onClick: () => {
              if (choose) {
                setOpen(true);
                return;
              }
              observe(phase === "running" ? "add" : "send", draft.length);
              setDraft("");
              setPhase("running");
            },
          }}
          stop={
            phase === "ready"
              ? undefined
              : {
                  label: stopping ? copy.draftStopping : copy.stopText,
                  isPending: stopping,
                  followUp:
                    hasDraft && !stopping
                      ? { label: copy.draftAddFull, shortLabel: copy.draftAdd }
                      : undefined,
                  onClick: async () => {
                    observe("stop");
                    setPhase("stopping");
                    await new Promise((resolve) => setTimeout(resolve, 900));
                    setPhase("ready");
                  },
                }
          }
        />
      </div>
      {held && (
        <span id={reason} {...stylex.props(type.uiSm, vocab.muted)}>
          {copy.offlineNotes}
        </span>
      )}
      <DialogPresence>
        {open && (
          <ContentDialog
            open
            title={copy.draftChoose}
            closeLabel={copy.close}
            onClose={() => setOpen(false)}
            isDismissable
            finalFocus={field}
            size="sm"
          >
            <div {...stylex.props(foundationStyles.pair)}>
              {[copy.bankFerry, copy.bankPier, copy.bankBirds].map((label) => (
                <Button
                  key={label}
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    observe("choose", label);
                    setOpen(false);
                    setChosen(true);
                  }}
                >
                  {label}
                </Button>
              ))}
            </div>
          </ContentDialog>
        )}
      </DialogPresence>
    </div>
  );
}
