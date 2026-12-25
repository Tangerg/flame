import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { expect, it } from "vitest";
import { parseJSON } from "@frame/sdk/json";
import {
  canonicalJSON,
  identifyJSON,
  InvocationOrigin,
  InvocationScope,
} from "@flame/backend-sdk";
import { METHODS } from "../contracts/methods";
import {
  remainingReceiptBudget,
  type ReceiptLimits,
} from "../contracts/limits";
import { evidenceBytes } from "./receiptEvidence";
import { Receipts, type OriginalCommand } from "./receipts";
import {
  deliverable,
  toolResult,
  type OriginalToolResult,
} from "./tool-result";

const limits = {
  maxRecords: 10,
  maxBytes: 4096,
  maxInputBytes: 1024,
  maxResultBytes: 512,
};

function command(id: string, method: string): OriginalCommand {
  const { canonical, digest } = identifyJSON({
    sessionId: "computer-test-session",
  });
  return {
    id,
    kind: "command",
    method,
    input: canonical,
    inputDigest: digest,
    invocation: {
      id,
      origin: InvocationOrigin.Human,
      target: { scope: InvocationScope.Installation, reference: "computer" },
    },
    admittedAt: "2026-12-08T00:00:00.000Z",
  };
}

function withReceipts(
  limits: ReceiptLimits,
  test: (receipts: Receipts) => void,
) {
  const path = mkdtempSync(join(tmpdir(), "flame-computer-receipts-"));
  try {
    const receipts = new Receipts(join(path, "computer.db"), limits);
    try {
      test(receipts);
    } finally {
      receipts.close();
    }
  } finally {
    rmSync(path, { recursive: true });
  }
}

function tool(id: string): OriginalCommand {
  const original = command(id, "js");
  return {
    ...original,
    kind: "tool",
    invocation: { ...original.invocation, origin: InvocationOrigin.Model },
  };
}

function retainedResult(receipts: Receipts, original: OriginalCommand) {
  const reply = receipts.receipt(original)?.reply;
  if (!reply || !("value" in reply)) throw new Error("no retained value");
  return toolResult(reply.value);
}

it("tells the model to inspect the computer when an engine result is unreadable", () => {
  const invalid = [
    { structuredContent: { a: 1 } },
    ...[[1], null, false, 5, "x"].map((structuredContent) => ({
      content: [],
      structuredContent,
    })),
    ...[
      "https://a]",
      "http://example.com:65537/",
      "file://host:8/x",
      "https://[fe80::1%25en0]/",
    ].map((uri) => ({ content: [{ type: "resource_link", uri, name: "x" }] })),
    ...["https://%25/abc", "https://:8/abc"].map((uri) => ({
      content: [{ type: "resource_link", name: "doc", uri }],
    })),
    {
      content: [
        {
          type: "resource_link",
          name: "doc",
          uri: "urn:doc",
          icons: [{ src: "urn:i", sizes: [null] }],
        },
      ],
    },
    {
      content: [
        {
          type: "text",
          text: "note",
          annotations: { lastModified: "2025-01-01T00:00:00+24:00" },
        },
      ],
    },
    {
      content: [
        {
          type: "text",
          text: "note",
          _meta: {
            "scope/content": { metadata: parseJSON("0.500000000000000000001") },
          },
        },
      ],
    },
    {
      content: [
        {
          type: "text",
          text: "note",
          annotations: { priority: parseJSON("1.0000000000000000001") },
        },
      ],
    },
    { content: [{ type: "image", mimeType: "image/png", data: "!" }] },
    {
      content: [
        { type: "image", data: "Zg==", mimeType: "image/png;encoding" },
      ],
    },
    { content: [], requestState: "pending", inputRequests: {} },
  ];
  for (const result of invalid)
    expect(toolResult(deliverable(result as OriginalToolResult))).toEqual({
      output: {
        content: [
          {
            kind: "text",
            text: expect.stringContaining("inspect the current state"),
          },
        ],
      },
      failureKind: "failed",
    });
});

it("retains exact metadata and structured object members after reopening", () => {
  const path = mkdtempSync(join(tmpdir(), "flame-exact-results-"));
  const database = join(path, "computer.db");
  const record = tool("exact");
  const value = parseJSON(
    '{"content":[{"type":"resource_link","name":"doc","uri":"urn:文档","size":9007199254740993,"annotations":{"priority":0.500000000000000000001}},{"type":"resource","resource":{"text":"a","uri":"urn:doc","_meta":{}}}],"structuredContent":{"__proto__":{"value":1},"negativeZero":-0}}',
  );
  try {
    const first = new Receipts(database, limits);
    try {
      first.admit(record);
      first.markDispatched(record.id);
      first.settle(record, { value });
    } finally {
      first.close();
    }
    const reopened = new Receipts(database, limits);
    try {
      const { output } = retainedResult(reopened, record);
      expect(output?.content?.[1]?.metadata?.["mcp/content"]).toStrictEqual({
        type: "resource",
        resource: { uri: "urn:doc", _meta: {} },
      });
      expect(canonicalJSON(output?.details)).toBe(
        '{"__proto__":{"value":1},"negativeZero":-0}',
      );
      expect(
        canonicalJSON(output?.content?.[0]?.metadata?.["mcp/content"]),
      ).toBe(
        '{"annotations":{"priority":0.500000000000000000001},"size":9007199254740993,"type":"resource_link"}',
      );
    } finally {
      reopened.close();
    }
  } finally {
    rmSync(path, { recursive: true });
  }
});

it("preserves refusals, failures and interrupted operations across restart", () => {
  const path = mkdtempSync(join(tmpdir(), "flame-computer-recovery-"));
  const database = join(path, "computer.db");
  const refused = tool("refused");
  const failed = tool("failed");
  const interrupted = tool("interrupted");
  const undispatched = tool("undispatched");
  const failure = { code: "unavailable", message: "No session" };
  const capacity = { ...limits, maxBytes: 16384 };
  try {
    const receipts = new Receipts(database, capacity);
    try {
      for (const original of [refused, failed, interrupted, undispatched])
        receipts.admit(original);
      receipts.settle(refused, { failure });
      receipts.markDispatched(failed.id);
      receipts.settle(failed, { value: { isError: true, content: [] } });
      receipts.markDispatched(interrupted.id);
    } finally {
      receipts.close();
    }
    const reopened = new Receipts(database, capacity);
    try {
      expect(reopened.receipt(refused)?.reply).toEqual({ failure });
      expect(retainedResult(reopened, failed)).toEqual({
        output: {},
        failureKind: "failed",
      });
      expect(reopened.receipt(interrupted)).toMatchObject({ dispatched: true });
      expect(reopened.receipt(interrupted)?.reply).toBeUndefined();
      expect(reopened.receipt(undispatched)).toBeUndefined();
      expect(reopened.admit(interrupted)).toMatchObject({ fresh: false });
    } finally {
      reopened.close();
    }
  } finally {
    rmSync(path, { recursive: true });
  }
});

it("withholds settled replies when stored caller evidence is invalid after restart", () => {
  const path = mkdtempSync(join(tmpdir(), "flame-computer-identity-"));
  const database = join(path, "computer.db");
  const original = command("original", METHODS.stop);
  const other = command("other", METHODS.close);
  try {
    const receipts = new Receipts(database, limits);
    try {
      for (const request of [original, other]) {
        receipts.admit(request);
        receipts.settle(request, { value: {} });
      }
    } finally {
      receipts.close();
    }

    const db = new DatabaseSync(database);
    try {
      const update = db.prepare("UPDATE commands SET invocation=? WHERE id=?");
      update.run(
        canonicalJSON({
          ...original.invocation,
          parent: original.invocation.id,
        }),
        original.id,
      );
      update.run(
        canonicalJSON({ ...other.invocation, origin: "unrecognized" }),
        other.id,
      );
    } finally {
      db.close();
    }

    const reopened = new Receipts(database, limits);
    try {
      expect(() => reopened.receipt(original)).toThrow(TypeError);
      expect(() => reopened.receipt(other)).toThrow(
        "unknown invocation origin",
      );
    } finally {
      reopened.close();
    }
  } finally {
    rmSync(path, { recursive: true });
  }
});

it("keeps the last record available for revocation and preserves replays", () => {
  withReceipts({ ...limits, maxRecords: 2 }, (receipts) => {
    const first = command("first", METHODS.stop);
    const last = command("last", METHODS.close);
    expect(receipts.admit(first)).toEqual({ fresh: true });
    receipts.settle(first, { value: {} });
    expect(receipts.admit(first)).toMatchObject({
      fresh: false,
      record: { reply: { value: {} } },
    });
    expect(() => receipts.admit(last)).toThrow(
      "computer receipt capacity exceeded",
    );
    expect(receipts.admit(last, "reserved")).toEqual({ fresh: true });
    expect(receipts.capacity()).toMatchObject({ records: 2, pending: 1 });
  });
});

it("reserves pending result bytes in the budget reported to the console", () => {
  const first = command("first", METHODS.stop);
  const next = command("next", METHODS.close);
  const firstBytes = evidenceBytes({
    ...first,
    invocation: canonicalJSON(first.invocation),
  });
  const nextBytes = evidenceBytes({
    ...next,
    invocation: canonicalJSON(next.invocation),
  });
  const bounded = {
    ...limits,
    maxBytes:
      limits.maxInputBytes +
      3 * limits.maxResultBytes +
      firstBytes +
      nextBytes -
      1,
  };
  withReceipts(bounded, (receipts) => {
    receipts.admit(first);
    const usage = receipts.capacity();
    expect(usage.pending).toBe(1);
    expect(
      remainingReceiptBudget(bounded, {
        records: BigInt(usage.records),
        bytes: BigInt(usage.bytes),
      }).inputBytes,
    ).toBe(BigInt(nextBytes - 1));
    expect(() => receipts.admit(next)).toThrow(
      "computer receipt capacity exceeded",
    );
    receipts.settle(first, { value: {} });
    expect(receipts.admit(next)).toEqual({ fresh: true });
  });
});
