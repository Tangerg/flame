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

type GitStep = "add" | "apply" | "remove" | "read-tree" | "compare-index";

async function interceptWriter(
  fixture: ReturnType<typeof useRuntimeFixture>,
  wrap: (native: string, pause: (writer: string) => string) => Promise<string> | string,
) {
  const writer = fixture.worktreeWriterExecutable;
  const native = writer + ".native";
  const path = writer + ".sock";
  const arrival = Promise.withResolvers<number>();
  let peer: Socket | undefined;
  const server = createServer((socket) => {
    if (peer) return socket.destroy();
    peer = socket;
    socket.once("data", (pid) => arrival.resolve(Number(pid)));
  });
  await once(server.listen(path), "listening");

  // The writer must remain blocked until the test observes the exact side effect.
  // Filesystem notifications can be coalesced or lost on a busy host.
  const wait = `const [, path, writer] = process.argv;
const socket = require("node:net").createConnection(path, () => socket.write(writer));
process.exitCode = 1;
socket.once("data", () => { process.exitCode = 0; socket.end(); });`;
  const pause = (pid: string) =>
    `${shellWord(process.execPath)} -e ${shellWord(wait)} ${shellWord(path)} "${pid}" || exit`;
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

  let restored: Promise<void> | undefined;
  const restore = () => (restored ??= rename(native, writer));
  const release = async (settle: (socket: Socket) => void) => {
    server.close();
    try {
      await restore();
    } catch (cause) {
      peer?.destroy();
      throw cause;
    }
    if (peer) settle(peer);
  };
  return {
    /** Resolves with the process ID of the writer. */
    entered: arrival.promise,
    /** Later writers are native ones, while this one stays at the boundary. */
    restore,
    resume: () => release((socket) => socket.end("resume")),
    /** Ends the paused command before it runs. */
    abandon: () => release((socket) => socket.destroy()),
  };
}

export function holdTaskWriter(fixture: ReturnType<typeof useRuntimeFixture>) {
  return interceptWriter(fixture, (_native, pause) => `${pause("$$")}\nexec "$0" "$@"`);
}

export function holdGitStep(
  fixture: ReturnType<typeof useRuntimeFixture>,
  command: GitStep,
  phase: "before" | "after",
) {
  return interceptWriter(fixture, async (native, pause) => {
    const control = join(fixture.root, `${command}-git`);
    await mkdir(control, { recursive: true });
    const intercepted = join(control, "git");
    const held = pause("$PPID");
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
    --cached) if [ "$previous" = --quiet ]; then selected=compare-index; fi ;;
    --reset) if [ "$previous" = read-tree ]; then selected=read-tree; fi ;;
  esac
  previous=$argument
done
if [ "$selected" != ${shellWord(command)} ]; then
  exec "$writer_git" "$@"
fi
${phase === "before" ? `${held}\nexec "$writer_git" "$@"` : `"$writer_git" "$@" || exit\n${held}`}
`,
      { mode: 0o700 },
    );
    return `export writer_git="$2"\nexec ${shellWord(native)} "$1" ${shellWord(intercepted)}`;
  });
}

type Boundary = Awaited<ReturnType<typeof interceptWriter>>;

/** Whether the task writer goes on without the Runtime, or ends together with it. */
export type WriterFate = "lives" | "dies";
export const writerFates: WriterFate[] = ["lives", "dies"];

/** Ends the Runtime while its writer is at the boundary. The caller releases the boundary. */
export async function crashAt(
  fixture: ReturnType<typeof useRuntimeFixture>,
  boundary: Boundary,
  fate: WriterFate,
  invoke: () => Promise<unknown>,
  observe?: () => Promise<void>,
) {
  const original = invoke().then(
    (response) => {
      throw new Error(`original request answered before termination: ${JSON.stringify(response)}`);
    },
    (cause) => cause,
  );
  const writer = await within(
    Promise.race([
      boundary.entered,
      original.then((cause) => {
        throw cause;
      }),
    ]),
    "the held task writer",
  );
  await observe?.();
  await fixture.client.close();
  await fixture.killRuntimeProcess();
  if (fate === "dies") process.kill(writer, "SIGKILL");
  await within(original, "the disconnected original request");
}

export async function crashAfterGit(
  fixture: ReturnType<typeof useRuntimeFixture>,
  command: GitStep,
  fate: WriterFate,
  invoke: () => Promise<unknown>,
  observeWrite: () => Promise<void>,
  afterExit?: () => Promise<void>,
) {
  const boundary = await holdGitStep(fixture, command, "after");
  try {
    await crashAt(fixture, boundary, fate, invoke, observeWrite);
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
