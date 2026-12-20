import { pluginContract, pluginSource } from "@flame/runtime-client";
import { useEffect, useRef, useState } from "react";
import {
  type Dependency,
  type PluginContribution,
  type PluginInstallation,
} from "@flame/runtime-client/wire";
import { Button, ListRow, Metadata, PanelSection, RecordGroup, Alert, Icon } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { type PackageOperations } from "@/features/plugins/adapters/packages";
type Read = {
  operations: PackageOperations;
  bindings?: Dependency[];
  error?: string;
  pending: boolean;
};

export function ContributionRequirements({
  installation,
  operations,
}: {
  installation: PluginInstallation;
  operations: PackageOperations;
}) {
  return (
    <>
      {installation.selected.contributions
        .filter((value) => value.requires.length > 0)
        .map((contribution) => (
          <RequirementBindings
            key={`${installation.selected.digest}/${contribution.id}`}
            installation={installation}
            contribution={contribution}
            operations={operations}
          />
        ))}
    </>
  );
}

function RequirementBindings({
  installation,
  contribution,
  operations,
}: {
  installation: PluginInstallation;
  contribution: PluginContribution;
  operations: PackageOperations;
}) {
  const t = useT();
  const [read, setRead] = useState<Read>();
  const controller = useRef<AbortController>(undefined);
  useEffect(() => () => controller.current?.abort(), [operations]);
  const current = read?.operations === operations ? read : undefined;
  async function inspect() {
    controller.current?.abort();
    const owned = new AbortController();
    controller.current = owned;
    const signal = AbortSignal.any([owned.signal, operations.signal]);
    if (signal.aborted) return;
    setRead((previous) => ({
      operations,
      bindings: previous?.operations === operations ? previous.bindings : undefined,
      pending: true,
    }));
    try {
      const result = await operations.track(async () =>
        operations.resolve(
          {
            kind: "requirements",
            owner: await pluginSource({
              installationId: installation.id,
              digest: installation.selected.digest,
              contribution: contribution.id,
              contract: contribution.contract,
            }),
          },
          signal,
        ),
      );
      if (!signal.aborted) setRead({ operations, bindings: result.requirements, pending: false });
    } catch (error) {
      if (!signal.aborted)
        setRead((previous) => ({
          operations,
          bindings: previous?.operations === operations ? previous.bindings : undefined,
          pending: false,
          error: error instanceof Error ? error.message : t("packages.requirements.failed"),
        }));
    }
  }
  return (
    <PanelSection
      title={`${contribution.id} · ${t("packages.requirements.title")}`}
      actions={
        <Button
          disabled={operations.signal.aborted}
          onClick={() => void inspect()}
          variant="tertiary"
          size="sm"
          isPending={current?.pending}
        >
          {t("packages.requirements.inspect")}
        </Button>
      }
    >
      {current?.error && (
        <Alert status="warning">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Description>{current.error}</Alert.Description>
          </Alert.Content>
        </Alert>
      )}
      <RecordGroup variant="list">
        {contribution.requires.map((required) => {
          const resolved = current?.bindings?.find((value) => value.id === required.id);
          return (
            <ListRow key={required.id}>
              <Metadata>
                {required.id} · {pluginContract(required.contract).reference} ·{" "}
                {t(
                  required.optional
                    ? "packages.requirements.optional"
                    : "packages.requirements.required",
                )}
              </Metadata>
              {resolved ? (
                resolved.state === "satisfied" ? (
                  resolved.bindings.map((binding) => (
                    <Metadata key={`${binding.installationId}/${binding.contributionId}`}>
                      {binding.installationId} · {binding.contributionId} · {binding.release}
                    </Metadata>
                  ))
                ) : (
                  <Metadata>{t("packages.requirements.absent")}</Metadata>
                )
              ) : (
                <Metadata>{t("packages.requirements.unread")}</Metadata>
              )}
            </ListRow>
          );
        })}
      </RecordGroup>
    </PanelSection>
  );
}
