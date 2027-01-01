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

/** The settings of the account that serves in place of a key. */
export const accountPageOf = ({ id, profile }: Provider) =>
  profile && id === "chatgpt" ? "chatgpt" : undefined;

/** A connection from Flame's own configuration can only be changed there. */
const isRemovable = ({ connectionSource }: Provider) =>
  connectionSource === "saved" || connectionSource === "managed";

export type Standing = "configured" | "available" | "plan" | "unavailable";

/** Undefined for one that is neither offered nor kept. */
export function standingOf(provider: Provider): Standing | undefined {
  const { configured, profile } = provider;
  if (!profile) return isRemovable(provider) ? "unavailable" : undefined;
  if (configured || isRemovable(provider)) return "configured";
  return profile.interactiveOnly ? "plan" : "available";
}

interface ProviderPartProps extends ProviderProps {
  /** Its last command has not been answered. */
  isUnanswered: boolean;
  /** One signs in to it, on a page of its own. */
  hasAccount: boolean;
}

function ProviderMenu({
  context,
  settings,
  provider,
  open,
  control,
  isUnanswered,
  hasAccount,
  isTestHeld,
  testMenuRef,
  t,
}: ProviderPartProps & {
  isTestHeld: boolean;
  testMenuRef: RefObject<HTMLButtonElement | null>;
}) {
  const { id, enabled, configured } = provider;
  return (
    <MoreMenu
      ref={control}
      label={t("providers.actions", { provider: providerDisplayName(id) })}
    >
      <MoreMenu.Item
        label={t(hasAccount ? "providers.account" : "common.edit")}
        disabled={isUnanswered}
        onAfterClose={() => open("connect")}
      />
      {configured && enabled && (
        <MoreMenu.Item
          label={t("providers.test")}
          disabled={isUnanswered || isTestHeld}
          onAfterClose={(opener) => {
            testMenuRef.current = opener;
            opener.focus({ preventScroll: true });
            void settings.test(context, provider);
          }}
        />
      )}
      {isRemovable(provider) && !hasAccount && (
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
  hasAccount,
  toggle,
  t,
}: ProviderPartProps & { toggle: Ref<HTMLElement> }) {
  const { id, enabled, configured } = provider;
  const name = { provider: providerDisplayName(id) };
  const connect = hasAccount ? "providers.signIn" : "providers.connect";
  switch (standingOf(provider)) {
    case "available":
    case "plan":
      return (
        <Button
          ref={control}
          variant="ghost"
          size="sm"
          aria-label={t(`${connect}.named`, name)}
          disabled={isUnanswered}
          onClick={() => open("connect")}
        >
          {t(connect)}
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
  hasAccount,
  onEdit,
  onTest,
  t,
}: {
  outcome: Exclude<Probe["state"], "reachable">;
  hasAccount: boolean;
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
          ? {
              label: t(hasAccount ? "providers.signIn" : "common.edit"),
              onClick: onEdit,
            }
          : { label: t("providers.test.again"), onClick: onTest }
      }
    >
      {t(
        hasAccount && outcome === "invalidCredentials"
          ? "providers.test.signedOut"
          : `providers.test.${outcome}`,
      )}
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
  const { id, configured, connectionSource, baseUrl, profile } = provider;
  const isKept = standingOf(provider) === "configured";
  const isKeptPlan = isKept && profile?.interactiveOnly;
  const isIncomplete = !configured && isKept;
  const hasAccount = accountPageOf(provider) !== undefined;
  const parts = {
    ...props,
    isUnanswered: commands.get(id)?.phase === "unknown",
    hasAccount,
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
          (baseUrl || embedding || isKeptPlan) && (
            <>
              {(baseUrl || embedding) && (
                <span data-copyable="" {...stylex.props(vocab.mono)}>
                  {baseUrl}
                  {embedding && <RecordExcerpt>{embedding}</RecordExcerpt>}
                </span>
              )}
              {isKeptPlan && (
                <RecordExcerpt>{t("providers.plan")}</RecordExcerpt>
              )}
            </>
          )
        }
        actions={
          isKept && (
            <ProviderMenu
              {...parts}
              isTestHeld={isHeld(test)}
              testMenuRef={testMenu}
            />
          )
        }
        controls={<ProviderControl {...parts} toggle={toggle} />}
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
      {outcome && outcome !== "reachable" ? (
        <TestProblem
          outcome={outcome}
          hasAccount={hasAccount}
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
