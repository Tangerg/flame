import { execFile, spawn } from "node:child_process";
import { performance } from "node:perf_hooks";
import { setTimeout as delay } from "node:timers/promises";
import { Refusal } from "@flame/backend-sdk/mcp";
import { LIMITS } from "../contracts/limits";
import type { ProcessPlan } from "./confinement";
import { refusal } from "./refusal";

export class UnconfirmedProcessExit extends Error {}

interface ProcessIO {
  input?: Uint8Array;
  inputBytes?: number;
  stdoutBytes?: number;
  stderrBytes?: number;
}

function missing(cause: unknown): boolean {
  return cause instanceof Error && "code" in cause && cause.code === "ESRCH";
}

function groupExists(pid: number): boolean {
  try {
    process.kill(-pid, 0);
    return true;
  } catch (cause) {
    if (missing(cause)) return false;
    throw new UnconfirmedProcessExit(
      "deliverables: process group cannot be inspected",
      { cause },
    );
  }
}

function residentBytes(pid: number): Promise<number> {
  return new Promise((resolve, reject) => {
    execFile(
      "/bin/ps",
      ["-o", "rss=", "-p", String(pid)],
      {
        encoding: "utf8",
        env: { LANG: "C", LC_ALL: "C" },
        timeout: 1000,
        killSignal: "SIGKILL",
        maxBuffer: 1024,
      },
      (error, stdout, stderr) => {
        if (error)
          return reject(
            error.code === 1 && stdout.trim() === "" && stderr === ""
              ? Object.assign(error, { code: "ESRCH" })
              : error,
          );
        const value = stdout.trim();
        const bytes = Number(value) * 1024;
        if (!/^\d+$/.test(value) || !Number.isSafeInteger(bytes))
          return reject(
            new Error("deliverables: invalid resident memory observation"),
          );
        resolve(bytes);
      },
    );
  });
}

function streamBounds(options: ProcessIO) {
  const bounds = {
    input: options.inputBytes ?? LIMITS.inputBytes,
    stdout: options.stdoutBytes ?? LIMITS.outputBytes,
    stderr: options.stderrBytes ?? LIMITS.outputBytes,
  };
  if (
    Object.values(bounds).some(
      (value) => !Number.isSafeInteger(value) || value < 0,
    )
  )
    throw new RangeError("deliverables: invalid process stream bound");
  return bounds;
}

function admittedInput(
  input: Uint8Array | undefined,
  limit: number,
): Buffer | undefined {
  if (input === undefined) return undefined;
  if (!(input instanceof Uint8Array) || input.byteLength > limit)
    throw refusal(
      "process_input_limit",
      "The confined process input exceeds its admitted byte limit.",
    );
  return Buffer.from(input);
}

// The kernel may observe exit before Node delivers the child event, so a
// vanished process is reported as exited: only the original close and status
// can settle the operation.
async function watchResidentMemory(
  pid: number,
  limit: number,
  signal: AbortSignal,
  report: { exited(): void; failed(cause: Refusal): void },
): Promise<void> {
  try {
    while (!signal.aborted) {
      const bytes = await residentBytes(pid);
      if (signal.aborted) return;
      if (bytes > limit)
        throw refusal(
          "process_memory_limit",
          "The confined process exceeded its resident memory limit.",
        );
      await delay(LIMITS.processMemorySampleMs, undefined, { signal });
    }
  } catch (cause) {
    if (signal.aborted) return;
    if (missing(cause)) {
      report.exited();
      return;
    }
    report.failed(
      cause instanceof Refusal
        ? cause
        : Object.assign(
            refusal(
              "process_resources_unavailable",
              "The confined process memory could not be measured.",
            ),
            { cause },
          ),
    );
  }
}

async function awaitGroupGone(pid: number): Promise<void> {
  const deadline = performance.now() + LIMITS.processExitMs;
  while (groupExists(pid)) {
    if (performance.now() >= deadline)
      throw new UnconfirmedProcessExit(
        "deliverables: descendants remain after process close",
      );
    await new Promise<void>((resolve) => setTimeout(resolve, 20));
  }
}

// One call owns every captured byte and the actual close. Linux's PID namespace
// contains descendants; Darwin's policy denies fork, so its child handle suffices.
export async function runProcess(
  plan: ProcessPlan,
  signal: AbortSignal,
  options: ProcessIO = {},
): Promise<{ stdout: string; stderr: string }> {
  signal.throwIfAborted();
  const {
    input: inputLimit,
    stdout: outputLimit,
    stderr: errorLimit,
  } = streamBounds(options);
  const input = admittedInput(options.input, inputLimit);
  const child = spawn(plan.command, plan.args, {
    cwd: plan.cwd,
    env: plan.env,
    detached: true,
    shell: false,
    stdio: [input === undefined ? "ignore" : "pipe", "pipe", "pipe"],
  });
  const stdout: Buffer[] = [];
  const stderr: Buffer[] = [];
  let outputSize = 0;
  let errorSize = 0;
  let failure: Error | undefined;
  let exited = false;
  let inputFinished = input === undefined;
  let exitTimer: ReturnType<typeof setTimeout> | undefined;
  const monitoring = new AbortController();
  let monitor = Promise.resolve();
  const unconfirmed = Promise.withResolvers<never>();
  const awaitExit = () => {
    exitTimer ??= setTimeout(() => {
      unconfirmed.reject(
        new UnconfirmedProcessExit(
          "deliverables: confined process exit is unconfirmed",
        ),
      );
    }, LIMITS.processExitMs);
  };
  const stop = () => {
    monitoring.abort();
    if (child.pid) {
      try {
        if (plan.containment.kind === "namespace")
          process.kill(-child.pid, "SIGKILL");
        else if (!exited) child.kill("SIGKILL");
      } catch (cause) {
        if (!missing(cause)) {
          failure = new UnconfirmedProcessExit(
            "deliverables: confined process could not be stopped",
            { cause },
          );
          unconfirmed.reject(failure);
        }
      }
    }
    awaitExit();
  };
  const capture = (stream: "stdout" | "stderr", chunk: Buffer) => {
    if (stream === "stderr") errorSize += chunk.byteLength;
    else outputSize += chunk.byteLength;
    if (outputSize > outputLimit || errorSize > errorLimit) {
      failure ??= refusal(
        "process_output_limit",
        "The confined process exceeded its admitted stream byte limit.",
      );
      stop();
      return;
    }
    (stream === "stderr" ? stderr : stdout).push(Buffer.from(chunk));
  };
  child.stdout!.on("data", (chunk: Buffer) => capture("stdout", chunk));
  child.stderr!.on("data", (chunk: Buffer) => capture("stderr", chunk));
  for (const stream of [child.stdout!, child.stderr!])
    stream.once("error", (cause: unknown) => {
      failure ??= Object.assign(
        refusal(
          "process_output_failed",
          "The confined process output could not be read completely.",
        ),
        { cause },
      );
      stop();
    });
  const closed = new Promise<Refusal | undefined>((resolve) => {
    child.once("error", (cause) => {
      failure ??= refusal(
        "process_unavailable",
        "The configured confinement tool could not be started.",
      );
      if (cause && child.pid) stop();
    });
    // Terminate descendants even when the direct command exits successfully;
    // otherwise a child retaining stdio would keep close pending indefinitely.
    child.once("exit", () => {
      exited = true;
      monitoring.abort();
      if (plan.containment.kind === "namespace") stop();
    });
    child.once("close", (status, terminationSignal) => {
      monitoring.abort();
      if (status === 0) return resolve(undefined);
      resolve(
        refusal(
          "process_failed",
          terminationSignal
            ? `the confined process terminated with ${terminationSignal}`
            : `the confined process exited with status ${status}`,
        ),
      );
    });
  });
  const abort = () => stop();
  signal.addEventListener("abort", abort, { once: true });
  child.once("spawn", () => {
    if (signal.aborted) stop();
    if (plan.containment.kind === "single" && child.pid) {
      const pid = child.pid;
      const limit = plan.containment.residentLimitBytes;
      monitor = watchResidentMemory(pid, limit, monitoring.signal, {
        exited: awaitExit,
        failed: (cause) => {
          failure ??= cause;
          stop();
        },
      });
    }
  });
  if (signal.aborted) stop();
  if (input !== undefined) {
    child.stdin!.once("error", (cause: unknown) => {
      if (signal.aborted || exited) return;
      failure ??= Object.assign(
        refusal(
          "process_input_failed",
          "The confined process did not accept its complete input.",
        ),
        { cause },
      );
      stop();
    });
    child.stdin!.once("finish", () => {
      inputFinished = true;
    });
    child.stdin!.end(input);
  }
  try {
    const exitFailure = await Promise.race([closed, unconfirmed.promise]);
    clearTimeout(exitTimer);
    if (child.pid && plan.containment.kind === "namespace")
      await awaitGroupGone(child.pid);
    if (failure) throw failure;
    signal.throwIfAborted();
    if (!inputFinished)
      throw refusal(
        "process_input_failed",
        "The confined process closed before its complete input was written.",
      );
    if (exitFailure) throw exitFailure;
    return {
      stdout: Buffer.concat(stdout).toString("utf8"),
      stderr: Buffer.concat(stderr).toString("utf8"),
    };
  } finally {
    monitoring.abort();
    await monitor;
    clearTimeout(exitTimer);
    signal.removeEventListener("abort", abort);
  }
}
