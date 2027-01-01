import { Refresh } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { Button, Input, NoticeTray, vocab } from "@flame/ui";
import { space, type } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  example: { width: "100%", minWidth: 0 },
  choice: { flexWrap: "wrap", padding: space.s1 },
  newer: { flexGrow: 1, paddingInline: space.s2, overflowWrap: "anywhere" },
});

export function NoticeTrayExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const entries = [copy.bankFerry, copy.bankPier, copy.bankBirds, copy.navLongNote];
  const [remaining, setRemaining] = useState(entries);
  const [pending, setPending] = useState<string>();
  const [shown, setShown] = useState(true);
  const field = useRef<HTMLInputElement>(null);
  const [draft, setDraft] = useState<string>(copy.bankFerry);
  const recover = async (name: string) => {
    if (pending) return;
    setPending(name);
    await new Promise((resolve) => setTimeout(resolve, 900));
    setRemaining((items) => items.filter((item) => item !== name));
    setPending(undefined);
    observe("restore", name);
  };
  const finish = (action: string) => {
    setShown(false);
    observe("action", action);
  };
  const waiting = variant === views.pending.id;
  const warning = variant === views.warning.id;
  return (
    <div {...stylex.props(foundationStyles.pair)}>
      <div {...stylex.props(styles.example)}>
        <NoticeTray label={copy.trayLabel} maxHeight="min(12rem, 50dvh)">
          {variant === views.restoreList.id ? (
            <NoticeTray.List
              items={remaining.map((name) => ({
                id: name,
                message: copy.trayUnread.replace("{name}", name),
                icon: Refresh,
                action: {
                  label: copy.restoreName,
                  disabled: !!pending && pending !== name,
                  isPending: pending === name,
                  onClick: () => void recover(name),
                },
              }))}
            />
          ) : variant === views.withField.id ? (
            <NoticeTray.Row shown={shown} onFocusExit={() => field.current?.focus()}>
              <div {...stylex.props(vocab.lineTight, styles.choice)}>
                <span {...stylex.props(type.uiSm, styles.newer)}>{copy.trayNewer}</span>
                <Button variant="ghost" size="sm" onClick={() => finish("keep")}>
                  {copy.trayKeep}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setDraft(copy.bankPier);
                    finish("replace");
                  }}
                >
                  {copy.trayUse}
                </Button>
              </div>
            </NoticeTray.Row>
          ) : (
            <NoticeTray.Item
              shown={shown}
              onFocusExit={() => field.current?.focus()}
              status={waiting ? "pending" : warning ? "warning" : "danger"}
              action={
                waiting
                  ? { label: copy.cancel, onClick: () => finish("cancel") }
                  : warning
                    ? undefined
                    : { label: copy.retryRead, onClick: () => finish("retry") }
              }
              dismiss={waiting ? undefined : { label: copy.close, onClick: () => finish("close") }}
            >
              {waiting ? copy.trayWaiting : warning ? copy.offlineNotes : copy.readerFailure}
            </NoticeTray.Item>
          )}
        </NoticeTray>
        <Input
          fullWidth
          ref={field}
          aria-label={copy.note}
          value={draft}
          onChange={(event) => setDraft(event.currentTarget.value)}
        />
      </div>
      <Button
        size="sm"
        variant="ghost"
        disabled={!!pending}
        onClick={() => {
          setRemaining(entries);
          setShown(true);
          observe("action", "reset");
        }}
      >
        {copy.reset}
      </Button>
    </div>
  );
}
