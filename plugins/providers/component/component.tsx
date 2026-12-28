import {
  useEffect,
  useEffectEvent,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  defineComponent,
  confirmationIssue,
  isVersionConflict,
  SnapshotStatus,
  type WorkbenchContext,
  useTranslator,
} from "@flame/component-sdk";
import type { Provider, RoleModel } from "@flame/runtime-client/wire";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { Server } from "@flame/icons/react";
import {
  Announcement,
  Button,
  ConfirmDialog,
  DialogPresence,
  EmptyState,
  FilterBar,
  Notice,
  PanelSection,
  PinnedList,
  RecordGroup,
  SearchField,
  useFocusReturn,
} from "@flame/ui";
import { ConnectionDialog } from "./connectionDialog";
import { EmbeddingDialog } from "./embeddingDialog";
import { CommandFeedback } from "./feedback";
import {
  ProviderRow,
  standingOf,
  type ProviderTask,
  type Standing,
} from "./providerRow";
import { canEmbed, RoleRow } from "./roles";
import { ProviderSettings, ROLES, testOf, type RoleKind } from "./settings";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

export const Providers = defineComponent((source) => {
  const settings = new ProviderSettings(source);
  return function ProviderSettingsView({ context, locale }) {
    return (
      <ProvidersPane context={context} locale={locale} settings={settings} />
    );
  };
});

/** What a removal takes away. */
const removalOf = ({ connectionSource, credential }: Provider) => {
  if (connectionSource === "managed") return "managed";
  return credential.configured ? "saved" : "address";
};

function ProvidersPane({
  context,
  locale,
  settings,
}: {
  context: WorkbenchContext;
  locale: string;
  settings: ProviderSettings;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const t = useTranslator(CATALOGS, locale);
  const [attempt, setAttempt] = useState(0);
  const observe = useEffectEvent(() => settings.observe(context));
  useEffect(() => observe(), [settings, context.signal, attempt]);
  const [task, setTask] = useState<
    | { kind: ProviderTask; provider: Provider }
    | { kind: "embedding"; original: RoleModel; providers: Provider[] }
  >();
  const [said, setSaid] = useState<string>();
  const [search, setSearch] = useState("");
  const field = useRef<HTMLInputElement>(null);
  const controls = useRef(new Map<string, HTMLButtonElement>());
  const { openedFrom, finalFocus } = useFocusReturn();

  const { providers, models, utility, embedding, commands, outcomes } = state;
  const listed = providers.value;
  const usable = listed?.filter(
    ({ enabled, configured }) => enabled && configured,
  );
  const [cameToConnect, setCameToConnect] = useState(false);
  if (usable?.length === 0 && !cameToConnect) setCameToConnect(true);
  const isReady =
    cameToConnect &&
    usable?.some((provider) => outcomes.get(testOf(provider)) === "reachable");

  const query = search.trim().toLowerCase();
  const matches = (text: string) => text.toLowerCase().includes(query);
  const matchesRole = (role: RoleKind) =>
    matches(role) ||
    matches(t(`providers.${role}`)) ||
    matches(t("providers.roles"));
  const selected = embedding.value?.model;
  const matchingModel = ({ id, profile }: Provider) => {
    if (!query || !profile?.embeddingCapable) return;
    const available = profile.defaultEmbeddingModel;
    const saved = selected?.provider === id ? selected.model : undefined;
    if (matchesRole("embedding"))
      return saved ?? available ?? t("providers.embedding.byName");
    return [saved, available].find((name) => name && matches(name));
  };
  const hasRoles = usable?.length || utility.value?.model || selected;
  const roles = ROLES.filter((role) => {
    const saved = state[role].value?.model;
    return (
      (hasRoles && matchesRole(role)) ||
      (saved && matches(saved.model)) ||
      (role === "embedding" && listed?.some(matchingModel))
    );
  });
  const { configured, available, unavailable } = Object.groupBy(
    (listed ?? []).filter(
      (provider) =>
        matches(provider.id) ||
        matches(providerDisplayName(provider.id)) ||
        matchingModel(provider),
    ),
    (provider) => standingOf(provider) ?? "absent",
  );

  const editing = task?.kind === "embedding";
  const providerId = editing ? undefined : task?.provider.id;
  const latest = listed?.find(({ id }) => id === providerId);
  const command = providerId ? commands.get(providerId) : undefined;
  const reads = [providers, utility, embedding, models];

  const open = (provider: Provider) => (kind: ProviderTask) => {
    openedFrom(controls.current.get(provider.id)!);
    setSaid(undefined);
    setTask({ kind, provider });
  };
  const embedders = listed?.filter(canEmbed);
  const customize = (button: HTMLButtonElement) => {
    if (!embedding.value || !embedders?.length) return;
    openedFrom(button, field.current ?? button);
    settings.dismissRefusal("embedding");
    setSaid(undefined);
    setTask({
      kind: "embedding",
      original: embedding.value,
      providers: embedders,
    });
  };
  const close = () => setTask(undefined);
  const returnToProvider = (id: string) => {
    const control = controls.current.get(id);
    return control && !control.disabled && control.ariaDisabled !== "true"
      ? control
      : finalFocus() || field.current;
  };
  const finish = (outcome: string) => {
    close();
    setSaid(outcome);
  };

  const group = (standing: Standing, members: Provider[] | undefined) =>
    members && (
      <PanelSection
        title={t(`providers.group.${standing}`)}
        description={
          standing === "unavailable" && t("providers.group.unavailable.reason")
        }
      >
        <RecordGroup variant="list">
          {members.map((provider) => {
            const { id } = provider;
            return (
              <ProviderRow
                key={id}
                context={context}
                settings={settings}
                provider={provider}
                embedding={matchingModel(provider)}
                isOpen={providerId === id}
                open={open(provider)}
                control={(control) => {
                  if (control) controls.current.set(id, control);
                  else controls.current.delete(id);
                }}
                t={t}
              />
            );
          })}
        </RecordGroup>
      </PanelSection>
    );

  return (
    <PinnedList
      controls={
        <FilterBar
          label={t("title")}
          search={
            <SearchField
              ref={field}
              aria-label={t("providers.search")}
              placeholder={t("providers.search")}
              clearLabel={t("common.clearSearch")}
              value={search}
              onValueChange={setSearch}
            />
          }
        />
      }
      feedback={[...commands].map(([resource, pending]) => {
        if (pending.phase === "running") return null;
        const { subject } = pending;
        if (
          "role" in subject
            ? roles.includes(subject.role) ||
              (editing && subject.role === "embedding")
            : providerId === subject.provider ||
              [configured, available, unavailable].some((group) =>
                group?.some(({ id }) => id === subject.provider),
              )
        )
          return null;
        return (
          <CommandFeedback
            key={resource}
            context={context}
            title={
              "role" in subject
                ? t(`providers.${subject.role}`)
                : providerDisplayName(subject.provider)
            }
            command={pending}
            onDismiss={() => settings.dismissRefusal(resource)}
            finalFocus={field}
            t={t}
          />
        );
      })}
    >
      <Announcement>{said}</Announcement>
      <SnapshotStatus
        snapshot={{
          value: listed,
          error:
            reads.find(({ error }) => error !== undefined)?.error ??
            state.unwatched,
          loading: reads.some(({ loading }) => loading),
          reload: () => setAttempt((count) => count + 1),
        }}
        failed={t("providers.unread")}
        t={t}
      />
      {isReady && <Notice status="success">{t("providers.ready")}</Notice>}
      {listed && !roles.length && !configured && !available && !unavailable && (
        <EmptyState
          icon={Server}
          size="compact"
          title={t(query ? "providers.search.none" : "providers.none")}
          action={
            query && (
              <Button
                variant="tertiary"
                size="sm"
                onClick={() => {
                  setSearch("");
                  field.current?.focus();
                }}
              >
                {t("common.clearSearch")}
              </Button>
            )
          }
        />
      )}
      {!query && group("configured", configured)}
      {roles.length > 0 && (
        <PanelSection title={t("providers.roles")}>
          <RecordGroup variant="list">
            {roles.map((role) => (
              <RoleRow
                key={role}
                role={role}
                context={context}
                settings={settings}
                editing={editing && role === "embedding"}
                onCustom={
                  role === "embedding" && embedding.value && embedders?.length
                    ? customize
                    : undefined
                }
                onSaved={() => setSaid(t("providers.said.saved"))}
                t={t}
              />
            ))}
          </RecordGroup>
        </PanelSection>
      )}
      {query && group("configured", configured)}
      {group("available", available)}
      {group("unavailable", unavailable)}
      <DialogPresence>
        {editing && (
          <EmbeddingDialog
            context={context}
            settings={settings}
            original={task.original}
            providers={task.providers}
            finalFocus={() => finalFocus() || field.current}
            t={t}
            onDone={() => finish(t("providers.said.saved"))}
            onClose={close}
          />
        )}
        {task?.kind === "connect" && (
          <ConnectionDialog
            context={context}
            settings={settings}
            provider={latest ?? task.provider}
            finalFocus={() => returnToProvider(task.provider.id)}
            t={t}
            onDone={() => finish(t("providers.said.saved"))}
            onClose={close}
          />
        )}
        {task?.kind === "disconnect" && (
          <ConfirmDialog
            open
            title={t("providers.disconnect.title", {
              provider: providerDisplayName(task.provider.id),
            })}
            description={t(`providers.disconnect.${removalOf(task.provider)}`)}
            confirmLabel={t("providers.disconnect")}
            cancelLabel={t("common.cancel")}
            destructive
            isPending={command?.phase === "running"}
            disabled={settings.isHeld(task.provider.id)}
            invalidated={
              !settings.isHeld(task.provider.id) &&
              confirmationIssue(
                t,
                task.provider.version,
                latest?.version,
                command?.phase === "refused" &&
                  isVersionConflict(command.error),
              )
            }
            finalFocus={() => returnToProvider(task.provider.id)}
            onConfirm={async () => {
              if (await settings.disconnect(context, task.provider))
                finish(t("providers.said.disconnected"));
            }}
            onCancel={() => {
              settings.dismissRefusal(task.provider.id);
              close();
            }}
            feedback={
              <CommandFeedback
                context={context}
                command={command}
                onSettled={() => finish(t("providers.said.disconnected"))}
                t={t}
              />
            }
          />
        )}
      </DialogPresence>
    </PinnedList>
  );
}
