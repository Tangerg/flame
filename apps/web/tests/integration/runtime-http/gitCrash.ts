import type { TaskTree } from "@flame/runtime-client/wire";

import { execFile } from "node:child_process";
import { mkdir, rename, watch, writeFile } from "node:fs/promises";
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

export function shellWord(value: string) {
  return `'${value.replaceAll("'", "'\\''")}'`;
}

type GitWrite = "add" | "apply" | "remove" | "read-tree";

export async function holdGitWrite(
  fixture: ReturnType<typeof useRuntimeFixture>,
  command: GitWrite,
  phase: "before" | "after",
) {
  const control = join(fixture.root, `${command}-git`);
  await mkdir(control);
  const git = (await exec("/bin/sh", ["-c", "command -v git"])).stdout.trim();
  const continued = join(control, "continue");
  const marker = "git-write-boundary";
  await writeFile(
    join(control, "git"),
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
if [ ${shellWord(phase)} = after ]; then
  ${shellWord(git)} "$@" || exit
fi
: > ${shellWord(join(control, marker))} || exit
while [ ! -f ${shellWord(continued)} ]; do sleep 0.02 || exit; done
if [ ${shellWord(phase)} = before ]; then
  exec ${shellWord(git)} "$@"
fi
`,
    { mode: 0o700 },
  );
  const writer = fixture.worktreeWriterExecutable;
  const native = writer + ".native";
  await rename(writer, native);
  try {
    await writeFile(
      writer,
      `#!/bin/sh
exec ${shellWord(native)} "$1" ${shellWord(join(control, "git"))}
`,
      { mode: 0o700 },
    );
    const cut = new AbortController();
    const events = watch(control, { signal: cut.signal });
    const entered = (async () => {
      for await (const event of events) if (event.filename === marker) return;
      throw new Error("native Git did not reach the write boundary");
    })();
    return {
      entered,
      async resume() {
        cut.abort();
        try {
          await writeFile(continued, "");
        } finally {
          await rename(native, writer);
        }
      },
    };
  } catch (error) {
    await rename(native, writer);
    throw error;
  }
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
