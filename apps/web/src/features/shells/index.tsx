import type { FlameClient } from "@flame/runtime-client";
import { definePlugin } from "@/extensions/definePlugin";
import { registerShellDataProviders } from "@/features/shells/adapters/runtimeShells";
import { SHELL_OUTPUT_VIEW } from "@/features/shells/application/shellsAccess";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
import { deferred } from "@/ui/deferred";

export { createShells } from "@/features/shells/adapters/runtimeShells";

export function createShellsPlugin(runtimeClient: () => FlameClient) {
  return definePlugin({
    name: "flame.builtin.shells",
    setup(ctx) {
      registerShellDataProviders(ctx.contributions, runtimeClient);
      ctx.contributions.add(WORKSPACE_VIEW, {
        id: SHELL_OUTPUT_VIEW,
        title: "shells.title",
        order: 65,
        target: "session",
        dock: { defaultPlacement: "dock", icon: "terminal" },
        component: deferred(() =>
          import(/* @flame-lazy:workspace */ "@/features/shells/ui/ShellOutput").then(
            (m) => m.ShellOutput,
          ),
        ),
      });
    },
  });
}
