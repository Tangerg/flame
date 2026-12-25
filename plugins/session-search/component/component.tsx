import { useEffect, useMemo, useState, type CSSProperties } from "react";
import {
  failureText,
  type PluginComponentProps,
  SnapshotStatus,
  useRuntimeSnapshot,
  useTranslator,
} from "@flame/component-sdk";
import { Message } from "@flame/icons/react";
import {
  ContentVisibility,
  EmptyState,
  formatMoment,
  formatRelative,
  Notice,
  SearchOverlay,
} from "@flame/ui";
import { color, fontSize, leading, space } from "@flame/ui/tokens.stylex";
import { sessionSearchCatalog } from "./catalog";
import { en } from "./locales/en";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { en, de, es, fr, ja, ko, zh, "zh-TW": zhTW };
const styles = {
  label: {
    minWidth: 0,
    flex: 1,
    display: "grid",
    gap: space.s0_5,
  },
  heading: {
    display: "flex",
    alignItems: "baseline",
    gap: space.s3,
    minWidth: 0,
  },
  title: {
    minWidth: 0,
    flex: 1,
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    lineHeight: leading.body,
  },
  workspace: {
    minWidth: 0,
    color: color.muted,
    fontSize: fontSize.uiXs,
    overflow: "hidden",
    whiteSpace: "nowrap",
    textOverflow: "ellipsis",
    lineHeight: leading.snug,
  },
  stamp: {
    flexShrink: 0,
    color: color.muted,
    fontSize: fontSize.uiXs,
    whiteSpace: "nowrap",
  },
} satisfies Record<string, CSSProperties>;

/** An opening of the search, which comes back with the session it could not open. */
interface Search {
  readonly unopened?: { readonly title: string; readonly reason: string };
}

export function SessionSearch({ context, locale }: PluginComponentProps) {
  const { registerCommand } = context;
  const t = useTranslator(catalogs, locale);
  const [search, setSearch] = useState<Search>();

  useEffect(
    () =>
      registerCommand({
        id: "find",
        label: t("command"),
        run: () => setSearch((current) => (current ? undefined : {})),
      }),
    [registerCommand, t],
  );

  return (
    <ContentVisibility visible={search !== undefined}>
      <Sessions
        context={context}
        locale={locale}
        search={search}
        onSearch={setSearch}
      />
    </ContentVisibility>
  );
}

function Sessions({
  context,
  locale,
  search,
  onSearch,
}: Pick<PluginComponentProps, "context" | "locale"> & {
  search: Search | undefined;
  onSearch(search: Search | undefined): void;
}) {
  const { runtime, signal, openSession, captureFocusReturn } = context;
  const t = useTranslator(catalogs, locale);
  const read = useRuntimeSnapshot(
    context,
    [{ name: "sessions" }],
    async (reading) => {
      const [cards, workspaces] = await Promise.all([
        runtime.sessions.list(undefined, reading).autoPagingToArray(),
        runtime.workspaces.list(undefined, reading).autoPagingToArray(),
      ]);
      return { cards, workspaces };
    },
  );
  const sessions = useMemo(
    () =>
      read.value &&
      sessionSearchCatalog(
        read.value.cards,
        read.value.workspaces,
        t("common.untitledSession"),
      ),
    [read.value, t],
  );
  const status = <SnapshotStatus snapshot={read} failed={t("failed")} t={t} />;
  const open = async (id: string, title: string) => {
    const refuse = (reason: string) => {
      if (!signal.aborted) onSearch({ unopened: { title, reason } });
    };
    try {
      if ((await openSession?.(id)) === "missing")
        refuse(t("common.sessionMissing"));
    } catch (error) {
      refuse(failureText(error, t));
    }
  };

  return (
    <SearchOverlay
      open={search !== undefined}
      onOpenChange={(next) => onSearch(next ? {} : undefined)}
      captureFocusReturn={captureFocusReturn}
      label={t("label")}
      placeholder={t("placeholder")}
      empty={<EmptyState icon={Message} size="compact" title={t("empty")} />}
      notice={
        <>
          {search?.unopened && (
            <Notice
              status="danger"
              title={t("unopened", { title: search.unopened.title })}
            >
              {search.unopened.reason}
            </Notice>
          )}
          {sessions && status}
        </>
      }
      feedback={sessions ? undefined : status}
      options={(query) =>
        (sessions?.matches(query) ?? []).map(
          ({ id, title, path, time, workspace, repeatedTitle }) => {
            const exactTime = formatMoment(locale, time, "second");
            return {
              key: id,
              onSelect: () => void open(id, title),
              children: (
                <span style={styles.label}>
                  <span style={styles.heading}>
                    <span style={styles.title}>{title}</span>
                    <time
                      dateTime={time}
                      title={repeatedTitle ? undefined : exactTime}
                      style={styles.stamp}
                    >
                      {repeatedTitle ? exactTime : formatRelative(locale, time)}
                    </time>
                  </span>
                  {path && (
                    <span dir="ltr" title={path} style={styles.workspace}>
                      {workspace}
                    </span>
                  )}
                </span>
              ),
            };
          },
        )
      }
    />
  );
}
