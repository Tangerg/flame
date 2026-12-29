import { useLayoutEffect, useState } from "react";
import { useTranslator, type PluginComponentProps } from "@flame/component-sdk";
import { Library } from "@flame/icons/react";
import { EmptyState, Panel, PanelHeader } from "@flame/ui";
import { addressText, parseAddress, type Address } from "./address";
import { Research } from "./research";
import { WorkspaceInbox } from "./workInbox";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export function WorkInbox({ context, locale }: PluginComponentProps) {
  return (
    <WorkspaceInbox
      context={context}
      locale={locale}
      t={useTranslator(CATALOGS, locale)}
    />
  );
}

export function ProjectResearch({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const { views } = context;
  const [address, setAddress] = useState<Address>();
  // Known before the first paint, so a link does not pass through the list.
  useLayoutEffect(
    () => views?.subscribeTarget((target) => setAddress(parseAddress(target))),
    [views],
  );
  if (!address?.projectId) {
    return (
      <Panel label={t("title")} header={<PanelHeader title={t("title")} />}>
        <EmptyState icon={Library} title={t("project.none")} />
      </Panel>
    );
  }
  return (
    <Research
      key={address.projectId}
      context={context}
      address={address}
      onAddress={(next) => {
        setAddress(next);
        views?.replaceTarget?.(addressText(next));
      }}
      locale={locale}
      t={t}
    />
  );
}
