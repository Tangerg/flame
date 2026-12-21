import type { InstalledPackage } from "@/features/plugins/adapters/packages";
import { useRef, useState, useSyncExternalStore } from "react";
import {
  Button,
  CodeBlock,
  Disclosure,
  handoffFocus,
  ListRow,
  Metadata,
  PanelSection,
  RecordBody,
  RecordGroup,
  Toolbar,
} from "@flame/ui";
import type { PendingComponentCommand } from "@flame/runtime-client";
import type { CommandLookup, InvocationTarget } from "@flame/runtime-client/wire";
import { useLocale, useT, type Translate } from "@/lib/i18n/index";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import { useCodeActionLabels } from "@/ui/index";
import { failureText } from "@/lib/rpcErrors";
import { type PackageOperations } from "@/features/plugins/adapters/packages";
import { type PluginCommandOutcome } from "@/features/plugins/adapters/pendingPluginCommands";

function originalPlugin(
  installations: readonly InstalledPackage[] | undefined,
  binding: InvocationTarget,
  locale: string,
  t: Translate,
) {
  const installation = installations?.find(({ id }) => id === binding.source.installationId);
  const release =
    installation?.selected.digest === binding.source.release ? installation.release : undefined;
  const component =
    release?.components.find(
      (entry) =>
        entry.contributionId === binding.source.contributionId &&
        entry.placement === "workspaceView",
    ) ??
    release?.components.find(
      (entry) =>
        entry.contributionId === binding.source.contributionId &&
        entry.placement === "settingsPane",
    );
  return {
    name: component
      ? presentationTitle(component.title, component.localizedTitles, locale)
      : (release?.summary.name ?? t("packages.commands.operation")),
    version: release?.summary.packageVersion,
    unavailable: installations !== undefined && (!release || !installation?.enabled),
  };
}

function OperationDetails({ details, output }: { details: string; output?: string }) {
  const t = useT();
  const labels = useCodeActionLabels();
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("packages.commands.details")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <RecordGroup>
            <CodeBlock label={t("packages.commands.details")} labels={labels}>
              {details}
            </CodeBlock>
            {output !== undefined && (
              <CodeBlock label={t("packages.commands.result")} labels={labels}>
                {output}
              </CodeBlock>
            )}
          </RecordGroup>
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

function componentOutcome(evidence: CommandLookup, t: Translate) {
  if (evidence.state === "retired") return t("packages.commands.retired");
  if (evidence.state === "expired" || evidence.body?.state === "expired")
    return t("packages.commands.expired");
  if (evidence.state === "processing" || evidence.outcome === "pending")
    return t("packages.commands.pending");
  if (evidence.state === "rejected" || evidence.outcome === "failed")
    return t("packages.commands.failedDecision");
  return t(
    evidence.outcome === "done" ? "packages.commands.confirmed" : "packages.commands.unknown",
  );
}

function ComponentCommandRow({
  command,
  operations,
}: {
  command: PendingComponentCommand;
  operations: Pick<PackageOperations, "pendingCommands" | "signal">;
}) {
  const t = useT();
  const [observation, setObservation] =
    useState<Awaited<ReturnType<PendingComponentCommand["check"]>>>();
  const [failure, setFailure] = useState<{ error: unknown }>();
  const [checking, setChecking] = useState(false);
  const inspect = async () => {
    setChecking(true);
    setFailure(undefined);
    setObservation(undefined);
    try {
      setObservation(await operations.pendingCommands.check(command));
    } catch (error) {
      setFailure({ error });
    } finally {
      setChecking(false);
    }
  };
  const name = command.component.componentId + " · " + (command.operation ?? command.method);
  const evidence = observation?.evidence;
  return (
    <ListRow role="group" aria-label={name}>
      <RecordBody>{name}</RecordBody>
      {evidence && <Metadata role="status">{componentOutcome(evidence, t)}</Metadata>}
      {evidence?.body?.state === "redacted" && (
        <Metadata>{t("packages.commands.restricted")}</Metadata>
      )}
      {failure && <Metadata role="alert">{diagnosticError(failure.error, t)}</Metadata>}
      <Toolbar label={name}>
        <Button
          disabled={operations.signal.aborted || checking}
          onClick={() => void inspect()}
          variant="secondary"
          size="sm"
        >
          {t("packages.providers.reconcile")}
        </Button>
        {observation?.acknowledge && (
          <Button
            variant="ghost"
            size="sm"
            disabled={operations.signal.aborted}
            onClick={() => {
              try {
                observation.acknowledge?.();
                operations.pendingCommands.refresh();
              } catch (error) {
                setFailure({ error });
              }
            }}
          >
            {t("packages.commands.acknowledge")}
          </Button>
        )}
      </Toolbar>
      <OperationDetails details={JSON.stringify({ ...command, evidence }, null, 2)} />
    </ListRow>
  );
}

function outcomeMessage(outcome: PluginCommandOutcome, t: Translate): string {
  return t(
    outcome.type === "unknown" && outcome.action === "retire"
      ? "packages.commands.notCanceled"
      : `packages.commands.${outcome.type}`,
  );
}

function diagnosticError(error: unknown, t: Translate): string {
  const cause = error instanceof Error ? error.cause : undefined;
  return failureText(cause ?? error, t("packages.commands.failed"));
}

export function PendingCommands({
  operations,
  installations,
}: {
  operations: Pick<PackageOperations, "pendingCommands" | "signal">;
  installations?: readonly InstalledPackage[];
}) {
  const t = useT();
  const locale = useLocale();
  const commands = operations.pendingCommands;
  const panel = useRef<HTMLElement>(null);
  const snapshot = useSyncExternalStore(commands.subscribe, commands.snapshot);
  if (!snapshot) return null;
  const { read, observation, components } = snapshot;
  const checking = observation?.type === "checking";
  const outcome = observation && observation.type !== "checking" ? observation : undefined;
  const disabled = checking || operations.signal.aborted;
  const pending = read.type === "ready" ? read.commands : [];
  const settled =
    outcome && !pending.some(({ idempotencyKey }) => idempotencyKey === outcome.key)
      ? { idempotencyKey: outcome.key, binding: outcome.binding, pending: false }
      : undefined;
  if (
    components.type === "ready" &&
    components.commands.length === 0 &&
    read.type === "ready" &&
    pending.length === 0 &&
    !observation
  )
    return null;
  const rows = pending.map((command) => ({ ...command, pending: true }));
  if (settled) rows.push(settled);
  const title = t(
    pending.length || !outcome ? "packages.commands.title" : "packages.commands.status",
  );

  return (
    <PanelSection
      ref={panel}
      tabIndex={-1}
      aria-label={title}
      title={title}
      description={pending.length > 0 ? t("packages.commands.explanation") : undefined}
      actions={
        (read.type === "failed" || components.type === "failed") && (
          <Button disabled={disabled} onClick={commands.refresh} variant="tertiary" size="sm">
            {t("packages.commands.refresh")}
          </Button>
        )
      }
    >
      <Metadata role="status" className={checking ? undefined : "sr-only"}>
        {checking &&
          t(
            observation.action === "retire"
              ? "packages.commands.checkingCancellation"
              : "packages.commands.checking",
          )}
      </Metadata>
      {read.type === "failed" && (
        <RecordGroup>
          <Metadata role="alert">{t("packages.commands.failed")}</Metadata>
          <OperationDetails details={diagnosticError(read.error, t)} />
        </RecordGroup>
      )}
      {components.type === "failed" ? (
        <Metadata role="alert">{diagnosticError(components.error, t)}</Metadata>
      ) : (
        components.commands.length > 0 && (
          <RecordGroup variant="list">
            {components.commands.map((command) => (
              <ComponentCommandRow
                key={JSON.stringify([command.namespace, command.idempotencyKey])}
                operations={operations}
                command={command}
              />
            ))}
          </RecordGroup>
        )
      )}
      {rows.length > 0 && (
        <RecordGroup variant="list">
          {rows.map(({ idempotencyKey, binding, pending }) => {
            const plugin = originalPlugin(installations, binding, locale, t);
            const attempt = outcome?.key === idempotencyKey ? outcome : undefined;
            return (
              <ListRow key={idempotencyKey} role="group" aria-label={plugin.name}>
                <RecordBody>{plugin.name}</RecordBody>
                {pending && plugin.unavailable && (
                  <Metadata>{t("packages.commands.ownerUnavailable")}</Metadata>
                )}
                {attempt && <Metadata role="status">{outcomeMessage(attempt, t)}</Metadata>}
                {pending && (
                  <Toolbar label={plugin.name}>
                    <Button
                      disabled={disabled}
                      onClick={(event) => {
                        handoffFocus(event.currentTarget, panel.current);
                        void commands.observe(idempotencyKey, "recover");
                      }}
                      variant="secondary"
                      size="sm"
                    >
                      {t("packages.commands.recover")}
                    </Button>
                    <Button
                      disabled={disabled}
                      onClick={(event) => {
                        handoffFocus(event.currentTarget, panel.current);
                        void commands.observe(idempotencyKey, "retire");
                      }}
                      variant="ghost"
                      size="sm"
                    >
                      {t("packages.commands.retire")}
                    </Button>
                  </Toolbar>
                )}
                <OperationDetails
                  details={JSON.stringify(
                    {
                      idempotencyKey,
                      ...binding,
                      version: plugin.version,
                      error:
                        attempt && "error" in attempt
                          ? diagnosticError(attempt.error, t)
                          : undefined,
                    },
                    null,
                    2,
                  )}
                  output={attempt?.type === "confirmed" ? attempt.output : undefined}
                />
              </ListRow>
            );
          })}
        </RecordGroup>
      )}
    </PanelSection>
  );
}
