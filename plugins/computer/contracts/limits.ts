export const LIMITS = Object.freeze({
  maxRecords: 10_000,
  maxBytes: 512 * 1024 * 1024,
  maxResultBytes: 16 * 1024 * 1024,
  maxInputBytes: 256 * 1024,
  maxSurfaceBytes: 256 * 1024,
  maxApprovalBytes: 64 * 1024,
  maxPermissionFields: 64,
  minLeaseSeconds: 60,
  maxLeaseSeconds: 3_600,
  defaultLeaseSeconds: 900,
  maxHistoryPage: 50,
});

export interface ReceiptLimits {
  readonly maxRecords: number;
  readonly maxBytes: number;
  readonly maxResultBytes: number;
  readonly maxInputBytes: number;
}

export function remainingReceiptBudget(
  limits: ReceiptLimits,
  usage: { readonly records: bigint; readonly bytes: bigint },
  admission: "ordinary" | "reserved" = "ordinary",
) {
  const resultBytes = BigInt(limits.maxResultBytes);
  const records = BigInt(limits.maxRecords) - usage.records;
  const inputBytes = BigInt(limits.maxBytes) - usage.bytes - resultBytes;
  // Ordinary work leaves a complete command and result slot for revocation.
  return admission === "reserved"
    ? { records, inputBytes }
    : {
        records: records - 1n,
        inputBytes: inputBytes - BigInt(limits.maxInputBytes) - resultBytes,
      };
}
