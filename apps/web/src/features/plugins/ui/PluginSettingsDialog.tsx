import { installationTarget, type InstalledPackage } from "@/features/plugins/adapters/packages";
import { type CommandState } from "@/features/plugins/adapters/trackedCommands";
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
  Switch,
  TextArea,
  vocab,
} from "@flame/ui";
import { layout, type } from "@flame/ui/tokens.stylex";
import { useLocale, useT, type Translate } from "@/lib/i18n/index";
import { CommandNotice } from "./CommandNotice";
import { labelIn } from "./pluginPresentation";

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
    return { error: t("plugins.configuration.jsonObject") };
  }
  if (value === null || typeof value !== "object" || Array.isArray(value))
    return { error: t("plugins.configuration.jsonObject") };

  const invalidField = (field: string, reason = t("plugins.configuration.declaredField")) => ({
    error: t("plugins.configuration.jsonField", { field, reason }),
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

export function PluginSettingsDialog({
  installation,
  name,
  runtime,
  enables,
  command,
  finalFocus,
  onEdit,
  onSave,
  onClose,
}: {
  installation: InstalledPackage;
  name: string;
  /** Where the settings are kept, unless that is this computer. */
  runtime?: string;
  /** Filled in because the plugin cannot be enabled without them. */
  enables: boolean;
  command: CommandState | undefined;
  finalFocus: FormDialogProps["finalFocus"];
  /** The last refusal is about something else now. */
  onEdit(): void;
  onSave(request: ConfigurePluginRequest): void;
  onClose(): void;
}) {
  const t = useT();
  const [jsonError, setJsonError] = useState("");
  const [draft, setDraft] = useState<ConfigurationDraft>({ kind: "form", changes: emptyChanges });
  const { release } = installation;
  const isRunning = command?.phase === "running";
  const isHeld = isRunning || command?.phase === "unanswered";
  const form = draft.kind === "form" ? draft.changes : undefined;
  const json = draft.kind === "json" ? draft : undefined;

  const isMixed = !enables && release.servers.length + release.skills.length > 0;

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

  function change(next: ConfigurationDraft) {
    setDraft(next);
    onEdit();
  }

  function changeForm(changes: ConfigurationChanges) {
    change({ kind: "form", changes });
  }

  function switchEditor() {
    if (!json) {
      setJsonError("");
      change({ kind: "json", source: JSON.stringify(form, null, 2) });
      return;
    }
    const request = readJson(json.source);
    if (!request) return;
    const { inputs = {}, servers = {}, skills = {} } = request;
    changeForm({ inputs, servers, skills });
  }

  const fields = (form: ConfigurationChanges) =>
    release.inputs.map((input) => (
      <ConfigurationInput
        key={input.id}
        input={input}
        initial={installation.inputs[input.id]}
        change={getChange(form.inputs, input.id)}
        busy={isHeld}
        invalid={invalidInputs.has(input.id)}
        onChange={(change) =>
          changeForm({ ...form, inputs: updateDraft(form.inputs, input.id, change) })
        }
      />
    ));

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
      title={t(enables ? "plugins.enable.title" : "plugins.configure.title", { name })}
      description={
        enables ? t("plugins.enable.needs") : runtime && t("plugins.configure.remote", { runtime })
      }
      feedback={<CommandNotice command={command} />}
      submitLabel={t(enables ? "plugins.enable.submit" : "common.save")}
      cancelLabel={t("common.cancel")}
      secondaryAction={{
        label: t(json ? "plugins.configuration.backToForm" : "plugins.configuration.advancedJson"),
        onClick: switchEditor,
      }}
      isPending={isRunning}
      disabled={isHeld || (!json && !formChanged)}
      finalFocus={finalFocus}
      onSubmit={submit}
      onClose={onClose}
    >
      {form &&
        (isMixed ? (
          <div {...stylex.props(styles.sections)}>
            {release.inputs.length > 0 && (
              <FormSection title={t("plugins.contents.settings")}>{fields(form)}</FormSection>
            )}
            <ComponentSwitches
              title={t("plugins.contents.programs")}
              components={release.servers}
              disabledNames={installation.disabledServers}
              changes={form.servers}
              busy={isHeld}
              onChange={(servers) => changeForm({ ...form, servers })}
            />
            <ComponentSwitches
              title={t("plugins.contents.skills")}
              components={release.skills}
              disabledNames={installation.disabledSkills}
              changes={form.skills}
              busy={isHeld}
              onChange={(skills) => changeForm({ ...form, skills })}
            />
          </div>
        ) : (
          fields(form)
        ))}
      {json && (
        <FormField label={t("plugins.configuration.jsonChanges")} error={jsonError}>
          <TextArea
            name="configurationChanges"
            rows={12}
            value={json.source}
            onChange={(event) => {
              setJsonError("");
              change({ kind: "json", source: event.target.value });
            }}
            disabled={isHeld}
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
  const { name, description } = labelIn(useLocale(), input);
  const original = !input.secret && initial?.state === "value" ? initial.value : undefined;
  const stored = original !== undefined || initial?.state === "configured";
  const clearing = change?.op === "clear";
  const value = (change?.op === "set" ? change.value : clearing ? "" : original) ?? "";
  const label = input.required ? t("plugins.configuration.requiredInput", { name }) : name;
  const placeholder = clearing
    ? t("plugins.configuration.clearedOnSave")
    : input.secret && stored
      ? t("plugins.configuration.replaceSecret")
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
      hint={description}
      error={invalid && t("plugins.configuration.valueTooLong")}
      action={
        stored && (
          <Button
            type="button"
            disabled={busy}
            aria-label={t(
              clearing
                ? "plugins.configuration.keepValueFor"
                : "plugins.configuration.clearValueFor",
              { name },
            )}
            onClick={() => onChange(clearing ? undefined : { op: "clear" })}
            variant="ghost"
          >
            {t(clearing ? "plugins.configuration.keepValue" : "plugins.configuration.clear")}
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
        <TextArea {...field} rows={1} {...stylex.props(vocab.mono, styles.multiline)} />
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
