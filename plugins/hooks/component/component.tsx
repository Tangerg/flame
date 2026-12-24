import { useCallback, useEffect, useRef, useState } from "react";
import {
  failureText,
  mutationSettlementIsUnknown,
  type PluginComponentProps,
  type Translate,
  useTranslator,
  observeRuntimeSnapshot,
} from "@flame/component-sdk";
import { type MutationPromise } from "@flame/runtime-client";
import {
  type Hook,
  type HookScope,
  type Hooks as HookCatalog,
} from "@flame/runtime-client/wire";
import { Refresh } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  ListRow,
  Notice,
  PanelSection,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  Switch,
  Tooltip,
  Icon,
} from "@flame/ui";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
type Read = {
  loading: boolean;
  accepted?: { result: HookCatalog; workspaceId: string };
  error?: string;
};
// One trust command at a time; an unknown settlement keeps its original
// command until a check through the same idempotency key settles it.
type Command = {
  original: MutationPromise<HookCatalog>;
  running: boolean;
  unknown?: string;
};
const literal = { whiteSpace: "pre-wrap", overflowWrap: "anywhere" } as const;

export function Hooks({ context, locale }: PluginComponentProps) {
  const { runtime, track, signal: componentSignal, sessionId } = context;
  const capturedId = context.workspace?.workspaceId;
  const t = useTranslator(CATALOGS, locale);
  const [read, setRead] = useState<Read>({ loading: true });
  const reading = useRef<AbortController>(undefined);
  const [observationError, setObservationError] = useState<string>();
  const [attempt, setAttempt] = useState(0);
  const [command, setCommand] = useState<Command>();
  const [commandError, setCommandError] = useState<string>();
  const refresh = useCallback(
    async (workspaceId: string) => {
      if (componentSignal.aborted) return;
      reading.current?.abort();
      const controller = new AbortController();
      reading.current = controller;
      const signal = AbortSignal.any([controller.signal, componentSignal]);
      setRead((previous) => ({ ...previous, loading: true, error: undefined }));
      try {
        const result = await track(() =>
          runtime.hooks.list({ workspaceId }, signal),
        );
        if (!signal.aborted)
          setRead({ loading: false, accepted: { result, workspaceId } });
      } catch (error) {
        if (!signal.aborted)
          setRead((previous) => ({
            ...previous,
            loading: false,
            error: failureText(error),
          }));
      }
    },
    [runtime, track, componentSignal],
  );
  useEffect(() => {
    if (sessionId && !capturedId) return;
    const controller = new AbortController();
    const signal = AbortSignal.any([componentSignal, controller.signal]);
    setObservationError(undefined);
    void track(
      async () =>
        capturedId ??
        (await runtime.workspaces.resolve({ kind: "default" }, signal)).id,
    ).then(
      (id) => {
        if (signal.aborted) return;
        observeRuntimeSnapshot(
          { runtime, track, signal },
          {
            topics: [{ name: "hooks", workspaceId: id }],
          },
          () => void refresh(id),
          (error) => setObservationError(failureText(error)),
        );
      },
      (error) => {
        if (!signal.aborted)
          setRead((previous) => ({
            ...previous,
            loading: false,
            error: failureText(error),
          }));
      },
    );
    return () => {
      controller.abort();
      reading.current?.abort();
    };
  }, [
    runtime,
    track,
    componentSignal,
    capturedId,
    sessionId,
    attempt,
    refresh,
  ]);

  function retry() {
    if (observationError || !read.accepted) setAttempt((value) => value + 1);
    else void refresh(read.accepted.workspaceId);
  }

  async function observe(command: Command, settlement: Promise<HookCatalog>) {
    setCommand(command);
    try {
      await settlement;
      if (context.signal.aborted) return;
      setCommand(undefined);
      if (read.accepted) await refresh(read.accepted.workspaceId);
    } catch (error) {
      if (context.signal.aborted) return;
      if (mutationSettlementIsUnknown(error))
        setCommand({
          original: command.original,
          running: false,
          unknown: failureText(error),
        });
      else {
        setCommand(undefined);
        setCommandError(failureText(error));
      }
    }
  }
  function trust(trusted: boolean) {
    const accepted = read.accepted;
    if (!accepted?.result.root || command || context.signal.aborted) return;
    setCommandError(undefined);
    try {
      const original = context.track(() =>
        context.runtime.hooks.setTrust({
          workspaceId: accepted.workspaceId,
          version: accepted.result.version,
          trusted,
        }),
      );
      void observe({ original, running: true }, original);
    } catch (error) {
      setCommandError(failureText(error));
    }
  }
  function check(command: Command) {
    void observe(
      { ...command, running: true },
      context.track(() => command.original.retry({ signal: context.signal })),
    );
  }
  const snapshot = read.accepted?.result;
  const readError = read.error ?? observationError;
  return (
    <>
      {read.loading && !snapshot && <p role="status">{t("common.loading")}</p>}
      {readError && (
        <Notice
          status="danger"
          title={t(snapshot ? "common.outOfDate" : "read.failed")}
          action={{ label: t("common.retry"), onClick: retry }}
        >
          {readError}
        </Notice>
      )}
      {commandError && (
        <Notice status="danger" title={t("error.trust")}>
          {commandError}
        </Notice>
      )}
      {command?.unknown && (
        <Notice
          status="warning"
          title={t("common.commandUnknown")}
          action={{
            label: t("common.checkResult"),
            onClick: () => check(command),
            isPending: command.running,
          }}
        >
          {command.unknown}
        </Notice>
      )}
      {snapshot &&
        (snapshot.items.length ? (
          sourceGroups(snapshot.items).map((group, index, groups) => (
            <PanelSection
              key={`${index}:${group.source}`}
              title={t(`scope.${group.scope}`)}
              description={<code style={literal}>{group.source}</code>}
              actions={
                index === 0 && (
                  <Tooltip.Button
                    aria-label={t("common.refresh")}
                    onClick={retry}
                    variant="ghost"
                    isIconOnly
                    isPending={read.loading}
                  >
                    <Icon glyph={Refresh} size="md" />
                  </Tooltip.Button>
                )
              }
            >
              <RecordGroup
                variant="list"
                aria-busy={
                  group.scope === "repository" ? command?.running : undefined
                }
              >
                {snapshot.root &&
                  groups.findIndex(({ scope }) => scope === "repository") ===
                    index && (
                    <ListRow data-focus-unit="">
                      <RecordHeading
                        title={t("trust")}
                        description={t("trust.sub")}
                        actions={
                          <Switch
                            checked={snapshot.trusted}
                            disabled={Boolean(command) || read.loading}
                            onCheckedChange={trust}
                          >
                            <Switch.Content aria-label={t("trust.aria")}>
                              <Switch.Control>
                                <Switch.Thumb />
                              </Switch.Control>
                            </Switch.Content>
                          </Switch>
                        }
                      />
                    </ListRow>
                  )}
                {group.hooks.map((value) => (
                  <HookRow key={value.id} value={value} t={t} />
                ))}
              </RecordGroup>
            </PanelSection>
          ))
        ) : (
          <EmptyState
            title={t("empty")}
            sub={t("empty.sub")}
            action={
              <Button
                onClick={retry}
                variant="tertiary"
                isPending={read.loading}
              >
                {t("common.refresh")}
              </Button>
            }
          />
        ))}
    </>
  );
}

// Runtime lists rules in their captured order, so consecutive rules share a file.
function sourceGroups(hooks: readonly Hook[]) {
  const groups: { source: string; scope: HookScope; hooks: Hook[] }[] = [];
  for (const hook of hooks) {
    const last = groups.at(-1);
    if (last?.source === hook.source) last.hooks.push(hook);
    else groups.push({ source: hook.source, scope: hook.scope, hooks: [hook] });
  }
  return groups;
}

function HookRow({ value, t }: { value: Hook; t: Translate }) {
  return (
    <ListRow>
      <RecordHeading
        title={value.event}
        status={
          <>
            {value.matcher && (
              <RecordMeta>
                <code title={t("matcher")} style={literal}>
                  {value.matcher}
                </code>
              </RecordMeta>
            )}
            {value.inject !== undefined && (
              <RecordMeta>{t("kind.inject")}</RecordMeta>
            )}
            {value.failurePolicy === "required" && (
              <RecordMeta>{t("failure.required")}</RecordMeta>
            )}
          </>
        }
        description={
          <code style={literal}>{value.command || value.inject}</code>
        }
      />
    </ListRow>
  );
}
