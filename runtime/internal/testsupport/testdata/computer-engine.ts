import { join } from "node:path";
import { createBackend } from "../../../../plugins/computer/backend/backend";
import { Engine } from "../../../../plugins/computer/backend/engine";

/**
 * The engine of the real application needs an account and a desktop. This one is
 * a process that speaks the same protocol, and the configured application is its
 * program.
 */
export default createBackend(async ({ application, data }, hooks) => {
  const engine = await Engine.connect(
    {
      command: process.execPath,
      args: [application],
      env: {},
      ownershipPath: join(data, "engine-ownership.json"),
    },
    hooks,
  );
  return {
    surface: () => engine.surface(),
    close: () => engine.close(),
    async call(tool, args, scope) {
      if (args.code !== "exit-backend") return engine.call(tool, args, scope);
      scope.onDispatch();
      process.exit(0);
    },
  };
});
