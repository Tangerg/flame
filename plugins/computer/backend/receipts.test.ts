import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { expect, it } from "vitest";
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

it.each([
  {
    scenario: "malformed media",
    invalid: {
      content: [
        { type: "image", data: "Zg==", mimeType: "image/png;encoding" },
      ],
    },
    content: [{ type: "text", text: "unavailable: No session" }],
    output: { content: [{ kind: "text", text: "unavailable: No session" }] },
  },
  {
    scenario: "pending input",
    invalid: { content: [], requestState: "pending", inputRequests: {} },
    content: [],
    output: {},
  },
])(
  "keeps $scenario unconfirmed and preserves refusals and failures across restart",
  ({ invalid, content, output }) => {
    const path = mkdtempSync(join(tmpdir(), "flame-computer-recovery-"));
    const database = join(path, "computer.db");
    const tool = (id: string): OriginalCommand => {
      const original = command(id, "js");
      return {
        ...original,
        kind: "tool",
        invocation: { ...original.invocation, origin: InvocationOrigin.Model },
      };
    };
    const refused = tool("refused");
    const failed = tool("failed");
    const malformed = tool("malformed");
    try {
      let receipts = new Receipts(database, limits);
      try {
        receipts.admit(refused);
        receipts.admit(failed);
        receipts.admit(malformed);
        receipts.markDispatched(malformed.id);
        expect(() => receipts.settle(malformed, { value: invalid })).toThrow();
        expect(
          receipts.settle(refused, {
            failure: { code: "unavailable", message: "No session" },
          }),
        ).toMatchObject({ result: { failureKind: "rejected" } });
        expect(
          receipts.settle(failed, {
            value: { isError: true, content },
          }),
        ).toMatchObject({ result: { failureKind: "failed" } });
      } finally {
        receipts.close();
      }
      receipts = new Receipts(database, limits);
      try {
        expect(receipts.toolReceipt(refused).result?.failureKind).toBe(
          "rejected",
        );
        expect(receipts.toolReceipt(failed)).toEqual({
          result: { output, failureKind: "failed" },
        });
        expect(receipts.toolReceipt(malformed)).toEqual({});
        expect(receipts.admit(malformed)).toMatchObject({
          fresh: false,
          record: { state: "pending", dispatched: true },
        });
      } finally {
        receipts.close();
      }
    } finally {
      rmSync(path, { recursive: true });
    }
  },
);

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
      expect(() => reopened.receipt(original)).toThrow(
        "invalid calling-owner evidence",
      );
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
      record: { state: "settled" },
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
