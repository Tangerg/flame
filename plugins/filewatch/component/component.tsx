import * as stylex from "@stylexjs/stylex";
import { useRef } from "react";
import { useTranslator, type PluginComponentProps } from "@flame/component-sdk";
import { Eye } from "@flame/icons/react";
import {
  Button,
  DialogPresence,
  EmptyState,
  Notice,
  Panel,
  PanelHeader,
  vocab,
} from "@flame/ui";
import { RuleEditor } from "./editor";
import { History } from "./history";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { Rule, StopConfirmation } from "./rule";
import {
  currentDestination,
  useFileWatch,
  type Destination,
} from "./useFileWatch";

const catalogs = { en, zh, "zh-TW": zhTW, de, es, fr, ja, ko };

export function FileWatch({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const watch = useFileWatch(context, t);
  const { reading, task, problem, busy } = watch;
  const read = reading.value;
  const opener = useRef<HTMLElement>(null);
  const main = useRef<HTMLButtonElement>(null);
  // A rule that came or went took the button that opened the dialog with it.
  const finalFocus = () =>
    opener.current?.isConnected ? opener.current : (main.current ?? true);
  const here = currentDestination(context);
  const { settings, observations, session } = read ?? {};
  const trigger = settings?.trigger;

  function edit(from: HTMLElement) {
    if (!settings) return;
    // A rule whose Session is gone can only move to this one.
    const keepsOwn =
      trigger &&
      trigger.targetSessionId !== here?.targetSessionId &&
      (session !== null || !here);
    opener.current = from;
    watch.begin({
      kind: "edit",
      revision: settings.revision,
      rule: trigger,
      destinations: [...(keepsOwn ? [trigger] : []), ...(here ? [here] : [])],
    });
  }

  const destinationName = ({ targetSessionId }: Destination) =>
    !targetSessionId
      ? t("session.new")
      : targetSessionId === here?.targetSessionId
        ? t("session.current")
        : session || t("common.untitledSession");

  const feedback = watch.unanswered ? (
    <Notice
      status="warning"
      title={t("common.commandUnknown")}
      action={{
        label: t("common.checkResult"),
        onClick: () => void watch.check(),
        isPending: watch.checking,
      }}
    >
      {problem}
    </Notice>
  ) : (
    problem && <Notice status="danger">{problem}</Notice>
  );

  return (
    <Panel label={t("title")} header={<PanelHeader title={t("title")} />}>
      <p role="status" {...stylex.props(vocab.spoken)}>
        {watch.said}
      </p>
      {!read && !reading.error && <p role="status">{t("common.loading")}</p>}
      {reading.error && (
        <Notice
          status="danger"
          title={t(read ? "common.outOfDate" : "read.failed")}
          action={{
            label: t("common.retry"),
            onClick: reading.reload,
            isPending: reading.loading,
          }}
        >
          {reading.error}
        </Notice>
      )}
      {!task && feedback}
      {read &&
        (trigger ? (
          <Rule
            t={t}
            context={context}
            read={read}
            trigger={trigger}
            busy={busy}
            mainRef={main}
            onEdit={edit}
            onStop={(from) => {
              opener.current = from;
              watch.begin({
                kind: "stop",
                revision: read.settings.revision,
                title: trigger.title,
              });
            }}
            onRearm={() => watch.configure(read.settings.revision, trigger)}
          />
        ) : (
          <EmptyState
            icon={Eye}
            title={t("empty.title")}
            sub={t(here ? "empty.sub" : "empty.noSession")}
            action={
              here && (
                <Button
                  ref={main}
                  variant="primary"
                  disabled={busy}
                  focusableWhenDisabled
                  onClick={(event) => edit(event.currentTarget)}
                >
                  {t("follow")}
                </Button>
              )
            }
          />
        ))}
      {observations && observations.length > 0 && (
        <History
          t={t}
          locale={locale}
          context={context}
          operations={watch.operations}
          title={trigger?.title}
          observations={observations}
        />
      )}
      <DialogPresence>
        {task?.kind === "edit" && (
          <RuleEditor
            t={t}
            task={task}
            destinationName={destinationName}
            current={here?.targetSessionId}
            feedback={feedback}
            watch={watch}
            finalFocus={finalFocus}
          />
        )}
        {task?.kind === "stop" && (
          <StopConfirmation
            t={t}
            title={task.title}
            feedback={feedback}
            watch={watch}
            finalFocus={finalFocus}
            onConfirm={() => watch.configure(task.revision)}
          />
        )}
      </DialogPresence>
    </Panel>
  );
}
