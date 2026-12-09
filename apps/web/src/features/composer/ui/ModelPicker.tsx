import { failureText } from "@/lib/rpcErrors";
import { tupleKey } from "@/lib/tupleKey";
import * as stylex from "@stylexjs/stylex";
import { useMemo } from "react";
import { type Translate, useT } from "@/lib/i18n/index";
import { Icon, ProviderIcon, RankedCatalogPicker, type CatalogPickerGroup } from "@/ui/index";
import { Alert, Button, Tooltip } from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { space } from "@flame/ui/tokens.stylex";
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
import { modelPickerDetails } from "@/features/composer/ui/ModelPickerDetails";

const styles = stylex.create({
  configureAction: { paddingInline: space.s1 },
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
  const recent = useRecentModelsStore((state) => state.recent);
  const remember = useRecentModelsStore((state) => state.remember);
  const composer = useComposer();
  const popup = useComposerChoicePopup();
  const setModel = composer.useSetModelPreference();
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
  const resolvingLabel = selection !== undefined && !selected && isPending;
  const label = selected?.label ?? (resolvingLabel ? undefined : selection?.modelId) ?? switchLabel;
  const refreshLabel = t(readFailed ? "common.retry" : "composer.models.refresh");
  const configureLabel = t("providers.setup.action");
  const refreshButton = (
    <Button
      aria-label={refreshLabel}
      onClick={() => void refetch()}
      variant={readFailed ? "tertiary" : "ghost"}
      isIconOnly={!readFailed}
      size="sm"
      isPending={isFetching}
    >
      <Icon name="loop" size="sm" />
      {readFailed && refreshLabel}
    </Button>
  );

  return (
    <RankedCatalogPicker
      popupRef={popup.popupRef}
      onOpenChange={popup.onOpenChange}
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
            <Alert status="default">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Description>
                  {label} · {t("composer.model.unavailable")}
                </Alert.Description>
              </Alert.Content>
            </Alert>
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
          <Button
            variant={emptyCatalog ? "tertiary" : "ghost"}
            size="sm"
            {...stylex.props(styles.configureAction)}
            onClick={() =>
              openWorkspaceSettingsPane(
                workspace,
                providersPane,
                popup.triggerRef.current ?? undefined,
              )
            }
          >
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
          ref={popup.triggerRef}
          actionLabel={switchLabel}
          aria-busy={resolvingLabel || undefined}
          variant="tertiary"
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
      placement="bottom start"
    />
  );
}
