import {
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
  type RefObject,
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
        agentId && cwd.trim()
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

const sameOrigin = (a: Origin, b: Origin) =>
  a.agentId === b.agentId && a.cwd === b.cwd;

export function FindSession({
  context,
  operations,
  agents,
  agentOf,
  folder,
  asked,
  onAsk,
  onOpen,
  locale,
  t,
}: {
  context: WorkbenchContext;
  operations: Operations;
  agents: readonly Agent[];
  agentOf(origin: Origin): string;
  folder: RefObject<HTMLInputElement | null>;
  asked: Origin;
  onAsk(origin: Origin): void;
  onOpen(id: string): void;
  locale: string;
  t: Translate;
}) {
  const [edit, setEdit] = useState<Origin>();
  const origin = edit ?? asked;
  const { pager, page } = useNativeSessions(context, operations, asked);
  const open = useCommand(context, operations, METHODS.open, "find", ({ id }) =>
    onOpen(id),
  );
  const [opening, setOpening] = useState<string>();
  const [nativeId, setNativeId] = useState("");
  const first = useRef<HTMLButtonElement>(null);
  const agent = agentOf(asked);
  const {
    value,
    error,
    loading,
    cursors = [],
  } = (edit ? undefined : page) ?? {};
  const { rows = [], capabilities } = value ?? {};
  const canRestore = capabilities?.load || capabilities?.resume;
  const blocked = open.busy || !!loading;

  function ask(next: Origin) {
    if (open.busy || !next.agentId || !next.cwd.trim()) return;
    setEdit(undefined);
    open.leave();
    if (sameOrigin(next, asked)) void pager.refresh();
    else {
      setNativeId("");
      onAsk(next);
    }
  }

  function change(next: Origin) {
    if (
      next.agentId !== origin.agentId &&
      next.cwd === asked.cwd &&
      next.cwd.trim()
    )
      return ask(next);
    open.leave();
    setEdit(sameOrigin(next, asked) ? undefined : next);
  }

  function take(id: string) {
    if (edit || blocked || !value) return;
    setOpening(id);
    void open.send({ ...asked, nativeId: id }, ({ id }) => onOpen(id));
  }

  const refused = refusalCode(open.error);
  const isFolderRefused =
    refusalCode(error) === "workspace_unavailable" ||
    refused === "workspace_unavailable";
  const checkId =
    refused === "session_unavailable" && capabilities?.list === false;
  let found: ReactNode;
  if (edit || !page || isFolderRefused) found = null;
  else if (error !== undefined)
    found = (
      <Notice
        status="danger"
        action={{
          label: t("common.retry"),
          onClick: () => void pager.refresh(),
          isPending: loading,
          finalFocus: () => first.current ?? folder.current,
        }}
      >
        {refusalText(error, t, agent)}
      </Notice>
    );
  else if (!value)
    found = <SkeletonList label={t("talk.starting", { agent })} />;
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
        <FormField
          label={t("find.id")}
          hint={t("find.noList", { agent })}
          error={checkId ? t("find.checkId") : undefined}
        >
          <Input
            value={nativeId}
            readOnly={blocked}
            onChange={({ target }) => {
              open.leave();
              setNativeId(target.value);
            }}
            {...stylex.props(vocab.mono)}
          />
        </FormField>
        <FormActions label={t("find")}>
          <Button
            type="submit"
            variant="primary"
            disabled={!nativeId.trim() || blocked}
            focusableWhenDisabled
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
        {rows.map((session: NativeSession, index) => (
          <RecordButton
            key={session.id}
            ref={index === 0 ? first : undefined}
            disabled={blocked}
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
        command={checkId || isFolderRefused ? undefined : open}
        finalFocus={folder}
        explain={(error, t) =>
          refused === "session_unavailable"
            ? t("find.checkOrigin")
            : refusalText(error, t, agent)
        }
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
          folder={folder}
          onChange={change}
          error={isFolderRefused ? t("refused.folder") : undefined}
          disabled={open.busy || !agents.length}
          t={t}
        />
        <FormActions label={t("find")}>
          <Button
            type="submit"
            variant="tertiary"
            disabled={open.busy || !origin.agentId || !origin.cwd.trim()}
            isPending={loading}
          >
            {t("find.look")}
          </Button>
        </FormActions>
      </Form>
      {found}
      {capabilities?.list && !isFolderRefused && (
        <PageControls
          label={t("find.pages")}
          previous={cursors.length > 0}
          next={value?.next !== undefined}
          loading={blocked}
          start={{ page: cursors.length, first }}
          onMove={(direction) => {
            open.leave();
            void pager.move(direction);
          }}
          t={t}
        />
      )}
    </>
  );
}
