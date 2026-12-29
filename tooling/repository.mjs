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

// Runs every named check, so one failure does not hide the result of another.
export async function checkAll(checks) {
  const failures = [];
  for (const [name, check] of checks) {
    try {
      await check();
    } catch (error) {
      console.error(error);
      failures.push(`${name}: ${error.message}`);
    }
  }
  if (failures.length > 0) {
    throw new Error(
      ["failed checks:", ...failures].join("\n").replaceAll("\n", "\n  "),
    );
  }
}
