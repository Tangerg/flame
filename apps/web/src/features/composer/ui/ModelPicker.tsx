import { failureText } from "@/lib/rpcErrors";
import { tupleKey } from "@/lib/tupleKey";
import { useMemo } from "react";
import { fmtTokens } from "@/lib/format";
import { type Translate, useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { ProviderIcon, providerDisplayName } from "@/ui/index";
import { RailCatalogPicker, type CatalogPickerGroup } from "@/ui/index";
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
import { useComposerChoicePopup } from "@/features/composer/ui/useComposerChoicePopup";
type Selection = NonNullable<ReturnType<typeof useSelectedModelSelection>>;

function modelItemId(model: SelectableModel): string {
  return tupleKey(model.provider, model.id);
}

const RECENT_GROUP_ID = "__recent";

function modelGroups(
  models: readonly SelectableModel[],
  selection: Selection | undefined,
  recent: readonly RecentModel[],
  carriesImages: boolean,
  t: Translate,
): CatalogPickerGroup[] {
  const byProvider = new Map<string, SelectableModel[]>();
  for (const model of models) {
    const items = byProvider.get(model.provider);
    if (items) items.push(model);
    else byProvider.set(model.provider, [model]);
  }

  const showProvider = byProvider.size > 1;
  const modelItem = (model: SelectableModel) => ({
    id: modelItemId(model),
    label: model.label,
    caption: showProvider ? providerDisplayName(model.provider) : undefined,
    title: modelCapabilities(model, t) || undefined,
    // Only the capability the draft depends on is spelled out; the rest stays in the hint.
    description:
      carriesImages && !model.acceptsInput("image")
        ? t("composer.attachImage.unsupported")
        : undefined,
    leading: <ProviderIcon provider={model.provider} size="md" />,
    keywords: [model.provider, model.id],
    active: model.provider === selection?.provider && model.id === selection.modelId,
  });

  const shelf = recent
    .map((entry) =>
      models.find((model) => model.provider === entry.provider && model.id === entry.id),
    )
    .filter((model): model is SelectableModel => model !== undefined);

  const providers = [...byProvider].map(([provider, items]) => ({
    id: provider,
    label: providerDisplayName(provider),
    leading: <ProviderIcon provider={provider} size="md" />,
    count: items.length,
    items: items.map(modelItem),
  }));

  return shelf.length > 0
    ? [
        {
          id: RECENT_GROUP_ID,
          label: t("composer.model.recent"),
          leading: <Icon name="history" size="md" />,
          count: shelf.length,
          items: shelf.map(modelItem),
        },
        ...providers,
      ]
    : providers;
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
  const groups = useMemo(
    () => modelGroups(models ?? [], selection, recent, carriesImages, t),
    [models, recent, selection, carriesImages, t],
  );
  const modelsByItemId = useMemo(
    () => new Map((models ?? []).map((model) => [modelItemId(model), model])),
    [models],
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
    <RailCatalogPicker
      anchor={popup.anchor}
      popupRef={popup.popupRef}
      onOpenChange={popup.onOpenChange}
      finalFocus={popup.finalFocus}
      groups={groups}
      openAtGroupId={
        selection && groups.some((group) => group.id === selection.provider)
          ? selection.provider
          : groups[0]?.id
      }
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
