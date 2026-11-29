import { definePlugin } from "@/extensions/definePlugin";
import { type createRuntimeConnection } from "@/features/connection/adapters/runtimeConnection";
import {
  RUNTIME_PLUGIN,
  RUNTIME_SERVER_SCOPE,
  RUNTIME_STREAM,
  type RuntimeConnectionGeneration,
  type RuntimeServerScope,
} from "@/features/connection/public/services";
export function createRuntimePlugin(connection: ReturnType<typeof createRuntimeConnection>) {
  return definePlugin({
    name: RUNTIME_PLUGIN,
    provides: { serverScope: RUNTIME_SERVER_SCOPE, stream: RUNTIME_STREAM },
    setup(ctx) {
      const binding = connection.bind(ctx);
      ctx.lifetime.defer(binding.dispose);
      const serverScope: RuntimeServerScope = {
        followStore: (onStore) => binding.owner.followStore(onStore),
        subscribeReplacement: (onReplace) => binding.owner.subscribeReplacement(onReplace),
      };
      return {
        serverScope,
        stream: {
          connectionGeneration: () => binding.owner.connectionGeneration(),
          subscribeConnection: (onChange: () => void) =>
            binding.owner.subscribeConnection(onChange),
          reportConnectionLoss: (expectedGeneration: RuntimeConnectionGeneration) =>
            binding.owner.reportConnectionLoss(expectedGeneration),
        },
      };
    },
  });
}
