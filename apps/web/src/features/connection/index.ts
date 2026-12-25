import { onlineManager } from "@tanstack/react-query";
import { definePlugin } from "@/extensions/definePlugin";
import { type createRuntimeConnection } from "@/features/connection/adapters/runtimeConnection";
import {
  RUNTIME_PLUGIN,
  RUNTIME_SERVER_SCOPE,
  RUNTIME_STREAM,
} from "@/features/connection/public/services";

export function createRuntimePlugin(connection: ReturnType<typeof createRuntimeConnection>) {
  return definePlugin({
    name: RUNTIME_PLUGIN,
    provides: { serverScope: RUNTIME_SERVER_SCOPE, stream: RUNTIME_STREAM },
    setup(ctx) {
      const { owner, dispose } = connection.bind(ctx);
      ctx.lifetime.defer(dispose);
      // Every read asks the Runtime, which can be away while the network is up and the reverse.
      onlineManager.setEventListener((setOnline) => {
        const update = () => setOnline(owner.catalogGeneration() !== null);
        update();
        return owner.subscribeConnection(update);
      });
      const wake = () => {
        if (document.visibilityState === "visible") owner.wake();
      };
      const { signal } = ctx.lifetime;
      document.addEventListener("visibilitychange", wake, { signal });
      window.addEventListener("focus", wake, { signal });
      window.addEventListener("online", wake, { signal });
      return { serverScope: connection.scope, stream: connection.stream };
    },
  });
}
