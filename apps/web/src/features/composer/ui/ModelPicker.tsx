import { failureText } from "@/lib/rpcErrors";
import { tupleKey } from "@/lib/tupleKey";
import { useMemo } from "react";
import { fmtTokens } from "@/lib/format";
import { type Translate, useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { ProviderIcon, providerDisplayName } from "@/ui/index";
import { RankedCatalogPicker, type CatalogPickerGroup } from "@/ui/index";
import { Button, FormActions, SystemMessage } from "@flame/ui";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useSettingsPaneForIntent } from "@/features/settings/public/intent";
import { type SelectableModel } from "@/features/providers/public/queries";
import { useModelCatalog } from "@/features/providers/public/queries";
import { useRecentModelsStore, type RecentModel } from "@/features/composer/adapters/recentModels";
import { AgentComposerChip } from "@/ui/agent/index";
import { useSelectedModelSelection } from "@/features/composer/public/selectedModel";
import { useComposer } from "@/features/composer/public/composer";
import { useComposerChoicePopup } from "@/features/composer/ui/composerToolbarPopup";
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
      caption: showProvider ? providerName : undefined,
      title: modelCapabilities(model, t) || undefined,
      // Only the capability the draft depends on is spelled out; the rest stays in the hint.
      description:
        carriesImages && !model.acceptsInput("image")
          ? t("composer.attachImage.unsupported")
          : undefined,
      leading: <ProviderIcon provider={model.provider} size="md" />,
      keywords: [model.provider, model.id, providerName],
      active: model.provider === selection?.provider && model.id === selection.modelId,
    };
  };

  const recentIds = new Set(recent.map(({ provider, id }) => tupleKey(provider, id)));
  const recentItems = [...recentIds].flatMap((id) => {
    const model = models.get(id);
    return model ? [modelItem(id, model)] : [];
  });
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

function modelCapabilities(model: SelectableModel, t: Translate): string {
  const tokenLimits = model.tokenLimits;
  return [
    tokenLimits?.contextWindow !== undefined
      ? t("composer.model.contextWindow", { tokens: fmtTokens(tokenLimits.contextWindow) })
      : null,
    model.inputModalities.length > 0
      ? t("composer.model.inputModalities", { modalities: model.inputModalities.join(" + ") })
      : null,
    model.reasoning
      ? model.reasoningLevels.length > 0
        ? t("composer.model.reasoningLevels", { levels: model.reasoningLevels.join(" / ") })
        : t("composer.model.reasoning")
      : null,
    tokenLimits?.maxInputTokens !== undefined &&
    tokenLimits.maxInputTokens !== tokenLimits.contextWindow
      ? t("composer.model.maxInput", { tokens: fmtTokens(tokenLimits.maxInputTokens) })
      : null,
    tokenLimits?.maxOutputTokens !== undefined
      ? t("composer.model.maxOutput", { tokens: fmtTokens(tokenLimits.maxOutputTokens) })
      : null,
    model.outputModalities.length > 0
      ? t("composer.model.outputModalities", { modalities: model.outputModalities.join(" + ") })
      : null,
    model.toolUse ? t("composer.model.toolUse") : null,
    model.structuredOutput ? t("composer.model.structuredOutput") : null,
    model.knowledgeCutoff
      ? t("composer.model.knowledgeCutoff", { cutoff: model.knowledgeCutoff })
      : null,
  ]
    .filter((value): value is string => value !== null)
    .join(" · ");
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
  const recent = useRecentModelsStore((state) => state.recent);
  const remember = useRecentModelsStore((state) => state.remember);
  const composer = useComposer();
  const popup = useComposerChoicePopup();
  const setModel = composer.useSetModelPreference();
  const leading = composer.useAttachments("beforeEditor");
  const trailing = composer.useAttachments("afterEditor");
  const carriesImages = [...leading, ...trailing].some((part) => part.kind === "image");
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
  const resolvingLabel = selection !== undefined && !selected && isPending;
  const label = selected?.label ?? (resolvingLabel ? undefined : selection?.modelId) ?? switchLabel;

  return (
    <RankedCatalogPicker
      anchor={popup.anchor}
      popupRef={popup.popupRef}
      onOpenChange={popup.onOpenChange}
      finalFocus={popup.finalFocus}
      groups={groups}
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
            <SystemMessage>
              {label} · {t("composer.model.unavailable")}
            </SystemMessage>
          )}
          {isError ? (
            <SystemMessage variant="warning">{t("composer.models.error")}</SystemMessage>
          ) : (
            catalog?.failures.map(({ provider, error }) => (
              <SystemMessage key={provider} variant="warning">
                {providerDisplayName(provider)} · {failureText(error, t("composer.models.error"))}
              </SystemMessage>
            ))
          )}
        </>
      }
      footer={({ searchMiss, clearSearch }) => {
        const clear = searchMiss && Boolean(models?.length) && !readFailed;
        return (
          <FormActions label={switchLabel}>
            {emptyCatalog && (
              <Button
                variant="soft"
                size="sm"
                onClick={() => openWorkspaceSettingsPane(workspace, providersPane)}
              >
                {t("providers.setup.action")}
              </Button>
            )}
            <Button
              variant={clear || readFailed ? "soft" : "ghost"}
              size="sm"
              pending={!clear && isFetching}
              onClick={clear ? clearSearch : () => void refetch()}
            >
              {!clear && <Icon name="loop" size="sm" />}
              {t(
                clear
                  ? "common.clearSearch"
                  : readFailed
                    ? "common.retry"
                    : "composer.models.refresh",
              )}
            </Button>
          </FormActions>
        );
      }}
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
          ref={popup.triggerRef}
          actionLabel={switchLabel}
          aria-busy={resolvingLabel || undefined}
          variant="soft"
          title={
            selection
              ? `${label} · ${providerDisplayName(selection.provider)}${selectionUnlisted ? ` · ${t("composer.model.unavailable")}` : ""}`
              : undefined
          }
          shrink="gives"
          leading={
            selection ? (
              <ProviderIcon provider={selection.provider} size="composer" />
            ) : (
              <Icon name="server" size="composer" />
            )
          }
          label={label}
        />
      }
      side="top"
      align="start"
    />
  );
}
