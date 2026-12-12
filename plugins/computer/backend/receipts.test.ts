import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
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

it("keeps the last record available for revocation and preserves replays", () => {
  withReceipts({ ...limits, maxRecords: 2 }, (receipts) => {
    const first = command("first", METHODS.stop);
    const last = command("last", METHODS.close);
    expect(receipts.admit(first)).toEqual({ fresh: true });
    receipts.settleCommand(first.id, { value: {} });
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
    receipts.settleCommand(first.id, { value: {} });
    expect(receipts.admit(next)).toEqual({ fresh: true });
  });
});
