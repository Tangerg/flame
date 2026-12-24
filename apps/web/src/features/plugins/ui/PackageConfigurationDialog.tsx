import { installationTarget } from "../adapters/packages";
import type { InstalledPackage } from "@/features/plugins/adapters/packages";
import { useState, type ChangeEvent } from "react";
import * as stylex from "@stylexjs/stylex";
import { parseJSON } from "@frame/sdk/json";
import { checkRequest, RpcProtocolError } from "@flame/runtime-client";
import { validateWire } from "@flame/runtime-client/validation";
import type {
  ConfigurePluginRequest,
  PluginInput,
  PluginInputState,
  SecretEdit,
} from "@flame/runtime-client/wire";
import {
  Button,
  FormDialog,
  type FormDialogProps,
  FormField,
  FormSection,
  Input,
  isImeKey,
  Notice,
  Switch,
  TextArea,
  vocab,
} from "@flame/ui";
import { layout, type } from "@flame/ui/tokens.stylex";
import { useT, type Translate } from "@/lib/i18n/index";

const styles = stylex.create({
  sections: { display: "grid", gap: layout.sectionGap },
  multiline: { maxHeight: "6lh" },
  toggle: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: layout.contentGap,
    minHeight: "var(--control-height-sm)",
  },
});

type ConfigurationChanges = Required<Pick<ConfigurePluginRequest, "inputs" | "servers" | "skills">>;

type ConfigurationDraft =
  { kind: "form"; changes: ConfigurationChanges } | { kind: "json"; source: string };

export type PackageConfigurationEdit = {
  installation: InstalledPackage;
  runtime: string;
  draft: ConfigurationDraft;
};

const emptyChanges: ConfigurationChanges = {
  inputs: {},
  servers: {},
  skills: {},
};

function configureRequest(
  installation: InstalledPackage,
  changes: ConfigurationChanges,
): ConfigurePluginRequest {
  return { ...changes, ...installationTarget(installation) };
}

function readJsonChanges(
  t: Translate,
  installation: InstalledPackage,
  source: string,
): { request: ConfigurePluginRequest } | { error: string } {
  let value: unknown;
  try {
    value = parseJSON(source);
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
    return { error: t("packages.configuration.jsonObject") };
  }
  if (value === null || typeof value !== "object" || Array.isArray(value))
    return { error: t("packages.configuration.jsonObject") };

  const invalidField = (field: string, reason = t("packages.configuration.declaredField")) => ({
    error: t("packages.configuration.jsonField", { field, reason }),
  });
  const unexpected = Object.keys(value).find((field) => !Object.hasOwn(emptyChanges, field));
  if (unexpected !== undefined) return invalidField(unexpected);

  let request: ConfigurePluginRequest;
  try {
    request = checkRequest("plugins.configure", {
      ...emptyChanges,
      ...value,
      ...installationTarget(installation),
    });
  } catch (error) {
    if (!(error instanceof RpcProtocolError)) throw error;
    const violation = error.violations[0]!;
    return invalidField(
      violation.path.replace(/^plugins[.]configure[.]params[.]/, ""),
      violation.detail,
    );
  }

  const release = installation.release;
  const declarations = [
    ["inputs", release.inputs.map(({ id }) => id)],
    ["servers", release.servers.map(({ id }) => id)],
    ["skills", release.skills.map(({ id }) => id)],
  ] as const;
  for (const [group, names] of declarations) {
    const unknown = Object.keys(request[group] ?? {}).find((name) => !names.includes(name));
    if (unknown !== undefined) return invalidField(group + "." + unknown);
  }
  return { request };
}

export function packageConfigurationEdit(
  installation: InstalledPackage,
  runtime: string,
): PackageConfigurationEdit {
  return { installation, runtime, draft: { kind: "form", changes: emptyChanges } };
}

function getChange<T>(changes: Readonly<Record<string, T>>, name: string): T | undefined {
  return Object.hasOwn(changes, name) ? changes[name] : undefined;
}

function updateDraft<T>(
  changes: Readonly<Record<string, T>>,
  name: string,
  change?: T,
): Record<string, T> {
  if (change !== undefined) return { ...changes, [name]: change };
  const next = { ...changes };
  delete next[name];
  return next;
}

export function PackageConfigurationDialog({
  edit,
  title,
  busy,
  error,
  finalFocus,
  onClose,
  onChange,
  onSave,
}: {
  edit: PackageConfigurationEdit;
  title: string;
  busy: boolean;
  error: string;
  finalFocus: FormDialogProps["finalFocus"];
  onClose(): void;
  onChange(edit: PackageConfigurationEdit): void;
  onSave(request: ConfigurePluginRequest): void;
}) {
  const t = useT();
  const [jsonError, setJsonError] = useState("");
  const { draft, installation } = edit;
  const { release } = installation;
  const form = draft.kind === "form" ? draft.changes : undefined;
  const json = draft.kind === "json" ? draft : undefined;

  const invalidInputs = new Set<string>();
  for (const [name, change] of Object.entries(form?.inputs ?? {})) {
    if (validateWire("SecretEdit", change).length > 0) invalidInputs.add(name);
  }
  const formChanged = !!form && Object.values(form).some((group) => Object.keys(group).length > 0);

  function readJson(source: string) {
    const result = readJsonChanges(t, installation, source);
    setJsonError("error" in result ? result.error : "");
    return "request" in result ? result.request : undefined;
  }

  function changeForm(changes: ConfigurationChanges) {
    onChange({ ...edit, draft: { kind: "form", changes } });
  }

  function switchEditor() {
    if (!json) {
      setJsonError("");
      onChange({ ...edit, draft: { kind: "json", source: JSON.stringify(form, null, 2) } });
      return;
    }
    const request = readJson(json.source);
    if (!request) return;
    const { inputs = {}, servers = {}, skills = {} } = request;
    changeForm({ inputs, servers, skills });
  }

  function submit() {
    if (form) {
      if (invalidInputs.size === 0) onSave(configureRequest(installation, form));
      return;
    }
    const request = json && readJson(json.source);
    if (request) onSave(request);
  }

  return (
    <FormDialog
      open
      title={title}
      description={t("packages.configuration.scope", { runtime: edit.runtime })}
      feedback={error && <Notice status="danger">{error}</Notice>}
      submitLabel={t("packages.save")}
      cancelLabel={t("common.cancel")}
      secondaryAction={{
        label: t(
          json ? "packages.configuration.backToForm" : "packages.configuration.advancedJson",
        ),
        onClick: switchEditor,
      }}
      isPending={busy}
      disabled={!json && !formChanged}
      finalFocus={finalFocus}
      onSubmit={submit}
      onClose={onClose}
    >
      {form && (
        <div {...stylex.props(styles.sections)}>
          {release.inputs.length > 0 && (
            <FormSection title={t("packages.configuration.parameters")}>
              {release.inputs.map((input) => (
                <ConfigurationInput
                  key={input.id}
                  input={input}
                  initial={installation.inputs[input.id]}
                  change={getChange(form.inputs, input.id)}
                  busy={busy}
                  invalid={invalidInputs.has(input.id)}
                  onChange={(change) =>
                    changeForm({
                      ...form,
                      inputs: updateDraft(form.inputs, input.id, change),
                    })
                  }
                />
              ))}
            </FormSection>
          )}
          <ComponentSwitches
            title={t("packages.configuration.servers")}
            components={release.servers}
            disabledNames={installation.disabledServers}
            changes={form.servers}
            busy={busy}
            onChange={(servers) => changeForm({ ...form, servers })}
          />
          <ComponentSwitches
            title={t("tools.family.skills")}
            components={release.skills}
            disabledNames={installation.disabledSkills}
            changes={form.skills}
            busy={busy}
            onChange={(skills) => changeForm({ ...form, skills })}
          />
        </div>
      )}
      {json && (
        <FormField label={t("packages.configuration.jsonChanges")} error={jsonError}>
          <TextArea
            name="configurationChanges"
            rows={12}
            value={json.source}
            onChange={(event) => {
              setJsonError("");
              onChange({ ...edit, draft: { kind: "json", source: event.target.value } });
            }}
            disabled={busy}
            spellCheck={false}
            autoCorrect="off"
            autoCapitalize="none"
            {...stylex.props(vocab.mono)}
          />
        </FormField>
      )}
    </FormDialog>
  );
}

function ConfigurationInput({
  input,
  initial,
  change,
  busy,
  invalid,
  onChange,
}: {
  input: PluginInput;
  initial: PluginInputState | undefined;
  change: SecretEdit | undefined;
  busy: boolean;
  invalid: boolean;
  onChange(change?: SecretEdit): void;
}) {
  const t = useT();
  const original = !input.secret && initial?.state === "value" ? initial.value : undefined;
  const stored = original !== undefined || initial?.state === "configured";
  const clearing = change?.op === "clear";
  const value = (change?.op === "set" ? change.value : clearing ? "" : original) ?? "";
  const label = input.required
    ? t("packages.configuration.requiredInput", { name: input.id })
    : input.id;
  const placeholder = clearing
    ? t("packages.configuration.clearedOnSave")
    : input.secret && stored
      ? t("packages.configuration.replaceSecret")
      : undefined;
  const field = {
    name: input.id,
    value,
    placeholder,
    disabled: busy,
    autoComplete: "off",
    onChange: (event: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      const text = event.target.value;
      onChange(text === (original ?? "") ? undefined : { op: "set", value: text });
    },
  };
  return (
    <FormField
      label={label}
      error={invalid && t("packages.configuration.valueTooLong")}
      action={
        stored && (
          <Button
            type="button"
            disabled={busy}
            aria-label={t(
              clearing
                ? "packages.configuration.keepValueFor"
                : "packages.configuration.clearValueFor",
              { name: input.id },
            )}
            onClick={() => onChange(clearing ? undefined : { op: "clear" })}
            variant="ghost"
          >
            {t(clearing ? "packages.configuration.keepValue" : "plugins.clear")}
          </Button>
        )
      }
    >
      {input.secret ? (
        <Input
          {...field}
          type="password"
          {...stylex.props(vocab.mono)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && isImeKey(event.nativeEvent)) event.preventDefault();
          }}
        />
      ) : (
        <TextArea
          {...field}
          rows={1}
          {...stylex.props(vocab.mono, vocab.autosize, styles.multiline)}
        />
      )}
    </FormField>
  );
}

function ComponentSwitches({
  title,
  components,
  disabledNames,
  changes,
  busy,
  onChange,
}: {
  title: string;
  components: readonly { id: string }[];
  disabledNames: readonly string[];
  changes: Readonly<Record<string, boolean>>;
  busy: boolean;
  onChange(changes: Readonly<Record<string, boolean>>): void;
}) {
  if (components.length === 0) return null;
  return (
    <FormSection title={title}>
      {components.map(({ id: name }) => {
        const enabled = !disabledNames.includes(name);
        const change = getChange(changes, name);
        return (
          <div key={name} {...stylex.props(styles.toggle, type.uiMd)}>
            <span>{name}</span>
            <Switch
              aria-label={name}
              disabled={busy}
              checked={change ?? enabled}
              onCheckedChange={(checked) => {
                onChange(updateDraft(changes, name, checked === enabled ? undefined : checked));
              }}
            />
          </div>
        );
      })}
    </FormSection>
  );
}
