import * as stylex from "@stylexjs/stylex";
import {
  useEffect,
  useEffectEvent,
  useId,
  useState,
  useSyncExternalStore,
  type CSSProperties,
} from "react";
import {
  defineComponent,
  type WorkbenchContext,
  useTranslator,
} from "@flame/component-sdk";
import * as token from "@flame/ui/tokens.stylex";
import { Plus, Refresh, Server } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  FilterBar,
  Icon,
  Metadata,
  PanelSection,
  PinnedList,
  RecordGroup,
  SearchField,
  Tooltip,
  vocab,
} from "@flame/ui";
import { MCPSettings } from "./settings";
import { ServerRow } from "./serverRow";
import { ServerForm } from "./serverForm";
import { JsonImport } from "./jsonImport";
import { ReadFailure, ReadStatus } from "./feedback";

import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";
const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
const serverList = {
  "--disclosure-row-padding": token.space.s1_5,
} as CSSProperties;
export const MCPServers = defineComponent((source) => {
  const settings = new MCPSettings(source);
  return function MCPSettingsView({ context, locale }) {
    return (
      <McpServersPane context={context} locale={locale} settings={settings} />
    );
  };
});
function McpServersPane({
  context,
  locale,
  settings,
}: {
  context: WorkbenchContext;
  locale: string;
  settings: MCPSettings;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const t = useTranslator(CATALOGS, locale);
  const [attempt, setAttempt] = useState(0);
  const observe = useEffectEvent(() => settings.observe(context));
  useEffect(() => observe(), [settings, context.signal, attempt]);
  const [adding, setAdding] = useState<HTMLElement | null>(null);
  const [filter, setFilter] = useState("");
  const [said, setSaid] = useState<string>();
  const panelId = useId();
  const servers = state.servers.data;
  const needle = filter.trim().toLowerCase();
  const rows = (servers ?? []).map((server) => ({
    server,
    matches: server.name.toLowerCase().includes(needle),
  }));
  const groups = [
    {
      title: "mcp.group.user",
      rows: rows.filter(({ server }) => server.origin === "user"),
    },
    {
      title: "mcp.group.plugin",
      rows: rows.filter(({ server }) => server.origin === "installation"),
    },
  ];
  const hasMatches = rows.some(({ matches }) => matches);
  return (
    <PinnedList
      controls={
        <FilterBar
          label={t("title")}
          search={
            <SearchField
              aria-label={t("mcp.filter")}
              clearLabel={t("mcp.filter.clear")}
              value={filter}
              onValueChange={setFilter}
            />
          }
          actions={
            <>
              <Button
                variant="primary"
                disabled={adding !== null}
                focusableWhenDisabled
                aria-expanded={adding !== null}
                aria-controls={panelId}
                onClick={(event) => setAdding(event.currentTarget)}
              >
                <Icon glyph={Plus} size="sm" />
                {t("mcp.add")}
              </Button>
              <JsonImport
                context={context}
                settings={settings}
                t={t}
                onImported={(count) => {
                  setFilter("");
                  setSaid(t("mcp.import.ok", { count }));
                }}
              />
              <Tooltip.Button
                aria-label={t("common.refresh")}
                onClick={() => setAttempt((value) => value + 1)}
                variant="ghost"
                isIconOnly
                isPending={state.servers.phase === "loading"}
              >
                <Icon glyph={Refresh} size="md" />
              </Tooltip.Button>
            </>
          }
        />
      }
    >
      <p role="status" {...stylex.props(vocab.spoken)}>
        {said}
      </p>
      {adding && (
        <div id={panelId}>
          <ServerForm
            context={context}
            settings={settings}
            t={t}
            returnFocus={adding}
            onDone={() => {
              setAdding(null);
              setFilter("");
            }}
            onCancel={() => setAdding(null)}
          />
        </div>
      )}
      {state.observationFailure && (
        <ReadFailure
          read={{ phase: "failed", error: state.observationFailure.error }}
          retry={() => setAttempt((n) => n + 1)}
          t={t}
        />
      )}
      <ReadStatus
        read={state.servers}
        retry={() => settings.readServers(context)}
        t={t}
      />
      {servers?.length === 0 && !adding && (
        <EmptyState icon={Server} title={t("mcp.empty")} />
      )}
      {rows.length > 0 && (
        <Metadata role="status" className={hasMatches ? "sr-only" : undefined}>
          {!hasMatches && t("mcp.filter.empty")}
        </Metadata>
      )}
      {groups.map(
        ({ title, rows: entries }) =>
          entries.length > 0 && (
            <div key={title} hidden={!entries.some(({ matches }) => matches)}>
              <PanelSection title={t(title)}>
                <RecordGroup
                  variant="list"
                  role="list"
                  aria-label={t(title)}
                  style={serverList}
                >
                  {entries.map(({ server, matches }) => (
                    <div key={server.id} role="listitem" hidden={!matches}>
                      <ServerRow
                        context={context}
                        settings={settings}
                        server={server}
                        t={t}
                      />
                    </div>
                  ))}
                </RecordGroup>
              </PanelSection>
            </div>
          ),
      )}
    </PinnedList>
  );
}
