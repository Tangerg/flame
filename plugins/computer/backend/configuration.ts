import { isAbsolute } from "node:path";
import { z } from "zod";
import { dataDirectory, packageDirectory, parseJSON } from "@flame/backend-sdk";

const desktopVariables = [
  "DISPLAY",
  "XAUTHORITY",
  "DBUS_SESSION_BUS_ADDRESS",
  "XDG_RUNTIME_DIR",
  "XDG_CONFIG_HOME",
  "XDG_DATA_HOME",
  "XDG_SESSION_TYPE",
  "LANG",
  "LC_ALL",
  "LC_CTYPE",
  "TZ",
] as const;
const desktopEnvironment = z.partialRecord(
  z.enum(desktopVariables),
  z
    .string()
    .max(16384)
    .refine((value) => !value.includes("\0")),
);

export interface Configuration {
  readonly application: string;
  readonly packageRoot: string;
  readonly data: string;
  readonly browser: boolean;
  readonly audio: boolean;
  readonly environment: Readonly<Record<string, string>>;
}

function absolute(value: string | undefined, label: string): string {
  if (!value || !isAbsolute(value) || /[\0\r\n]/.test(value)) {
    throw new Error(`computer: ${label} must be an absolute path`);
  }
  return value;
}

function enabled(value: string | undefined, label: string): boolean {
  if (value === undefined || value === "false") return false;
  if (value === "true") return true;
  throw new Error(`computer: ${label} must be true or false`);
}

type DesktopOverrides = Partial<
  Record<(typeof desktopVariables)[number], string>
>;

function desktopOverrides(encoded: string): DesktopOverrides {
  if (Buffer.byteLength(encoded) > 64 * 1024) {
    throw new Error("computer: desktop environment exceeds its bound");
  }
  try {
    const value = parseJSON(encoded);
    if (
      value &&
      typeof value === "object" &&
      Object.keys(value).some(
        (key) => !(desktopVariables as readonly string[]).includes(key),
      )
    ) {
      throw new Error("unsupported desktop variable");
    }
    return desktopEnvironment.parse(value);
  } catch (cause) {
    throw new Error("computer: invalid desktop environment", { cause });
  }
}

// An override wins over the Runtime's own value for each desktop variable.
function desktopSelection(
  overrides: DesktopOverrides,
  environment: NodeJS.ProcessEnv,
): Record<string, string> {
  const selected: Record<string, string> = {};
  for (const name of desktopVariables) {
    const value = overrides[name] ?? environment[name];
    if (value === undefined) continue;
    if (value.includes("\0") || value.startsWith("()")) {
      throw new Error("computer: invalid desktop environment");
    }
    selected[name] = value;
  }
  return selected;
}

export function configuration(
  environment: NodeJS.ProcessEnv,
): Configuration | undefined {
  const application = environment.FLAME_COMPUTER_APPLICATION;
  const browser = enabled(environment.FLAME_COMPUTER_BROWSER, "browser");
  const audio = enabled(environment.FLAME_COMPUTER_AUDIO, "audio");
  if (application === undefined || application === "") {
    if (browser || audio || environment.FLAME_COMPUTER_DESKTOP_ENVIRONMENT) {
      throw new Error("computer: options require a selected CUA application");
    }
    return undefined;
  }
  const selected = desktopSelection(
    desktopOverrides(environment.FLAME_COMPUTER_DESKTOP_ENVIRONMENT ?? "{}"),
    environment,
  );
  return Object.freeze({
    application: absolute(application, "CUA application"),
    packageRoot: absolute(packageDirectory(), "plugin root"),
    data: absolute(dataDirectory(), "plugin data"),
    browser,
    audio,
    environment: Object.freeze(selected),
  });
}
