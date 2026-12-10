import console, { Console } from "node:console";
import { syncBuiltinESMExports } from "node:module";
import { Backend } from "./backend.ts";
import { failureDiagnostic, type FailurePhase } from "./diagnostic.ts";

// stdout carries only Frame frames, so every log goes to stderr before the
// author module and its dependencies are evaluated.
export async function startBackend(options: {
  load(): Promise<{ default: Backend }>;
}): Promise<void> {
  Object.assign(
    console,
    new Console({ stdout: process.stderr, stderr: process.stderr }),
  );
  globalThis.console = console;
  syncBuiltinESMExports();
  let failure = false;
  let phase: FailurePhase = "startup";
  const report = (stage: FailurePhase, cause: unknown) => {
    failure = true;
    process.stderr.write(failureDiagnostic(stage, cause));
  };
  // Ending input closes the unit the same way Runtime's close request does.
  const shutdown = () => process.stdin.destroy();
  const uncaught = (cause: unknown) => {
    report("uncaught exception", cause);
    shutdown();
  };
  const rejected = (cause: unknown) => {
    report("unhandled rejection", cause);
    shutdown();
  };
  process.once("uncaughtException", uncaught);
  process.once("unhandledRejection", rejected);
  process.once("SIGTERM", shutdown);
  process.once("SIGINT", shutdown);
  try {
    const loaded = await options.load();
    if (!(loaded.default instanceof Backend))
      throw new Error("plugin: module must export its Backend as default");
    phase = "service";
    await loaded.default.serve();
  } catch (cause) {
    report(phase, cause);
  } finally {
    process.off("uncaughtException", uncaught);
    process.off("unhandledRejection", rejected);
    process.off("SIGTERM", shutdown);
    process.off("SIGINT", shutdown);
    if (failure) process.exitCode = 1;
  }
}
