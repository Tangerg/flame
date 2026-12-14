import { Lifetime } from "@frame/sdk";
import { expect, it } from "vitest";
import { releaseComponent } from "@/features/plugins/adapters/componentLifetime";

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
