import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const root = fileURLToPath(new URL("../", import.meta.url));

export function run(
  command,
  args,
  cwd = root,
  env = process.env,
  capture = false,
) {
  return execFileSync(command, args, {
    cwd,
    // Go uses PWD for workspace matching when it names the child directory through a symlink.
    env: { ...env, PWD: resolve(cwd) },
    stdio: capture ? ["ignore", "pipe", "pipe"] : "inherit",
    maxBuffer: 64 * 1024 * 1024,
  });
}
