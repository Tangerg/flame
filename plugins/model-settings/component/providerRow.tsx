import * as stylex from "@stylexjs/stylex";
import {
  useRef,
  useSyncExternalStore,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import {
  failureText,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { Probe, Provider } from "@flame/runtime-client/wire";
import { Trash } from "@flame/icons/react";
import {
  Button,
  Icon,
  ListRow,
  MoreMenu,
  Notice,
  RecordExcerpt,
  RecordHeading,
  RecordMeta,
  Switch,
  Tooltip,
  useProviderGlyph,
  vocab,
} from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { CommandFeedback } from "./feedback";
import {
  isHeld,
  previousTest,
  testOf,
  type ProviderSettings,
} from "./settings";

const planHints = new Map([
  ["nanogpt-pro", "providers.nano"],
  ["poe", "providers.poe"],
  ["ollama-cloud", "providers.ollama"],
  ["opencode-go", "providers.goBalance"],
  ["minimax-m-plan-cn", "providers.minimaxCredits"],
  ["minimax-m-plan-global", "providers.minimaxCredits"],
  ["xiaomi-token-plan-cn", "providers.mimoKeys"],
  ["xiaomi-token-plan-sgp", "providers.mimoKeys"],
  ["xiaomi-token-plan-ams", "providers.mimoKeys"],
]);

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
  if (!provider.profile) {
    return isRemovable(provider) ? "unavailable" : undefined;
  }
  return provider.configured || isRemovable(provider)
    ? "configured"
    : "available";
}

interface ProviderPartProps extends ProviderProps {
  /** Its last command has not been answered. */
  isUnanswered: boolean;
}

function ProviderMenu({
  context,
  settings,
  provider,
  open,
  control,
  isUnanswered,
  isTestHeld,
  testMenu,
  t,
}: ProviderPartProps & {
  isTestHeld: boolean;
  testMenu: RefObject<HTMLButtonElement | null>;
}) {
  const { id, enabled, configured } = provider;
  return (
    <MoreMenu
      ref={control}
      label={t("providers.actions", { provider: providerDisplayName(id) })}
    >
      <MoreMenu.Item
        label={t("common.edit")}
        disabled={isUnanswered}
        onAfterClose={() => open("connect")}
      />
      {configured && enabled && (
        <MoreMenu.Item
          label={t("providers.test")}
          disabled={isUnanswered || isTestHeld}
          onAfterClose={(opener) => {
            testMenu.current = opener;
            opener.focus({ preventScroll: true });
            void settings.test(context, provider);
          }}
        />
      )}
      {isRemovable(provider) && (
        <MoreMenu.Item
          label={t("providers.disconnect")}
          variant="danger"
          disabled={isUnanswered}
          onAfterClose={() => open("disconnect")}
        />
      )}
    </MoreMenu>
  );
}

function ProviderControl({
  context,
  settings,
  provider,
  open,
  control,
  isUnanswered,
  toggle,
  t,
}: ProviderPartProps & { toggle: Ref<HTMLElement> }) {
  const { id, enabled, configured } = provider;
  const name = { provider: providerDisplayName(id) };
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
        configured && (
          <Switch
            ref={toggle}
            aria-label={t("providers.enable.named", name)}
            disabled={isUnanswered}
            checked={enabled}
            onCheckedChange={(value) =>
              settings.setEnabled(context, provider, value)
            }
          />
        )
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
  embedding,
  ...props
}: ProviderProps & {
  embedding?: string;
  /** Its dialog tells what became of its commands. */
  isOpen: boolean;
}) {
  const { context, settings, provider, open, t } = props;
  const toggle = useRef<HTMLElement>(null);
  const testMenu = useRef<HTMLButtonElement>(null);
  const { commands, outcomes, models } = useSyncExternalStore(
    settings.subscribe,
    settings.getSnapshot,
  );
  const { id, configured, connectionSource, baseUrl } = provider;
  const planHint = planHints.get(id);
  const isKept = standingOf(provider) === "configured";
  const isIncomplete = !configured && isKept;
  const parts = {
    ...props,
    isUnanswered: commands.get(id)?.phase === "unknown",
  };
  const test = commands.get(testOf(provider));
  const outcome = test ? undefined : outcomes.get(testOf(provider));
  const previous = previousTest(commands, provider);
  const unread = models.value?.failures.find(
    (failed) => failed.provider === id,
  );

  const standing = (): ReactNode => {
    if (test?.phase === "running") return t("providers.test.running");
    if (outcome === "reachable") {
      return (
        <RecordMeta tone="success">{t("providers.test.reachable")}</RecordMeta>
      );
    }
    if (isIncomplete) {
      return (
        <RecordMeta tone="warning">{t("providers.incomplete")}</RecordMeta>
      );
    }
    return undefined;
  };

  return (
    <ListRow tabIndex={-1}>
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
          id === "chatgpt" && provider.profile
            ? t("providers.chatgpt")
            : (baseUrl || embedding || provider.profile?.interactiveOnly) && (
                <>
                  {(baseUrl ||
                    embedding ||
                    provider.profile?.endpointPolicy?.fixedUrl) && (
                    <span data-copyable="" {...stylex.props(vocab.mono)}>
                      {baseUrl ?? provider.profile?.endpointPolicy?.fixedUrl}
                      {embedding && <RecordExcerpt>{embedding}</RecordExcerpt>}
                    </span>
                  )}
                  {provider.profile?.interactiveOnly && (
                    <RecordExcerpt>
                      {t("providers.interactiveOnly")}
                    </RecordExcerpt>
                  )}
                  {planHint && <RecordExcerpt>{t(planHint)}</RecordExcerpt>}
                </>
              )
        }
        actions={
          isKept &&
          (id !== "chatgpt" || !provider.profile) && (
            <ProviderMenu
              {...parts}
              isTestHeld={isHeld(test)}
              testMenu={testMenu}
            />
          )
        }
        controls={
          (id !== "chatgpt" || !provider.profile || isKept) && (
            <ProviderControl {...parts} toggle={toggle} />
          )
        }
      />
      {!isOpen && (
        <CommandFeedback
          context={context}
          command={commands.get(id)}
          finalFocus={toggle}
          t={t}
        />
      )}
      <CommandFeedback
        context={context}
        command={test}
        finalFocus={testMenu}
        t={t}
      />
      {previous && (previous.phase === "unknown" || (!test && !outcome)) && (
        <CommandFeedback
          context={context}
          title={t("providers.test.previous")}
          command={previous}
          finalFocus={testMenu}
          t={t}
        />
      )}
      {outcome && outcome !== "reachable" && id !== "chatgpt" ? (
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
