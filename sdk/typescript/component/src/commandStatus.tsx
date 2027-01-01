import {
  MutationLookupError,
  RpcTransportError,
  isErrorType,
  runtimeFailure,
} from "@flame/runtime-client";
import { Notice, type NoticeAction } from "@flame/ui";
import { compareJSONNumbers, type JSONNumber } from "@frame/sdk/json";
import { failureText } from "./errorText";
import type { Translate } from "./translate";

type Check = {
  error?: unknown;
  checking?: boolean;
  check(): void;
};

type Labels = {
  t: Translate;
  finalFocus?: NoticeAction["finalFocus"];
};

/** What helps against a refusal, where more than another attempt does. */
export type Remedy = (error: unknown) => NoticeAction | undefined;

type Version = string | JSONNumber;

export function isVersionConflict(error: unknown) {
  return (
    isErrorType(error, "source_changed") ||
    isErrorType(error, "version_conflict")
  );
}

export function confirmationIssue(
  t: Translate,
  original: Version,
  current: Version | undefined,
  conflict = false,
) {
  if (current === undefined) return t("common.confirmRemoved");
  const same =
    typeof original === "string" || typeof current === "string"
      ? original === current
      : compareJSONNumbers(original, current) === 0;
  return (conflict || !same) && t("common.confirmChanged");
}

function resultMessage(error: unknown, t: Translate, unconfirmed?: string) {
  if (!(error instanceof MutationLookupError)) {
    return unconfirmed ?? t("common.commandUnknown");
  }
  const record = error.evidence;
  if (!record) return t("common.checkFailed");
  if (record.state === "absent") return t("common.resultMissing");
  if (
    record.state === "expired" ||
    ("body" in record && record.body?.state === "expired")
  ) {
    return t("common.resultExpired");
  }
  if (
    record.state === "processing" ||
    record.state === "pending" ||
    ("outcome" in record && record.outcome === "pending")
  ) {
    return t("common.stillWorking");
  }
  return t("common.resultUnavailable");
}

export function ResultCheck({
  error,
  title,
  unconfirmed,
  checking,
  check,
  t,
  finalFocus,
}: Partial<Check> & Labels & { title?: string; unconfirmed?: string }) {
  const message = resultMessage(error, t, unconfirmed);
  const reason =
    error instanceof MutationLookupError && !error.evidence
      ? error.cause
      : undefined;
  const problem = runtimeFailure(reason);
  const detail =
    (problem && problem.code !== "internal") ||
    reason instanceof RpcTransportError
      ? failureText(reason, t)
      : undefined;
  return (
    <Notice
      status="warning"
      title={title ?? (detail && message)}
      action={
        check && {
          label: t("common.checkResult"),
          onClick: () => void check(),
          isPending: checking,
          finalFocus,
        }
      }
    >
      {title && detail ? `${message} ${detail}` : (detail ?? message)}
    </Notice>
  );
}

export function CommandStatus({
  command,
  explain = failureText,
  remedy,
  t,
  finalFocus,
}: Labels & {
  command?: Check & { unanswered: boolean };
  explain?(error: unknown, t: Translate): string;
  remedy?: Remedy;
}) {
  if (!command) return null;
  const { error, unanswered, checking, check } = command;
  if (unanswered) {
    return (
      <ResultCheck
        error={error}
        checking={checking}
        check={check}
        t={t}
        finalFocus={finalFocus}
      />
    );
  }
  if (error === undefined) return null;
  return (
    <Notice status="danger" action={remedy?.(error)}>
      {explain(error, t)}
    </Notice>
  );
}
