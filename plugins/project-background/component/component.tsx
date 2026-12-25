import { useLayoutEffect, useState } from "react";
import {
  failureText,
  isErrorType,
  PageControls,
  SnapshotStatus,
  useTranslator,
  type PluginComponentProps,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { CirclePlay } from "@flame/icons/react";
import {
  Announcement,
  DialogPresence,
  EmptyState,
  Notice,
  Panel,
  PanelFeedback,
  PanelHeader,
  useFocusReturn,
} from "@flame/ui";
import { LimitsDialog, type Limits } from "./limitsDialog";
import { Policy } from "./policy";
import { Runs } from "./runs";
import { useBackground } from "./useBackground";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export function ProjectBackground({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const { views } = context;
  const [projectId, setProjectId] = useState<string>();
  useLayoutEffect(() => views?.subscribeTarget(setProjectId), [views]);
  return projectId ? (
    <Background
      key={projectId}
      context={context}
      projectId={projectId}
      locale={locale}
      t={t}
    />
  ) : (
    <Panel label={t("title")} header={<PanelHeader title={t("title")} />}>
      <EmptyState icon={CirclePlay} title={t("project.none")} />
    </Panel>
  );
}

function Background({
  context,
  projectId,
  locale,
  t,
}: {
  context: WorkbenchContext;
  projectId: string;
  locale: string;
  t: Translate;
}) {
  const state = useBackground(context, projectId);
  const { reading, background, sent, busy, unanswered, pages } = state;
  const [limits, setLimits] = useState<Limits>();
  const [said, setSaid] = useState("");
  const { openedFrom, finalFocus } = useFocusReturn();

  const refused = sent?.phase === "refused";
  const notice = unanswered ? (
    <Notice
      status="warning"
      title={t("common.commandUnknown")}
      action={{
        label: t("common.checkResult"),
        onClick: () => sent?.check?.(),
        isPending: sent?.phase === "checking",
      }}
    >
      {failureText(sent?.error, t)}
    </Notice>
  ) : (
    refused && (
      <Notice status="danger">
        {isErrorType(sent.error, "version_conflict")
          ? t(limits ? "limits.changed" : "changed")
          : failureText(sent.error, t)}
      </Notice>
    )
  );
  const runs = background?.recent.items;

  return (
    <Panel
      label={t("title")}
      header={<PanelHeader title={t("title")} />}
      view={background?.cursor}
    >
      <PanelFeedback>
        <Announcement>{said}</Announcement>
        <SnapshotStatus snapshot={reading} failed={t("read.failed")} t={t} />
        {!limits && notice}
      </PanelFeedback>
      {background && (
        <Policy
          background={background}
          busy={busy}
          onChange={(change) => {
            setSaid("");
            return state.change(background.policy, change);
          }}
          onChangeLimits={(opener) => {
            setSaid("");
            state.leave();
            openedFrom(opener);
            setLimits(background.policy);
          }}
          locale={locale}
          t={t}
        />
      )}
      {runs && runs.length > 0 && (
        <Runs context={context} runs={runs} locale={locale} t={t} />
      )}
      {runs?.length === 0 && (
        <EmptyState
          icon={CirclePlay}
          title={t("runs.empty")}
          sub={t("runs.emptyHint")}
        />
      )}
      <PageControls label={t("runs")} {...pages} t={t} />
      <DialogPresence>
        {limits && background && (
          <LimitsDialog
            limits={limits}
            feedback={notice}
            isPending={sent?.phase === "running"}
            disabled={busy}
            finalFocus={finalFocus}
            onSave={(entered) =>
              void state.change(background.policy, entered, () => {
                setLimits(undefined);
                setSaid(t("limits.saved"));
              })
            }
            onClose={() => {
              state.leave();
              setLimits(undefined);
            }}
            t={t}
          />
        )}
      </DialogPresence>
    </Panel>
  );
}
