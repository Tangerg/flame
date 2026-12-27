import {
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import {
  CommandStatus,
  CursorPager,
  PageControls,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Search } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  Form,
  FormActions,
  FormField,
  formatMoment,
  Input,
  Notice,
  RecordButton,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  SkeletonList,
  vocab,
} from "@flame/ui";
import * as stylex from "@stylexjs/stylex";
import { METHODS } from "./methods";
import type {
  Agent,
  NativeSession,
  NativeSessions,
  Operations,
} from "./operations";
import { OriginFields, type Origin } from "./originFields";
import { refusalCode, refusalText } from "./refusals";
import { sessionName } from "./sessions";
import { useCommand } from "./useCommand";

type Page = NativeSessions & { next: string | undefined };

/** The sessions an agent keeps for one folder. It is started to ask for them. */
function useNativeSessions(
  context: WorkbenchContext,
  operations: Operations,
  { agentId, cwd }: Origin,
) {
  const pager = useMemo(
    () =>
      new CursorPager<Page>(
        context.signal,
        cwd
          ? async (cursor, signal) => {
              const page = await operations.query(
                METHODS.list,
                { agentId, cwd, ...(cursor && { cursor }) },
                signal,
              );
              return { ...page, next: page.nextCursor };
            }
          : undefined,
      ),
    [context, operations, agentId, cwd],
  );
  useEffect(() => {
    void pager.refresh();
    return pager.stop;
  }, [pager]);
  return { pager, page: useSyncExternalStore(pager.subscribe, pager.snapshot) };
}

/** Takes up a session that was started in the agent's own program. */
export function FindSession({
  context,
  operations,
  agents,
  agentOf,
  origin,
  onOrigin,
  onOpen,
  locale,
  t,
}: {
  context: WorkbenchContext;
  operations: Operations;
  agents: readonly Agent[];
  agentOf(origin: Origin): string;
  origin: Origin;
  onOrigin(origin: Origin): void;
  onOpen(id: string): void;
  locale: string;
  t: Translate;
}) {
  // A folder is asked about once it is written out.
  const [asked, setAsked] = useState(origin);
  const { pager, page } = useNativeSessions(context, operations, asked);
  const open = useCommand(context, operations, METHODS.open, "find");
  const [opening, setOpening] = useState<string>();
  const [nativeId, setNativeId] = useState("");
  const agent = agentOf(asked);
  const { value, error, loading, cursors = [] } = page ?? {};
  const { rows = [], capabilities } = value ?? {};
  const canRestore = capabilities?.load || capabilities?.resume;

  function ask(next: Origin) {
    open.leave();
    if (next.cwd === asked.cwd && next.agentId === asked.agentId)
      void pager.refresh();
    else setAsked(next);
  }

  function take(id: string) {
    setOpening(id);
    void open.send({ ...asked, nativeId: id }, ({ id }) => onOpen(id));
  }

  const isFolderRefused = refusalCode(error) === "workspace_unavailable";
  let found: ReactNode;
  if (error !== undefined)
    found = !isFolderRefused && (
      <Notice
        status="danger"
        action={{
          label: t("common.retry"),
          onClick: () => void pager.refresh(),
          isPending: loading,
        }}
      >
        {refusalText(error, t, agent)}
      </Notice>
    );
  else if (!value)
    found = asked.cwd && <SkeletonList label={t("talk.starting", { agent })} />;
  else if (!canRestore)
    found = <EmptyState icon={Search} title={t("find.noRestore", { agent })} />;
  else if (!capabilities?.list)
    found = (
      <Form
        onSubmit={(event) => {
          event.preventDefault();
          const id = nativeId.trim();
          if (id) take(id);
        }}
      >
        <FormField label={t("find.id")} hint={t("find.noList", { agent })}>
          <Input
            value={nativeId}
            onChange={({ target }) => setNativeId(target.value)}
            {...stylex.props(vocab.mono)}
          />
        </FormField>
        <FormActions label={t("find")}>
          <Button
            type="submit"
            variant="primary"
            disabled={!nativeId.trim() || open.busy}
            isPending={open.running}
          >
            {t("find.open")}
          </Button>
        </FormActions>
      </Form>
    );
  else if (rows.length === 0)
    found = (
      <EmptyState
        icon={Search}
        title={t(cursors.length > 0 ? "find.noMore" : "find.none", { agent })}
      />
    );
  else
    found = (
      <RecordGroup variant="list">
        {rows.map((session: NativeSession) => (
          <RecordButton
            key={session.id}
            disabled={open.busy}
            focusableWhenDisabled
            onClick={() => take(session.id)}
          >
            <RecordSummary
              title={sessionName(session, t)}
              time={
                session.updatedAt && (
                  <time dateTime={session.updatedAt}>
                    {formatMoment(locale, session.updatedAt)}
                  </time>
                )
              }
              status={
                open.running &&
                opening === session.id && (
                  <RecordMeta>{t("find.opening")}</RecordMeta>
                )
              }
            />
          </RecordButton>
        ))}
      </RecordGroup>
    );

  return (
    <>
      <CommandStatus
        command={open}
        explain={(error, t) => refusalText(error, t, agent)}
        t={t}
      />
      <Form
        onSubmit={(event) => {
          event.preventDefault();
          ask(origin);
        }}
      >
        <OriginFields
          context={context}
          agents={agents}
          value={origin}
          onChange={(next) => {
            onOrigin(next);
            if (next.agentId !== origin.agentId) ask(next);
          }}
          error={isFolderRefused ? t("refused.folder") : undefined}
          disabled={open.running}
          t={t}
        />
        <FormActions label={t("find")}>
          <Button
            type="submit"
            variant="tertiary"
            disabled={!origin.cwd.trim()}
            isPending={loading && asked.cwd !== ""}
          >
            {t("find.look")}
          </Button>
        </FormActions>
      </Form>
      {found}
      {capabilities?.list && (
        <PageControls
          label={t("find.pages")}
          previous={cursors.length > 0}
          next={value?.next !== undefined}
          loading={loading}
          onMove={(direction) => void pager.move(direction)}
          t={t}
        />
      )}
    </>
  );
}
