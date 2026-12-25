import { useRef, useState, useSyncExternalStore } from "react";
import type { PendingComponentCommand } from "@flame/runtime-client";
import type { CommandLookup, InvocationTarget } from "@flame/runtime-client/wire";
import {
  Button,
  CodeBlock,
  Disclosure,
  handoffFocus,
  ListRow,
  Notice,
  PanelSection,
  RecordGroup,
  RecordHeading,
} from "@flame/ui";
import type { InstalledPackage, PackageOperations } from "@/features/plugins/adapters/packages";
import type { PluginCommandOutcome } from "@/features/plugins/adapters/pendingPluginCommands";
import { useLocale, useT, type Translate } from "@/lib/i18n/index";
import { localizedText } from "@/lib/i18n/localizedText";
import { failureText } from "@/lib/rpcErrors";
import { useCodeActionLabels } from "@/ui/index";
import { labelIn } from "./pluginPresentation";

type Operations = Pick<PackageOperations, "pendingCommands" | "signal">;

function originalPlugin(
  installations: readonly InstalledPackage[] | undefined,
  binding: InvocationTarget,
  locale: string,
  t: Translate,
) {
  const { contributionId, installationId, release: digest } = binding.source;
  const installation = installations?.find(({ id }) => id === installationId);
  const release = installation?.selected.digest === digest ? installation.release : undefined;
  const component = (["workspaceView", "settingsPane"] as const)
    .map((placement) =>
      release?.components.find(
        (entry) => entry.contributionId === contributionId && entry.placement === placement,
      ),
    )
    .find(Boolean);
  return {
    name: component
      ? localizedText(component.title, component.localizedTitles, locale)
      : release
        ? labelIn(locale, release.summary).name
        : t("plugins.commands.operation"),
    version: release?.summary.packageVersion,
    isGone: installations !== undefined && (!release || !installation?.enabled),
  };
}

const causeText = (error: unknown, t: Translate) =>
  failureText((error instanceof Error && error.cause) || error, t("common.failed"));

function OperationDetails({ details, output }: { details: unknown; output?: string }) {
  const t = useT();
  const labels = useCodeActionLabels();
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("common.technicalDetails")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <CodeBlock label={t("plugins.commands.details")} language="json" labels={labels}>
            {JSON.stringify(details, null, 2)}
          </CodeBlock>
          {output !== undefined && (
            <CodeBlock
              label={t("plugins.commands.result")}
              caption={t("plugins.commands.result")}
              language="json"
              labels={labels}
            >
              {output}
            </CodeBlock>
          )}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

function evidenceText(evidence: CommandLookup, t: Translate) {
  const { state, outcome, body } = evidence;
  if (state === "retired") return t("plugins.commands.retired");
  if (state === "expired" || body?.state === "expired") return t("plugins.commands.expired");
  if (state === "processing" || outcome === "pending") return t("plugins.commands.pending");
  if (state === "rejected" || outcome === "failed") return t("plugins.commands.failed");
  return t(outcome === "done" ? "plugins.commands.confirmed" : "plugins.commands.unknown");
}

function ComponentCommandRow({
  command,
  name,
  operations,
}: {
  command: PendingComponentCommand;
  name: string;
  operations: Operations;
}) {
  const t = useT();
  const [observation, setObservation] =
    useState<Awaited<ReturnType<PendingComponentCommand["check"]>>>();
  const [failure, setFailure] = useState<{ error: unknown }>();
  const [isChecking, setChecking] = useState(false);
  const { evidence, acknowledge } = observation ?? {};

  async function check() {
    setChecking(true);
    setFailure(undefined);
    try {
      setObservation(await operations.pendingCommands.check(command));
    } catch (error) {
      setFailure({ error });
    } finally {
      setChecking(false);
    }
  }

  function dismiss() {
    try {
      acknowledge!();
      operations.pendingCommands.refresh();
    } catch (error) {
      setFailure({ error });
    }
  }

  return (
    <ListRow tabIndex={-1}>
      <RecordHeading
        title={name}
        description={command.operation ?? command.method}
        actions={
          !acknowledge && (
            <Button
              variant="tertiary"
              size="sm"
              disabled={operations.signal.aborted}
              isPending={isChecking}
              onClick={() => void check()}
            >
              {t("common.checkResult")}
            </Button>
          )
        }
      />
      {evidence && (
        <Notice action={acknowledge && { label: t("common.close"), onClick: dismiss }}>
          {evidenceText(evidence, t)}
          {evidence.body?.state === "redacted" && ` ${t("plugins.commands.restricted")}`}
        </Notice>
      )}
      {failure && <Notice status="danger">{causeText(failure.error, t)}</Notice>}
      <OperationDetails details={{ ...command, evidence }} />
    </ListRow>
  );
}

const OUTCOME = {
  confirmed: "success",
  retired: "default",
  refused: "danger",
  unknown: "warning",
} as const satisfies Record<PluginCommandOutcome["type"], string>;

function PluginCommandRow({
  command: { idempotencyKey, binding },
  isPending,
  checking,
  outcome,
  operations,
  installations,
}: {
  command: { idempotencyKey: string; binding: InvocationTarget };
  isPending: boolean;
  /** What is being asked about it. */
  checking: "recover" | "retire" | undefined;
  outcome: PluginCommandOutcome | undefined;
  operations: Operations;
  installations: readonly InstalledPackage[] | undefined;
}) {
  const t = useT();
  const locale = useLocale();
  const row = useRef<HTMLDivElement>(null);
  const { pendingCommands } = operations;
  const { name, version, isGone } = originalPlugin(installations, binding, locale, t);
  const error = outcome && "error" in outcome ? causeText(outcome.error, t) : undefined;
  const button = (action: "recover" | "retire") => ({
    size: "sm" as const,
    disabled: checking !== undefined || operations.signal.aborted,
    isPending: checking === action,
    onClick: (event: { currentTarget: HTMLElement }) => {
      // The button goes with the answer.
      handoffFocus(event.currentTarget, row.current);
      void pendingCommands.observe(idempotencyKey, action);
    },
  });
  return (
    <ListRow ref={row} tabIndex={-1}>
      <RecordHeading
        title={name}
        description={isPending && isGone && t("plugins.commands.ownerUnavailable")}
        actions={
          isPending && (
            <>
              <Button variant="ghost" {...button("retire")}>
                {t("plugins.commands.retire")}
              </Button>
              <Button variant="tertiary" {...button("recover")}>
                {t("plugins.commands.recover")}
              </Button>
            </>
          )
        }
      />
      {outcome && (
        <Notice
          status={OUTCOME[outcome.type]}
          title={
            error &&
            t(
              outcome.action === "retire" && outcome.type === "unknown"
                ? "plugins.commands.notCanceled"
                : `plugins.commands.${outcome.type}`,
            )
          }
          action={{ label: t("common.close"), onClick: pendingCommands.dismiss }}
        >
          {error ?? t(`plugins.commands.${outcome.type}`)}
        </Notice>
      )}
      <OperationDetails
        details={{ idempotencyKey, ...binding, version }}
        output={outcome?.type === "confirmed" ? outcome.output : undefined}
      />
    </ListRow>
  );
}

function UnreadCommands({ error, retry }: { error: unknown; retry(): void }) {
  const t = useT();
  return (
    <Notice
      status="danger"
      title={t("plugins.commands.unread")}
      action={{ label: t("common.retry"), onClick: retry }}
    >
      {causeText(error, t)}
    </Notice>
  );
}

/** The commands of plugins that were sent without an answer. */
export function PendingCommands({
  operations,
  installations,
}: {
  operations: Operations;
  installations?: readonly InstalledPackage[];
}) {
  const t = useT();
  const locale = useLocale();
  const { pendingCommands } = operations;
  const snapshot = useSyncExternalStore(pendingCommands.subscribe, pendingCommands.snapshot);
  if (!snapshot) return null;
  const { read, components, observation } = snapshot;
  const rows =
    read.type === "ready" ? read.commands.map((command) => ({ command, isPending: true })) : [];
  const outcome = observation && observation.type !== "checking" ? observation : undefined;
  // Its answer is told where it was asked for. The command is gone a moment before.
  if (observation && !rows.some(({ command }) => command.idempotencyKey === observation.key))
    rows.push({
      command: { idempotencyKey: observation.key, binding: observation.binding },
      isPending: !outcome,
    });
  const own = components.type === "ready" ? components.commands : [];
  const isUnread = read.type === "failed" || components.type === "failed";
  if (!rows.length && !own.length && !isUnread) return null;

  const nameOf = (command: PendingComponentCommand) => {
    const { installationId, componentId } = command.component;
    const installation = installations?.find(({ id }) => id === installationId);
    return installation ? labelIn(locale, installation.selected).name : componentId;
  };

  return (
    <PanelSection
      title={t("plugins.commands.title")}
      description={rows.some(({ isPending }) => isPending) && t("plugins.commands.explanation")}
    >
      {read.type === "failed" && (
        <UnreadCommands error={read.error} retry={pendingCommands.refresh} />
      )}
      {components.type === "failed" && (
        <UnreadCommands error={components.error} retry={pendingCommands.refresh} />
      )}
      <RecordGroup variant="list">
        {own.map((command) => (
          <ComponentCommandRow
            key={JSON.stringify([command.namespace, command.idempotencyKey])}
            command={command}
            name={nameOf(command)}
            operations={operations}
          />
        ))}
        {rows.map(({ command, isPending }) => (
          <PluginCommandRow
            key={command.idempotencyKey}
            command={command}
            isPending={isPending}
            checking={
              observation?.type === "checking" && observation.key === command.idempotencyKey
                ? observation.action
                : undefined
            }
            outcome={outcome?.key === command.idempotencyKey ? outcome : undefined}
            operations={operations}
            installations={installations}
          />
        ))}
      </RecordGroup>
    </PanelSection>
  );
}
