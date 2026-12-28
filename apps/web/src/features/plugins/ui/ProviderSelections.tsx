import { useState, useSyncExternalStore } from "react";
import type { BindingChoice, Role } from "@flame/runtime-client/wire";
import { AsyncContent, ListRow, PanelSection, RecordGroup, Select, SettingField } from "@flame/ui";
import { usePluginProviders, type PackageOperations } from "@/features/plugins/adapters/packages";
import { chooseProvider, roleSubject } from "@/features/plugins/adapters/pluginTasks";
import { isHeld, type CommandState } from "@/features/plugins/adapters/trackedCommands";
import { choiceKey } from "@/features/plugins/application/sourceKey";
import { isMessageKey, useLocale, useT, type Translate } from "@/lib/i18n/index";
import { failureText } from "@/lib/rpcErrors";
import { CommandNotice } from "./CommandNotice";
import type { ListedPlugin } from "./pluginPresentation";

const NOBODY = "";

/** Flame's own word for a job that it knows. */
function roleTitle(role: string, t: Translate) {
  const key = `plugins.role.${role.replace(/^flame\.|\.v\d+$/g, "")}`;
  return isMessageKey(key) ? t(key) : role;
}

/** The jobs that only one plugin can do, and which one does each. */
export function ProviderSelections({
  plugins,
  operations,
}: {
  plugins: readonly ListedPlugin[];
  operations: PackageOperations;
}) {
  const t = useT();
  const { compare } = new Intl.Collator(useLocale());
  const roles = usePluginProviders();
  const { commands } = operations;
  const states = useSyncExternalStore(commands.subscribe, commands.snapshot);
  if (roles.data?.length === 0 && !roles.error) return null;
  return (
    <PanelSection title={t("plugins.roles")}>
      <AsyncContent
        value={roles.data}
        loading={{ label: t("common.loading"), variant: "label" }}
        failure={
          roles.error
            ? {
                staleTitle: t("common.outOfDate"),
                message: failureText(roles.error, t("common.failed")),
                retry: {
                  label: t("common.retry"),
                  onClick: () => void roles.refetch(),
                  isPending: roles.isFetching,
                },
              }
            : undefined
        }
      >
        {(roles) => (
          <RecordGroup variant="list">
            {roles
              .map((role) => ({ role, title: roleTitle(role.role, t) }))
              .sort((a, b) => compare(a.title, b.title))
              .map(({ role, title }) => (
                <RoleRow
                  key={role.role}
                  role={role}
                  title={title}
                  plugins={plugins}
                  operations={operations}
                  command={states.get(roleSubject(role.role))}
                />
              ))}
          </RecordGroup>
        )}
      </AsyncContent>
    </PanelSection>
  );
}

function RoleRow({
  role,
  title,
  plugins,
  operations,
  command,
}: {
  role: Role;
  title: string;
  plugins: readonly ListedPlugin[];
  operations: PackageOperations;
  command: CommandState | undefined;
}) {
  const t = useT();
  const [picked, setPicked] = useState<string>();
  const { candidates, choice } = role;
  const held = isHeld(command) || operations.signal.aborted;
  const chosen = choice ? choiceKey(choice) : NOBODY;
  const nameOf = ({ installationId }: BindingChoice) =>
    plugins.find(({ installation }) => installation.id === installationId)?.name ??
    t("plugins.role.uninstalled");
  const isGone = choice !== null && !candidates.some((source) => choiceKey(source) === chosen);
  const offers = (isGone ? [...candidates, choice] : candidates).map((source) => ({
    value: choiceKey(source),
    name: nameOf(source),
    source,
    disabled: isGone && source === choice,
  }));
  const options = [
    { value: NOBODY, label: t("plugins.role.nobody") },
    ...offers.map(({ value, name, source, disabled }) => ({
      value,
      disabled,
      label: offers.some((other) => other.value !== value && other.name === name)
        ? `${name} · ${source.contributionId} · ${source.installationId}`
        : name,
    })),
  ];
  return (
    <ListRow tabIndex={-1}>
      <SettingField
        label={title}
        error={isGone && t("plugins.role.unavailable", { name: nameOf(choice) })}
      >
        <Select
          disabled={held}
          value={(held ? picked : undefined) ?? chosen}
          onValueChange={(value) => {
            setPicked(value);
            const source = candidates.find((candidate) => choiceKey(candidate) === value);
            void chooseProvider(operations, role, source ?? null).finally(() =>
              setPicked(undefined),
            );
          }}
          options={options}
        />
      </SettingField>
      <CommandNotice command={command} />
    </ListRow>
  );
}
