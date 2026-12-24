import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  failureText,
  type LogRow,
  type MetricRow,
  type PluginComponentProps,
  type SpanRow,
  type TelemetrySnapshot,
  useTranslator,
} from "@flame/component-sdk";
import { Activity, ListX, Refresh } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  FilterBar,
  Icon,
  Notice,
  Panel,
  PanelHeader,
  SearchField,
  SegmentedControl,
  Tooltip,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { makeFormatters } from "./format";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";
import { Records, SIGNALS, type Signal } from "./signals";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

interface Read {
  snapshot?: TelemetrySnapshot;
  error?: { operation: "read" | "clear"; cause: unknown };
}

/** What a record says in words and IDs. The page shows its numbers in another form. */
function says({ attrs, ...record }: SpanRow | MetricRow | LogRow) {
  return [
    ...Object.values(record).filter((value) => typeof value === "string"),
    ...Object.entries(attrs).flat(),
  ]
    .join("\n")
    .toLocaleLowerCase();
}

function search(
  { spans, metrics, logs }: TelemetrySnapshot,
  query: string,
): TelemetrySnapshot {
  const matching = <Row extends SpanRow | MetricRow | LogRow>(rows: Row[]) =>
    query ? rows.filter((row) => says(row).includes(query)) : rows;
  return {
    spans: matching(spans),
    metrics: matching(metrics),
    logs: matching(logs),
  };
}

export function Diagnostics({ context, locale }: PluginComponentProps) {
  const { telemetry, signal: lifetime } = context;
  const t = useTranslator(CATALOGS, locale);
  const fmt = useMemo(() => makeFormatters(locale), [locale]);
  const [signal, setSignal] = useState<Signal>("spans");
  const [text, setText] = useState("");
  const [{ snapshot, error }, setRead] = useState<Read>({});
  const body = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const refresh = useCallback(() => {
    try {
      lifetime.throwIfAborted();
      setRead({ snapshot: telemetry.read() });
    } catch (cause) {
      setRead((previous) => ({
        ...previous,
        error: { operation: "read", cause },
      }));
    }
  }, [telemetry, lifetime]);
  useEffect(refresh, [refresh]);
  function clear() {
    try {
      lifetime.throwIfAborted();
      telemetry.clear();
      setText("");
      setRead({});
      refresh();
    } catch (cause) {
      setRead((previous) => ({
        ...previous,
        error: { operation: "clear", cause },
      }));
    }
  }
  const query = text.trim().toLocaleLowerCase();
  const found = useMemo(
    () => snapshot && search(snapshot, query),
    [snapshot, query],
  );
  return (
    <Panel
      bodyViewportRef={body}
      label={t("panel.title")}
      header={<PanelHeader title={t("panel.title")} />}
      controls={
        <>
          <FilterBar
            label={t("controls.label")}
            search={
              <SearchField value={text} onClear={() => setText("")}>
                <SearchField.Group>
                  <SearchField.SearchIcon />
                  <SearchField.Input
                    ref={input}
                    aria-label={t("search.label")}
                    placeholder={t("search.placeholder")}
                    onChange={(event) => setText(event.target.value)}
                  />
                  <SearchField.ClearButton
                    aria-label={t("common.clearSearch")}
                  />
                </SearchField.Group>
              </SearchField>
            }
            actions={
              <>
                <Tooltip.Button
                  aria-label={t("common.refresh")}
                  disabled={lifetime.aborted}
                  onClick={refresh}
                  variant="ghost"
                  isIconOnly
                  size="md"
                >
                  <Icon glyph={Refresh} size="md" />
                </Tooltip.Button>
                <Tooltip.Button
                  aria-label={t("clear")}
                  disabled={lifetime.aborted}
                  onClick={clear}
                  variant="ghost"
                  isIconOnly
                  size="md"
                >
                  <Icon glyph={ListX} size="md" />
                </Tooltip.Button>
              </>
            }
          >
            <SegmentedControl
              aria-label={t("signal.label")}
              value={signal}
              onValueChange={setSignal}
            >
              {SIGNALS.map((name) => (
                <SegmentedControl.Item key={name} value={name}>
                  {t(`signal.${name}`)}
                  {found && (
                    <span style={{ color: token.color.muted }}>
                      {"\u2002"}
                      {fmt.count(found[name].length)}
                    </span>
                  )}
                </SegmentedControl.Item>
              ))}
            </SegmentedControl>
          </FilterBar>
          {error && (
            <Notice
              status="danger"
              title={t(
                error.operation === "read" && snapshot
                  ? "common.outOfDate"
                  : `${error.operation}.failed`,
              )}
              action={
                error.operation === "read"
                  ? { label: t("common.retry"), onClick: refresh }
                  : undefined
              }
            >
              {failureText(error.cause)}
            </Notice>
          )}
        </>
      }
    >
      <p role="status" className="sr-only">
        {found &&
          SIGNALS.map(
            (name) => `${t(`signal.${name}`)} ${fmt.count(found[name].length)}`,
          ).join(", ")}
      </p>
      {snapshot && found && (
        <Records
          signal={signal}
          found={found}
          spans={snapshot.spans}
          empty={
            query ? (
              <EmptyState
                size="compact"
                title={t("search.empty")}
                action={
                  <Button
                    onClick={() => {
                      setText("");
                      input.current?.focus();
                    }}
                    variant="tertiary"
                    size="sm"
                  >
                    {t("common.clearSearch")}
                  </Button>
                }
              />
            ) : (
              <EmptyState icon={Activity} title={t("empty")} />
            )
          }
          t={t}
          fmt={fmt}
          locale={locale}
        />
      )}
    </Panel>
  );
}
