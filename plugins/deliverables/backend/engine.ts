import { lstat, mkdtemp, realpath, rm } from "node:fs/promises";
import { join } from "node:path";
import { LIMITS } from "../contracts/limits";
import type { Format } from "../contracts/content";
import {
  ENGINE_SETTINGS,
  OFFICE_PREVIEW_TOOLS,
  type EngineCatalog,
  type EngineRenderReport,
  type Recalculation,
} from "../contracts/evidence";
import {
  SYSTEM_FILES,
  SYSTEM_ROOTS,
  type PrivateDirectory,
} from "./confinement";
import { UnconfirmedProcessExit } from "./process";
import { RenderInvocation } from "./engine-invocation";
import {
  type Configuration,
  TESSDATA,
  type Tool,
  absolute,
  configuration,
  hasErrorCode,
  requireConfinement,
  within,
} from "./engine-installation";
import {
  type RenderFile,
  checkedDirectory,
  privateDirectory,
} from "./engine-output";
import { refusal } from "./refusal";

export class Engine {
  readonly #configuration: Configuration;
  readonly #data: string;
  readonly #lifetime = new AbortController();
  #active?: Promise<unknown>;
  #cleanupFailure?: unknown;

  constructor(environment: NodeJS.ProcessEnv, privateData: string) {
    this.#configuration = configuration(environment);
    this.#data = privateData;
    if (!absolute(privateData)) {
      this.#configuration.issues.push(
        "The plugin data directory must be an absolute canonical path.",
      );
    }
  }

  catalog(): EngineCatalog {
    const config = this.#configuration;
    return {
      platform: process.platform,
      configured:
        !config.issues.length &&
        (process.platform === "linux" || process.platform === "darwin") &&
        OFFICE_PREVIEW_TOOLS.every((name) => config.tools[name]),
      configuration: Object.fromEntries([
        ...Object.entries(ENGINE_SETTINGS).map(([tool, name]) => [
          name,
          config.tools[tool as Tool],
        ]),
        [TESSDATA, config.tessdata],
        ["FLAME_DELIVERABLES_TOOL_ROOTS", JSON.stringify(config.roots)],
      ]),
      limitations: [
        ...config.issues,
        "Configured paths do not establish availability; each invocation verifies executable files and native confinement.",
        "LibreOffice can change Microsoft Office features, layout and formula behavior. Recalculation creates a new revision and needs formula-result inspection.",
        "Font substitution and visual quality remain unverified until the actual page previews are reviewed.",
        "Only explicitly mounted system fonts and installation assets are readable; user font directories are not exposed.",
        "macOS requires actual binaries that work with process-fork denied. Launchers or tools requiring helper processes are refused.",
        ...(!config.tools.pdftotext
          ? ["Embedded PDF text requires FLAME_DELIVERABLES_PDFTOTEXT."]
          : []),
        ...(!config.tools.tesseract
          ? [
              "PDF scan recognition requires a confined Tesseract installation and English trained data.",
            ]
          : []),
      ],
    };
  }

  render(
    format: Format,
    bytes: Uint8Array,
    signal: AbortSignal,
  ): Promise<{ report: EngineRenderReport; files: RenderFile[] }> {
    return this.#admit(bytes, signal, (invocation) =>
      invocation.render(format),
    );
  }

  recalculate(
    bytes: Uint8Array,
    signal: AbortSignal,
  ): Promise<{ bytes: Uint8Array; report: Recalculation }> {
    return this.#admit(bytes, signal, (invocation) => invocation.recalculate());
  }

  async close(): Promise<void> {
    this.#lifetime.abort(
      refusal("engine_closed", "the rendering engine is closed"),
    );
    await this.#active?.catch(() => {});
    if (this.#cleanupFailure) throw this.#cleanupFailure;
  }

  #admit<T>(
    bytes: Uint8Array,
    signal: AbortSignal,
    operation: (invocation: RenderInvocation) => Promise<T>,
  ): Promise<T> {
    signal.throwIfAborted();
    this.#lifetime.signal.throwIfAborted();
    if (this.#cleanupFailure) {
      throw refusal(
        "engine_closed",
        "rendering is unavailable after unconfirmed cleanup",
      );
    }
    if (this.#active) {
      throw refusal(
        "engine_busy",
        "A rendering operation is already active; no second operation was queued.",
      );
    }
    if (
      !(bytes instanceof Uint8Array) ||
      !bytes.byteLength ||
      bytes.byteLength > LIMITS.fileBytes
    ) {
      throw refusal(
        "engine_input_limit",
        "The native source bytes exceed the rendering input limit.",
      );
    }
    if (this.#configuration.issues.length) {
      throw refusal(
        "engine_configuration",
        this.#configuration.issues.join(" "),
      );
    }
    if (process.platform !== "linux" && process.platform !== "darwin") {
      throw refusal(
        "engine_unavailable",
        "Native rendering confinement is unsupported on this platform.",
      );
    }
    const input = new Uint8Array(bytes);
    const deadline = new AbortController();
    const timer = setTimeout(
      () =>
        deadline.abort(
          refusal(
            "engine_timeout",
            "the native office or PDF operation exceeded its deadline",
          ),
        ),
      LIMITS.processMs,
    );
    const owned = AbortSignal.any([
      signal,
      this.#lifetime.signal,
      deadline.signal,
    ]);
    const done = this.#invoke(
      process.platform,
      input,
      owned,
      operation,
    ).finally(() => {
      clearTimeout(timer);
      this.#active = undefined;
    });
    this.#active = done;
    return done;
  }

  async #invoke<T>(
    platform: "darwin" | "linux",
    input: Uint8Array,
    signal: AbortSignal,
    operation: (invocation: RenderInvocation) => Promise<T>,
  ): Promise<T> {
    let directory: PrivateDirectory | undefined;
    let result!: T;
    let failure: { cause: unknown } | undefined;
    try {
      await this.#admitReadRoots(SYSTEM_ROOTS[platform], signal);
      await requireConfinement();
      directory = await this.#directory(signal);
      signal.throwIfAborted();
      result = await operation(
        new RenderInvocation(
          platform,
          this.#configuration,
          directory,
          input,
          signal,
        ),
      );
    } catch (cause) {
      if (cause instanceof UnconfirmedProcessExit) this.#cleanupFailure = cause;
      failure = { cause };
    }
    if (directory && !this.#cleanupFailure) {
      try {
        await rm(directory.root, { recursive: true, force: true });
      } catch (cause) {
        this.#cleanupFailure = cause;
        failure = {
          cause: failure
            ? new AggregateError(
                [failure.cause, cause],
                "deliverables: invocation and scratch cleanup failed",
              )
            : cause,
        };
      }
    }
    if (failure) throw failure.cause;
    signal.throwIfAborted();
    return result;
  }

  // Every read root is mounted into the renderer, so none may expose private plugin data.
  async #admitReadRoots(
    system: readonly string[],
    signal: AbortSignal,
  ): Promise<void> {
    const configuredRoots = this.#configuration.roots;
    const data = await realpath(this.#data);
    if (data !== this.#data || !(await lstat(data)).isDirectory()) {
      throw refusal(
        "engine_private_directory",
        "The plugin data directory must be canonical.",
      );
    }
    for (const root of [...system, ...SYSTEM_FILES, ...configuredRoots]) {
      signal.throwIfAborted();
      const configured = configuredRoots.includes(root);
      let canonical: string;
      try {
        canonical = await realpath(root);
      } catch (cause) {
        if (configured || !hasErrorCode(cause, "ENOENT")) throw cause;
        canonical = root;
      }
      if (
        within(canonical, data) ||
        within(data, canonical) ||
        (configured &&
          (canonical !== root || !(await lstat(root)).isDirectory()))
      ) {
        throw refusal(
          "engine_configuration",
          "An installation read root is noncanonical or overlaps private plugin data.",
        );
      }
    }
  }

  async #directory(signal: AbortSignal): Promise<PrivateDirectory> {
    signal.throwIfAborted();
    const base = join(this.#data, "engine");
    try {
      await privateDirectory(base);
    } catch (cause) {
      if (!hasErrorCode(cause, "EEXIST")) throw cause;
    }
    await checkedDirectory(base);
    const root = await mkdtemp(join(base, "invocation-"));
    try {
      await checkedDirectory(root);
      const directory = {
        root,
        input: join(root, "input"),
        output: join(root, "output"),
        home: join(root, "home"),
        temporary: join(root, "tmp"),
      };
      for (const child of [
        directory.input,
        directory.output,
        directory.home,
        directory.temporary,
      ]) {
        await privateDirectory(child);
      }
      for (const child of ["cache", "config", "data"]) {
        await privateDirectory(join(directory.home, child));
      }
      await privateDirectory(join(directory.home, "cache", "fontconfig"));
      return directory;
    } catch (cause) {
      try {
        await rm(root, { recursive: true, force: true });
      } catch (cleanup) {
        this.#cleanupFailure = cleanup;
        throw cleanup;
      }
      throw cause;
    }
  }
}
