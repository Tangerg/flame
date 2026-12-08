import { useId, useLayoutEffect, useRef, useState, type ChangeEvent } from "react";
import * as stylex from "@stylexjs/stylex";
import { parseJSON } from "@frame/sdk/json";
import { checkRequest, RpcProtocolError } from "@flame/runtime-client";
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
  type ModalContainerProps,
  Switch,
  TextArea,
  isImeKey,
  Input,
  vocab,
  Alert,
  Modal,
} from "@flame/ui";
import { color, layout, type } from "@flame/ui/tokens.stylex";
import { useT, type Translate } from "@/lib/i18n/index";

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
  fieldError: { gridColumn: "1 / -1", color: color.dangerSoftForeground, overflowWrap: "anywhere" },
  editorSwitch: { marginInlineEnd: "auto" },
  toggle: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: layout.contentGap,
    minHeight: "var(--control-height-sm)",
  },
});

type ConfigurationChanges = Pick<
  ConfigurePluginRequest,
  "valueChanges" | "serverChanges" | "skillChanges"
>;

type ConfigurationDraft =
  { kind: "form"; changes: ConfigurationChanges } | { kind: "json"; source: string };

export type PackageConfigurationEdit = {
  installation: PluginInstallation;
  runtime: string;
  draft: ConfigurationDraft;
};

const emptyChanges: ConfigurationChanges = {
  valueChanges: {},
  serverChanges: {},
  skillChanges: {},
};

function configureRequest(
  installation: PluginInstallation,
  changes: ConfigurationChanges,
): ConfigurePluginRequest {
  return { ...changes, installationId: installation.id, digest: installation.selected.digest };
}

function readJsonChanges(
  t: Translate,
  installation: PluginInstallation,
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
      installationId: installation.id,
      digest: installation.selected.digest,
    });
  } catch (error) {
    if (!(error instanceof RpcProtocolError)) throw error;
    const violation = error.violations[0]!;
    return invalidField(
      violation.path.replace(/^plugins[.]configure[.]params[.]/, ""),
      violation.detail,
    );
  }

  const release = installation.selected;
  const declarations = [
    ["valueChanges", release.inputs.map(({ id }) => id)],
    ["serverChanges", release.servers.map(({ name }) => name)],
    ["skillChanges", release.skills.map(({ name }) => name)],
  ] as const;
  for (const [group, names] of declarations) {
    const unknown = Object.keys(request[group]).find((name) => !names.includes(name));
    if (unknown !== undefined) return invalidField(group + "." + unknown);
  }
  return { request };
}

export function packageConfigurationEdit(
  installation: PluginInstallation,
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
  edit: PackageConfigurationEdit | undefined;
  title: string;
  busy: boolean;
  error: string;
  finalFocus: ModalContainerProps["finalFocus"];
  onClose(): void;
  onChange(edit: PackageConfigurationEdit): void;
  onSave(request: ConfigurePluginRequest): void;
}) {
  const t = useT();
  const body = useRef<HTMLDivElement>(null);
  const errorMessage = useRef<HTMLDivElement>(null);
  const jsonField = useRef<HTMLTextAreaElement>(null);
  const jsonErrorId = useId();
  const [jsonError, setJsonError] = useState("");
  const draft = edit?.draft;
  const mode = draft?.kind;
  const previousMode = useRef(mode);
  const form = draft?.kind === "form" ? draft.changes : undefined;
  const json = draft?.kind === "json" ? draft : undefined;
  const installation = edit?.installation;
  const release = installation?.selected;
  const initialFocus = () =>
    body.current?.querySelector<HTMLElement>(
      '[data-slot="input"], [data-slot="textarea"], [role="switch"]',
    );
  useLayoutEffect(() => {
    if (mode && previousMode.current && previousMode.current !== mode) initialFocus()?.focus();
    previousMode.current = mode;
  }, [mode]);
  useLayoutEffect(() => {
    if (jsonError) jsonField.current?.focus();
  }, [jsonError]);
  useLayoutEffect(() => {
    if (error) errorMessage.current?.scrollIntoView({ block: "nearest" });
  }, [error]);

  const invalidInputs = new Set<string>();
  for (const [name, change] of Object.entries(form?.valueChanges ?? {})) {
    if (validateWire("PluginValueChange", change, "request").length > 0) invalidInputs.add(name);
  }
  const formChanged = !!form && Object.values(form).some((group) => Object.keys(group).length > 0);

  function readCurrentJson() {
    if (!edit || !json) return;
    const result = readJsonChanges(t, edit.installation, json.source);
    if ("request" in result) return result.request;
    if (result.error === jsonError) jsonField.current?.focus();
    setJsonError(result.error);
  }

  function switchEditor() {
    if (!edit) return;
    if (form) {
      setJsonError("");
      onChange({
        ...edit,
        draft: { kind: "json", source: JSON.stringify(form, null, 2) },
      });
      return;
    }
    const request = readCurrentJson();
    if (request) {
      setJsonError("");
      const { valueChanges, serverChanges, skillChanges } = request;
      changeForm({ valueChanges, serverChanges, skillChanges });
    }
  }

  function changeForm(changes: ConfigurationChanges) {
    if (edit) onChange({ ...edit, draft: { kind: "form", changes } });
  }

  return (
    <Modal
      open={edit !== undefined}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <Modal.Backdrop isDismissable={!busy} isKeyboardDismissDisabled={!!busy}>
        <Modal.Container initialFocus={initialFocus} finalFocus={finalFocus}>
          <Modal.Dialog>
            <form
              onSubmit={(event) => {
                event.preventDefault();
                if (!edit || busy) return;
                if (json) {
                  const request = readCurrentJson();
                  if (request) onSave(request);
                  return;
                }
                if (!formChanged || !form) return;
                if (invalidInputs.size > 0) {
                  body.current
                    ?.querySelector<HTMLElement>(
                      'input[aria-invalid="true"], textarea[aria-invalid="true"]',
                    )
                    ?.focus();
                  return;
                }
                onSave(configureRequest(edit.installation, form));
              }}
              style={{ display: "contents" }}
            >
              <Modal.CloseTrigger aria-label={t("common.close")} disabled={!!busy} />
              <Modal.Header>
                <Modal.Heading>{title}</Modal.Heading>
              </Modal.Header>
              <Modal.Body ref={body} {...stylex.props(styles.sections)}>
                <Modal.Description>
                  {edit && t("packages.configuration.scope", { runtime: edit.runtime })}
                </Modal.Description>
                {form && installation && release && (
                  <>
                    {release.inputs.length > 0 && (
                      <FormSection title={t("packages.configuration.parameters")}>
                        {release.inputs.map((input) => (
                          <ConfigurationInput
                            key={input.id}
                            input={input}
                            initial={installation.inputStates[input.id]}
                            change={getChange(form.valueChanges, input.id)}
                            busy={busy}
                            invalid={invalidInputs.has(input.id)}
                            onChange={(change) =>
                              changeForm({
                                ...form,
                                valueChanges: updateDraft(form.valueChanges, input.id, change),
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
                      changes={form.serverChanges}
                      busy={busy}
                      onChange={(serverChanges) => changeForm({ ...form, serverChanges })}
                    />
                    <ComponentSwitches
                      title={t("tools.family.skills")}
                      components={release.skills}
                      disabledNames={installation.disabledSkills}
                      changes={form.skillChanges}
                      busy={busy}
                      onChange={(skillChanges) => changeForm({ ...form, skillChanges })}
                    />
                  </>
                )}
                {edit && json && (
                  <div {...stylex.props(styles.input)}>
                    <FormField label={t("packages.configuration.jsonChanges")}>
                      <TextArea
                        ref={jsonField}
                        name="configurationChanges"
                        rows={12}
                        value={json.source}
                        aria-describedby={jsonError ? jsonErrorId : undefined}
                        onChange={(event) => {
                          setJsonError("");
                          onChange({
                            ...edit,
                            draft: { kind: "json", source: event.target.value },
                          });
                        }}
                        aria-invalid={!!jsonError || undefined}
                        readOnly={busy}
                        aria-disabled={busy || undefined}
                        spellCheck={false}
                        autoCorrect="off"
                        autoCapitalize="none"
                        {...stylex.props(vocab.mono)}
                      />
                    </FormField>
                    {jsonError && (
                      <span
                        id={jsonErrorId}
                        role="alert"
                        {...stylex.props(styles.fieldError, type.uiSm)}
                      >
                        {jsonError}
                      </span>
                    )}
                  </div>
                )}
                {error && (
                  <Alert ref={errorMessage} status="danger">
                    <Alert.Indicator />
                    <Alert.Content>
                      <Alert.Description>{error}</Alert.Description>
                    </Alert.Content>
                  </Alert>
                )}
              </Modal.Body>
              <Modal.Footer>
                {edit && (
                  <Button
                    type="button"
                    variant="ghost"
                    disabled={busy}
                    onClick={switchEditor}
                    {...stylex.props(styles.editorSwitch)}
                  >
                    {t(
                      json
                        ? "packages.configuration.backToForm"
                        : "packages.configuration.advancedJson",
                    )}
                  </Button>
                )}
                <Button type="button" disabled={busy} onClick={onClose} variant="secondary">
                  {t("common.cancel")}
                </Button>
                <Button
                  type="submit"
                  disabled={!json && !formChanged}
                  variant="primary"
                  isPending={busy}
                >
                  {t("packages.save")}
                </Button>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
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
    value,
    placeholder,
    "aria-invalid": invalid || undefined,
    "aria-describedby": invalid ? errorId : undefined,
    readOnly: busy,
    "aria-disabled": busy || undefined,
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
          <TextArea
            {...field}
            rows={1}
            {...stylex.props(vocab.mono, vocab.autosize, styles.multiline)}
          />
        ) : (
          <Input
            {...field}
            type={input.secret ? "password" : "text"}
            {...stylex.props(vocab.mono)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && isImeKey(event.nativeEvent)) event.preventDefault();
            }}
          />
        )}
      </FormField>
      {stored && (
        <Button
          type="button"
          disabled={busy}
          aria-label={t(
            clearing
              ? "packages.configuration.keepValueFor"
              : "packages.configuration.clearValueFor",
            { name: input.id },
          )}
          onClick={() => onChange(clearing ? undefined : { type: "clear" })}
          variant="ghost"
          size="sm"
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
  changes: Readonly<Record<string, PluginComponentChange>>;
  busy: boolean;
  onChange(changes: Readonly<Record<string, PluginComponentChange>>): void;
}) {
  if (components.length === 0) return null;
  return (
    <FormSection title={title}>
      {components.map(({ name }) => {
        const enabled = !disabledNames.includes(name);
        const change = getChange(changes, name);
        return (
          <div key={name} {...stylex.props(styles.toggle, type.uiMd)}>
            <span>{name}</span>
            <Switch
              checked={change === undefined ? enabled : change === "enable"}
              disabled={busy}
              onCheckedChange={(checked) => {
                const next = checked ? "enable" : "disable";
                onChange(updateDraft(changes, name, checked === enabled ? undefined : next));
              }}
            >
              <Switch.Content aria-label={name}>
                <Switch.Control>
                  <Switch.Thumb />
                </Switch.Control>
              </Switch.Content>
            </Switch>
          </div>
        );
      })}
    </FormSection>
  );
}
