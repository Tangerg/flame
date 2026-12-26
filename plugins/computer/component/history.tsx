import {
  failureText,
  PageControls,
  type CursorPager,
} from "@flame/component-sdk";
import {
  DaySections,
  Disclosure,
  EmptyState,
  formatClock,
  Notice,
  RecordMeta,
  RecordSummary,
  SkeletonList,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { MODEL_TOOLS } from "../contracts/tools";
import { isControlled } from "./control";
import { OperationDetails } from "./result";
import type { HistoryEntry, HistoryPage, Session } from "./types";
import type { View } from "./useComputer";

const ACTIONS: Record<string, string> = {
  [MODEL_TOOLS.js]: "action.js",
  [MODEL_TOOLS.js_reset]: "action.reset",
  [METHODS.open]: "action.open",
  [METHODS.close]: "action.close",
  [METHODS.stop]: "action.stop",
  [METHODS.reply]: "action.reply",
  [METHODS.execute]: "action.execute",
};

/** The newest operations, up to the one that started the control, that a busy control may still finish. */
function openEnded(
  session: Session | undefined,
  entries: readonly HistoryEntry[],
) {
  if (!isControlled(session) || session!.state === "ready") return [];
  const start = entries.findIndex(({ method }) => method === METHODS.open);
  return entries.slice(0, start < 0 ? undefined : start + 1);
}

function Operation({
  entry: { id, method, admittedAt, settled },
  running,
  view,
}: {
  entry: HistoryEntry;
  running: boolean;
  view: View;
}) {
  const { locale, t } = view;
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          <RecordSummary
            title={t(ACTIONS[method] ?? method)}
            time={
              <time dateTime={admittedAt}>
                {formatClock(locale, admittedAt)}
              </time>
            }
            status={
              !settled && (
                <RecordMeta tone={running ? "default" : "warning"}>
                  {t(running ? "history.running" : "history.unknown")}
                </RecordMeta>
              )
            }
          />
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <OperationDetails
            id={id}
            settled={settled}
            running={running}
            view={view}
          />
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

export function History({
  history,
  pager,
  session,
  view,
}: {
  history: ReturnType<CursorPager<HistoryPage>["snapshot"]>;
  pager: CursorPager<HistoryPage>;
  session: Session | undefined;
  view: View;
}) {
  const { locale, t } = view;
  const { value, loading = true, error, cursors = [] } = history ?? {};
  const entries = value?.entries ?? [];
  const pending = cursors.length ? [] : openEnded(session, entries);
  return (
    <>
      {error !== undefined ? (
        <Notice
          status="danger"
          title={value ? t("common.outOfDate") : t("history.unread")}
          action={{
            label: t("common.retry"),
            onClick: () => void pager.refresh(),
          }}
        >
          {failureText(error, t)}
        </Notice>
      ) : (
        !value && <SkeletonList label={t("common.loading")} />
      )}
      {value && !entries.length && (
        <EmptyState size="compact" title={t("history.empty")} />
      )}
      <DaySections
        records={entries}
        at={({ admittedAt }) => admittedAt}
        locale={locale}
      >
        {(entry) => (
          <Operation
            key={entry.id}
            entry={entry}
            running={!entry.settled && pending.includes(entry)}
            view={view}
          />
        )}
      </DaySections>
      <PageControls
        label={t("history.pages")}
        previous={cursors.length > 0}
        next={value?.next !== undefined}
        loading={loading}
        onMove={(direction) => void pager.move(direction)}
        t={t}
      />
    </>
  );
}
