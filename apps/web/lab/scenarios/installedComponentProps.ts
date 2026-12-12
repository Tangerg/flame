import { type ComponentProps } from "react";
import { type FlameClient } from "@flame/runtime-client";
import { type PluginOperationBinding } from "@flame/runtime-client/wire";
import { type ContributionScope } from "@/extensions/definePlugin";
import { InstalledComponent } from "@/features/plugins/ui/InstalledComponent";
import {
  VISUAL_COMPONENT_INSTALLATION,
  VISUAL_RUNTIME_GENERATION,
  VISUAL_PLUGIN_DIGEST,
} from "./agentFixtureFacts";
export function visualComponentProps(
  runtime: FlameClient,
  lifetime: ContributionScope,
  componentId: string,
  binding?: PluginOperationBinding,
): Omit<ComponentProps<typeof InstalledComponent>, "entry" | "scope"> {
  return {
    runtime,
    lifetime,
    resources: lifetime.lifetime.signal,
    generation: VISUAL_RUNTIME_GENERATION,
    component: {
      installationId: binding?.installationId ?? VISUAL_COMPONENT_INSTALLATION,
      digest: binding?.digest ?? VISUAL_PLUGIN_DIGEST,
      componentId,
    },
    binding,
    saveFile: async () => "requested",
    compose: () => {
      throw new Error("The visual fixture has no component composition");
    },
  };
}
