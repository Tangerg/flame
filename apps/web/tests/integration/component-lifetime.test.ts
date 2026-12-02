import { Lifetime } from "@frame/sdk";
import { expect, it } from "vitest";
import {
  releaseComponent,
  trackComponentWork,
} from "@/features/plugins/adapters/componentLifetime";

it("keeps command identity and joins in-flight component work without replaying its rejection", async () => {
  const use = new Lifetime("component");
  const first = Promise.withResolvers<void>();
  const original = Object.assign(first.promise, { retry: () => Promise.resolve("confirmed") });
  const returned = trackComponentWork(use, use.signal, () => original);
  expect(returned).toBe(original);
  const handled = expect(returned).rejects.toThrow("response lost");
  first.reject(new Error("response lost"));
  await handled;
  await expect(trackComponentWork(use, use.signal, returned.retry)).resolves.toBe("confirmed");
  expect(() =>
    trackComponentWork(use, use.signal, () => {
      throw new Error("factory failed");
    }),
  ).toThrow("factory failed");
  const pending = Promise.withResolvers<void>();
  trackComponentWork(use, use.signal, () => pending.promise);
  let flushed = false;
  const retirement = releaseComponent(use, async () => {
    flushed = true;
  });
  expect(use.signal.aborted).toBe(true);
  expect(flushed).toBe(false);
  pending.resolve();
  await retirement;
  expect(flushed).toBe(true);
  expect((await use.wait()).failures).toEqual([]);
});

it("flushes available proofs and reports both pending owners and transport failure", async () => {
  const use = new Lifetime("component");
  const mount = use.branch("mount");
  const resource = mount.cleanup(() => ({ status: "unconfirmed" }), "reader");
  const flushFailure = new Error("proof transport unavailable");
  const release = releaseComponent(
    use,
    async () => {
      throw flushFailure;
    },
    mount,
  );
  await expect(release).rejects.toMatchObject({
    errors: [
      { cause: { code: "close_unconfirmed", cause: { pending: ["reader"] } } },
      { cause: { code: "close_unconfirmed", cause: { status: "unconfirmed" } } },
      flushFailure,
    ],
  });
  resource.confirmReleased("reader exited");
  expect((await use.wait()).status).toBe("released");
});

it("reports diagnostics when a component has proved release", async () => {
  const use = new Lifetime("component");
  use.cleanup(() => ({ status: "released", error: new Error("cleanup error") }));
  await expect(releaseComponent(use, async () => {})).rejects.toMatchObject({
    errors: [
      {
        cause: {
          code: "close_failed",
          cause: { status: "released", failures: [{ phase: "cleanup" }] },
        },
      },
    ],
  });
});
