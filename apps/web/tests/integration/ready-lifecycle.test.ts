import { remove } from "dougong";
import { expect, it, onTestFinished } from "vitest";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { definePlugin } from "@/extensions/definePlugin";
import { READY_HANDLER } from "@/extensions/lifecycle";
import { contributionsTo } from "@/extensions/kernel";
import { defineExtensionPoint } from "@/extensions/contracts";
import { usePluginErrorStore } from "@/extensions/errors";

it("runs ready handlers in order and withdraws what a removed plugin contributed", async () => {
  const point = defineExtensionPoint<string>({ id: "test.withdrawn", keying: "multi" });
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
      name: "test.contributor",
      setup({ contributions }) {
        contributions.add(point, "contributed");
      },
    }),
  ]);
  onTestFinished(() => stopKernel(host));
  expect(calls).toEqual(["first", "last"]);
  expect(usePluginErrorStore.getState().log).toContainEqual(
    expect.objectContaining({ plugin: "test.ready", message: "ready rejected" }),
  );
  const values = () =>
    contributionsTo(point)
      .get()
      .map(({ value }) => value);
  expect(values()).toEqual(["contributed"]);
  await host.apply(await host.plan([remove("test.contributor")]));
  expect(values()).toEqual([]);
});
