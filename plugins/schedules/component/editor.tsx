import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import {
  Button,
  Checkbox,
  FormActions,
  FormRow,
  FormSection,
  FormField,
  Select,
  TextArea,
  ListBox,
  Label,
  Input,
  vocab,
  Modal,
} from "@flame/ui";
import { selection, modelKey, DEFAULT_CHOICE } from "./useSchedules";
import { type Edit } from "./types";
import { type ScheduleState, type Translate } from "./useSchedules";

// A model that is no longer offered stays selectable under its saved name, so
// opening an existing schedule never silently changes its model.
function modelOptions(
  t: Translate,
  models: ScheduleState["models"],
  selectedKey: string,
  selectedModel: ScheduleState["selectedModel"],
  saved: Edit["draft"]["modelSelection"],
) {
  const options = [
    { value: DEFAULT_CHOICE, label: t("model.default") },
    ...models
      .filter((model) => !model.deprecated)
      .map((model) => ({
        value: modelKey(model.provider, model.id),
        label: `${model.provider} / ${model.displayName ?? model.id}`,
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
) {
  const levels = selectedModel?.capabilities?.reasoningLevels ?? [];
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

export function ScheduleEditor({
  t,
  edit,
  feedback,
  busy,
  canSave,
  titleElement,
  resolveOpener,
  cancelTask,
  save,
  patch,
  projectScoped,
  selectedKey,
  models,
  selectedModel,
  currentModels,
  setModelRefresh,
}: Pick<
  ScheduleState,
  | "t"
  | "busy"
  | "canSave"
  | "titleElement"
  | "resolveOpener"
  | "cancelTask"
  | "save"
  | "patch"
  | "projectScoped"
  | "selectedKey"
  | "models"
  | "selectedModel"
  | "currentModels"
  | "setModelRefresh"
> & { edit: Edit; feedback: ReactNode }) {
  const { draft } = edit;
  return (
    <Modal
      open
      onOpenChange={(open) => {
        if (!open) cancelTask();
      }}
    >
      <Modal.Backdrop isDismissable={!busy} isKeyboardDismissDisabled={!!busy}>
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
                disabled={!!busy}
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
              <Modal.Body>
                <FormField label={t("field.title")}>
                  <Input
                    ref={titleElement}
                    aria-label={t("field.title")}
                    value={draft.title}
                    disabled={busy}
                    onChange={(event) => patch("title", event.target.value)}
                  />
                </FormField>
                <FormField label={t("field.instructions")}>
                  <TextArea
                    aria-label={t("field.instructions")}
                    value={draft.instructions}
                    disabled={busy}
                    rows={4}
                    onChange={(event) =>
                      patch("instructions", event.target.value)
                    }
                  />
                </FormField>
                <FormSection title={t("editor.section.timing.title")}>
                  <FormRow>
                    <FormField label={t("field.cron")}>
                      <Input
                        aria-label={t("field.cron")}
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
                    <FormField label={t("field.timeZone")}>
                      <Input
                        aria-label={t("field.timeZone")}
                        value={draft.timeZone}
                        disabled={busy}
                        onChange={(event) =>
                          patch("timeZone", event.target.value)
                        }
                      />
                    </FormField>
                  </FormRow>
                  {!projectScoped && (
                    <FormField label={t("field.project")}>
                      <Input
                        value={draft.projectId ?? ""}
                        disabled={busy}
                        onChange={(event) =>
                          patch("projectId", event.target.value)
                        }
                      />
                    </FormField>
                  )}
                  <FormField label={t("field.workspace")}>
                    <Input
                      aria-label={t("field.workspace")}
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
                </FormSection>
                <FormSection title={t("editor.section.execution.title")}>
                  <FormRow>
                    <FormField label={t("field.model")}>
                      <Select
                        value={selectedKey}
                        disabled={busy}
                        onValueChange={(key) =>
                          patch(
                            "modelSelection",
                            selection(
                              models.find(
                                (model) =>
                                  modelKey(model.provider, model.id) === key,
                              ),
                            ),
                          )
                        }
                        items={modelOptions(
                          t,
                          models,
                          selectedKey,
                          selectedModel,
                          draft.modelSelection,
                        )}
                      >
                        <Select.Trigger aria-label={t("field.model")}>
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
                    <FormField label={t("field.reasoning")}>
                      <Select
                        value={
                          draft.modelSelection.reasoningEffort || DEFAULT_CHOICE
                        }
                        disabled={busy || !draft.modelSelection.model}
                        onValueChange={(value) =>
                          patch("modelSelection", {
                            ...draft.modelSelection,
                            reasoningEffort:
                              value === null || value === DEFAULT_CHOICE
                                ? ""
                                : value,
                          })
                        }
                        items={reasoningOptions(
                          t,
                          selectedModel,
                          draft.modelSelection.reasoningEffort,
                        )}
                      >
                        <Select.Trigger aria-label={t("field.reasoning")}>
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
                  </FormRow>
                  <FormActions
                    label={t("models.refresh")}
                    feedback={
                      currentModels?.error && (
                        <p role="alert">
                          {t("models.error", { error: currentModels.error })}
                        </p>
                      )
                    }
                  >
                    <Button
                      aria-busy={currentModels?.loading}
                      disabled={busy || currentModels?.loading}
                      onClick={() => setModelRefresh((value) => value + 1)}
                      variant="ghost"
                      isPending={currentModels?.loading && !busy}
                    >
                      {currentModels?.loading
                        ? t("models.refreshing")
                        : t("models.refresh")}
                    </Button>
                  </FormActions>
                </FormSection>
              </Modal.Body>
              <Modal.Footer>
                <Button
                  variant="secondary"
                  disabled={busy}
                  onClick={cancelTask}
                >
                  {t("cancel")}
                </Button>
                <Button variant="primary" type="submit" disabled={!canSave}>
                  {t("command.save")}
                </Button>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
