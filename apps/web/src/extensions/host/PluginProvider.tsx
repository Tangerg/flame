import { type ReactNode } from "react";
import { useEffect, useMemo, useRef, useState } from "react";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import type { AnyPlugin, Host } from "dougong";

interface Props {
  children: ReactNode;
  plugins: AnyPlugin[];
}

export function PluginProvider({ children, plugins }: Props) {
  // Successive kernels share renderer-owned features and must not overlap their lifetimes.
  const predecessor = useRef<Promise<void>>(Promise.resolve());
  const installation = useMemo(() => ({ plugins }), [plugins]);
  const [outcome, setOutcome] = useState<
    | { installation: object; status: "ready" }
    | { installation: object; status: "failed"; error: Error }
    | null
  >(null);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    const previous = predecessor.current;
    const lifetime = (async () => {
      await previous;
      if (signal.aborted) return;
      let host: Host;
      try {
        host = await startKernel(installation.plugins, signal);
      } catch (error) {
        if (signal.aborted && error === signal.reason) return;
        throw error;
      }
      if (!signal.aborted) {
        setOutcome({ installation, status: "ready" });
        await new Promise((resolve) => signal.addEventListener("abort", resolve, { once: true }));
      }
      await stopKernel(host);
    })();
    predecessor.current = lifetime;
    void lifetime.catch((error: unknown) => {
      if (signal.aborted) console.error("[plugin] kernel retirement failed:", error);
      else
        setOutcome({
          installation,
          status: "failed",
          error: new Error("plugin kernel lifecycle failed", { cause: error }),
        });
    });

    return () => controller.abort();
  }, [installation]);

  if (outcome?.installation !== installation) return null;
  if (outcome.status === "failed") throw outcome.error;

  return children;
}
