import {
  useEffect,
  useEffectEvent,
  useState,
  useSyncExternalStore,
} from "react";
import {
  defineComponent,
  type ComponentContext,
  useTranslator,
} from "@flame/component-sdk";
import * as token from "@flame/ui/tokens.stylex";
import { Refresh, Server } from "@flame/icons/react";
import {
  EmptyState,
  FilterBar,
  IconButton,
  Metadata,
  PanelSection,
  RecordGroup,
  SearchField,
} from "@flame/ui";
import { ProviderSettings } from "./settings";
import { ProviderRow } from "./providerRow";
import { RoleSection } from "./roles";
import { ReadFailure } from "./feedback";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
const column = {
  display: "grid",
  minWidth: 0,
  gap: token.layout.fieldGap,
} as const;
export const Providers = defineComponent((source) => {
  const settings = new ProviderSettings(source);
  return function ProviderSettingsView({ context, locale }) {
    return <ProvidersPane context={context} locale={locale} settings={settings} />;
  };
});

function ProvidersPane({
  context,
  locale,
  settings,
}: {
  context: ComponentContext;
  locale: string;
  settings: ProviderSettings;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const t = useTranslator(CATALOGS, locale);
  const [attempt, setAttempt] = useState(0);
  const [filter, setFilter] = useState("");
  const observe = useEffectEvent(() => settings.observe(context));
  useEffect(() => observe(), [settings, context.signal, attempt]);
  const providers = state.providers.data;
  const query = filter.trim();
  const needle = query.toLowerCase();
  const rows = (providers ?? []).map((provider) => ({
    provider,
    matches: provider.id.toLowerCase().includes(needle),
  }));
  const hasMatches = rows.some(({ matches }) => matches);
  const unset =
    providers !== undefined &&
    !providers.some((provider) => provider.configured);
  const [onboarding, setOnboarding] = useState({ settings, cameUnset: false });
  if (onboarding.settings !== settings)
    setOnboarding({ settings, cameUnset: unset });
  else if (unset && !onboarding.cameUnset)
    setOnboarding({ settings, cameUnset: true });
  return (
    <div style={column}>
      <FilterBar
        label={t("title")}
        search={
          <SearchField
            aria-label={t("providers.filter")}
            placeholder={t("providers.filter")}
            value={filter}
            onChange={(event) => setFilter(event.currentTarget.value)}
            clearLabel={t("providers.filter.clear")}
            onClear={() => setFilter("")}
          />
        }
        actions={
          <IconButton
            icon={Refresh}
            aria-label={t("refresh")}
            pending={state.providers.phase === "loading"}
            onClick={() => setAttempt((value) => value + 1)}
          />
        }
      />
      {onboarding.settings === settings &&
        onboarding.cameUnset &&
        providers !== undefined &&
        !unset && <p role="status">{t("providers.setup.done")}</p>}
      {state.observationFailure !== undefined && (
        <ReadFailure
          error={state.observationFailure.error}
          t={t}
          retry={() => setAttempt((value) => value + 1)}
        />
      )}
      {state.providers.phase === "failed" && (
        <ReadFailure
          error={state.providers.error}
          retained={providers !== undefined}
          t={t}
          retry={() => settings.refreshRead(context, "providers")}
        />
      )}
      {providers === undefined ? (
        state.providers.phase === "loading" && (
          <p role="status">{t("reading")}</p>
        )
      ) : providers.length ? (
        <>
          <Metadata role="status" className={hasMatches ? "sr-only" : undefined}>
            {!hasMatches && t("providers.filter.empty", { query })}
          </Metadata>
          <RecordGroup variant="list" hidden={!hasMatches}>
            {rows.map(({ provider, matches }) => (
              <div key={provider.id} hidden={!matches}>
                <ProviderRow
                  context={context}
                  settings={settings}
                  provider={provider}
                  t={t}
                />
              </div>
            ))}
          </RecordGroup>
        </>
      ) : (
        <EmptyState
          icon={Server}
          title={t("providers.empty")}
          sub={t("providers.empty.sub")}
        />
      )}
      <PanelSection title={t("providers.roles.heading")}>
        <RecordGroup variant="list">
          <RoleSection
            kind="utility"
            context={context}
            settings={settings}
            t={t}
          />
          <RoleSection
            kind="embedding"
            context={context}
            settings={settings}
            t={t}
          />
        </RecordGroup>
      </PanelSection>
    </div>
  );
}
