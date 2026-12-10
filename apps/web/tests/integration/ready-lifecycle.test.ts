import { expect, it, onTestFinished } from "vitest";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { definePlugin } from "@/extensions/definePlugin";
import { READY_HANDLER } from "@/extensions/lifecycle";
import { contributionsTo } from "@/extensions/kernel";
import { defineExtensionPoint } from "@/extensions/contracts";
import { usePluginErrorStore } from "@/extensions/errors";

it("releases ready handlers after dispatch while published readers retain their owners", async () => {
  const retained = defineExtensionPoint<string>({ id: "test.long-reader", keying: "multi" });
  const calls: string[] = [];
  const host = await startKernel([
    definePlugin({
      name: "test.ready",
      setup({ contributions }) {
        contributions.add(
          READY_HANDLER,
          Object.assign(
            () => {
              calls.push("last");
            },
            { order: 4 },
          ),
        );
        contributions.add(
          READY_HANDLER,
          Object.assign(
            () => {
              calls.push("first");
              throw "ready rejected";
            },
            { order: 1 },
          ),
        );
      },
    }),
    definePlugin({
      name: "test.reader",
      setup({ contributions }) {
        contributions.add(retained, "held");
      },
    }),
  ]);
  onTestFinished(() => stopKernel(host));
  expect(calls).toEqual(["first", "last"]);
  expect(usePluginErrorStore.getState().log).toContainEqual(
    expect.objectContaining({ plugin: "test.ready", message: "ready rejected" }),
  );
  expect(contributionsTo(retained).map(({ value }) => value)).toEqual(["held"]);
  const remove = async (name: string) => {
    const change = host.change();
    change.remove(host.installation(name)!);
    await host.apply(await host.plan(change));
  };
  await remove("test.ready");
  await expect(remove("test.reader")).rejects.toMatchObject({ code: "HOST_BUSY" });
});
