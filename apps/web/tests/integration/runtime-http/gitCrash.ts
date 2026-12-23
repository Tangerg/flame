import type { TaskTree } from "@flame/runtime-client/wire";

import { execFile } from "node:child_process";
import { once } from "node:events";
import { mkdir, rename, writeFile } from "node:fs/promises";
import { createServer, type Socket } from "node:net";
import { join } from "node:path";
import { promisify } from "node:util";
import type { useRuntimeFixture } from "./fixture";
import { within } from "./observation";

const exec = promisify(execFile);

export function gitIn(cwd: string) {
  return (...args: string[]) =>
    exec(
      "git",
      [
        "-c",
        "user.name=Receipt Fixture",
        "-c",
        "user.email=fixture@example.test",
        "-c",
        "core.hooksPath=/dev/null",
        "-c",
        "commit.gpgSign=false",
        ...args,
      ],
      { cwd },
    );
}

function shellWord(value: string) {
  return `'${value.replaceAll("'", "'\\''")}'`;
}

type GitWrite = "add" | "apply" | "remove" | "read-tree";

async function interceptWriter(
  fixture: ReturnType<typeof useRuntimeFixture>,
  wrap: (native: string, pause: string) => Promise<string> | string,
) {
  const writer = fixture.worktreeWriterExecutable;
  const native = writer + ".native";
  const path = writer + ".sock";
  const arrival = Promise.withResolvers<void>();
  let peer: Socket | undefined;
  const server = createServer((socket) => {
    if (peer) return socket.destroy();
    peer = socket;
    arrival.resolve();
  });
  await once(server.listen(path), "listening");

  // The writer must remain blocked until the test observes the exact side effect.
  // Filesystem notifications can be coalesced or lost on a busy host.
  const wait = `const socket = require("node:net").createConnection(process.argv[1]);
process.exitCode = 1;
socket.once("data", () => { process.exitCode = 0; socket.end(); });`;
  const pause = `${shellWord(process.execPath)} -e ${shellWord(wait)} ${shellWord(path)} || exit`;
  try {
    const script = await wrap(native, pause);
    await rename(writer, native);
    try {
      await writeFile(writer, `#!/bin/sh\n${script}\n`, { mode: 0o700 });
    } catch (cause) {
      await rename(native, writer);
      throw cause;
    }
  } catch (cause) {
    server.close();
    throw cause;
  }

  return {
    entered: arrival.promise,
    async resume() {
      server.close();
      try {
        await rename(native, writer);
        peer?.end("resume");
      } catch (cause) {
        peer?.destroy();
        throw cause;
      }
    },
  };
}

export function holdTaskWriter(fixture: ReturnType<typeof useRuntimeFixture>) {
  return interceptWriter(fixture, (_native, pause) => `${pause}\nexec "$0" "$@"`);
}

export function holdGitWrite(
  fixture: ReturnType<typeof useRuntimeFixture>,
  command: GitWrite,
  phase: "before" | "after",
) {
  return interceptWriter(fixture, async (native, pause) => {
    const control = join(fixture.root, `${command}-git`);
    await mkdir(control);
    const git = (await exec("/bin/sh", ["-c", "command -v git"])).stdout.trim();
    const intercepted = join(control, "git");
    await writeFile(
      intercepted,
      `#!/bin/sh
previous=
selected=
for argument do
  case "$argument" in
    add) if [ "$previous" = worktree ]; then selected=add; fi ;;
    apply) selected=apply ;;
    remove) if [ "$previous" = worktree ]; then selected=remove; fi ;;
    --reset) if [ "$previous" = read-tree ]; then selected=read-tree; fi ;;
  esac
  previous=$argument
done
if [ "$selected" != ${shellWord(command)} ]; then
  exec ${shellWord(git)} "$@"
fi
${phase === "before" ? `${pause}\nexec ${shellWord(git)} "$@"` : `${shellWord(git)} "$@" || exit\n${pause}`}
`,
      { mode: 0o700 },
    );
    return `exec ${shellWord(native)} "$1" ${shellWord(intercepted)}`;
  });
}

export async function crashAfterGit(
  fixture: ReturnType<typeof useRuntimeFixture>,
  command: GitWrite,
  invoke: () => Promise<unknown>,
  observeWrite: () => Promise<void>,
  afterExit?: () => Promise<void>,
) {
  const boundary = await holdGitWrite(fixture, command, "after");
  const original = invoke().then(
    (response) => {
      throw new Error(`original request answered before termination: ${JSON.stringify(response)}`);
    },
    (cause) => cause,
  );
  try {
    await within(
      Promise.race([
        boundary.entered,
        original.then((cause) => {
          throw cause;
        }),
      ]),
      "the completed native Git write",
    );
    await observeWrite();
    await fixture.client.close();
    await fixture.killRuntimeProcess();
    await within(original, "the disconnected original request");
    await afterExit?.();
  } finally {
    await boundary.resume();
  }
}

export async function taskOpening(fixture: ReturnType<typeof useRuntimeFixture>, path: string) {
  const sourceId = await fixture.resolveWorkspaceId(path);
  const state = await fixture.client.workspaces.checkout({ workspaceId: sourceId });
  if (!state) throw new Error("Missing test checkout");
  return { sourceId, revision: state.revision, base: "HEAD" };
}
export function taskKey(task: TaskTree) {
  return { taskId: task.id, version: task.version };
}
