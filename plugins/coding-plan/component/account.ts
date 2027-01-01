import { bindOperations, type WorkbenchContext } from "@flame/component-sdk";
import {
  CAPABILITY_JSON,
  type AccountsV1Output,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/account/methods.generated";

const PROVIDER = "chatgpt";
const SIGN_IN_PAGE = "https://auth.openai.com/api/accounts/authorize";
const SIGN_IN_POLL_MS = 1500;

/** What the plan of the account that is signed in does for conversations. */
export type Plan =
  | "inUse"
  | "unused"
  /** Flame takes its ChatGPT models from somewhere else. */
  | "unselected"
  /** The account was signed out. */
  | "ended"
  | "notEntitled"
  | "quotaExhausted"
  | "timedOut"
  | "failed";

function operations(context: WorkbenchContext) {
  if (!context.binding) throw new Error("missing ChatGPT account binding");
  return bindOperations<MethodInputs, MethodOutputs>(context, CAPABILITY_JSON, {
    scope: "installation",
    reference: context.binding.installationId,
  });
}

export const readAccounts = (
  context: WorkbenchContext,
  signal: AbortSignal,
): Promise<AccountsV1Output> =>
  operations(context).query("flame.coding-plan/accounts.v1", {}, signal);

async function readProvider(context: WorkbenchContext, signal: AbortSignal) {
  const [provider] = await context.track(() =>
    context.runtime.providers
      .list({ provider: PROVIDER }, signal)
      .autoPagingToArray(),
  );
  return provider?.profile ? provider : undefined;
}

export async function readPlan(
  context: WorkbenchContext,
  reference: string,
  signal: AbortSignal,
): Promise<Plan> {
  const provider = await readProvider(context, signal);
  if (!provider) return "unselected";
  const { id, version, configured, enabled } = provider;
  if (!configured || !enabled) return "unused";
  const { state } = await context.track(() =>
    context.runtime.providers.test({ provider: id, version }, signal),
  );
  switch (state) {
    case "reachable":
    case "unsupported":
      return "inUse";
    case "invalidCredentials":
    case "notEntitled": {
      // A refused renewal signs the account out. Otherwise the connection still
      // names an earlier session.
      const accounts = await readAccounts(context, signal);
      if (accounts.reference !== reference) return "ended";
      return state === "notEntitled" ? state : "unused";
    }
    case "notConfigured":
      return "unused";
    default:
      return state;
  }
}

/** Resolves to the page of OpenAI where the sign-in goes on. */
export async function beginSignIn(
  context: WorkbenchContext,
  registration: string,
  signal: AbortSignal,
): Promise<string> {
  const { url } = await operations(context).query(
    "flame.coding-plan/authorize.v1",
    { registration },
    signal,
  );
  const page = new URL(url);
  if (
    page.origin + page.pathname !== SIGN_IN_PAGE ||
    page.username ||
    page.password
  ) {
    throw new Error("unexpected ChatGPT sign-in page");
  }
  return page.href;
}

/** Resolves once the sign-in was finished in the browser, declined or left. */
export async function signInEnd(
  context: WorkbenchContext,
  signal: AbortSignal,
) {
  for (;;) {
    await new Promise((resolve) => setTimeout(resolve, SIGN_IN_POLL_MS));
    signal.throwIfAborted();
    const accounts = await readAccounts(context, signal);
    if (!accounts.pending) return accounts;
  }
}

/** Lets conversations use the plan of a session. */
export async function connectPlan(
  context: WorkbenchContext,
  reference: string,
  signal: AbortSignal,
) {
  const provider = await readProvider(context, signal);
  if (!provider) return;
  await context.track(() =>
    context.runtime.providers.update({
      provider: provider.id,
      version: provider.version,
      enabled: true,
      credential: { op: "set", value: reference },
    }),
  );
}

/** Resolves to whether OpenAI confirmed that Flame has no access any more. */
export async function signOut(
  context: WorkbenchContext,
  reference: string,
  signal: AbortSignal,
): Promise<boolean> {
  const { revoked } = await operations(context).command(
    "flame.coding-plan/sign-out.v1",
    { reference },
  );
  const provider = await readProvider(context, signal);
  if (provider?.credential.configured) {
    await context.track(() =>
      context.runtime.providers.update({
        provider: provider.id,
        version: provider.version,
        credential: { op: "clear" },
      }),
    );
  }
  return revoked;
}
