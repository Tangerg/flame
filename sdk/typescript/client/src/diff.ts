import type { FlameClient } from "./sdk";
import type { DiffFile, GetDiffRequest } from "./generated/wire.generated";
import { validateWire } from "./generated/wire.validate.generated";

export async function readDiff(
  client: {
    changes: Pick<FlameClient["changes"], "diff">;
    content: Pick<FlameClient["content"], "read">;
  },
  request: GetDiffRequest,
  signal?: AbortSignal,
) {
  const {
    comparison,
    format,
    files: inline,
    manifest,
  } = await client.changes.diff(request, signal);
  if (
    comparison.workspaceId !== request.workspaceId ||
    comparison.mode !== request.mode ||
    (request.revision !== undefined && comparison.revision !== request.revision) ||
    format !== request.format ||
    (inline === undefined) === (manifest === undefined)
  ) {
    throw new Error("Invalid diff response");
  }
  let files: DiffFile[];
  if (manifest) {
    const bytes = await client.content.read(manifest, signal);
    const data: unknown = JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
    if (
      !Array.isArray(data) ||
      !data.every((file): file is DiffFile => !validateWire("DiffFile", file).length)
    ) {
      throw new Error("Invalid diff manifest");
    }
    files = data;
  } else if (inline) {
    files = inline;
  } else {
    throw new Error("Missing diff files");
  }
  const returned = new Set(files.map(({ change }) => change.id));
  if (
    returned.size !== files.length ||
    (request.changeIds &&
      (files.length !== request.changeIds.length ||
        request.changeIds.some((id) => !returned.has(id))))
  ) {
    throw new Error("Diff files do not match the requested changes");
  }
  return { comparison, format, files };
}
