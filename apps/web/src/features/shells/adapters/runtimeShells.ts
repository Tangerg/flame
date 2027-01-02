import { isErrorType, type FlameClient } from "@flame/runtime-client";
import type { Shell } from "@flame/runtime-client/wire";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import type { Contributor } from "@/extensions/definePlugin";
import {
  SESSION_SHELLS_KEY,
  SHELL_COMMAND_KEY,
  type SessionShell,
  type ShellCommandRef,
} from "@/features/shells/application/sessionShells";
import type { ShellsAccess } from "@/features/shells/application/shellsAccess";

function sessionShell({ id, sessionId, itemId, title, state, exitCode }: Shell): SessionShell {
  return { id, sessionId, itemId, title, state, ...(exitCode === undefined ? {} : { exitCode }) };
}

export function registerShellDataProviders(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
): void {
  ctx.add(DATA_PROVIDER, {
    key: SESSION_SHELLS_KEY,
    follows: ["shells"],
    isAffected: ({ sessionId }: { sessionId: string }, { sessionIds }) =>
      !sessionIds?.length || sessionIds.includes(sessionId),
    fetcher: async (params, signal) => {
      const { sessionId } = requiredParams<{ sessionId: string }>(SESSION_SHELLS_KEY, params);
      const shells = await runtimeClient().shells.list({ sessionId }, signal).autoPagingToArray();
      return shells.map(sessionShell);
    },
  });
  ctx.add(DATA_PROVIDER, {
    key: SHELL_COMMAND_KEY,
    fetcher: async (params, signal) => {
      const ref = requiredParams<ShellCommandRef>(SHELL_COMMAND_KEY, params);
      const { body } = await runtimeClient().items.get(ref, signal);
      return (body.type === "tool" && body.target) || null;
    },
  });
}

export function createShells(runtimeClient: () => FlameClient): ShellsAccess {
  return {
    async stop({ sessionId, id }) {
      await runtimeClient().shells.stop({ sessionId, shellId: id });
    },
    async *follow({ sessionId, id }, from, signal) {
      try {
        const { events } = await runtimeClient().shells.watch(
          { sessionId, shellId: id, ...(from === undefined ? {} : { offset: from }) },
          signal,
        );
        for await (const { data, exit } of events) {
          if (data) {
            yield {
              kind: "text",
              bytes: Uint8Array.fromBase64(data.bytes),
              next: data.next,
              more: data.hasMore,
            };
            continue;
          }
          yield { kind: exit ? "end" : "released" };
          return;
        }
      } catch (error) {
        if (!isErrorType(error, "output_released") && !isErrorType(error, "not_found")) throw error;
        yield { kind: "released" };
      }
    },
  };
}
