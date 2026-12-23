import {
  useEffect,
  useEffectEvent,
  useState,
  useSyncExternalStore,
} from "react";
import {
  defineComponent,
  type WorkbenchContext,
  useTranslator,
} from "@flame/component-sdk";
import * as token from "@flame/ui/tokens.stylex";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { Refresh, Server } from "@flame/icons/react";
import {
  EmptyState,
  FilterBar,
  Metadata,
  PanelSection,
  RecordGroup,
  SearchField,
  Button,
  Tooltip,
  Icon,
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
const groupHeading = {
  margin: 0,
  paddingInline: token.space.s3,
  paddingBlockStart: token.space.s2,
  color: token.color.muted,
  fontSize: token.fontSize.uiSm,
  fontWeight: token.weight.semibold,
} as const;
const roleSection = {
  paddingInline: token.space.s3,
  marginBlock: token.layout.contentGap,
} as const;
export const Providers = defineComponent((source) => {
  const settings = new ProviderSettings(source);
  return function ProviderSettingsView({ context, locale }) {
    return (
      <ProvidersPane context={context} locale={locale} settings={settings} />
    );
  };
});

function ProvidersPane({
  context,
  locale,
  settings,
}: {
  context: WorkbenchContext;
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
    matches:
      provider.id.toLowerCase().includes(needle) ||
      providerDisplayName(provider.id).toLowerCase().includes(needle),
  }));
  const configured = rows.filter(({ provider }) => provider.configured);
  const available = rows.filter(
    ({ provider }) => provider.profile && !provider.configured,
  );
  const unavailable = rows.filter(({ provider }) => !provider.profile);
  const hasMatches = rows.some(({ matches }) => matches);
  const hasConfigured = configured.length > 0;
  const unset = providers !== undefined && !hasConfigured;
  const [onboarding, setOnboarding] = useState({ settings, cameUnset: false });
  if (onboarding.settings !== settings)
    setOnboarding({ settings, cameUnset: unset });
  else if (unset && !onboarding.cameUnset)
    setOnboarding({ settings, cameUnset: true });
  const renderProvider = ({ provider, matches }: (typeof rows)[number]) => (
    <div key={`provider:${provider.id}`} hidden={!matches}>
      <ProviderRow
        context={context}
        settings={settings}
        provider={provider}
        t={t}
      />
    </div>
  );
  const modelRoles = (
    <div key="roles" style={roleSection} hidden={Boolean(query)}>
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
  return (
    <div style={column}>
      <FilterBar
        label={t("title")}
        search={
          <SearchField value={filter} onClear={() => setFilter("")}>
            <SearchField.Group>
              <SearchField.SearchIcon />
              <SearchField.Input
                aria-label={t("providers.filter")}
                placeholder={t("providers.filter")}
                onChange={(event) => setFilter(event.currentTarget.value)}
              />
              <SearchField.ClearButton
                aria-label={t("providers.filter.clear")}
              />
            </SearchField.Group>
          </SearchField>
        }
        actions={
          <Tooltip>
            <Button
              aria-label={t("refresh")}
              onClick={() => setAttempt((value) => value + 1)}
              variant="ghost"
              isIconOnly
              isPending={state.providers.phase === "loading"}
              size="md"
            >
              <Icon glyph={Refresh} size="md" />
            </Button>
            <Tooltip.Content>{t("refresh")}</Tooltip.Content>
          </Tooltip>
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
        <Metadata role="status" className={hasMatches ? "sr-only" : undefined}>
          {!hasMatches && t("providers.filter.empty", { query })}
        </Metadata>
      ) : (
        <EmptyState
          icon={Server}
          title={t("providers.empty")}
          sub={t("providers.empty.sub")}
        />
      )}
      <RecordGroup variant="list">
        {/* Keep rows in one keyed list so configuring a provider preserves its open editor. */}
        {[
          <h2
            key="configured"
            style={groupHeading}
            hidden={!configured.some(({ matches }) => matches)}
          >
            {t("providers.configured")}
          </h2>,
          ...configured.map(renderProvider),
          hasConfigured && modelRoles,
          <h2
            key="available"
            style={groupHeading}
            hidden={!available.some(({ matches }) => matches)}
          >
            {t("providers.available")}
          </h2>,
          ...available.map(renderProvider),
          <h2
            key="unavailable"
            style={groupHeading}
            hidden={!unavailable.some(({ matches }) => matches)}
          >
            {t("providers.unavailable")}
          </h2>,
          ...unavailable.map(renderProvider),
          !hasConfigured && modelRoles,
        ]}
      </RecordGroup>
    </div>
  );
}
