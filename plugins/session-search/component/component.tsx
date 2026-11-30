import { useEffect, useState, type CSSProperties } from "react";
import {
  failureText,
  type PluginComponentProps,
  useContextState,
  useTranslator,
  watchRuntimeTopics,
} from "@flame/component-sdk";
import { Message } from "@flame/icons/react";
import type { Session } from "@flame/runtime-client";
import { Button, EmptyState, SearchOverlay, formatRelative } from "@flame/ui";
import { color, font, fontSize, leading, space } from "@flame/ui/tokens.stylex";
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
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    lineHeight: leading.body,
  },
  path: {
    display: "block",
    marginBlockStart: space.s0_5,
    color: color.fgMuted,
    fontFamily: font.mono,
    fontSize: fontSize.uiXs,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    lineHeight: leading.snug,
  },
  stamp: { flexShrink: 0, color: color.fgFaint, fontSize: fontSize.uiSm },
} satisfies Record<string, CSSProperties>;

type Catalog = { sessions: readonly Session[] } | { error: unknown };

export function SessionSearch({ context, locale }: PluginComponentProps) {
  const {
    runtime,
    signal,
    track,
    registerCommand,
    openSession,
    captureFocusReturn,
  } = context;
  const t = useTranslator(catalogs, locale);
  const [open, setOpen] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [openFailure, setOpenFailure] = useContextState<string>(context);
  const [catalog, setCatalog] = useContextState<Catalog>(context);
  const sessions =
    catalog && "sessions" in catalog ? catalog.sessions : undefined;
  const problem =
    openFailure ??
    (catalog && "error" in catalog
      ? failureText(catalog.error, t("failed"))
      : undefined);

  useEffect(
    () =>
      registerCommand({
        id: "find",
        label: t("command"),
        combo: "Mod+K",
        intent: "searchSessions",
        run: () => setOpen((visible) => !visible),
      }),
    [registerCommand, t],
  );

  useEffect(() => {
    if (!open) return;
    const stop = new AbortController();
    const watching = AbortSignal.any([signal, stop.signal]);
    let previousRead: AbortController | undefined;
    const refresh = () => {
      previousRead?.abort();
      const read = new AbortController();
      previousRead = read;
      const reading = AbortSignal.any([watching, read.signal]);
      void track(() =>
        runtime.sessions.list(undefined, reading).autoPagingToArray(),
      ).then(
        (values) => {
          if (!reading.aborted) setCatalog({ sessions: values });
        },
        (failure: unknown) => {
          if (!reading.aborted) setCatalog({ error: failure });
        },
      );
    };
    void track(() =>
      watchRuntimeTopics(
        runtime,
        { topics: ["sessions.changed"] },
        watching,
        refresh,
      ),
    ).catch((failure: unknown) => {
      if (!watching.aborted) setCatalog({ error: failure });
    });
    return () => stop.abort();
  }, [open, attempt, runtime, setCatalog, signal, track]);

  return (
    <SearchOverlay
      open={open}
      onOpenChange={setOpen}
      captureFocusReturn={captureFocusReturn}
      label={t("label")}
      placeholder={t("placeholder")}
      empty={<EmptyState icon={Message} size="compact" title={t("empty")} />}
      feedback={
        problem !== undefined ? (
          <div role="alert">
            <p>{problem}</p>
            <Button
              onClick={() => {
                setOpenFailure(undefined);
                setCatalog(undefined);
                setAttempt((current) => current + 1);
              }}
            >
              {t("retry")}
            </Button>
          </div>
        ) : sessions ? undefined : (
          <p role="status">{t("loading")}</p>
        )
      }
      options={(query) => {
        const needle = query.trim().toLowerCase();
        const matches = (sessions ?? [])
          .filter((session) => session.title.toLowerCase().includes(needle))
          .map((session) => ({
            id: session.id,
            title: session.title.trim() ? session.title : t("untitled"),
            path: session.workspace.ref.path,
            time: session.updatedAt || session.createdAt,
          }))
          .sort((first, next) => next.time.localeCompare(first.time))
          .slice(0, 20);
        return matches.map(({ id, title, path, time }) => ({
          key: id,
          onSelect: () => {
            if (!openSession) return;
            const unavailable = (failure: string) => {
              if (signal.aborted) return;
              setOpenFailure(failure);
              setOpen(true);
            };
            void openSession(id).then(
              (outcome) => {
                if (outcome === "missing") unavailable(t("unavailable"));
              },
              (failure: unknown) =>
                unavailable(failureText(failure, t("unavailable"))),
            );
          },
          children: (
            <>
              <span style={styles.label}>
                {title}
                {path &&
                  matches.some(
                    (other) =>
                      other.title === title &&
                      other.path &&
                      other.path !== path,
                  ) && (
                    <span dir="ltr" style={styles.path}>
                      {path}
                    </span>
                  )}
              </span>
              <span style={styles.stamp}>{formatRelative(locale, time)}</span>
            </>
          ),
        }));
      }}
    />
  );
}
