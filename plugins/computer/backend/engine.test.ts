import { mkdtemp, readFile, rm } from "node:fs/promises";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, expect, it, vi } from "vitest";
import { rolldown } from "rolldown";
import { canonicalJSON } from "@frame/sdk/json";
import { Engine, type EngineCallScope } from "./engine";

const fixture = fileURLToPath(
  new URL("./fixtures/engine.mjs", import.meta.url),
);
const cleanups: Array<() => Promise<unknown>> = [];

afterEach(async () => {
  for (const cleanup of cleanups.splice(0).reverse()) {
    await cleanup();
  }
  vi.unstubAllEnvs();
});

async function open({
  mode,
  env,
  ownershipPath,
}: {
  mode?: string;
  env?: Record<string, string>;
  ownershipPath?: string;
} = {}): Promise<Engine> {
  const directory = await mkdtemp(join(tmpdir(), "flame-computer-engine-"));
  cleanups.push(() => rm(directory, { recursive: true, force: true }));
  const engine = await Engine.connect(
    {
      command: process.execPath,
      args: [fixture],
      ownershipPath: ownershipPath ?? join(directory, "engine-ownership.json"),
      env: { ...(mode && { COMPUTER_FIXTURE_MODE: mode }), ...env },
    },
    {
      signal: new AbortController().signal,
      onElicitation: async () => ({ action: "cancel" }),
      onRetired() {},
    },
  );
  cleanups.push(() => engine.close());
  return engine;
}

const scope: EngineCallScope = {
  sessionId: "control-session-1",
  turnId: "control-turn-1",
  callId: "original-call-1",
  onDispatch() {},
};

it("keeps exact JSON from the engine through protocol admission", async () => {
  const engine = await open();
  const { result } = await engine.call("js", { code: "exact-result" }, scope);
  expect(canonicalJSON(result.structuredContent)).toBe(
    '{"decimal":1.0000000000000001,"exponent":1e1000,"wide":9007199254740993}',
  );
  expect(canonicalJSON(result.content[0])).toBe(
    '{"_meta":{"wide":9007199254740993},"extension":{"wide":9007199254740993},"text":"exact","type":"text"}',
  );
});

it("uses only the selected process environment without ambient desktop state or credentials", async () => {
  vi.stubEnv("DISPLAY", ":fixture");
  vi.stubEnv("COMPUTER_AMBIENT_SECRET", "private");
  const engine = await open({
    env: { DISPLAY: ":selected", COMPUTER_CONFIGURED: "explicit" },
  });
  expect(
    (await engine.call("js", { code: "environment" }, scope)).result.content,
  ).toEqual([
    {
      type: "text",
      text: JSON.stringify({ display: ":selected", configured: "explicit" }),
    },
  ]);
});

it("rejects a shell command string and does not expose child stderr payloads", async () => {
  await expect(
    Engine.connect(
      {
        command: "node --eval bad",
        args: [],
        env: {},
        ownershipPath: "/unused",
      },
      {
        signal: new AbortController().signal,
        onElicitation: async () => ({ action: "cancel" }),
        onRetired() {},
      },
    ),
  ).rejects.toMatchObject({
    name: "EngineStartupFailure",
    cleanup: "closed",
    cause: expect.objectContaining({
      message: expect.stringContaining("absolute executable"),
    }),
  });
  await expect(open({ mode: "missing-instructions" })).rejects.toMatchObject({
    message:
      "computer: engine connection could not be established (other, permission)",
  });
});

it("stops its owned POSIX worker group before releasing durable ownership", async () => {
  if (process.platform === "win32") return;
  const engine = await open();
  const result = await engine.call("js", { code: "worker" }, scope);
  const pid = Number((result.result.content[0] as { text: string }).text);
  expect(pid).toBeGreaterThan(0);
  await engine.close();
  await expect
    .poll(async () => {
      try {
        if (process.platform === "linux") {
          const state = await readFile(`/proc/${pid}/stat`, "utf8");
          return state.slice(state.lastIndexOf(")") + 2).startsWith("Z");
        }
        process.kill(pid, 0);
        return false;
      } catch (error) {
        return (
          error instanceof Error &&
          "code" in error &&
          ["ENOENT", "ESRCH"].includes(String(error.code))
        );
      }
    })
    .toBe(true);
}, 15_000);

it("a crashed backend cannot launch beside its surviving engine", async () => {
  if (process.platform === "win32") return;
  const directory = await mkdtemp(
    join(tmpdir(), "flame-computer-crash-owner-"),
  );
  cleanups.push(() => rm(directory, { recursive: true, force: true }));
  const ownershipPath = join(directory, "engine-ownership.json");
  const log = join(directory, "engine.jsonl");
  const bundle = await rolldown({
    input: fileURLToPath(new URL("./fixtures/owner.ts", import.meta.url)),
    platform: "node",
    resolve: { mainFields: ["module", "main"] },
  });
  const entry = join(directory, "owner.mjs");
  try {
    await bundle.write({ file: entry, format: "esm" });
  } finally {
    await bundle.close();
  }
  const owner = spawn(process.execPath, [entry, fixture, ownershipPath, log], {
    stdio: ["ignore", "ignore", "pipe", "ipc"],
  });
  let diagnostics = "";
  owner.stderr!.setEncoding("utf8");
  owner.stderr!.on("data", (text: string) => {
    diagnostics = (diagnostics + text).slice(-8192);
  });
  const ownerClosed = new Promise<void>((resolve) =>
    owner.once("close", () => resolve()),
  );
  cleanups.push(async () => {
    if (owner.exitCode === null && owner.signalCode === null) {
      owner.kill("SIGKILL");
    }
    await ownerClosed;
    let ownership: { pid: number | null };
    try {
      ownership = JSON.parse(await readFile(ownershipPath, "utf8"));
    } catch (error) {
      if (
        error instanceof Error &&
        "code" in error &&
        error.code === "ENOENT"
      ) {
        return;
      }
      throw error;
    }
    if (ownership.pid !== null) {
      try {
        process.kill(-ownership.pid, "SIGKILL");
      } catch (error) {
        if (!(
          error instanceof Error &&
          "code" in error &&
          error.code === "ESRCH"
        )) {
          throw error;
        }
      }
    }
  });
  const [request] = await Promise.race([
    once(owner, "message"),
    ownerClosed.then(() => {
      throw new Error(
        "fixture owner exited before request admission: " + diagnostics,
      );
    }),
  ]);
  const record = JSON.parse(await readFile(ownershipPath, "utf8")) as {
    pid: number;
  };
  expect(request).toMatchObject({
    message: "Allow the fixture to use its test window?",
  });
  expect((await readFile(log, "utf8")).includes('"name":"js"')).toBe(true);
  owner.kill("SIGKILL");
  await ownerClosed;
  expect(() => process.kill(-record.pid, 0)).not.toThrow();
  await expect(open({ ownershipPath })).rejects.toMatchObject({
    name: "EngineStartupFailure",
    cleanup: "unconfirmed",
  });
  expect(
    (await readFile(log, "utf8"))
      .trim()
      .split("\n")
      .filter((line) => JSON.parse(line).kind === "start"),
  ).toHaveLength(1);
}, 30_000);
