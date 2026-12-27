import type { Translate } from "@flame/component-sdk";
import {
  DaySections,
  formatClock,
  RecordButton,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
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
  if (waiting)
    return <RecordMeta tone="warning">{t("state.waiting")}</RecordMeta>;
  switch (turn?.status) {
    case "running":
      return <RecordMeta>{t("state.running")}</RecordMeta>;
    case "failed":
      return <RecordMeta tone="danger">{t("state.failed")}</RecordMeta>;
    case "unconfirmed":
      return <RecordMeta tone="warning">{t("state.interrupted")}</RecordMeta>;
  }
}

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
      {(session) => {
        const { id, cwd, updatedAt } = session;
        const known = [
          hasDraft(id) && t("state.draft"),
          cwd !== here && folderName(cwd),
          agentOf(session),
        ]
          .filter(Boolean)
          .join(" · ");
        return (
          <RecordButton
            key={id}
            recordId={id}
            onClick={(event) => onOpen(session, event.currentTarget)}
          >
            <RecordSummary
              title={sessionName(session, t)}
              time={
                <time dateTime={updatedAt}>
                  {formatClock(locale, updatedAt)}
                </time>
              }
              status={<Standing session={session} t={t} />}
              description={known && <RecordMeta>{known}</RecordMeta>}
            />
          </RecordButton>
        );
      }}
    </DaySections>
  );
}
