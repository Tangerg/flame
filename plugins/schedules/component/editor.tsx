import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, type ReactNode } from "react";
import { Refresh } from "@flame/icons/react";
import {
  Button,
  Checkbox,
  FormRow,
  FormField,
  Icon,
  Select,
  TextArea,
  ListBox,
  Label,
  Input,
  Tooltip,
  vocab,
  Modal,
} from "@flame/ui";
import { selection, modelKey, DEFAULT_CHOICE } from "./useSchedules";
import { type Edit } from "./types";
import { type ScheduleState, type Translate } from "./useSchedules";

interface Option {
  value: string;
  label: string;
}

// A model that is no longer offered stays selectable under its saved name, so
// opening an existing schedule never silently changes its model.
function modelOptions(
  t: Translate,
  models: ScheduleState["models"],
  selectedKey: string,
  selectedModel: ScheduleState["selectedModel"],
  saved: Edit["draft"]["modelSelection"],
): Option[] {
  const options = [
    { value: DEFAULT_CHOICE, label: t("model.default") },
    ...models
      .filter((model) => !model.deprecated)
      .map((model) => ({
        value: modelKey(model.provider, model.model),
        label: `${model.provider} / ${model.name}`,
      })),
  ];
  if (
    selectedKey !== DEFAULT_CHOICE &&
    (!selectedModel || selectedModel.deprecated)
  )
    options.push({
      value: selectedKey,
      label: t("model.existing", {
        provider: saved.provider,
        model: saved.model,
        state: selectedModel?.deprecated
          ? t("model.deprecated")
          : t("model.unavailable"),
      }),
    });
  return options;
}

function reasoningOptions(
  t: Translate,
  selectedModel: ScheduleState["selectedModel"],
  effort: string,
): Option[] {
  const levels = selectedModel?.capabilities.efforts ?? [];
  const options = [
    { value: DEFAULT_CHOICE, label: t("reasoning.default") },
    ...levels.map((value) => ({ value, label: value })),
  ];
  if (effort && !levels.includes(effort))
    options.push({
      value: effort,
      label: t("reasoning.unavailable", { effort }),
    });
  return options;
}

function projectOptions(
  t: Translate,
  projects: ScheduleState["projects"],
  current: ScheduleState["currentProject"],
  selected: string | undefined,
): Option[] {
  const options = [
    { value: DEFAULT_CHOICE, label: t("project.none") },
    ...(projects?.items ?? []).map(({ id, name }) => ({
      value: id,
      label: name,
    })),
  ];
  if (selected && !options.some(({ value }) => value === selected))
    options.push({
      value: selected,
      label:
        current?.id === selected
          ? current.name
          : t(projects ? "project.unlisted" : "project.reading"),
    });
  return options;
}

function ChoiceField({
  label,
  hint,
  error,
  action,
  options,
  value,
  disabled,
  onChange,
}: {
  label: string;
  hint?: ReactNode;
  error?: ReactNode;
  action?: ReactNode;
  options: Option[];
  value: string;
  disabled: boolean;
  onChange(value: string): void;
}) {
  return (
    <FormField label={label} hint={hint} error={error} action={action}>
      <Select
        value={value}
        disabled={disabled}
        onValueChange={(next) => next !== null && onChange(next)}
        items={options}
      >
        <Select.Trigger aria-label={label}>
          <Select.Value />
          <Select.Indicator />
        </Select.Trigger>
        <Select.Popover>
          <ListBox>
            {(option) => (
              <ListBox.Item
                id={option.value}
                textValue={option.label}
                disabled={option.disabled}
              >
                {option.label}
                <ListBox.ItemIndicator />
              </ListBox.Item>
            )}
          </ListBox>
        </Select.Popover>
      </Select>
    </FormField>
  );
}

export function ScheduleEditor({
  t,
  edit,
  feedback,
  outcome,
  command,
  busy,
  canSave,
  titleElement,
  resolveOpener,
  cancelTask,
  save,
  patch,
  choosesProject,
  projects,
  currentProject,
  selectedKey,
  models,
  selectedModel,
  currentModels,
  setModelRefresh,
}: Pick<
  ScheduleState,
  | "t"
  | "outcome"
  | "command"
  | "busy"
  | "canSave"
  | "titleElement"
  | "resolveOpener"
  | "cancelTask"
  | "save"
  | "patch"
  | "choosesProject"
  | "projects"
  | "currentProject"
  | "selectedKey"
  | "models"
  | "selectedModel"
  | "currentModels"
  | "setModelRefresh"
> & { edit: Edit; feedback: ReactNode }) {
  const { draft } = edit;
  const body = useRef<HTMLDivElement>(null);
  const refused = outcome?.kind === "problem" ? outcome.field : undefined;
  const refusal = (field: keyof Edit["draft"]) =>
    refused === field && outcome?.kind === "problem" ? outcome.text : undefined;
  useLayoutEffect(() => {
    if (refused && !busy)
      body.current
        ?.querySelector<HTMLElement>('[aria-invalid="true"]')
        ?.focus();
  }, [refused, busy]);
  return (
    <Modal
      open
      onOpenChange={(open) => {
        if (!open) cancelTask();
      }}
    >
      <Modal.Backdrop
        isDismissable={!command}
        isKeyboardDismissDisabled={!!command}
      >
        <Modal.Container
          size="lg"
          initialFocus={titleElement}
          finalFocus={resolveOpener}
        >
          <Modal.Dialog>
            <form
              onSubmit={(event) => {
                event.preventDefault();
                save();
              }}
              style={{ display: "contents" }}
            >
              <Modal.CloseTrigger
                aria-label={t("editor.close")}
                disabled={!!command}
              />
              <Modal.Header>
                <Modal.Heading>
                  {edit.basis
                    ? t("editor.edit.title", {
                        title: edit.basis.title || t("editor.edit.untitled"),
                      })
                    : t("editor.new.title")}
                </Modal.Heading>
              </Modal.Header>
              <Modal.Body ref={body}>
                {feedback}
                <FormField label={t("field.title")}>
                  <Input
                    ref={titleElement}
                    value={draft.title}
                    disabled={busy}
                    onChange={(event) => patch("title", event.target.value)}
                  />
                </FormField>
                <FormField label={t("field.instructions")}>
                  <TextArea
                    value={draft.instructions}
                    disabled={busy}
                    rows={4}
                    onChange={(event) =>
                      patch("instructions", event.target.value)
                    }
                    {...stylex.props(vocab.autosize)}
                  />
                </FormField>
                <FormRow>
                  <FormField
                    label={t("field.cron")}
                    hint={t("field.cron.hint")}
                    error={refusal("cron")}
                  >
                    <Input
                      placeholder="0 9 * * 1"
                      value={draft.cron}
                      disabled={busy}
                      onChange={(event) => patch("cron", event.target.value)}
                      spellCheck={false}
                      autoCorrect="off"
                      autoCapitalize="none"
                      {...stylex.props(vocab.mono)}
                    />
                  </FormField>
                  <FormField
                    label={t("field.timeZone")}
                    error={refusal("timeZone")}
                  >
                    <Input
                      placeholder="Asia/Shanghai"
                      value={draft.timeZone}
                      disabled={busy}
                      onChange={(event) =>
                        patch("timeZone", event.target.value)
                      }
                      spellCheck={false}
                      autoCorrect="off"
                      autoCapitalize="none"
                    />
                  </FormField>
                </FormRow>
                {choosesProject && (
                  <ChoiceField
                    label={t("field.project")}
                    hint={projects?.error}
                    error={refusal("projectId")}
                    value={draft.projectId || DEFAULT_CHOICE}
                    disabled={busy}
                    onChange={(value) =>
                      patch("projectId", value === DEFAULT_CHOICE ? "" : value)
                    }
                    options={projectOptions(
                      t,
                      projects,
                      currentProject,
                      draft.projectId,
                    )}
                  />
                )}
                <FormField label={t("field.workspace")} error={refusal("cwd")}>
                  <Input
                    placeholder={t("field.workspace.placeholder")}
                    value={draft.cwd}
                    disabled={busy}
                    onChange={(event) => patch("cwd", event.target.value)}
                    spellCheck={false}
                    autoCorrect="off"
                    autoCapitalize="none"
                    {...stylex.props(vocab.mono)}
                  />
                </FormField>
                <FormRow>
                  <ChoiceField
                    label={t("field.model")}
                    hint={
                      currentModels?.error &&
                      t("models.error", { error: currentModels.error })
                    }
                    error={refusal("modelSelection")}
                    action={
                      <Tooltip.Button
                        aria-label={t("models.refresh")}
                        variant="ghost"
                        isIconOnly
                        disabled={busy}
                        isPending={currentModels?.loading && !busy}
                        onClick={() => setModelRefresh((value) => value + 1)}
                      >
                        <Icon glyph={Refresh} size="md" />
                      </Tooltip.Button>
                    }
                    value={selectedKey}
                    disabled={busy}
                    onChange={(key) =>
                      patch(
                        "modelSelection",
                        selection(
                          models.find(
                            (model) =>
                              modelKey(model.provider, model.model) === key,
                          ),
                        ),
                      )
                    }
                    options={modelOptions(
                      t,
                      models,
                      selectedKey,
                      selectedModel,
                      draft.modelSelection,
                    )}
                  />
                  <ChoiceField
                    label={t("field.reasoning")}
                    value={
                      draft.modelSelection.reasoningEffort || DEFAULT_CHOICE
                    }
                    disabled={busy || !draft.modelSelection.model}
                    onChange={(value) =>
                      patch("modelSelection", {
                        ...draft.modelSelection,
                        reasoningEffort: value === DEFAULT_CHOICE ? "" : value,
                      })
                    }
                    options={reasoningOptions(
                      t,
                      selectedModel,
                      draft.modelSelection.reasoningEffort,
                    )}
                  />
                </FormRow>
                <Checkbox
                  checked={draft.enabled}
                  disabled={busy}
                  onCheckedChange={(value) => patch("enabled", value)}
                >
                  <Checkbox.Content>
                    <Checkbox.Control>
                      <Checkbox.Indicator />
                    </Checkbox.Control>
                    <Label>{t("status.enabled")}</Label>
                  </Checkbox.Content>
                </Checkbox>
              </Modal.Body>
              <Modal.Footer>
                <Button
                  variant="tertiary"
                  disabled={!!command}
                  onClick={cancelTask}
                >
                  {t("common.cancel")}
                </Button>
                <Button
                  variant="primary"
                  type="submit"
                  disabled={!canSave}
                  isPending={!!command && !command.recovering}
                >
                  {t(edit.basis ? "command.save" : "command.create")}
                </Button>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
