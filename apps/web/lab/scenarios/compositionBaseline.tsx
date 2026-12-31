import { visualPackage } from "./componentSnapshots";
import type { ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import { vocab } from "@flame/ui";
import { AgentWorkspaceView } from "@/ui/agent/index";
import type { WorkbenchContext } from "@flame/component-sdk";
import type {
  PluginClientComponent,
  PluginComposition,
  PointOrdering,
} from "@flame/runtime-client/wire";
import { definePlugin, type ContributionScope } from "@/extensions/definePlugin";
import { loadPluginsForTest } from "@/test/kernel";
import { DATA_PROVIDER } from "@/extensions/dataProvider";
import { queryClient } from "@/lib/queryClient";
import { RuntimeConnectionGeneration, RuntimeProcess } from "@/features/connection/public/services";
import { ComponentModules } from "@/features/plugins/adapters/componentModules";
import { ComponentCompositions } from "@/features/plugins/ui/ComponentCompositions";
import { RenderingComponent } from "@/features/plugins/ui/InstalledComponent";
import { PACKAGES_KEY } from "@/features/plugins/adapters/packages";
import { COMPOSITION_SAMPLES } from "./compositionFixtureStates";
import { createCompositionTransport } from "./compositionTransport";
import { VISUAL_RUNTIME_PROCESS } from "./agentFixtureFacts";
import declaration from "../../../../examples/plugins/composition/provider/package/io.github.tangerg.flame/declaration.json";
import frames from "../../../../examples/plugins/composition/provider/package/io.github.tangerg.flame/contracts/frames.json";

const styles = stylex.create({
  frame: { display: "flex", height: "100dvh", minHeight: 0, minWidth: 0 },
});

export async function createCompositionFixture(
  state: string,
  wrap: (children: ReactNode) => ReactNode,
) {
  const sample = COMPOSITION_SAMPLES.find((sample) => sample.id === state);
  if (!sample) throw new Error(`Unknown composition sample: ${state}`);
  const entry = declaration.components.find((row) => row.id === "frame") as PluginClientComponent;
  const reference = {
    installationId: "22222222-2222-4222-8222-222222222222",
    release: "b".repeat(64),
    componentId: "composition-consumer",
  };
  const provider = visualPackage(
    "11111111-1111-4111-8111-111111111111",
    "composition-provider",
    "a".repeat(64),
    { components: [entry] },
  );
  const consumer = visualPackage(
    reference.installationId,
    "composition-consumer",
    reference.release,
    {
      points: [
        {
          id: "frames",
          contract: frames.reference,
          composition: frames.composition as PluginComposition,
          scope: frames.scope,
          optional: frames.optional,
          ordering: frames.ordering as PointOrdering,
          value: frames.value,
          attributes: frames.applicability,
        },
      ],
    },
  );
  const rows = [provider, consumer].map(({ installation, release }) => ({
    ...installation,
    release,
  }));
  const installation = provider.installation;
  const count = sample.frames;
  const transport = await createCompositionTransport(installation, entry);
  const runtime = transport.client;
  const modules = new ComponentModules(
    async (_generation, _browser, source) =>
      source ? { ...runtime, componentMethods: [] } : runtime,
    wrap,
  );
  let lifetime!: ContributionScope;
  await loadPluginsForTest(
    definePlugin({
      name: "flame.lab.composition",
      setup(ctx) {
        lifetime = ctx.contributions.child("browser-modules");
        ctx.contributions.add(DATA_PROVIDER, {
          key: PACKAGES_KEY,
          fetcher: async () => rows,
        });
        ctx.lifetime.defer(async () => {
          try {
            await modules.close();
          } finally {
            transport.dispose();
          }
        });
      },
    }),
  );
  queryClient.setQueryData([PACKAGES_KEY], rows);
  const process = new RuntimeProcess(
    "composition-lab",
    VISUAL_RUNTIME_PROCESS.storeNamespace,
    location.origin,
  );
  const connection = new RuntimeConnectionGeneration(process);
  modules.follow({
    connectionGeneration: () => connection,
    subscribeConnection: () => () => {},
    reportConnectionLoss: () => {},
  });
  const compositions = new ComponentCompositions(runtime, modules, process, lifetime);
  function Board({ context }: { context: WorkbenchContext }) {
    return context.compose({
      pointId: "frames",
      target: { scope: "installation", reference: reference.installationId },
      attributes: {},
      order: Array.from({ length: count }, (_, index) => ({
        installationId: installation.id,
        release: installation.selected.digest,
        contributionId: `frame-${index}`,
        contract: frames.reference,
        contractDigest: "f".repeat(64),
      })),
      children: <p>Consumer payload</p>,
    });
  }
  return {
    client: runtime,
    node: (
      <div {...stylex.props(styles.frame)}>
        <AgentWorkspaceView>
          <div {...stylex.props(vocab.scroller)}>
            <RenderingComponent
              entry={Board}
              component={reference}
              process={process}
              compose={compositions.renderer(lifetime, [reference])}
              saveFile={async () => "requested"}
              runtime={runtime}
              binding={undefined}
              lifetime={lifetime}
              resources={lifetime.lifetime.signal}
            />
          </div>
        </AgentWorkspaceView>
      </div>
    ),
  };
}
