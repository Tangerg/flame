import type {
  AnyPlugin,
  Plugin,
  PluginContext as ContractContext,
  Provisions,
  Requirements,
} from "dougong";
import { ContributionScope } from "@/extensions/contributionScope";
import { type AmbientShell } from "@/extensions/context";
import { createStorage } from "@/extensions/storage";

export { ContributionScope } from "@/extensions/contributionScope";

export type PluginContext<Requires extends Requirements = Requirements> = Omit<
  ContractContext<Requires>,
  "contributions"
> &
  AmbientShell & {
    readonly contributions: ContributionScope;
  };

type PluginSpec<Requires extends Requirements = {}, Provides extends Provisions = {}> = Pick<
  Plugin<void, Requires, Provides>,
  "name" | "requires" | "provides"
> & {
  readonly setup: (
    ctx: PluginContext<NoInfer<Requires>>,
  ) => ReturnType<Plugin<void, Requires, Provides>["setup"]>;
};

export function definePlugin<Requires extends Requirements = {}, Provides extends Provisions = {}>(
  spec: PluginSpec<Requires, Provides>,
): AnyPlugin {
  return {
    ...spec,
    setup: (ctx: ContractContext<Requires>) =>
      spec.setup({
        ...ctx,
        contributions: new ContributionScope(ctx.lifetime, ctx.contributions),
        storage: createStorage(ctx.metadata.pluginName),
      }),
  };
}

export type Contributor = Pick<ContributionScope, "add">;
