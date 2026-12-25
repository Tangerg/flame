import * as stylex from "@stylexjs/stylex";
import { useSyncExternalStore, type ReactNode, type Ref } from "react";
import {
  failureText,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { Probe, Provider } from "@flame/runtime-client/wire";
import { Ellipsis, Trash } from "@flame/icons/react";
import {
  Button,
  Dropdown,
  Icon,
  ListRow,
  Notice,
  RecordHeading,
  RecordMeta,
  Switch,
  Tooltip,
  useProviderGlyph,
  vocab,
} from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { CommandFeedback } from "./feedback";
import { testOf, type ProviderSettings } from "./settings";

export type ProviderTask = "connect" | "disconnect";

interface ProviderProps {
  context: WorkbenchContext;
  settings: ProviderSettings;
  provider: Provider;
  open(task: ProviderTask): void;
  /** Its own button, where the focus returns to from a dialog. */
  control: Ref<HTMLButtonElement>;
  t: Translate;
}

/** A connection from Flame's own configuration can only be changed there. */
const isRemovable = ({ connectionSource }: Provider) =>
  connectionSource === "saved" || connectionSource === "managed";

export type Standing = "configured" | "available" | "unavailable";

/** Undefined for one that is neither offered nor kept. */
export function standingOf(provider: Provider): Standing | undefined {
  if (!provider.profile)
    return isRemovable(provider) ? "unavailable" : undefined;
  return provider.configured || isRemovable(provider)
    ? "configured"
    : "available";
}

function ProviderActions({
  context,
  settings,
  provider,
  open,
  control,
  t,
}: ProviderProps) {
  const { id, enabled, configured } = provider;
  const isUnanswered =
    settings.getSnapshot().commands.get(id)?.phase === "unknown";
  const name = { provider: providerDisplayName(id) };
  const more = t("providers.actions", name);
  switch (standingOf(provider)) {
    case "available":
      return (
        <Button
          ref={control}
          variant="ghost"
          size="sm"
          aria-label={t("providers.connect.named", name)}
          disabled={isUnanswered}
          onClick={() => open("connect")}
        >
          {t("providers.connect")}
        </Button>
      );
    case "unavailable":
      return (
        <Tooltip.Button
          ref={control}
          variant="ghost"
          isIconOnly
          aria-label={t("providers.disconnect.named", name)}
          disabled={isUnanswered}
          onClick={() => open("disconnect")}
        >
          <Icon glyph={Trash} />
        </Tooltip.Button>
      );
    default:
      return (
        <>
          {configured && (
            <Switch
              aria-label={t("providers.enable.named", name)}
              disabled={isUnanswered}
              checked={enabled}
              onCheckedChange={(value) =>
                settings.setEnabled(context, provider, value)
              }
            />
          )}
          <Dropdown>
            <Button ref={control} aria-label={more} variant="ghost" isIconOnly>
              <Icon glyph={Ellipsis} />
            </Button>
            <Dropdown.Popover placement="bottom end" aria-label={more}>
              <Dropdown.Menu>
                <Dropdown.Item
                  disabled={isUnanswered}
                  onAfterClose={() => open("connect")}
                >
                  {t("common.edit")}
                </Dropdown.Item>
                {configured && enabled && (
                  <Dropdown.Item
                    disabled={isUnanswered}
                    onClick={() => void settings.test(context, provider)}
                  >
                    {t("providers.test")}
                  </Dropdown.Item>
                )}
                {isRemovable(provider) && (
                  <Dropdown.Item
                    variant="danger"
                    disabled={isUnanswered}
                    onAfterClose={() => open("disconnect")}
                  >
                    {t("providers.disconnect")}
                  </Dropdown.Item>
                )}
              </Dropdown.Menu>
            </Dropdown.Popover>
          </Dropdown>
        </>
      );
  }
}

/** What keeps a provider from being used, and the way on. */
function TestProblem({
  outcome,
  onEdit,
  onTest,
  t,
}: {
  outcome: Exclude<Probe["state"], "reachable">;
  onEdit(): void;
  onTest(): void;
  t: Translate;
}) {
  const isSetup =
    outcome === "invalidCredentials" || outcome === "notConfigured";
  return (
    <Notice
      status="danger"
      action={
        isSetup
          ? { label: t("common.edit"), onClick: onEdit }
          : { label: t("providers.test.again"), onClick: onTest }
      }
    >
      {t(`providers.test.${outcome}`)}
    </Notice>
  );
}

export function ProviderRow({
  isOpen,
  ...props
}: ProviderProps & {
  /** Its dialog tells what became of its commands. */
  isOpen: boolean;
}) {
  const { context, settings, provider, open, t } = props;
  const { commands, outcomes, models } = useSyncExternalStore(
    settings.subscribe,
    settings.getSnapshot,
  );
  const { id, configured, connectionSource, baseUrl } = provider;
  const isIncomplete = !configured && standingOf(provider) === "configured";
  const test = commands.get(testOf(provider));
  const outcome = test ? undefined : outcomes.get(testOf(provider));
  const unread = models.value?.failures.find(
    (failed) => failed.provider === id,
  );

  const standing = (): ReactNode => {
    if (test?.phase === "running") return t("providers.test.running");
    if (outcome === "reachable")
      return (
        <RecordMeta tone="success">{t("providers.test.reachable")}</RecordMeta>
      );
    if (isIncomplete)
      return (
        <RecordMeta tone="warning">{t("providers.incomplete")}</RecordMeta>
      );
    return undefined;
  };

  return (
    <ListRow>
      <RecordHeading
        icon={useProviderGlyph(id)}
        title={providerDisplayName(id)}
        status={
          <>
            {(connectionSource === "launch" ||
              connectionSource === "managed") && (
              <RecordMeta>
                {t(`providers.connection.${connectionSource}`)}
              </RecordMeta>
            )}
            <RecordMeta>
              <span role="status">{standing()}</span>
            </RecordMeta>
          </>
        }
        description={
          baseUrl && (
            <span data-copyable="" {...stylex.props(vocab.mono)}>
              {baseUrl}
            </span>
          )
        }
        actions={<ProviderActions {...props} />}
      />
      {!isOpen && (
        <CommandFeedback context={context} command={commands.get(id)} t={t} />
      )}
      <CommandFeedback context={context} command={test} t={t} />
      {outcome && outcome !== "reachable" ? (
        <TestProblem
          outcome={outcome}
          onEdit={() => open("connect")}
          onTest={() => void settings.test(context, provider)}
          t={t}
        />
      ) : (
        unread &&
        !test && (
          <Notice
            status="danger"
            title={t("providers.models.unread")}
            action={{
              label: t("common.retry"),
              onClick: () => settings.read(context, "models"),
              isPending: models.loading,
            }}
          >
            {failureText(unread.error, t)}
          </Notice>
        )
      )}
    </ListRow>
  );
}
