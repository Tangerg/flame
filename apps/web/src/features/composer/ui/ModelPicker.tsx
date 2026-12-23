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
import { type Translate, useT } from "@/lib/i18n/index";
import { Icon, ProviderIcon } from "@/ui/index";
import {
  RankedCatalogPicker,
  type CatalogPickerGroup,
  Alert,
  Button,
  ToggleButtonGroup,
  ToggleButton,
  Tooltip,
  vocab,
} from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useSettingsPaneForIntent } from "@/features/settings/public/intent";
import { type SelectableModel } from "@/features/providers/public/queries";
import { useModelCatalog } from "@/features/providers/public/queries";
import { reasoningEffortLabel } from "@/features/providers/public/reasoningEffort";
import { useRecentModelsStore, type RecentModel } from "@/features/composer/adapters/recentModels";
import { AgentComposerChip } from "@/ui/agent/index";
import { useSelectedModelSelection } from "@/features/composer/public/selectedModel";
import { useComposer } from "@/features/composer/public/composer";
import { useComposerChoicePopup } from "@/features/composer/ui/composerToolbarPopup";
import { modelPickerDetails } from "@/features/composer/ui/ModelPickerDetails";

const styles = stylex.create({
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

type Selection = NonNullable<ReturnType<typeof useSelectedModelSelection>>;

function modelItemId(model: SelectableModel): string {
  return tupleKey(model.provider, model.id);
}

function modelGroups(
  models: ReadonlyMap<string, SelectableModel>,
  selection: Selection | undefined,
  recent: readonly RecentModel[],
  carriesImages: boolean,
  t: Translate,
): CatalogPickerGroup[] {
  const showProvider = new Set(Array.from(models.values(), (model) => model.provider)).size > 1;
  const modelItem = (id: string, model: SelectableModel) => {
    const providerName = providerDisplayName(model.provider);
    return {
      id,
      label: model.label,
      detailsLabel: t("composer.model.details", { model: model.label }),
      caption: showProvider ? providerName : undefined,
      warning:
        carriesImages && model.rejectsInput("image")
          ? t("composer.attachImage.unsupported")
          : undefined,
      leading: showProvider ? <ProviderIcon provider={model.provider} size="md" /> : undefined,
      keywords: [model.provider, model.id, providerName],
      active: model.provider === selection?.provider && model.id === selection.modelId,
    };
  };

  const recentIds = new Set(recent.map(({ provider, id }) => tupleKey(provider, id)));
  const recentItems = [...recentIds].flatMap((id) => {
    const model = models.get(id);
    return model ? [modelItem(id, model)] : [];
  });
  if (!showProvider) {
    if (!models.size) return [];
    const remaining = [...models].flatMap(([id, model]) =>
      recentIds.has(id) ? [] : [modelItem(id, model)],
    );
    return [{ id: "models", items: [...recentItems, ...remaining] }];
  }

  const providers = new Map<string, CatalogPickerGroup>();
  for (const [id, model] of models) {
    if (recentIds.has(id)) continue;
    const item = modelItem(id, model);
    const group = providers.get(model.provider);
    if (group) group.items.push(item);
    else {
      providers.set(model.provider, {
        id: `provider:${model.provider}`,
        label: providerDisplayName(model.provider),
        items: [item],
      });
    }
  }
  const groups = [...providers.values()];
  if (recentItems.length) {
    groups.unshift({ id: "recent", label: t("composer.model.recent"), items: recentItems });
  }
  return groups;
}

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
  // A choice updates recents immediately, but its row must stay put until the next opening.
  const [recent, setRecent] = useState<readonly RecentModel[]>([]);
  const remember = useRecentModelsStore((state) => state.remember);
  const composer = useComposer();
  const popup = useComposerChoicePopup();
  const sessionId = useActiveSessionId();
  const { data: session } = useAgentSessionSummary(sessionId || undefined);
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
  const modelsByItemId = useMemo(
    () => new Map((models ?? []).map((model) => [modelItemId(model), model])),
    [models],
  );
  const groups = useMemo(
    () => modelGroups(modelsByItemId, selection, recent, carriesImages, t),
    [modelsByItemId, recent, selection, carriesImages, t],
  );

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
  const resolvingLabel = selection !== undefined && !selected && isPending;
  const label = selected?.label ?? (resolvingLabel ? undefined : selection?.modelId) ?? switchLabel;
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
      <Icon name="loop" size="sm" />
      {readFailed && refreshLabel}
    </Button>
  );

  return (
    <RankedCatalogPicker
      popupRef={popup.popupRef}
      onOpenChange={(open) => {
        if (open) setRecent(useRecentModelsStore.getState().recent);
        popup.onOpenChange(open);
      }}
      finalFocus={popup.finalFocus}
      groups={groups}
      renderDetails={(item) => {
        const model = modelsByItemId.get(item.id);
        return model ? modelPickerDetails(model, t) : undefined;
      }}
      detailsText={t("composer.model.details.action")}
      backLabel={t("composer.model.details.back")}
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
            <Alert status="warning">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Description>{t("composer.models.error")}</Alert.Description>
              </Alert.Content>
            </Alert>
          ) : (
            catalog?.failures.map(({ provider, error }) => (
              <Alert key={provider} status="warning">
                <Alert.Indicator />
                <Alert.Content>
                  <Alert.Description>
                    {providerDisplayName(provider)} ·{" "}
                    {failureText(error, t("composer.models.error"))}
                  </Alert.Description>
                </Alert.Content>
              </Alert>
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
                  popup.resumeDraftAfterChoice();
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
      onSelect={(item) => {
        const model = modelsByItemId.get(item.id);
        if (!model) return;
        popup.resumeDraftAfterChoice();
        remember({ provider: model.provider, id: model.id });
        const reasoningEffort = model.reasoningLevelOrDefault(selection?.reasoningEffort);
        setModel({
          provider: model.provider,
          model: model.id,
          ...(reasoningEffort ? { reasoningEffort } : {}),
        });
      }}
      trigger={
        <AgentComposerChip
          {...popup.trigger}
          actionLabel={detail ? t("composer.modelOptions") : switchLabel}
          detail={detail}
          disabled={disabled}
          aria-busy={resolvingLabel || saving || undefined}
          hint={title}
          label={label}
        />
      }
      placement="top end"
    />
  );
}
