import type { Translate } from "@flame/component-sdk";
import { DaySections, RecordEntry, RecordMeta } from "@flame/ui";
import type { SessionSummary } from "./operations";
import { folderName, sessionName } from "./sessions";

/** How a session stands, unless its last turn simply ended. */
function Standing({
  session: { waiting, turn },
  t,
}: {
  session: SessionSummary;
  t: Translate;
}) {
  if (waiting) {
    return <RecordMeta tone="warning">{t("state.waiting")}</RecordMeta>;
  }
  switch (turn?.status) {
    case "running":
      return <RecordMeta>{t("state.running")}</RecordMeta>;
    case "failed":
      return <RecordMeta tone="danger">{t("state.failed")}</RecordMeta>;
    case "unconfirmed":
      return <RecordMeta tone="warning">{t("state.interrupted")}</RecordMeta>;
    default:
      return null;
  }
}

/** Group native sessions by day and name folders outside the active workspace. */
export function SessionList({
  sessions,
  hasDraft,
  here,
  agentOf,
  onOpen,
  locale,
  t,
}: {
  sessions: readonly SessionSummary[];
  hasDraft(id: string): boolean;
  /** The folder the reader works in, which needs no mention. */
  here: string | undefined;
  /** Names the agent of a session where that tells sessions apart. */
  agentOf(session: SessionSummary): string | undefined;
  onOpen(session: SessionSummary, row: HTMLElement): void;
  locale: string;
  t: Translate;
}) {
  return (
    <DaySections
      records={sessions}
      at={({ updatedAt }) => updatedAt}
      locale={locale}
    >
      {(session, time) => {
        const { id, cwd } = session;
        const known = [
          hasDraft(id) && t("state.draft"),
          session.workspaceId !== here && folderName(cwd),
          agentOf(session),
        ]
          .filter(Boolean)
          .join(" · ");
        return (
          <RecordEntry
            key={id}
            recordId={id}
            onOpen={(row) => onOpen(session, row)}
            title={sessionName(session, t)}
            time={time}
            status={<Standing session={session} t={t} />}
            description={known && <RecordMeta>{known}</RecordMeta>}
          />
        );
      }}
    </DaySections>
  );
}
