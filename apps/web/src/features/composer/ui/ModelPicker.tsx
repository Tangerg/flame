import type { SessionModel } from "@flame/runtime-client/wire";
import {
  useActiveSessionId,
  useAgentSessionSummary,
  useSetSessionModel,
} from "@/features/agent/public/session";
import { failureText } from "@/lib/rpcErrors";
import { tupleKey } from "@/lib/tupleKey";
import * as stylex from "@stylexjs/stylex";
import { useMemo, useState } from "react";
import { useT } from "@/lib/i18n/index";
import { useHeld } from "@/lib/useHeld";
import { Icon } from "@/ui/index";
import {
  RankedCatalogPicker,
  ToolButton,
  useChoiceFocus,
  Notice,
  Button,
  ProviderIcon,
  ToggleButtonGroup,
  ToggleButton,
  Tooltip,
  vocab,
} from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { color, motion, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useSettingsPaneForIntent } from "@/features/settings/public/intent";
import { useModelCatalog } from "@/features/providers/public/queries";
import { reasoningEffortLabel } from "@/features/providers/public/reasoningEffort";
import { useRecentModelsStore } from "@/features/composer/adapters/recentModels";
import { useSelectedModelSelection } from "@/features/composer/public/selectedModel";
import { useComposer } from "@/features/composer/public/composer";
import { useComposerChoiceOrigin } from "./choiceOrigin";
import { modelPickerDetails } from "./ModelPickerDetails";

const appear = stylex.keyframes({ from: { opacity: 0 } });
// After this it is better to offer the choice without the name of the model.
const NAME_WITHIN_MS = 800;

const styles = stylex.create({
  unnamed: { visibility: "hidden" },
  named: { animationName: appear, animationDuration: motion.med },
  configureAction: { paddingInline: space.s2, gap: space.s1_5 },
  secondaryAction: { color: color.muted },
  unavailable: {
    color: color.muted,
    overflowWrap: "anywhere",
    padding: space.s1,
  },
  effort: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    flexWrap: "wrap",
    gap: space.s1,
    width: "100%",
    color: color.muted,
  },
  effortLabel: { paddingInlineStart: space.s2 },
  levels: {
    flexWrap: "wrap",
    justifyContent: "start",
    gap: space.s0_5,
    maxWidth: "100%",
    maxHeight: "5.5rem",
    overflowY: "auto",
    padding: space.s0_5,
  },
  level: {
    minWidth: "max(2rem, var(--control-target-min))",
    minHeight: "var(--control-target-min)",
    maxWidth: "100%",
    paddingInline: space.s1,
    outline: { ":focus-visible": "var(--focus-ring)" },
    outlineOffset: "var(--focus-inset-offset)",
    boxShadow: { ":focus-visible": "none" },
  },
});

export function ModelPicker() {
  const providersPane = useSettingsPaneForIntent("model-providers");
  const t = useT();
  const workspace = useWorkspace();
  const { data: catalog, isPending, isError, isFetching, refetch } = useModelCatalog();
  const models = catalog?.models;
  const readFailed = isError || Boolean(catalog?.failures.length);
  const emptyCatalog = models?.length === 0 && !readFailed;
  const selection = useSelectedModelSelection();
  const selected = selection?.model;
  const recent = useRecentModelsStore((state) => state.recent);
  const remember = useRecentModelsStore((state) => state.remember);
  const composer = useComposer();
  const popup = useChoiceFocus(useComposerChoiceOrigin());
  const sessionId = useActiveSessionId();
  const { data: session, isPending: sessionPending } = useAgentSessionSummary(
    sessionId || undefined,
  );
  const setSessionModel = useSetSessionModel();
  const setUnassignedModel = composer.useSetUnassignedModel();
  const [saving, setSaving] = useState(false);
  const defaults = session?.defaults;
  const disabled = saving || Boolean(sessionId && !defaults);
  function setModel(choice: SessionModel) {
    if (disabled) return;
    if (!sessionId) {
      setUnassignedModel(choice);
      return;
    }
    if (!defaults) return;
    const previous = defaults.model;
    const model =
      previous && previous.provider === choice.provider && previous.model === choice.model
        ? { ...previous, ...choice }
        : choice;
    setSaving(true);
    void setSessionModel({ sessionId, version: defaults.version, model }).finally(() =>
      setSaving(false),
    );
  }
  const carriesImages = composer.useHasImages();
  const items = useMemo(() => {
    const showProvider = new Set(models?.map((model) => model.provider)).size > 1;
    return (models ?? []).map((model) => {
      const providerName = providerDisplayName(model.provider);
      return {
        id: tupleKey(model.provider, model.id),
        label: model.label,
        group: showProvider ? { id: model.provider, label: providerName } : undefined,
        leading: showProvider ? <ProviderIcon provider={model.provider} /> : undefined,
        keywords: [model.provider, model.id, providerName],
        active: model.provider === selection?.provider && model.id === selection.modelId,
        warning:
          carriesImages && model.rejectsInput("image")
            ? t("composer.attachImage.unsupported")
            : undefined,
        model,
      };
    });
  }, [models, selection, carriesImages, t]);

  const selectionUnlisted =
    selection &&
    !selected &&
    catalog &&
    !isError &&
    !catalog.failures.some(({ provider }) => provider === selection.provider);
  const switchLabel = t("composer.switchModel");
  const effort =
    selected && selected.reasoningLevels.length > 1 ? selection.reasoningEffort : undefined;
  const detail = effort === undefined ? undefined : reasoningEffortLabel(effort, t);
  const label = selected?.label ?? selection?.modelId ?? switchLabel;
  const naming = !selected && (isPending || (sessionId !== "" && sessionPending));
  const [namedAtOnce] = useState(!naming);
  const overdue = useHeld(naming, NAME_WITHIN_MS);
  const provider = selection && providerDisplayName(selection.provider);
  const title = selection
    ? [
        label,
        provider && !label.startsWith(provider) && provider,
        detail && `${t("composer.reasoningEffort")} ${detail}`,
        selectionUnlisted && t("composer.model.unavailable"),
      ]
        .filter(Boolean)
        .join(" · ")
    : undefined;
  const refreshLabel = t(readFailed ? "common.retry" : "composer.models.refresh");
  const configureLabel = t("providers.setup.action");
  const refreshButton = (
    <Button
      aria-label={refreshLabel}
      onClick={() => void refetch()}
      variant={readFailed ? "tertiary" : "ghost"}
      isIconOnly={!readFailed}
      size="sm"
      {...stylex.props(!readFailed && styles.secondaryAction)}
      isPending={isFetching}
    >
      <Icon name="refresh" />
      {readFailed && refreshLabel}
    </Button>
  );

  return (
    <RankedCatalogPicker
      popupRef={popup.popupRef}
      onOpenChange={popup.onOpenChange}
      finalFocus={popup.finalFocus}
      items={items}
      recent={{
        label: t("composer.model.recent"),
        ids: recent.map(({ provider, id }) => tupleKey(provider, id)),
      }}
      details={{
        label: ({ label }) => t("composer.model.details", { model: label }),
        title: t("composer.model.details.action"),
        backLabel: t("composer.model.details.back"),
        render: ({ model }) => modelPickerDetails(model, t),
      }}
      label={switchLabel}
      placeholder={t("composer.model.search.placeholder")}
      emptyLabel={
        isPending
          ? t("common.loading")
          : emptyCatalog
            ? t("composer.models.none")
            : models?.length
              ? t("composer.model.search.empty")
              : null
      }
      feedback={
        <>
          {selectionUnlisted && (
            <div role="status" {...stylex.props(styles.unavailable, typeStep.uiSm)}>
              <bdi>{label}</bdi> · {t("composer.model.unavailable")}
            </div>
          )}
          {isError ? (
            <Notice status="warning">{t("composer.models.error")}</Notice>
          ) : (
            catalog?.failures.map(({ provider, error }) => (
              <Notice key={provider} status="warning">
                {providerDisplayName(provider)} · {failureText(error, t("composer.models.error"))}
              </Notice>
            ))
          )}
        </>
      }
      actions={
        <>
          {selected && effort !== undefined && (
            <div {...stylex.props(styles.effort, typeStep.uiSm)}>
              <span {...stylex.props(styles.effortLabel)}>{t("composer.reasoningEffort")}</span>
              <ToggleButtonGroup
                aria-label={t("composer.switchReasoningEffort")}
                className={stylex.props(styles.levels).className}
                size="sm"
                isDetached
                disabled={disabled}
                disallowEmptySelection
                value={[effort]}
                onValueChange={([next]) => {
                  if (next === undefined) return;
                  popup.resumeOnClose();
                  setModel({
                    provider: selected.provider,
                    model: selected.id,
                    reasoningEffort: next,
                  });
                }}
              >
                {selected.reasoningLevels.map((level) => (
                  <ToggleButton
                    key={level}
                    value={level}
                    variant="ghost"
                    className={stylex.props(styles.level, typeStep.uiSm).className}
                  >
                    <span {...stylex.props(vocab.truncate)}>{reasoningEffortLabel(level, t)}</span>
                  </ToggleButton>
                ))}
              </ToggleButtonGroup>
            </div>
          )}
          <Button
            variant={emptyCatalog ? "tertiary" : "ghost"}
            size="sm"
            {...stylex.props(
              styles.configureAction,
              !emptyCatalog && styles.secondaryAction,
              typeStep.uiSm,
            )}
            onClick={() =>
              openWorkspaceSettingsPane(
                workspace,
                providersPane,
                popup.trigger.ref.current ?? undefined,
              )
            }
          >
            <Icon name="settings" size="sm" />
            {configureLabel}
          </Button>
          {readFailed ? (
            refreshButton
          ) : (
            <Tooltip>
              {refreshButton}
              <Tooltip.Content>{refreshLabel}</Tooltip.Content>
            </Tooltip>
          )}
        </>
      }
      clearLabel={t("common.clearSearch")}
      onSelect={({ model }) => {
        popup.resumeOnClose();
        remember({ provider: model.provider, id: model.id });
        const reasoningEffort = model.reasoningLevelOrDefault(selection?.reasoningEffort);
        setModel({
          provider: model.provider,
          model: model.id,
          ...(reasoningEffort ? { reasoningEffort } : {}),
        });
      }}
      trigger={
        <ToolButton
          {...popup.trigger}
          {...stylex.props(!namedAtOnce && (naming && !overdue ? styles.unnamed : styles.named))}
          actionLabel={detail ? t("composer.modelOptions") : switchLabel}
          detail={detail}
          disabled={disabled}
          aria-busy={naming || saving || undefined}
          hint={title}
          label={label}
        />
      }
      placement="top end"
    />
  );
}
