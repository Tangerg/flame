import type { KeyValueStore } from "@/extensions/storage";
import type { LifetimeContext } from "dougong";
import {
  sameRuntimeTarget,
  type RuntimeEndpointConfiguration,
  type RuntimeEndpointTarget,
  type TrustedRuntime,
} from "@/features/connection/application/runtimeEndpoint";
import { normalizeRuntimeEndpoint } from "@flame/runtime-client";

const STORAGE_KEY = "configuration";

interface ConnectionPreferences {
  selected?: Pick<RuntimeEndpointTarget, "endpoint" | "localToken">;
  trusted?: TrustedRuntime;
}

function readProfile(value: unknown): TrustedRuntime | undefined {
  if (!value || typeof value !== "object") return undefined;
  const { endpoint, name, store } = value as Partial<TrustedRuntime>;
  if (
    typeof endpoint !== "string" ||
    normalizeRuntimeEndpoint(endpoint) !== endpoint ||
    typeof name !== "string" ||
    !name ||
    typeof store !== "string" ||
    !/^[!-~]+$/.test(store)
  ) {
    return undefined;
  }
  return { endpoint, name, store };
}

function readPreferences(value: unknown): ConnectionPreferences {
  if (!value || typeof value !== "object") return {};
  const { endpoint, trusted } = value as { endpoint?: unknown; trusted?: unknown };
  const selected = typeof endpoint === "string" ? normalizeRuntimeEndpoint(endpoint) : null;
  return { selected: selected ? { endpoint: selected } : undefined, trusted: readProfile(trusted) };
}

interface EndpointBindings {
  lifetime: Pick<LifetimeContext, "defer">;
  storage: KeyValueStore;
}

type ReplaceRuntimeEndpoint = (commit: () => void) => void;

export function bindRuntimeEndpointConfiguration(
  ctx: EndpointBindings,
  replaceConnection: ReplaceRuntimeEndpoint,
  bootstrap: () => RuntimeEndpointTarget,
  onChange: () => void,
) {
  let preferences: ConnectionPreferences | null = readPreferences(ctx.storage.get(STORAGE_KEY));
  ctx.lifetime.defer(() => {
    preferences = null;
  });

  function current() {
    if (!preferences) throw new Error("Runtime endpoint owner is retired");
    return preferences;
  }
  function defaultTarget() {
    const target = bootstrap();
    const endpoint = normalizeRuntimeEndpoint(target.endpoint);
    if (!endpoint) throw new Error("invalid bootstrap Runtime endpoint");
    return { ...target, endpoint };
  }

  function trustedStore({ selected, trusted }: ConnectionPreferences): string | undefined {
    return selected && trusted?.endpoint === selected.endpoint ? trusted.store : undefined;
  }

  function target(state: ConnectionPreferences): RuntimeEndpointTarget {
    if (!state.selected) return defaultTarget();
    return { ...state.selected, expectedScope: trustedStore(state) };
  }

  function commit(next: ConnectionPreferences): boolean {
    const before = current();
    const changesAddress = before.selected?.endpoint !== next.selected?.endpoint;
    const changesRegistration = before.trusted !== next.trusted;
    const replacesConnection = changesAddress || !sameRuntimeTarget(target(before), target(next));
    if (!replacesConnection && !changesRegistration) return false;

    if (changesAddress || changesRegistration) {
      ctx.storage.set(STORAGE_KEY, {
        endpoint: next.selected?.endpoint ?? null,
        trusted: next.trusted ?? null,
      });
    }
    const apply = () => {
      preferences = next;
      onChange();
    };
    if (replacesConnection) {
      replaceConnection(apply);
    } else {
      apply();
    }
    return replacesConnection;
  }

  return {
    profile: () => current().trusted,
    register(trusted, localToken) {
      return commit({ trusted, selected: { endpoint: trusted.endpoint, localToken } });
    },
    forget() {
      const state = current();
      if (!state.trusted) return false;
      commit({ selected: trustedStore(state) ? undefined : state.selected });
      return true;
    },
    usesHostCredential: () => !current().selected,
    read: () => target(current()),
    defaultTarget,
    replace({ endpoint, localToken }) {
      const state = current();
      const next = { ...state, selected: { endpoint, localToken } };
      if (!state.selected && sameRuntimeTarget(defaultTarget(), target(next))) return false;
      return commit(next);
    },
    reset() {
      return commit({ trusted: current().trusted });
    },
  } satisfies RuntimeEndpointConfiguration & {
    profile(): TrustedRuntime | undefined;
    register(profile: TrustedRuntime, localToken: string): boolean;
    forget(): boolean;
  };
}
