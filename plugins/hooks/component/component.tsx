import { useRef } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  codeLabels,
  failureText,
  isErrorType,
  mutationSettlementIsUnknown,
  type PluginComponentProps,
  ResultCheck,
  SnapshotStatus,
  type Translate,
  useContextState,
  useRuntimeSnapshot,
  useTranslator,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { MutationPromise } from "@flame/runtime-client";
import type { Hook, Hooks as Rules } from "@flame/runtime-client/wire";
import {
  CodeBlock,
  ListRow,
  Notice,
  PanelSection,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  Switch,
  vocab,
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

export function Hooks({ context, locale }: PluginComponentProps) {
  const { runtime, workspace, sessionId } = context;
  const t = useTranslator(CATALOGS, locale);
  const captured = workspace?.workspaceId;
  const byDefault = useRuntimeSnapshot(
    context,
    [],
    async (signal) =>
      // A session without its folder yet is about to get one.
      captured || sessionId
        ? undefined
        : (await runtime.workspaces.resolve({ kind: "default" }, signal)).id,
    captured,
  );
  const workspaceId = captured ?? byDefault.value;
  return workspaceId ? (
    <FolderHooks
      key={workspaceId}
      context={context}
      workspaceId={workspaceId}
      t={t}
    />
  ) : (
    <SnapshotStatus snapshot={byDefault} failed={t("read.failed")} t={t} />
  );
}

function FolderHooks({
  context,
  workspaceId,
  t,
}: {
  context: WorkbenchContext;
  workspaceId: string;
  t: Translate;
}) {
  const { runtime } = context;
  const reading = useRuntimeSnapshot(
    context,
    [{ name: "hooks", workspaceId }],
    (signal) => runtime.hooks.list({ workspaceId }, signal),
  );
  const trust = useTrust(context, workspaceId, reading);
  const toggle = useRef<HTMLElement>(null);
  const rules = reading.value;
  const files = rules && Map.groupBy(rules.items, ({ source }) => source);
  const reviewed = rules?.items.find(({ scope }) => scope === "repository");
  const { unsettled } = trust;
  const feedback =
    unsettled &&
    (unsettled.phase === "refused" ? (
      <Notice status="danger">
        {isErrorType(unsettled.error, "workspace_changed")
          ? t("trust.changed")
          : failureText(unsettled.error, t)}
      </Notice>
    ) : (
      <ResultCheck
        t={t}
        error={unsettled.error}
        checking={unsettled.phase === "checking"}
        finalFocus={toggle}
        title={reviewed ? undefined : t("trust")}
        check={() => trust.check(unsettled)}
      />
    ));
  return (
    <>
      <SnapshotStatus snapshot={reading} failed={t("read.failed")} t={t} />
      {!reviewed && feedback}
      {files?.size === 0 && (
        <PanelSection title={t("empty")} description={t("empty.sub")}>
          <CodeBlock
            label={t("example")}
            language="json"
            labels={codeLabels(t)}
          >
            {EXAMPLE}
          </CodeBlock>
        </PanelSection>
      )}
      {files &&
        Array.from(files, ([source, hooks]) => (
          <PanelSection
            key={source}
            title={t(`scope.${hooks[0]!.scope}`)}
            description={
              <span data-copyable="" {...stylex.props(vocab.mono)}>
                {source}
              </span>
            }
          >
            <RecordGroup variant="list">
              {rules && source === reviewed?.source && (
                <ListRow tabIndex={-1}>
                  <RecordHeading
                    title={t("trust")}
                    description={t("trust.sub")}
                    actions={
                      <Switch
                        ref={toggle}
                        aria-label={t("trust")}
                        checked={rules.trusted}
                        disabled={unsettled && unsettled.phase !== "refused"}
                        onCheckedChange={(trusted) =>
                          trust.change(rules.version, trusted)
                        }
                      />
                    }
                  />
                  {feedback}
                </ListRow>
              )}
              {hooks.map((hook) => (
                <HookRow key={hook.id} hook={hook} t={t} />
              ))}
            </RecordGroup>
          </PanelSection>
        ))}
    </>
  );
}

interface Unsettled {
  version: Rules["version"];
  phase: "refused" | "unanswered" | "checking";
  error: unknown;
  answer: MutationPromise<Rules>;
}

function useTrust(
  context: WorkbenchContext,
  workspaceId: string,
  reading: ReturnType<typeof useRuntimeSnapshot<Rules>>,
) {
  const [unsettled, setUnsettled] = useContextState<Unsettled>(context);

  async function settle(
    version: Rules["version"],
    answer: MutationPromise<Rules>,
    reply = answer,
  ) {
    try {
      const saved = await reply;
      if (context.signal.aborted) return;
      reading.adopt((current) =>
        current?.version === version ? saved : current,
      );
      setUnsettled(undefined);
    } catch (error) {
      if (context.signal.aborted) return;
      const phase = mutationSettlementIsUnknown(error)
        ? "unanswered"
        : "refused";
      setUnsettled({ phase, version, error, answer });
      if (isErrorType(error, "workspace_changed")) reading.reload();
    }
  }
  return {
    unsettled,
    change(version: Rules["version"], trusted: boolean) {
      setUnsettled(undefined);
      return settle(
        version,
        context.track(() =>
          context.runtime.hooks.setTrust({ workspaceId, version, trusted }),
        ),
      );
    },
    check(pending: Unsettled) {
      const { answer, version } = pending;
      setUnsettled({ ...pending, phase: "checking" });
      void settle(
        version,
        answer,
        context.track(() => answer.retry({ signal: context.signal })),
      );
    },
  };
}

const EXAMPLE = `{
  "hooks": [
    {
      "event": "SessionStart",
      "inject": "Read DEVELOPMENT.md before changing code."
    },
    {
      "event": "PostToolUse",
      "matcher": "edit",
      "command": "npx prettier --write . >&2"
    }
  ]
}`;

function HookRow({
  hook: { event, matcher, command, inject, failurePolicy },
  t,
}: {
  hook: Hook;
  t: Translate;
}) {
  return (
    <ListRow>
      <RecordHeading
        title={
          matcher
            ? t(`event.${event}.matched`, { tool: matcher })
            : t(`event.${event}`)
        }
        status={
          (inject || failurePolicy === "required") && (
            <RecordMeta>{t(inject ? "inject" : "required")}</RecordMeta>
          )
        }
        description={
          <span
            data-copyable=""
            {...stylex.props(vocab.wrapText, Boolean(command) && vocab.mono)}
          >
            {command || inject}
          </span>
        }
      />
    </ListRow>
  );
}
