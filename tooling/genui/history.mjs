import { createHash } from "node:crypto";
import { readFile, readdir } from "node:fs/promises";
import { isDeepStrictEqual } from "node:util";
import { getValue, NodeResolver } from "@a2ui/web_core";
import {
  A2UI_VERSION,
  CATALOG_ID,
} from "../../plugins/genui/contracts/catalog.ts";
import { bindFields } from "../../plugins/genui/contracts/form.ts";
import { isDraftPath } from "../../plugins/genui/contracts/surfaceData.ts";
import plugin from "../../plugins/genui/package/plugin.json" with { type: "json" };
import plugins from "../../plugins/package.json" with { type: "json" };

function digest(value) {
  return createHash("sha256").update(JSON.stringify(value)).digest("hex");
}

async function version() {
  const skill = new URL(
    "../../plugins/genui/package/skills/flame-genui/",
    import.meta.url,
  );
  const files = (await readdir(skill, { recursive: true }))
    .filter((name) => name.endsWith(".md"))
    .sort();
  const contents = await Promise.all(
    files.map(async (name) => [
      name,
      await readFile(new URL(name, skill), "utf8"),
    ]),
  );
  const { locale, timeZone } = Intl.DateTimeFormat().resolvedOptions();
  return {
    plugin: plugin.version,
    catalog: CATALOG_ID,
    protocol: A2UI_VERSION,
    sdk: Object.fromEntries(
      Object.entries(plugins.dependencies).filter(([name]) =>
        name.startsWith("@a2ui/"),
      ),
    ),
    skill: digest(contents),
    locale,
    timeZone,
  };
}

export function resolved(surface, read) {
  const resolver = new NodeResolver(surface);
  try {
    const root = getValue(resolver.rootNode);
    if (!root) throw new Error("missing root on accepted surface");
    const unbind = bindFields(surface.dataModel, root);
    try {
      return read(root);
    } finally {
      unbind();
    }
  } finally {
    resolver.dispose();
  }
}

// Resolved actions serialize as "<Action>". Capture the actual targets
// separately, without dispatching them or installing a host.
function inspect(surface, edits) {
  const { dataModel, componentsModel } = surface;
  const graph = Array.from(
    componentsModel.values,
    ({ id, type, properties }) => ({ id, type, properties }),
  );
  // Inline children can be registered in different batches. Display order
  // belongs to the parent's references, never to registry insertion order.
  graph.sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  const actions = graph.flatMap(({ id, properties }) =>
    properties.action ? [[id, properties.action]] : [],
  );
  return resolved(surface, (root) => {
    const defaults = digest(dataModel.get("/"));
    const initial = digest(root.toJSON());
    const changes = [];
    for (const { path, value } of edits) {
      if (!dataModel.hasPath(path)) {
        throw new Error("unknown replay draft field");
      }
      dataModel.set(path, value);
      changes.push(digest(root.toJSON()));
    }
    return {
      defaults,
      graph: digest(graph),
      actions: digest(actions),
      initial,
      changes,
    };
  });
}

export async function history(responses, file) {
  const edits = file ? JSON.parse(await readFile(file, "utf8")) : [];
  if (
    !Array.isArray(edits) ||
    edits.some(
      (edit) =>
        !Number.isSafeInteger(edit?.block) ||
        edit.block < 1 ||
        typeof edit.path !== "string" ||
        !isDraftPath(edit.path) ||
        !Object.hasOwn(edit, "value"),
    )
  ) {
    throw new Error(
      "expected a list of draft edits with block, path and value",
    );
  }
  const blocks = [];
  const release = await version();
  const perBlock = Map.groupBy(edits, (edit) => edit.block);
  return {
    capture(index, surface) {
      blocks[index - 1] = inspect(surface, perBlock.get(index) ?? []);
    },
    matches(index, surface) {
      return isDeepStrictEqual(
        blocks[index - 1],
        inspect(surface, perBlock.get(index) ?? []),
      );
    },
    result(count) {
      if (edits.some((edit) => edit.block > count)) {
        throw new Error("unknown render block for draft edit");
      }
      return {
        release,
        source: digest(responses.map(({ text }) => text)),
        edits: digest(edits),
        blocks,
      };
    },
  };
}

export function compareHistory(baseline, current) {
  const previous = new Map(baseline.map((row) => [row.runId, row]));
  if (previous.size !== baseline.length) {
    throw new Error("duplicate historical run");
  }
  const results = current.map(({ id, runId, history, blocks }) => {
    const before = previous.get(runId);
    if (
      !history ||
      !before?.history ||
      before.id !== id ||
      history.source !== before.history.source ||
      history.edits !== before.history.edits
    ) {
      throw new Error("replay the same captured runs with identical edits");
    }
    previous.delete(runId);
    const changes = [];
    for (let i = 0; i < Math.max(before.blocks.length, blocks.length); i++) {
      const from = before.blocks[i] ?? "absent";
      const to = blocks[i] ?? "absent";
      if (from !== to) {
        changes.push({ block: i + 1, from, to });
      } else if (from === "accepted") {
        const a = before.history.blocks[i];
        const b = history.blocks[i];
        const fields = Object.keys(a).filter(
          (key) => JSON.stringify(a[key]) !== JSON.stringify(b[key]),
        );
        if (fields.length) changes.push({ block: i + 1, fields });
      }
    }
    return {
      id,
      runId,
      before: before.history.release,
      after: history.release,
      changes,
    };
  });
  if (previous.size) throw new Error("missing historical runs");
  if (results.some((row) => row.changes.length)) process.exitCode = 1;
  return results;
}
