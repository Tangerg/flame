import { useEffect, useEffectEvent, useState } from "react";
import {
  bindOperations,
  defineComponent,
  failureText,
  useTranslator,
  type OperationContext,
} from "@flame/component-sdk";
import { Button, Metadata, PanelSection, RecordBody } from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import {
  CAPABILITY_JSON,
  type AccountsV1Output,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/account/methods.generated";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

const catalogs = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
const column = {
  display: "grid",
  gap: token.layout.fieldGap,
  justifyItems: "start",
  overflowWrap: "anywhere",
} as const;

function operations(context: OperationContext) {
  if (!context.binding) throw new Error("missing ChatGPT account binding");
  return bindOperations<MethodInputs, MethodOutputs>(context, CAPABILITY_JSON, {
    scope: "installation",
    reference: context.binding.installationId,
  });
}

export const ChatGPT = defineComponent(() => {
  return function AccountSettings({ context, locale }) {
    const t = useTranslator(catalogs, locale);
    const [state, setState] = useState<AccountsV1Output>();
    const [url, setURL] = useState("");
    const [busy, setBusy] = useState(false);
    const [connected, setConnected] = useState(false);
    const [warning, setWarning] = useState(false);
    const [error, setError] = useState("");
    const active = state?.registrations.find(({ id }) => id === state.active);

    async function perform(action: () => Promise<void>) {
      setBusy(true);
      setError("");
      try {
        await action();
      } catch (err) {
        if (!context.signal.aborted) setError(failureText(err, t));
      } finally {
        setBusy(false);
      }
    }

    async function provider() {
      const [current] = await context.track((signal) =>
        context.runtime.providers
          .list({ provider: "chatgpt" }, signal)
          .autoPagingToArray(),
      );
      if (!current?.profile) throw new Error(t("declined"));
      return current;
    }

    async function read() {
      const accounts = await operations(context).query(
        "flame.coding-plan/accounts.v1",
        {},
      );
      if (!accounts.pending) {
        if (url && !accounts.active) setError(t("declined"));
        setURL("");
      }
      setState(accounts);
      setConnected(false);
      if (!accounts.active || url) return;
      const current = await provider();
      if (!current.configured || !current.enabled) return;
      // A saved reference may point to a session that has been signed out.
      const result = await context.track((signal) =>
        context.runtime.providers.test(
          { provider: current.id, version: current.version },
          signal,
        ),
      );
      if (result.state === "reachable") setConnected(true);
      if (
        result.state === "invalidCredentials" ||
        result.state === "notEntitled"
      ) {
        setState(
          await operations(context).query("flame.coding-plan/accounts.v1", {}),
        );
      }
    }

    const refresh = useEffectEvent(() => void perform(read));
    useEffect(() => {
      refresh();
    }, [context.signal]);
    useEffect(() => {
      if (!url || error || busy) return;
      const timer = setTimeout(refresh, 1500);
      return () => clearTimeout(timer);
    }, [url, error, busy]);

    function authorize(registration: string) {
      void perform(async () => {
        setWarning(false);
        const next = await operations(context).query(
          "flame.coding-plan/authorize.v1",
          { registration },
        );
        const link = new URL(next.url);
        if (
          link.origin !== "https://auth.openai.com" ||
          link.pathname !== "/api/accounts/authorize" ||
          link.username ||
          link.password
        ) {
          throw new Error(t("declined"));
        }
        setURL(link.href);
      });
    }

    function activatePlan(reference: string) {
      void perform(async () => {
        const current = await provider();
        await context.track(() =>
          context.runtime.providers.update({
            provider: current.id,
            version: current.version,
            enabled: true,
            credential: { op: "set", value: reference },
          }),
        );
        setConnected(true);
      });
    }

    function disconnect(reference: string) {
      void perform(async () => {
        const current = await provider();
        const result = await operations(context).command(
          "flame.coding-plan/sign-out.v1",
          { reference },
        );
        setWarning(!result.revoked);
        setConnected(false);
        setState(undefined);
        await context.track(() =>
          context.runtime.providers.update({
            provider: current.id,
            version: current.version,
            credential: { op: "clear" },
          }),
        );
        await read();
      });
    }

    return (
      <PanelSection title="ChatGPT">
        <div style={column}>
          <RecordBody>{t("explain")}</RecordBody>
          <a
            href="https://chatgpt.com/settings/usage"
            target="_blank"
            rel="noopener noreferrer"
          >
            {t("usage")}
          </a>
          {state && active && (
            <>
              <strong>{active.label}</strong>
              {connected ? (
                <span role="status">{t("connected")}</span>
              ) : (
                <Button
                  variant="primary"
                  disabled={busy}
                  onClick={() => activatePlan(state.reference)}
                >
                  {t("use")}
                </Button>
              )}
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => disconnect(state.reference)}
              >
                {t("signOut")}
              </Button>
            </>
          )}
          {state && !active && (
            <>
              <Metadata>{t("local")}</Metadata>
              {url ? (
                <a href={url} target="_blank" rel="noopener noreferrer">
                  {t("continue")}
                </a>
              ) : (
                <>
                  {state.registrations.map((entry) => (
                    <Button
                      key={entry.id}
                      variant="outline"
                      disabled={busy}
                      onClick={() => authorize(entry.id)}
                    >
                      {t("again", { label: entry.label })}
                    </Button>
                  ))}
                  <Button
                    variant="primary"
                    disabled={busy}
                    onClick={() => authorize("")}
                  >
                    {state.registrations.length ? t("add") : t("signIn")}
                  </Button>
                </>
              )}
            </>
          )}
          {warning && <div role="alert">{t("revocation")}</div>}
          {error && <div role="alert">{error}</div>}
          <Button
            variant="ghost"
            disabled={busy}
            onClick={() => void perform(read)}
          >
            {t("refresh")}
          </Button>
        </div>
      </PanelSection>
    );
  };
});
