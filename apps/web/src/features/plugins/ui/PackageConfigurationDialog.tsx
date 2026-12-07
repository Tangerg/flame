import { useId, useLayoutEffect, useRef, type ChangeEvent, type ComponentProps } from "react";
import * as stylex from "@stylexjs/stylex";
import { validateWire } from "@flame/runtime-client/validation";
import type {
  ConfigurePluginRequest,
  PluginComponentChange,
  PluginInput,
  PluginInputState,
  PluginInstallation,
  PluginValueChange,
} from "@flame/runtime-client/wire";
import {
  Button,
  FormField,
  FormSection,
  ModalDialog,
  Switch,
  SystemMessage,
  TextArea,
  TextField,
  isImeKey,
} from "@flame/ui";
import { color, layout, type } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  sections: { gap: layout.sectionGap },
  input: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    rowGap: layout.labelGap,
    minWidth: 0,
  },
  inputWithAction: {
    gridTemplateColumns: "minmax(0, 1fr) auto",
    alignItems: "end",
    columnGap: layout.contentGap,
  },
  multiline: { maxHeight: "6lh" },
  fieldError: { gridColumn: "1 / -1", color: color.negative },
  toggle: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: layout.contentGap,
    minHeight: "var(--control-height-sm)",
  },
});

export type PackageConfigurationEdit = {
  installation: PluginInstallation;
  runtime: string;
  values: ReadonlyMap<string, PluginValueChange>;
  servers: ReadonlyMap<string, PluginComponentChange>;
  skills: ReadonlyMap<string, PluginComponentChange>;
};

export function packageConfigurationEdit(
  installation: PluginInstallation,
  runtime: string,
): PackageConfigurationEdit {
  return { installation, runtime, values: new Map(), servers: new Map(), skills: new Map() };
}

function updateDraft<T>(
  changes: ReadonlyMap<string, T>,
  name: string,
  change?: T,
): ReadonlyMap<string, T> {
  const next = new Map(changes);
  if (change === undefined) next.delete(name);
  else next.set(name, change);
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
  edit: PackageConfigurationEdit | undefined;
  title: string;
  busy: boolean;
  error: string;
  finalFocus: ComponentProps<typeof ModalDialog>["finalFocus"];
  onClose(): void;
  onChange(edit: PackageConfigurationEdit): void;
  onSave(request: ConfigurePluginRequest): void;
}) {
  const t = useT();
  const body = useRef<HTMLDivElement>(null);
  const errorMessage = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (error) errorMessage.current?.scrollIntoView({ block: "nearest" });
  }, [error]);
  const invalidInputs = new Set<string>();
  for (const [name, change] of edit?.values ?? []) {
    if (validateWire("PluginValueChange", change, "request").length > 0) invalidInputs.add(name);
  }
  const canSave = !!edit && invalidInputs.size === 0 &&
    edit.values.size + edit.servers.size + edit.skills.size > 0;
  const installation = edit?.installation;
  const release = installation?.selected;
  return (
    <ModalDialog
      open={edit !== undefined}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={title}
      description={edit && t("packages.configuration.scope", { runtime: edit.runtime })}
      closeLabel={t("common.close")}
      dismissible={!busy}
      bodyRef={body}
      bodyStyles={styles.sections}
      initialFocus={() =>
        body.current?.querySelector<HTMLElement>("[data-field-control], [role='switch']")
      }
      finalFocus={finalFocus}
      onSubmit={(event) => {
        event.preventDefault();
        if (!canSave || busy) return;
        onSave({
          installationId: edit.installation.id,
          digest: edit.installation.selected.digest,
          valueChanges: Object.fromEntries(edit.values),
          serverChanges: Object.fromEntries(edit.servers),
          skillChanges: Object.fromEntries(edit.skills),
        });
      }}
      footer={
        <>
          <Button type="button" disabled={busy} onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" variant="primary" disabled={!canSave} pending={busy}>
            {busy ? t("packages.loading") : t("packages.save")}
          </Button>
        </>
      }
    >
      {edit && installation && release && (
        <>
          {release.inputs.length > 0 && (
            <FormSection title={t("packages.configuration.parameters")}>
              {release.inputs.map((input) => (
                <ConfigurationInput
                  key={input.id}
                  input={input}
                  initial={installation.inputStates[input.id]}
                  change={edit.values.get(input.id)}
                  busy={busy}
                  invalid={invalidInputs.has(input.id)}
                  onChange={(change) => onChange({
                    ...edit,
                    values: updateDraft(edit.values, input.id, change),
                  })}
                />
              ))}
            </FormSection>
          )}
          <ComponentSwitches
            title={t("packages.configuration.servers")}
            components={release.servers}
            disabledNames={installation.disabledServers}
            changes={edit.servers}
            busy={busy}
            onChange={(servers) => onChange({ ...edit, servers })}
          />
          <ComponentSwitches
            title={t("tools.family.skills")}
            components={release.skills}
            disabledNames={installation.disabledSkills}
            changes={edit.skills}
            busy={busy}
            onChange={(skills) => onChange({ ...edit, skills })}
          />
          {error && (
            <SystemMessage ref={errorMessage} variant="error">{error}</SystemMessage>
          )}
        </>
      )}
    </ModalDialog>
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
  change: PluginValueChange | undefined;
  busy: boolean;
  invalid: boolean;
  onChange(change?: PluginValueChange): void;
}) {
  const t = useT();
  const errorId = useId();
  const original = !input.secret && initial?.type === "value" ? initial.value : undefined;
  const stored = original !== undefined || initial?.type === "configured";
  const clearing = change?.type === "clear";
  const value = (change?.type === "set" ? change.value : clearing ? "" : original) ?? "";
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
    font: "mono" as const,
    value,
    placeholder,
    invalid,
    "aria-describedby": invalid ? errorId : undefined,
    pending: busy,
    autoComplete: "off",
    onChange: (event: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      const text = event.target.value;
      onChange(text === (original ?? "") ? undefined : { type: "set", value: text });
    },
  };
  return (
    <div {...stylex.props(styles.input, stored && styles.inputWithAction)}>
      <FormField label={label}>
        {input.target === "env" && !input.secret ? (
          <TextArea {...field} rows={1} size="sm" autosize styles={styles.multiline} />
        ) : (
          <TextField
            {...field}
            type={input.secret ? "password" : "text"}
            onKeyDown={(event) => {
              if (event.key === "Enter" && isImeKey(event.nativeEvent)) event.preventDefault();
            }}
          />
        )}
      </FormField>
      {stored && (
        <Button
          type="button"
          size="sm"
          disabled={busy}
          aria-label={t(
            clearing ? "packages.configuration.keepValueFor" : "packages.configuration.clearValueFor",
            { name: input.id },
          )}
          onClick={() => onChange(clearing ? undefined : { type: "clear" })}
        >
          {t(clearing ? "packages.configuration.keepValue" : "plugins.clear")}
        </Button>
      )}
      {invalid && (
        <span id={errorId} role="alert" {...stylex.props(styles.fieldError, type.uiSm)}>
          {t("packages.configuration.valueTooLong")}
        </span>
      )}
    </div>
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
  components: readonly { name: string }[];
  disabledNames: readonly string[];
  changes: ReadonlyMap<string, PluginComponentChange>;
  busy: boolean;
  onChange(changes: ReadonlyMap<string, PluginComponentChange>): void;
}) {
  if (components.length === 0) return null;
  return (
    <FormSection title={title}>
      {components.map(({ name }) => {
        const enabled = !disabledNames.includes(name);
        const change = changes.get(name);
        return (
          <div key={name} {...stylex.props(styles.toggle, type.uiMd)}>
            <span>{name}</span>
            <Switch
              ariaLabel={name}
              checked={change === undefined ? enabled : change === "enable"}
              disabled={busy}
              onCheckedChange={(checked) => {
                const next = checked ? "enable" : "disable";
                onChange(updateDraft(changes, name, checked === enabled ? undefined : next));
              }}
            />
          </div>
        );
      })}
    </FormSection>
  );
}
