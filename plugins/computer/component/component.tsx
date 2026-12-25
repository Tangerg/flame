import { useMemo, useState } from "react";
import {
  SnapshotStatus,
  type PluginComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import { Panel, PanelHeader } from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { ControlState } from "./control";
import { ControlDetails } from "./details";
import { History } from "./history";
import { ManualRun } from "./manual";
import { PermissionCard } from "./permission";
import { useCommand } from "./useCommand";
import { useComputer } from "./useComputer";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

function Console({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const { operations, control, history, pager } = useComputer(context);
  const view = { context, operations, locale, t };
  const [code, setCode] = useState("");
  const snapshot = control.value;
  const session = snapshot?.session;
  const opening = useCommand(view, METHODS.open, snapshot);
  const closing = useCommand(view, METHODS.close, snapshot);
  return (
    <Panel
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
    >
      <SnapshotStatus snapshot={control} failed={t("read.failed")} t={t} />
      {snapshot && (
        <>
          <ControlState
            snapshot={snapshot}
            lost={control.lost ?? false}
            opening={opening}
            closing={closing}
            onOpen={(leaseSeconds) => opening.send({ leaseSeconds })}
            onClose={({ id }) => closing.send({ sessionId: id })}
            view={view}
          >
            {session?.approval && (
              <PermissionCard
                key={session.approval.id}
                approval={session.approval}
                control={snapshot}
                view={view}
              />
            )}
          </ControlState>
          {session?.surfaceDigest && (
            <ManualRun
              key={session.id}
              session={session}
              control={snapshot}
              code={code}
              onCodeChange={setCode}
              view={view}
            />
          )}
          <History
            history={history}
            pager={pager}
            session={session}
            view={view}
          />
          <ControlDetails snapshot={snapshot} view={view} />
        </>
      )}
    </Panel>
  );
}

export function Computer({ context, locale }: PluginComponentProps) {
  const instance = useMemo(() => crypto.randomUUID(), [context.signal]);
  return <Console key={instance} context={context} locale={locale} />;
}
