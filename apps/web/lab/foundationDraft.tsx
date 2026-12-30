import { BookOpen, FileText, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useRef, useState } from "react";
import {
  AttachmentChip,
  AttachmentTray,
  Button,
  ChoiceMenu,
  ContentDialog,
  DialogPresence,
  DraftActions,
  DraftBox,
  Icon,
  Input,
  Tooltip,
  vocab,
} from "@flame/ui";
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

export function DraftBoxExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const busy = variant === views.loading.id;
  const held = variant === views.warning.id;
  const [dropping, setDropping] = useState(variant === views.dropCue.id);
  const [attached, setAttached] = useState(variant === views.oneFile.id);
  const [running, setRunning] = useState(variant === views.followUp.id);
  const [mode, setMode] = useState<"read" | "note">("read");
  const [draft, setDraft] = useState<string>(
    variant === views.scrolling.id
      ? copy.readerJournal
      : running
        ? copy.draftHint
        : held || attached
          ? copy.beaconQuestion
          : "",
  );
  const field = useRef<HTMLTextAreaElement>(null);
  const reason = useId();
  const hasDraft = !!draft.trim() || attached;
  const disabled = busy || held || !hasDraft;
  const focus = () => field.current?.focus({ preventScroll: true });
  function attach(value: boolean) {
    observe("attach", value);
    setAttached(value);
    focus();
  }
  function send() {
    if (disabled) return;
    observe(running ? "add" : "send", draft.length);
    setRunning(true);
    setDraft("");
    setAttached(false);
  }
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <DraftBox
        loadingLabel={busy ? copy.boxLoading : undefined}
        drop={dropping ? { label: copy.boxDropping, icon: FileText } : undefined}
        status={held ? { id: reason, message: copy.offlineNotes } : undefined}
        before={
          <AttachmentTray
            draft
            items={
              attached
                ? [
                    {
                      id: "notes",
                      announcement: copy.notesFile,
                      content: (
                        <AttachmentChip
                          icon={FileText}
                          remove={{ label: copy.removeFile, onClick: () => attach(false) }}
                        >
                          {copy.notesFile}
                        </AttachmentChip>
                      ),
                    },
                  ]
                : []
            }
          />
        }
        controls={
          <>
            <Tooltip.Button
              aria-label={copy.boxAttach}
              variant="ghost"
              isIconOnly
              disabled={busy || attached}
              onClick={() => attach(true)}
            >
              <Icon glyph={Plus} />
            </Tooltip.Button>
            <ChoiceMenu
              label={copy.modeSwitch}
              value={mode}
              options={[
                { value: "read", label: copy.modeReading },
                { value: "note", label: copy.modeNotes },
              ]}
              onValueChange={(next) => {
                setMode(next);
                observe("mode", next);
              }}
            />
          </>
        }
        actions={
          <DraftActions
            onFocusExit={focus}
            send={{
              label: copy.sendText,
              disabled,
              descriptionId: held ? reason : undefined,
              onClick: send,
            }}
            stop={
              running
                ? {
                    label: copy.stopText,
                    followUp: hasDraft
                      ? { label: copy.draftAddFull, shortLabel: copy.draftAdd }
                      : undefined,
                    onClick: () => {
                      observe("stop");
                      setRunning(false);
                    },
                  }
                : undefined
            }
          />
        }
      >
        <DraftBox.Input
          ref={field}
          label={copy.composeText}
          placeholder={copy.messagePrompt}
          value={draft}
          onValueChange={setDraft}
          aria-describedby={held ? reason : undefined}
          onSend={send}
        />
      </DraftBox>
      {variant === views.dropCue.id && (
        <div>
          <Button
            size="sm"
            variant="ghost"
            aria-pressed={dropping}
            onClick={() => setDropping(!dropping)}
          >
            {views.dropCue.title[locale]}
          </Button>
        </div>
      )}
    </div>
  );
}

export function DraftActionsExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const target = variant === views.chooseTarget.id;
  const held = variant === views.disabled.id;
  const aside = variant === views.queued.id;
  const [queued, setQueued] = useState(aside);
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState(false);
  const [draft, setDraft] = useState<string>(
    variant === views.running.id
      ? ""
      : aside || variant === views.followUp.id
        ? copy.draftHint
        : copy.beaconQuestion,
  );
  const [phase, setPhase] = useState<"ready" | "running" | "stopping">(
    aside || variant === views.running.id || variant === views.followUp.id ? "running" : "ready",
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
              if (aside) {
                observe("queue", !queued);
                setQueued(!queued);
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
                  isAside: aside,
                  followUp:
                    hasDraft && !stopping
                      ? aside
                        ? { label: copy.draftAfter, isQueued: queued }
                        : { label: copy.draftAddFull, shortLabel: copy.draftAdd }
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
