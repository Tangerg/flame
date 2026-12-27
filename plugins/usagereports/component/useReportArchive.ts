import { useMemo, useState, useSyncExternalStore } from "react";
import {
  bindOperations,
  contributionTopic,
  failureText,
  mutationSettlementIsUnknown,
  OperationFailure,
  useContextState,
  useRuntimeSnapshot,
  type Translate,
} from "@flame/component-sdk";
import { LIMITS } from "../contracts/limits";
import { METHODS } from "../contracts/methods";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "./methods.generated";
import type { BoundContext, Header, Period } from "./model";

const ARCHIVE_CAPACITY = "archive_capacity";

/** A report and the row it was opened from. */
interface Opened {
  report: Header;
  row: HTMLElement;
}

export function useReportArchive(context: BoundContext, t: Translate) {
  const operations = useMemo(
    () =>
      bindOperations<MethodInputs, MethodOutputs>(context, CAPABILITY_JSON, {
        scope: "installation",
        reference: context.binding.installationId,
      }),
    [context],
  );
  const reading = useRuntimeSnapshot(
    context,
    [contributionTopic(context)],
    async (signal) =>
      (await operations.query(METHODS.list, {}, signal)).reports,
  );
  const [opened, setOpened] = useState<Opened>();
  const [removing, setRemoving] = useState<Header>();
  const [problem, setProblem] = useContextState<{
    title?: string;
    text?: string;
    lookupError?: unknown;
  }>(context);
  const [said, setSaid] = useContextState<string>(context);
  const [checking, setChecking] = useState(false);
  useSyncExternalStore(
    operations.subscribeCommands,
    operations.commandsVersion,
  );
  const [command] = context.signal.aborted
    ? []
    : operations.commands(METHODS.capture, METHODS.delete);
  const unconfirmed = command?.state === "recoverable" ? command : undefined;
  const unanswered = unconfirmed !== undefined || checking;

  async function send<Result>(
    failed: string,
    execute: () => Promise<Result>,
    settle: (result: Result) => void,
  ) {
    if (!unconfirmed) setProblem(undefined);
    setSaid(undefined);
    try {
      const result = await execute();
      if (!context.signal.aborted) settle(result);
    } catch (error) {
      if (mutationSettlementIsUnknown(error)) {
        setProblem({ lookupError: error });
        return;
      }
      setProblem({
        title: t(failed),
        text:
          error instanceof OperationFailure && error.code === ARCHIVE_CAPACITY
            ? t("capture.full", { max: LIMITS.maxReports })
            : failureText(error, t),
      });
    }
  }
  const capture = (execute: () => Promise<Header>) =>
    send("capture.failed", execute, (saved) => {
      if (unconfirmed) reading.reload();
      else
        reading.adopt(
          (reports) =>
            reports && [saved, ...reports.filter(({ id }) => id !== saved.id)],
        );
      setSaid(t("said.saved"));
    });
  const remove = (execute: () => Promise<{ id: string }>) =>
    send("removal.failed", execute, (removed) => {
      const kept = (report?: Header) =>
        report?.id === removed.id ? undefined : report;
      reading.adopt((reports) => reports?.filter(kept));
      setRemoving(kept);
      setOpened((current) => (kept(current?.report) ? current : undefined));
      setSaid(t("said.removed"));
    });

  // A refusal stops speaking once its reader has moved on.
  const moveOn = () => {
    if (!unconfirmed) setProblem(undefined);
  };

  return {
    operations,
    reading,
    opened,
    removing,
    problem,
    said,
    /** No other command can be sent yet. */
    busy: command !== undefined,
    running:
      command?.state === "active" && !checking ? command.method : undefined,
    /** The last command's result is unknown; it has to be checked before the next. */
    unanswered,
    checking,
    open(report: Header, row: HTMLElement) {
      moveOn();
      setOpened({ report, row });
    },
    close() {
      moveOn();
      setOpened(undefined);
    },
    save: (period: Period) =>
      void capture(() => operations.command(METHODS.capture, { period })),
    askToRemove(report: Header) {
      moveOn();
      setRemoving(report);
    },
    cancelRemoval() {
      moveOn();
      setRemoving(undefined);
    },
    confirmRemoval: ({ id }: Header) =>
      void remove(() => operations.command(METHODS.delete, { id })),
    async check() {
      if (!unconfirmed || checking) return;
      setChecking(true);
      await (unconfirmed.method === METHODS.capture
        ? capture(() => unconfirmed.recover())
        : remove(() => unconfirmed.recover()));
      setChecking(false);
    },
  };
}

export type ReportArchive = ReturnType<typeof useReportArchive>;
