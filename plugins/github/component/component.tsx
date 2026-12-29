import { useLayoutEffect, useState } from "react";
import {
  useTranslator,
  type PluginComponentProps,
  type SessionSummaryInput,
} from "@flame/component-sdk";
import { GitPullRequest } from "@flame/icons/react";
import { EmptyState, Panel, PanelHeader } from "@flame/ui";
import { CheckoutReview } from "./checkoutReview";
import { ProjectReviews } from "./projectReviews";
import { addressText, parseAddress, type Address } from "./references";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export function GitHubTaskReview({
  context,
  input,
  locale,
}: PluginComponentProps<SessionSummaryInput>) {
  const t = useTranslator(CATALOGS, locale);
  return <CheckoutReview context={context} checkout={input?.checkout} t={t} />;
}

export function GitHubReviews({ context, locale }: PluginComponentProps) {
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
        <EmptyState icon={GitPullRequest} title={t("project.none")} />
      </Panel>
    );
  }
  return (
    <ProjectReviews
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
