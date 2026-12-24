import { useEffect, useEffectEvent } from "react";
import { readInstalledViewReference } from "@flame/component-sdk/view-reference";
import { AgentClientPage } from "@/pages/AgentClientPage";
import { definePlugin } from "@/extensions/definePlugin";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { ROUTE } from "@/features/shell/public/routes";
import { useOpenReferenceSource } from "@/features/workspace/public/useOpenReferenceSource";
import { type ClientHost } from "@/platform/host";
import { type Navigator } from "@/lib/navigation";
import { readTranscriptSource } from "@/ui/agent/transcript-source";

export function createMainRoute(host: ClientHost, navigation: Navigator) {
  function OpenReferenceLinks() {
    const openSource = useOpenReferenceSource();
    const open = useEffectEvent((link: URL, signal: AbortSignal) => {
      const transcript = readTranscriptSource(link);
      if (transcript) {
        void openSource(transcript, undefined, { signal });
        return;
      }

      const material = readInstalledViewReference(link);
      if (material) {
        const { view, target, source } = material;
        navigation.go({
          session: "",
          view,
          target,
          source: source ?? null,
          dock: null,
          settings: null,
          subagent: null,
        });
      }
    });

    useEffect(() => {
      let attempt: AbortController | undefined;
      let retired = false;
      const stop = host
        .onReferenceLink?.((link) => {
          if (retired) return;
          attempt?.abort();
          attempt = new AbortController();
          open(link, attempt.signal);
        })
        .catch((error: unknown) =>
          console.error("[desktop] could not subscribe to reference links:", error),
        );
      return () => {
        retired = true;
        attempt?.abort();
        void stop?.then((dispose) => dispose?.());
      };
    }, []);

    return null;
  }

  return definePlugin({
    name: "flame.builtin.main-route",
    setup(ctx) {
      ctx.contributions.add(ROUTE, { id: "main", path: "/", order: 0, component: AgentClientPage });
      if (host.onReferenceLink) {
        contributeLayout(ctx.contributions, "app.overlay", {
          id: "navigation.reference-links",
          component: OpenReferenceLinks,
        });
      }
    },
  });
}
