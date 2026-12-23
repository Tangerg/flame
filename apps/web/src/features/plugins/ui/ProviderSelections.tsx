import { sourceKey } from "../application/sourceKey";
import { useState, useSyncExternalStore } from "react";
import { type PluginInstallation, type Role, type Source } from "@flame/runtime-client/wire";
import { Button, PanelSection, Select, Toolbar, Alert, Icon, ListBox } from "@flame/ui";
import { DataError, DataView } from "@/ui/index";
import { SettingRow } from "@/ui/settings/SettingRow";
import { SettingsGroup } from "@/ui/settings/SettingsGroup";
import { useT } from "@/lib/i18n/index";
import { failureText } from "@/lib/rpcErrors";
import { usePluginProviders, type PackageOperations } from "@/features/plugins/adapters/packages";
export function ProviderSelections({
  installations,
  operations,
}: {
  installations: PluginInstallation[];
  operations: PackageOperations;
}) {
  const t = useT();
  const providers = usePluginProviders();
  const hasRead = providers.data !== undefined;
  const roles = providers.data ?? [];
  return (
    <PanelSection
      title={t("packages.providers.title")}
      actions={
        <Button
          onClick={() => void providers.refetch()}
          variant="tertiary"
          size="sm"
          isPending={providers.isFetching}
        >
          {t("packages.providers.refresh")}
        </Button>
      }
    >
      {roles.length > 0 ? (
        <>
          {providers.error != null && (
            <DataError
              failure={providers.error}
              sub={hasRead ? t("packages.providers.stale") : undefined}
              size="compact"
            />
          )}
          <SettingsGroup>
            {roles.map((current) => (
              <ProviderRole
                key={current.role}
                current={current}
                stale={providers.isFetching || providers.error !== null}
                installations={installations}
                operations={operations}
              />
            ))}
          </SettingsGroup>
        </>
      ) : (
        <DataView
          items={providers.data ?? []}
          isLoading={providers.isPending}
          failure={providers.error}
          onRetry={providers.refetch}
          empty={{ icon: "plug", title: t("packages.providers.none") }}
        >
          {() => null}
        </DataView>
      )}
    </PanelSection>
  );
}

function ProviderRole({
  current,
  stale,
  installations,
  operations,
}: {
  current: Role;
  stale: boolean;
  installations: PluginInstallation[];
  operations: PackageOperations;
}) {
  const t = useT();
  const { role, candidates, selected, version } = current;
  const name = (source: Source) =>
    installations.find(
      (row) => row.id === source.installationId && row.selected.digest === source.release,
    )?.selected.name ?? source.installationId;
  const commands = operations.providerSelections;
  const state = useSyncExternalStore(commands.subscribe, () => commands.snapshot(role));
  const [draftChoice, setDraftChoice] = useState<{
    source: typeof commands;
    version: string;
    value: string | null;
  }>();
  const draft =
    draftChoice?.source === commands && draftChoice.version === version ? draftChoice.value : null;
  const clearDraft = () =>
    setDraftChoice((previous) => (previous?.source === commands ? undefined : previous));
  const busy = state?.kind === "observing";
  const unconfirmed = state?.kind === "unconfirmed" ? state : undefined;
  const failure =
    state && state.kind !== "observing"
      ? failureText(state.error, t("packages.providers.failed"))
      : undefined;
  const clear = "none";
  const candidate = draft === clear ? null : candidates.find((value) => sourceKey(value) === draft);
  const chosenKey = selected ? sourceKey(selected) : clear;
  const available = !selected || candidates.some((value) => sourceKey(value) === chosenKey);
  async function select() {
    if (stale || candidate === undefined) return;
    if (await commands.select({ role, version, selected: candidate })) clearDraft();
  }
  return (
    <SettingRow
      label={role}
      sub={
        selected && !available
          ? t("packages.providers.unavailable", {
              name: name(selected),
              contribution: selected.contributionId,
            })
          : undefined
      }
    >
      <Toolbar label={role}>
        <Select
          placeholder={t("packages.providers.choose")}
          value={draft ?? (available ? chosenKey : null)}
          onValueChange={(value) => setDraftChoice({ source: commands, version, value })}
          disabled={stale || busy || !!unconfirmed || operations.signal.aborted}
          items={[
            { value: clear, label: t("packages.providers.unselected") },
            ...candidates.map((source) => ({
              value: sourceKey(source),
              label: `${name(source)} · ${source.contributionId} · ${source.installationId}`,
            })),
          ]}
        >
          <Select.Trigger aria-label={t("packages.providers.chooseFor", { role })}>
            <Select.Value />
            <Select.Indicator />
          </Select.Trigger>
          <Select.Popover>
            <ListBox>
              {(option) => (
                <ListBox.Item id={option.value} textValue={option.label} disabled={option.disabled}>
                  {option.label}
                  <ListBox.ItemIndicator />
                </ListBox.Item>
              )}
            </ListBox>
          </Select.Popover>
        </Select>
        {candidate !== undefined && draft !== chosenKey && (
          <Button
            disabled={stale || !!unconfirmed || operations.signal.aborted}
            onClick={() => void select()}
            variant="tertiary"
            isPending={busy && !unconfirmed}
          >
            {t("packages.providers.apply")}
          </Button>
        )}
      </Toolbar>
      {failure && (
        <Alert status="warning">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Description>{failure}</Alert.Description>
          </Alert.Content>
        </Alert>
      )}
      {unconfirmed && (
        <Alert status="warning">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Description>
              {t("packages.providers.unknown", { id: unconfirmed.idempotencyKey })}
              <Button
                disabled={operations.signal.aborted}
                onClick={async () => {
                  if (await commands.check(role, unconfirmed)) clearDraft();
                }}
                variant="ghost"
                isPending={busy}
              >
                {t("packages.providers.reconcile")}
              </Button>
            </Alert.Description>
          </Alert.Content>
        </Alert>
      )}
    </SettingRow>
  );
}
