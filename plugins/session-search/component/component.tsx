import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import {
  failureText,
  type PluginComponentProps,
  useContextState,
  useTranslator,
  watchRuntimeTopics,
} from "@flame/component-sdk";
import { Message } from "@flame/icons/react";
import type { Session } from "@flame/runtime-client";
import {
  Button,
  EmptyState,
  SearchOverlay,
  formatClock,
  formatDay,
  formatRelative,
} from "@flame/ui";
import { color, font, fontSize, leading, space } from "@flame/ui/tokens.stylex";
import { workspaceLabels } from "@flame/ui/workspace-labels";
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
    color: color.fgMuted,
    fontSize: fontSize.uiXs,
    overflow: "hidden",
    whiteSpace: "nowrap",
    textOverflow: "ellipsis",
    lineHeight: leading.snug,
  },
  stamp: {
    flexShrink: 0,
    color: color.fgMuted,
    fontSize: fontSize.uiXs,
    whiteSpace: "nowrap",
  },
  notice: {
    padding: space.s2,
    color: color.fgMuted,
  },
  noticeRow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s1_5,
  },
  noticeText: { margin: 0, minInlineSize: 0, flex: "1 1 13rem" },
  failureDetails: {
    marginBlock: space.s1,
    fontFamily: font.mono,
    fontSize: fontSize.uiXs,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
} satisfies Record<string, CSSProperties>;

interface Catalog {
  snapshot?: { sessions: readonly Session[]; readAt: number };
  failure?: { detail?: string; retrying?: boolean };
}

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
  const queryRef = useRef<HTMLInputElement>(null);
  const [openFailure, setOpenFailure] = useContextState<{ detail?: string }>(
    context,
  );
  const [catalog, setCatalog] = useContextState<Catalog>(context);
  const snapshot = catalog?.snapshot;
  const { rows, repeatedNames, workspaces } = useMemo(() => {
    const seenNames = new Set<string>();
    const repeatedNames = new Set<string>();
    const rows = (snapshot?.sessions ?? []).map((session) => {
      const title = session.title.trim() ? session.title : t("untitled");
      const path = session.workspace.ref.path;
      const nameKey = JSON.stringify([path, title]);
      if (seenNames.has(nameKey)) repeatedNames.add(nameKey);
      else seenNames.add(nameKey);
      return {
        id: session.id,
        title,
        path,
        nameKey,
        time: session.updatedAt || session.createdAt,
      };
    });
    return { rows, repeatedNames, workspaces: workspaceLabels(rows.map(({ path }) => path)) };
  }, [snapshot?.sessions, t]);
  const problem = openFailure
    ? { message: t("unavailable"), detail: openFailure.detail }
    : catalog?.failure
      ? {
          message: snapshot
            ? t("stale", {
                at: new Intl.DateTimeFormat(locale, {
                  dateStyle: "medium",
                  timeStyle: "short",
                }).format(snapshot.readAt),
              })
            : t("failed"),
          detail: catalog.failure.detail,
        }
      : undefined;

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
    const fail = (reason?: unknown) =>
      setCatalog((current) => ({
        snapshot: current?.snapshot,
        failure: { detail: failureText(reason, "") || undefined },
      }));
    const refresh = () => {
      previousRead?.abort();
      const read = new AbortController();
      previousRead = read;
      const reading = AbortSignal.any([watching, read.signal]);
      void track(() =>
        runtime.sessions.list(undefined, reading).autoPagingToArray(),
      ).then(
        (values) => {
          if (!reading.aborted)
            setCatalog({ snapshot: { sessions: values, readAt: Date.now() } });
        },
        (failure: unknown) => {
          if (!reading.aborted) fail(failure);
        },
      );
    };
    const observationEnded = (reason?: unknown) => {
      if (watching.aborted) return;
      previousRead?.abort();
      fail(reason);
    };
    void track(() =>
      watchRuntimeTopics(
        runtime,
        { topics: ["sessions.changed"] },
        watching,
        refresh,
      ),
    ).then(() => observationEnded(), observationEnded);
    return () => stop.abort();
  }, [open, attempt, runtime, setCatalog, signal, track]);

  const problemView = problem ? (
    <div style={styles.notice}>
      <div style={styles.noticeRow}>
        <p role={snapshot ? "status" : "alert"} style={styles.noticeText}>
          {problem.message}
        </p>
        <Button
          size="sm"
          pending={catalog?.failure?.retrying}
          onClick={() => {
            queryRef.current?.focus();
            setOpenFailure(undefined);
            setCatalog((current) =>
              current?.failure
                ? {
                    ...current,
                    failure: { ...current.failure, retrying: true },
                  }
                : current,
            );
            setAttempt((current) => current + 1);
          }}
        >
          {t("retry")}
        </Button>
      </div>
      {problem.detail && (
        <details>
          <summary>{t("details")}</summary>
          <p style={styles.failureDetails}>{problem.detail}</p>
        </details>
      )}
    </div>
  ) : null;

  return (
    <SearchOverlay
      open={open}
      onOpenChange={setOpen}
      captureFocusReturn={captureFocusReturn}
      label={t("label")}
      placeholder={t("placeholder")}
      queryRef={queryRef}
      empty={
        <EmptyState
          icon={Message}
          size="compact"
          title={t(catalog?.failure ? "emptyStale" : "empty")}
        />
      }
      notice={snapshot ? problemView : undefined}
      feedback={
        snapshot
          ? undefined
          : (problemView ?? <p role="status">{t("loading")}</p>)
      }
      options={(query) => {
        const terms = query
          .trim()
          .toLowerCase()
          .split(/\s+/u)
          .map((term) => ({ title: term, path: term.replaceAll("\\", "/") }));
        const matches = rows
          .flatMap((row) => {
            const title = row.title.toLowerCase();
            const path = row.path.replaceAll("\\", "/").toLowerCase();
            const titleMatch = terms.every((term) => title.includes(term.title));
            if (
              !titleMatch &&
              !terms.every((term) => title.includes(term.title) || path.includes(term.path))
            )
              return [];
            return [{ ...row, titleMatch }];
          })
          .sort(
            (first, next) =>
              Number(next.titleMatch) - Number(first.titleMatch) ||
              next.time.localeCompare(first.time),
          )
          .slice(0, 20);
        return matches.map(({ id, title, path, nameKey, time }) => {
          const day = formatDay(locale, time);
          const clock = formatClock(locale, time, "second");
          const exactTime = `${day} ${clock}`.trim();
          const showExactTime = repeatedNames.has(nameKey);
          return {
            key: id,
            onSelect: () => {
              if (!openSession) return;
              const unavailable = (failure?: unknown) => {
                if (signal.aborted) return;
                setOpenFailure({ detail: failureText(failure, "") || undefined });
                setOpen(true);
              };
              void openSession(id).then((outcome) => {
                if (outcome === "missing") unavailable();
              }, unavailable);
            },
            children: (
              <span style={styles.label}>
                <span style={styles.heading}>
                  <span style={styles.title}>{title}</span>
                  <time
                    dateTime={time}
                    title={showExactTime ? undefined : exactTime}
                    style={styles.stamp}
                  >
                    {showExactTime ? exactTime : formatRelative(locale, time)}
                  </time>
                </span>
                {path && (
                  <span dir="ltr" title={path} style={styles.workspace}>
                    {workspaces.get(path) ?? path}
                  </span>
                )}
              </span>
            ),
          };
        });
      }}
    />
  );
}
