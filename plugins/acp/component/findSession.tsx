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
  pageLabels,
  CommandStatus,
  CursorPager,
  folderLocator,
  sameFolder,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Search } from "@flame/icons/react";
import {
  ResultPager,
  Button,
  EmptyState,
  Form,
  FormActions,
  FormField,
  RecordTime,
  Input,
  Notice,
  RecordEntry,
  RecordGroup,
  RecordMeta,
  SkeletonList,
} from "@flame/ui";
import { METHODS } from "./methods";
import type {
  Agent,
  NativeSession,
  NativeSessions,
  Operations,
} from "./operations";
import { OriginFields, type Origin } from "./originFields";
import { refusalCode, refusalRemedy, refusalText } from "./refusals";
import { sessionName } from "./sessions";
import { useCommand } from "./useCommand";

type Page = NativeSessions & { next: string | undefined };

/** The sessions an agent keeps for one folder. It is started to ask for them. */
function useNativeSessions(
  context: WorkbenchContext,
  operations: Operations,
  asked: Origin,
) {
  const pager = useMemo(
    () =>
      new CursorPager<Page>(
        context.signal,
        asked.agentId && asked.folder.hostPath.trim()
          ? async (cursor, signal) => {
              const page = await operations.query(
                METHODS.list,
                {
                  agentId: asked.agentId,
                  locator: folderLocator(asked.folder),
                  ...(cursor && { cursor }),
                },
                signal,
              );
              return { ...page, next: page.nextCursor };
            }
          : undefined,
      ),
    [context, operations, asked],
  );
  useEffect(() => {
    void pager.refresh();
    return pager.stop;
  }, [pager]);
  return { pager, page: useSyncExternalStore(pager.subscribe, pager.snapshot) };
}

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
    if (open.busy || !next.agentId || !next.folder.hostPath.trim()) return;
    setEdit(undefined);
    open.leave();
    setNativeId("");
    // Submitting the form starts a new search even at the same path.
    onAsk({ ...next });
  }

  function change(next: Origin) {
    if (
      next.agentId !== origin.agentId &&
      sameFolder(next.folder, asked.folder) &&
      next.folder.hostPath.trim()
    ) {
      return ask(next);
    }
    open.leave();
    setEdit(
      next.agentId === asked.agentId && sameFolder(next.folder, asked.folder)
        ? undefined
        : next,
    );
  }

  function take(id: string) {
    if (edit || blocked || !value) return;
    setOpening(id);
    void open.send(
      { agentId: asked.agentId, workspaceId: value.workspaceId, nativeId: id },
      ({ id }) => onOpen(id),
    );
  }

  const remedy = refusalRemedy(context, t);
  const refused = refusalCode(open.error);
  const isFolderRefused =
    refusalCode(error) === "workspace_unavailable" ||
    refused === "workspace_unavailable";
  const checkId =
    refused === "session_unavailable" && capabilities?.list === false;
  let found: ReactNode;
  if (edit || !page || isFolderRefused) {
    found = null;
  } else if (error !== undefined) {
    found = (
      <Notice
        status="danger"
        action={
          remedy(error) ?? {
            label: t("common.retry"),
            onClick: () => void pager.refresh(),
            isPending: loading,
            finalFocus: () => first.current ?? folder.current,
          }
        }
      >
        {refusalText(error, t, agent)}
      </Notice>
    );
  } else if (!value) {
    found = <SkeletonList label={t("talk.starting", { agent })} />;
  } else if (!canRestore) {
    found = <EmptyState icon={Search} title={t("find.noRestore", { agent })} />;
  } else if (!capabilities?.list) {
    found = (
      <Form
        isPending={open.running}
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
            literal
            value={nativeId}
            readOnly={blocked}
            onChange={({ target }) => {
              open.leave();
              setNativeId(target.value);
            }}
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
  } else if (rows.length === 0) {
    found = (
      <EmptyState
        icon={Search}
        title={t(cursors.length > 0 ? "find.noMore" : "find.none", { agent })}
      />
    );
  } else {
    found = (
      <RecordGroup variant="list">
        {rows.map((session: NativeSession, index) => (
          <RecordEntry
            key={session.id}
            ref={index === 0 ? first : undefined}
            disabled={blocked}
            focusableWhenDisabled
            onOpen={() => take(session.id)}
            title={sessionName(session, t)}
            time={
              session.updatedAt && (
                <RecordTime at={session.updatedAt} locale={locale} />
              )
            }
            status={
              open.running &&
              opening === session.id && (
                <RecordMeta>{t("find.opening")}</RecordMeta>
              )
            }
          />
        ))}
      </RecordGroup>
    );
  }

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
        remedy={remedy}
        t={t}
      />
      <Form
        isPending={loading || open.running}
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
            disabled={
              open.busy || !origin.agentId || !origin.folder.hostPath.trim()
            }
            isPending={loading}
          >
            {t("find.look")}
          </Button>
        </FormActions>
      </Form>
      {found}
      {capabilities?.list && !isFolderRefused && (
        <ResultPager
          label={t("find.pages")}
          previous={cursors.length > 0}
          next={value?.next !== undefined}
          loading={blocked}
          start={{ page: cursors.length, first }}
          onMove={(direction) => {
            open.leave();
            void pager.move(direction);
          }}
          labels={pageLabels(t)}
        />
      )}
    </>
  );
}
