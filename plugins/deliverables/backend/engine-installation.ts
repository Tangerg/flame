import { constants } from "node:fs";
import { access, lstat, realpath } from "node:fs/promises";
import { isAbsolute, join, relative, resolve, sep } from "node:path";
import { ENGINE_SETTINGS } from "../contracts/evidence";
import { DARWIN_SHELL } from "./confinement";
import { refusal } from "./refusal";

export const TESSDATA = "FLAME_DELIVERABLES_TESSDATA";
export type Tool = keyof typeof ENGINE_SETTINGS;

export interface Configuration {
  tools: Record<Tool, string>;
  tessdata: string;
  roots: string[];
  issues: string[];
}

const GENERAL_ROOTS = new Set([
  "/",
  "/home",
  "/Users",
  "/root",
  "/workspace",
  "/workspace/scratch",
  "/tmp",
  "/var",
  "/private",
  "/opt",
  "/Applications",
  "/etc",
]);

export function within(root: string, path: string): boolean {
  const suffix = relative(root, path);
  return (
    suffix === "" ||
    (!suffix.startsWith(`..${sep}`) && suffix !== ".." && !isAbsolute(suffix))
  );
}

export function absolute(value: string): boolean {
  return (
    isAbsolute(value) &&
    resolve(value) === value &&
    !Array.from(value).some(
      (character) =>
        character.codePointAt(0)! < 32 || character.codePointAt(0) === 127,
    )
  );
}

export function configuration(environment: NodeJS.ProcessEnv): Configuration {
  const issues: string[] = [];
  // ENGINE_SETTINGS has one entry for every tool, so the loop fills this record.
  const tools = {} as Record<Tool, string>;
  for (const [tool, setting] of Object.entries(ENGINE_SETTINGS) as Array<
    [Tool, string]
  >) {
    const value = environment[setting] ?? "";
    tools[tool] = value;
    if (value && !absolute(value)) {
      issues.push(`${setting} must be an absolute normalized executable path.`);
    }
  }
  const tessdata = environment[TESSDATA] ?? "";
  if (tessdata && !absolute(tessdata)) {
    issues.push(`${TESSDATA} must be an absolute normalized directory.`);
  }
  if (Boolean(tessdata) !== Boolean(tools.tesseract)) {
    issues.push(
      `${TESSDATA} and ${ENGINE_SETTINGS.tesseract} must be configured together.`,
    );
  }
  if (tools.tesseract && !tools.pdftotext) {
    issues.push(
      `${ENGINE_SETTINGS.tesseract} requires ${ENGINE_SETTINGS.pdftotext}.`,
    );
  }
  let roots: string[] = [];
  if (environment.FLAME_DELIVERABLES_TOOL_ROOTS) {
    try {
      const value: unknown = JSON.parse(
        environment.FLAME_DELIVERABLES_TOOL_ROOTS,
      );
      if (
        !Array.isArray(value) ||
        value.length > 16 ||
        value.some(
          (root) =>
            typeof root !== "string" ||
            !absolute(root) ||
            GENERAL_ROOTS.has(root),
        )
      ) {
        throw new Error("invalid roots");
      }
      roots = [...new Set(value as string[])].sort();
    } catch {
      issues.push(
        "FLAME_DELIVERABLES_TOOL_ROOTS must name at most 16 specific absolute installation directories, never a general host root.",
      );
    }
  }
  return { tools, tessdata, roots, issues };
}

export function hasErrorCode(cause: unknown, ...codes: string[]): boolean {
  return (
    cause instanceof Error &&
    "code" in cause &&
    codes.includes(cause.code as string)
  );
}

export async function installedExecutable(
  name: Tool,
  configuration: Configuration,
  roots: readonly string[],
): Promise<string> {
  const configured = configuration.tools[name];
  if (!configured) {
    throw refusal(
      "engine_not_configured",
      `${ENGINE_SETTINGS[name]} is required for this operation.`,
    );
  }
  const invalid = () =>
    refusal(
      "engine_configuration",
      `${ENGINE_SETTINGS[name]} must identify an executable inside an admitted installation root.`,
    );
  try {
    const path = await realpath(configured);
    const info = await lstat(path);
    if (
      !info.isFile() ||
      info.isSymbolicLink() ||
      !roots.some((root) => within(root, path))
    ) {
      throw invalid();
    }
    await access(path, constants.X_OK);
    return path;
  } catch (cause) {
    if (hasErrorCode(cause, "ENOENT", "ENOTDIR", "ELOOP", "EACCES", "EPERM")) {
      throw invalid();
    }
    throw cause;
  }
}

export async function requireTessdata(
  tessdata: string,
  roots: readonly string[],
): Promise<void> {
  const trained = join(tessdata, "eng.traineddata");
  let admitted = false;
  if (roots.some((root) => within(root, tessdata))) {
    try {
      admitted =
        (await realpath(tessdata)) === tessdata &&
        (await lstat(trained)).isFile();
    } catch (cause) {
      if (!hasErrorCode(cause, "ENOENT", "ENOTDIR")) throw cause;
    }
  }
  if (!admitted) {
    throw refusal(
      "engine_configuration",
      `${TESSDATA} must identify an admitted directory containing eng.traineddata.`,
    );
  }
}

export async function requireConfinement(): Promise<void> {
  const confinement =
    process.platform === "linux"
      ? ["/usr/bin/bwrap", "/usr/bin/prlimit"]
      : ["/usr/bin/sandbox-exec", DARWIN_SHELL, "/bin/ps"];
  for (const path of confinement) {
    try {
      await access(path, constants.X_OK);
    } catch {
      throw refusal(
        "engine_unavailable",
        "The required native confinement or resource-limit tool is unavailable.",
      );
    }
  }
}
