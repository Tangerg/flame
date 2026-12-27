import { useRef, useState } from "react";
import {
  CommandStatus,
  failureText,
  KeptStateNotice,
  SnapshotStatus,
  useContextState,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Library, Plus } from "@flame/icons/react";
import {
  Announcement,
  Button,
  DialogPresence,
  EmptyState,
  FilterBar,
  Icon,
  isImeKey,
  Notice,
  PanelHeader,
  RecordMeta,
  RecordPanel,
  SearchField,
  SegmentedControl,
  selectAllInReader,
  useFocusReturn,
} from "@flame/ui";
import {
  addressText,
  PARTS,
  recordKey,
  type Address,
  type Opened,
} from "./address";
import { ClaimEditor } from "./claimEditor";
import { ClaimList } from "./claimList";
import { ClaimPage } from "./claimPage";
import { isBegun, MAX_QUOTES, newDraft, withQuote, type Draft } from "./draft";
import { MaterialList } from "./materialList";
import { MaterialPage } from "./materialPage";
import { openDocument, useOperations } from "./operations";
import { citationOf, evidencePlace, linesText } from "./passages";
import { claimQuote, passageQuote, workQuote } from "./quotes";
import { refusalText } from "./refusals";
import { SourceWords } from "./sourceWords";
import { TaskDialog, type Ended } from "./taskDialog";
import type { Task } from "./tasks";
import { useCommand } from "./useCommand";
import { useContents } from "./useContents";
import { useDraft } from "./useDraft";
import { useLists, type Lists } from "./useLists";
import { useMaterial } from "./useMaterial";
import { usePlaces } from "./usePlaces";
import { useReindex } from "./useReindex";
import { WorkList } from "./workList";
import { WorkPage } from "./workPage";

const NOTHING: Lists = { materials: [], claims: [], works: [], unread: [] };

/**
 * What a project knows: its materials, the conclusions drawn from them, and what
 * was made of those.
 */
export function Research({
  context,
  address,
  onAddress,
  locale,
  t,
}: {
  context: WorkbenchContext;
  address: Address;
  onAddress(address: Address): void;
  locale: string;
  t: Translate;
}) {
  const { projectId } = address;
  const { views, composer } = context;
  const operations = useOperations(context);
  const command = useCommand(context, operations, projectId);
  const listing = useLists(context, operations, projectId, locale);
  const contents = useContents(operations, projectId);
  const places = usePlaces(address, onAddress);
  const { part, opened, replacing } = places;
  const { materials, claims, works, unread } = listing.value ?? NOTHING;
  const reindexing = useReindex(command, materials);
  const material = materials.find(
    ({ id }) => opened?.part === "materials" && id === opened.id,
  );
  const reading = useMaterial(
    context,
    operations,
    projectId,
    opened,
    material,
    listing.reload,
  );
  const [typed, setTyped] = useState("");
  const [draft, setDraft, draftIssue] = useDraft(
    context,
    operations,
    projectId,
    materials,
  );
  const [dropped, setDropped] = useState<Draft>();
  const [task, setTask] = useState<Task>();
  const [said, setSaid] = useState("");
  const [fault, setFault] = useContextState<unknown>(context);
  const { openedFrom, finalFocus } = useFocusReturn();
  const field = useRef<HTMLInputElement>(null);
  const reader = useRef<HTMLDivElement>(null);
  const statement = useRef<HTMLTextAreaElement>(null);
  const addClaim = useRef<HTMLButtonElement>(null);
  const search = typed.trim();
  const linkTo =
    views &&
    ((opened: Opened) =>
      views.reference(
        context.component.componentId,
        addressText({ projectId, opened }),
      ));

  /** Turns to something else, so what was said about the last thing goes. */
  function leave() {
    command.leave();
    setFault(undefined);
    setDropped(undefined);
    setSaid("");
  }
  function begin(task: Task, opener: HTMLElement) {
    leave();
    openedFrom(opener);
    setTask(task);
  }
  function close() {
    // It was refused because something here is no longer the newest.
    if (command.error !== undefined) listing.reload();
    // One that is not answered yet is still waited for, on the page behind.
    command.dismiss();
    setTask(undefined);
  }
  function open(opened: Opened, row?: HTMLElement) {
    leave();
    places.open(opened, row);
  }
  function write(row?: HTMLElement) {
    leave();
    places.write(row);
  }
  /** Goes to another place in the opened record. */
  function turn(opened: Opened) {
    command.leave();
    places.turn(opened);
  }
  function end({ kind, id }: Ended, isAwaited: boolean) {
    setSaid(t(`said.${kind}`));
    if (!isAwaited) return;
    setTask(undefined);
    if (kind === "added") places.open({ part: "materials", id });
    else if (kind === "accepted") places.settle({ part: "works", id });
    else if (kind === "moved" || kind === "deleted") places.back();
    else if (opened?.part === "materials")
      places.turn({ part: "materials", id, page: opened.page });
  }
  function clearSearch() {
    setTyped("");
    field.current?.focus();
  }
  function revise(revision: Draft) {
    setDraft(revision);
    write();
  }
  function drop() {
    leave();
    if (draft) {
      setDropped(draft);
      setDraft(undefined);
    }
    places.back();
  }
  function accept(submitted: Draft) {
    leave();
    const { id, base, statement, reason, quotes } = submitted;
    void command.send(
      "acceptClaim",
      {
        project: projectId,
        id,
        expectedRevision: base,
        statement: statement.trim(),
        reason: reason.trim(),
        citations: quotes.map(citationOf),
      },
      ({ revision }, isAwaited) => {
        if (submitted === draft)
          setDraft((current) => {
            if (current === submitted) return undefined;
            return current?.id === id && current.base === base
              ? { ...current, base: revision }
              : current;
          });
        setSaid(t("said.concluded"));
        if (isAwaited) places.settle({ part: "claims", id });
      },
    );
  }

  const attention = {
    materials: 0,
    claims: claims.filter(({ state }) => state !== "current").length,
    works: works.filter(({ state }) => state === "recheck").length,
  };
  const addButton = {
    materials: (
      <Button
        variant="primary"
        onClick={({ currentTarget }) =>
          begin({ kind: "add", id: crypto.randomUUID() }, currentTarget)
        }
      >
        <Icon glyph={Plus} size="sm" /> {t("add")}
      </Button>
    ),
    // One conclusion is written at a time.
    claims: !draft && (
      <Button
        ref={addClaim}
        variant="primary"
        onClick={() => {
          setTyped("");
          write();
        }}
      >
        <Icon glyph={Plus} size="sm" /> {t("claim.new")}
      </Button>
    ),
    works: (
      <Button
        variant="primary"
        onClick={({ currentTarget }) =>
          begin({ kind: "accept" }, currentTarget)
        }
      >
        <Icon glyph={Plus} size="sm" /> {t("accept")}
      </Button>
    ),
  }[part];
  const records = { materials, claims, works }[part];

  function page() {
    if (places.isWriting)
      return {
        id: "draft",
        title: t(draft?.base ? "claim.revise.title" : "claim.new"),
        initialFocus: statement,
        children: (
          <ClaimEditor
            draft={draft}
            head={claims.find(({ id }) => id === draft?.id)}
            materials={materials}
            command={command}
            field={statement}
            onChange={(change) => {
              command.leave();
              setDraft((current = newDraft()) => {
                const next = { ...current, ...change };
                return isBegun(next) ? next : undefined;
              });
            }}
            onCite={() => {
              leave();
              places.show("materials");
            }}
            onReplace={(quote) => {
              leave();
              places.replace(quote, {
                ...evidencePlace(quote),
                revision: undefined,
              });
            }}
            onOpen={open}
            onAccept={() => draft && accept(draft)}
            onDrop={drop}
            t={t}
          />
        ),
      };
    if (!opened) return;
    const key = recordKey(opened.part, opened.id);
    const onNewest = () => turn({ part: opened.part, id: opened.id });
    switch (opened.part) {
      case "materials":
        return {
          id: key,
          title: material?.displayTitle ?? t("part.materials"),
          view:
            reading.value &&
            `${reading.value.document.revision} ${reading.value.page}`,
          children: material ? (
            <MaterialPage
              key={key}
              locale={locale}
              material={material}
              opened={opened}
              reading={reading}
              reader={reader}
              citing={replacing ? "replace" : draft ? "add" : "conclude"}
              canCite={(quote) =>
                !draft ||
                withQuote(draft, quote, replacing).quotes.length <= MAX_QUOTES
              }
              onTurn={turn}
              onCite={(quote) => {
                setDraft((current = newDraft()) =>
                  withQuote(current, quote, replacing),
                );
                write();
              }}
              onQuote={
                composer &&
                ((quote) =>
                  void composer.addReference(
                    passageQuote(
                      quote,
                      `${quote.title} · ${linesText(quote, t)}`,
                    ),
                  ))
              }
              onTask={begin}
              onOriginal={
                views?.openRelatedMaterial &&
                ((source, page, opener) => {
                  leave();
                  void openDocument(context, source, opener, {
                    id: source.render,
                    page,
                  })?.catch(setFault);
                })
              }
              linkTo={linkTo}
              t={t}
            />
          ) : (
            listing.value && (
              <EmptyState icon={Library} title={t("material.gone")} />
            )
          ),
        };
      case "claims":
        return {
          id: key,
          title: t("claim"),
          children: (
            <ClaimPage
              key={key}
              context={context}
              operations={operations}
              project={projectId}
              id={opened.id}
              revision={opened.revision}
              head={claims.find(({ id }) => id === opened.id)}
              materials={materials}
              isDrafting={draft !== undefined}
              isAccepting={command.busy}
              onRevise={revise}
              onAccept={accept}
              onNewest={onNewest}
              onOpen={open}
              onQuote={
                composer &&
                ((claim) => void composer.addReference(claimQuote(claim)))
              }
              linkTo={linkTo}
              locale={locale}
              t={t}
            />
          ),
        };
      case "works": {
        const listed = works.find(({ id }) => id === opened.id);
        return {
          id: key,
          title: listed ? listed.title || t("work.withheld") : t("work"),
          children: listing.value && (
            <WorkPage
              key={key}
              context={context}
              operations={operations}
              project={projectId}
              id={opened.id}
              revision={opened.revision}
              listed={listed}
              claims={claims}
              onNewest={onNewest}
              onOpen={open}
              onTask={begin}
              onDocument={
                views?.openRelatedMaterial &&
                ((artifact, opener) => {
                  leave();
                  void openDocument(context, artifact, opener)?.catch(setFault);
                })
              }
              onQuote={
                composer &&
                ((work) => void composer.addReference(workQuote(work)))
              }
              linkTo={linkTo}
              t={t}
            />
          ),
        };
      }
    }
  }
  const shown = page();

  return (
    <RecordPanel
      label={t("title")}
      listPending={!listing.value && listing.error === undefined}
      header={<PanelHeader title={t("title")} />}
      view={`${part} ${search}`}
      onKeyDown={(event) => {
        if (reader.current) selectAllInReader(event, reader.current);
        // The passage is taken back first, then the material is left.
        if (
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          opened?.part !== "materials" ||
          !opened.passage ||
          !event.currentTarget.contains(event.target as Node)
        )
          return;
        event.preventDefault();
        const { id, revision, page } = opened;
        turn({
          part: "materials",
          id,
          revision: revision === material?.revision ? undefined : revision,
          page,
        });
      }}
      controls={
        <FilterBar
          label={t("title")}
          lists={
            <SegmentedControl
              aria-label={t("part.label")}
              value={part}
              onValueChange={(part) => {
                leave();
                places.show(part);
              }}
            >
              {PARTS.map((value) => (
                <SegmentedControl.Item
                  key={value}
                  value={value}
                  aria-label={
                    attention[value] > 0
                      ? t("part.attention", {
                          part: t(`part.${value}`),
                          count: attention[value],
                        })
                      : undefined
                  }
                >
                  {t(`part.${value}`)}
                  {attention[value] > 0 && (
                    <RecordMeta tone="warning">{attention[value]}</RecordMeta>
                  )}
                </SegmentedControl.Item>
              ))}
            </SegmentedControl>
          }
          search={
            <SearchField
              ref={field}
              aria-label={t(`search.${part}`)}
              placeholder={t(`search.${part}`)}
              clearLabel={t("common.clearSearch")}
              value={typed}
              onValueChange={setTyped}
              onKeyDown={(event) => {
                if (
                  event.key === "Enter" &&
                  !isImeKey(event.nativeEvent) &&
                  part === "materials" &&
                  search
                )
                  void contents.search(search);
              }}
            />
          }
          actions={records.length > 0 && addButton}
        />
      }
      opened={
        shown && {
          ...shown,
          row:
            places.row ?? (places.isWriting && !draft ? addClaim : undefined),
          backLabel: t("back"),
          onBack: () => {
            leave();
            places.back();
          },
        }
      }
      feedback={
        <>
          <Announcement>{said}</Announcement>
          <KeptStateNotice issues={[draftIssue]} t={t} />
          <SnapshotStatus
            snapshot={listing}
            failed={t("lists.failed")}
            explain={refusalText}
            t={t}
          />
          {!task && (
            <CommandStatus command={command} explain={refusalText} t={t} />
          )}
          {fault !== undefined && (
            <Notice status="danger">{failureText(fault, t)}</Notice>
          )}
          {dropped && !draft && (
            <Notice
              action={{
                label: t("draft.restore"),
                onClick: () => {
                  setDraft(dropped);
                  write();
                },
              }}
            >
              {t("draft.dropped")}
            </Notice>
          )}
          {replacing ? (
            <Notice title={t("draft.replacing")}>
              <SourceWords isReminder>{replacing.excerpt}</SourceWords>
            </Notice>
          ) : (
            draft &&
            part === "materials" &&
            !places.isWriting && (
              <Notice
                action={{ label: t("draft.goOn"), onClick: () => write() }}
              >
                {t("draft.citing")}
              </Notice>
            )
          )}
        </>
      }
    >
      {listing.value &&
        {
          materials: (
            <MaterialList
              locale={locale}
              materials={materials}
              search={search}
              contents={contents}
              reindexing={reindexing}
              addButton={addButton}
              onOpen={open}
              onClear={clearSearch}
              t={t}
            />
          ),
          claims: (
            <ClaimList
              claims={claims}
              draft={draft}
              search={search}
              addButton={addButton}
              onOpen={open}
              onDraft={write}
              onClear={clearSearch}
              t={t}
            />
          ),
          works: (
            <WorkList
              works={works}
              claims={claims}
              unread={unread}
              search={search}
              addButton={addButton}
              onOpen={open}
              onReload={listing.reload}
              isReloading={listing.loading}
              onClear={clearSearch}
              t={t}
            />
          ),
        }[part]}
      <DialogPresence>
        {task && (
          <TaskDialog
            task={task}
            reading={reading}
            materials={materials}
            claims={claims}
            context={context}
            projectId={projectId}
            command={command}
            finalFocus={finalFocus}
            locale={locale}
            onEnd={end}
            onClose={close}
            t={t}
          />
        )}
      </DialogPresence>
    </RecordPanel>
  );
}
