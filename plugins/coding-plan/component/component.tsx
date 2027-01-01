import { useRef, useState } from "react";
import {
  defineComponent,
  failureText,
  OperationFailure,
  SnapshotStatus,
  useRuntimeSnapshot,
  useTranslator,
  type PluginComponentProps,
  type Translate,
  useProviderGlyph,
} from "@flame/component-sdk";
import { Plus } from "@flame/icons/react";
import {
  Button,
  handoffFocus,
  Link,
  ListRow,
  Notice,
  PanelSection,
  RecordGroup,
  RecordHeading,
  RecordMeta,
  type IconGlyph,
} from "@flame/ui";
import {
  beginSignIn,
  connectPlan,
  readAccounts,
  readPlan,
  signInEnd,
  signOut,
  type Plan,
} from "./account";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
const USAGE = "https://chatgpt.com/settings/usage";

/** The row of an account Flame does not know yet. */
const NEW_ACCOUNT = "";

/** The last command, in the row it was given in, and what it leaves to say. */
type Activity = { readonly row: string } & (
  | {
      readonly kind: "signIn";
      /** Where it goes on. */
      readonly page?: string;
    }
  | { readonly kind: "connect" | "signOut" }
  | { readonly kind: "unfinished" | "unconfirmed" }
  | { readonly kind: "failed"; readonly error: unknown }
);

/** The page shows an account that has changed since. Reading it again is enough. */
const isOutdated = (error: unknown) =>
  error instanceof OperationFailure &&
  (error.code === "signed_in" || error.code === "stale_session");

/** Goes on in the browser as a press on the link would. */
function follow(page: string) {
  const link = document.createElement("a");
  link.href = page;
  link.target = "_blank";
  link.rel = "noopener noreferrer";
  document.body.append(link);
  link.click();
  link.remove();
}

function ActivityNotice({
  activity,
  t,
}: {
  activity: Activity | undefined;
  t: Translate;
}) {
  switch (activity?.kind) {
    case "signIn":
      return (
        activity.page && (
          <Notice action={{ label: t("signIn.open"), href: activity.page }}>
            {t("signIn.continue")}
          </Notice>
        )
      );
    case "unfinished":
      return <Notice status="danger">{t("signIn.unfinished")}</Notice>;
    case "unconfirmed":
      return <Notice status="warning">{t("signOut.unconfirmed")}</Notice>;
    case "failed":
      return <Notice status="danger">{failureText(activity.error, t)}</Notice>;
    default:
      return null;
  }
}

function SignedOutRow({
  icon,
  title,
  description,
  isMain,
  activity,
  signIn,
  t,
}: {
  icon: IconGlyph;
  title: string;
  description?: string;
  isMain: boolean;
  activity: Activity | undefined;
  signIn(): void;
  t: Translate;
}) {
  return (
    <ListRow>
      <RecordHeading
        icon={icon}
        title={title}
        description={description}
        controls={
          <Button
            variant={isMain ? "primary" : "ghost"}
            size="sm"
            aria-label={t("signIn.named", { account: title })}
            isPending={activity?.kind === "signIn"}
            onClick={signIn}
          >
            {t("signIn")}
          </Button>
        }
      />
      <ActivityNotice activity={activity} t={t} />
    </ListRow>
  );
}

function SignedInRow({
  label,
  plan,
  activity,
  connect,
  disconnect,
  t,
}: {
  label: string;
  plan: ReturnType<typeof useRuntimeSnapshot<Plan | undefined>>;
  activity: Activity | undefined;
  connect(): void;
  disconnect(): void;
  t: Translate;
}) {
  const row = useRef<HTMLElement>(null);
  const isConnecting = activity?.kind === "connect";
  const isLeaving = activity?.kind === "signOut";
  const isInUse = plan.value === "inUse";
  const isUnread = plan.value === undefined || plan.value === "ended";

  const problem = () => {
    switch (plan.value) {
      case "unselected":
      case "notEntitled":
        return <Notice status="danger">{t(`plan.${plan.value}`)}</Notice>;
      case "quotaExhausted":
      case "timedOut":
      case "failed":
        return (
          <Notice
            status="danger"
            action={{
              label: t("common.retry"),
              onClick: plan.reload,
              isPending: plan.loading,
            }}
          >
            {t(`plan.${plan.value}`)}
          </Notice>
        );
      default:
        return null;
    }
  };

  return (
    <ListRow ref={row} tabIndex={-1}>
      <RecordHeading
        icon={useProviderGlyph("chatgpt")}
        title={label}
        status={
          <RecordMeta tone={isInUse ? "success" : undefined}>
            <span role="status">
              {isInUse && t("plan.inUse")}
              {isUnread && plan.loading && t("plan.checking")}
            </span>
          </RecordMeta>
        }
        description={
          <>
            {t(isInUse ? "plan.choose" : "plan.counted")}{" "}
            <Link.External href={USAGE}>{t("plan.usage")}</Link.External>
          </>
        }
        controls={
          <>
            <Button
              variant="ghost"
              size="sm"
              isPending={isLeaving}
              disabled={isConnecting}
              onClick={disconnect}
            >
              {t("signOut")}
            </Button>
            {plan.value === "unused" && (
              <Button
                variant="primary"
                size="sm"
                isPending={isConnecting || plan.loading}
                disabled={isLeaving}
                onClick={({ currentTarget }) => {
                  handoffFocus(currentTarget, row.current);
                  connect();
                }}
              >
                {t("plan.use")}
              </Button>
            )}
          </>
        }
      />
      <SnapshotStatus snapshot={plan} placeholder={null} t={t} />
      {problem()}
      <ActivityNotice activity={activity} t={t} />
    </ListRow>
  );
}

function AccountSettings({ context, locale }: PluginComponentProps) {
  const t = useTranslator(CATALOGS, locale);
  const glyph = useProviderGlyph("chatgpt");
  const accounts = useRuntimeSnapshot(context, [], (signal) =>
    readAccounts(context, signal),
  );
  const { registrations = [], active, reference } = accounts.value ?? {};
  const plan = useRuntimeSnapshot<Plan | undefined>(
    context,
    [{ name: "models" }],
    async (signal) => {
      if (!reference) return undefined;
      const standing = await readPlan(context, reference, signal);
      if (standing === "ended") accounts.reload();
      return standing;
    },
    { subject: reference },
  );
  const [activity, setActivity] = useState<Activity>();
  const command = useRef<AbortController>(null);

  // A sign-in can wait in the browser for minutes, so the next command replaces it.
  function begin(
    started: Activity,
    act: (signal: AbortSignal) => Promise<Activity | undefined>,
  ) {
    command.current?.abort();
    const controller = new AbortController();
    command.current = controller;
    const signal = AbortSignal.any([context.signal, controller.signal]);
    const { row } = started;
    setActivity(started);
    void act(signal)
      .catch((error: unknown): Activity | undefined =>
        isOutdated(error) ? undefined : { row, kind: "failed", error },
      )
      .then((left) => {
        if (signal.aborted) return;
        setActivity(left);
        accounts.reload();
      });
  }

  const signIn = (row: string) =>
    begin({ row, kind: "signIn" }, async (signal) => {
      const page = await beginSignIn(context, row, signal);
      setActivity({ row, kind: "signIn", page });
      follow(page);
      const signedIn = await signInEnd(context, signal);
      if (!signedIn.active) return { row, kind: "unfinished" };
      try {
        await connectPlan(context, signedIn.reference, signal);
      } catch (error) {
        return { row: signedIn.active, kind: "failed", error };
      }
      return undefined;
    });

  const connect = (row: string, reference: string) =>
    begin({ row, kind: "connect" }, async (signal) => {
      await connectPlan(context, reference, signal);
      return undefined;
    });

  const disconnect = (row: string, reference: string) =>
    begin({ row, kind: "signOut" }, async (signal) =>
      (await signOut(context, reference, signal))
        ? undefined
        : { row, kind: "unconfirmed" },
    );

  const current = registrations.find(({ id }) => id === active);
  const activityOf = (row: string) =>
    activity?.row === row ? activity : undefined;

  return (
    <PanelSection>
      <SnapshotStatus snapshot={accounts} t={t} />
      {accounts.value && (
        <RecordGroup variant="list">
          {current && reference ? (
            <SignedInRow
              key={current.id}
              label={current.label}
              plan={plan}
              activity={activityOf(current.id)}
              connect={() => connect(current.id, reference)}
              disconnect={() => disconnect(current.id, reference)}
              t={t}
            />
          ) : (
            <>
              {registrations.map(({ id, label }, at) => (
                <SignedOutRow
                  key={id}
                  icon={glyph}
                  title={label}
                  isMain={at === 0}
                  activity={activityOf(id)}
                  signIn={() => signIn(id)}
                  t={t}
                />
              ))}
              <SignedOutRow
                icon={registrations.length ? Plus : glyph}
                title={t(
                  registrations.length ? "account.other" : "account.first",
                )}
                description={
                  registrations.length ? undefined : t("plan.counted")
                }
                isMain={!registrations.length}
                activity={activityOf(NEW_ACCOUNT)}
                signIn={() => signIn(NEW_ACCOUNT)}
                t={t}
              />
            </>
          )}
        </RecordGroup>
      )}
    </PanelSection>
  );
}

export const ChatGPT = defineComponent(() => AccountSettings);
