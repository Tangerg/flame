import { useLayoutEffect, useRef, useState } from "react";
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
  Icon,
  Notice,
  PanelHeader,
  RecordPanel,
  type Passage,
  useFocusReturn,
} from "@flame/ui";
import { addressText, recordKey, type Address, type Opened } from "./address";
import { ClaimEditor } from "./claimEditor";
import { ClaimList } from "./claimList";
import { ClaimPage } from "./claimPage";
import { MAX_QUOTES, withQuote, type Draft } from "./draft";
import { MaterialList } from "./materialList";
import { MaterialPage } from "./materialPage";
import { openDocument, useOperations } from "./operations";
import { PartsBar } from "./partsBar";
import { citationOf, evidencePlace, linesText } from "./passages";
import { claimQuote, passageQuote, workQuote } from "./quotes";
import { refusalRemedy, refusalText } from "./refusals";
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
  const { materials, claims, works, unread } = listing.value ?? NOTHING;
  const drafting = useDraft(context, operations, projectId, materials);
  const { draft, dropped } = drafting;
  const places = usePlaces(address, onAddress, draft !== undefined);
  const { part, opened, replacing } = places;
  // An answer that got lost is looked up later, from wherever the reader is then.
  const latest = useRef({ places, draft });
  useLayoutEffect(() => {
    latest.current = { places, draft };
  });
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
  const [task, setTask] = useState<Task>();
  const [said, setSaid] = useState("");
  const [fault, setFault] = useContextState<unknown>(context);
  const { openedFrom, finalFocus } = useFocusReturn();
  const field = useRef<HTMLInputElement>(null);
  const reader = useRef<HTMLDivElement>(null);
  const statement = useRef<HTMLTextAreaElement>(null);
  const addClaim = useRef<HTMLButtonElement>(null);
  const search = typed.trim();
  const remedy = refusalRemedy(context, t);
  const linkTo = (opened: Opened) =>
    views?.reference(
      context.component.componentId,
      addressText({ projectId, opened }),
    );

  /** Turns to something else, so what was said about the last thing goes. */
  function leave() {
    command.leave();
    setFault(undefined);
    drafting.forgetDropped();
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
    if (kind === "added") {
      places.open({ part: "materials", id });
    } else if (kind === "accepted") {
      places.settle({ part: "works", id });
    } else if (kind === "moved" || kind === "deleted") {
      places.back();
    } else if (opened?.part === "materials") {
      places.turn({ part: "materials", id, page: opened.page });
    }
  }
  function clearSearch() {
    setTyped("");
    field.current?.focus();
  }
  function goOnWith(next: Draft) {
    drafting.replace(next);
    write();
  }
  function drop() {
    leave();
    drafting.drop();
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
        const { places, draft } = latest.current;
        const isAtForm = places.isWriting && draft === submitted;
        drafting.accepted(submitted, revision);
        setSaid(t("said.concluded"));
        if (isAwaited || isAtForm) places.settle({ part: "claims", id });
      },
    );
  }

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
    if (places.isWriting) {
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
              drafting.change(change);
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
    }
    if (!opened) return;
    const key = recordKey(opened.part, opened.id);
    const onNewest = () => turn({ part: opened.part, id: opened.id });
    switch (opened.part) {
      case "materials": {
        const revision = opened.revision ?? material?.revision;
        const select = (passage?: Passage) =>
          turn({
            part: "materials",
            id: opened.id,
            revision:
              passage || revision !== material?.revision ? revision : undefined,
            page: opened.page,
            passage,
          });
        return {
          id: key,
          reader: {
            source: reader,
            clearSelection: opened.passage ? select : undefined,
          },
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
              onPassageChange={select}
              citing={replacing ? "replace" : draft ? "add" : "conclude"}
              canCite={(quote) =>
                !draft ||
                withQuote(draft, quote, replacing).quotes.length <= MAX_QUOTES
              }
              onTurn={turn}
              onCite={(quote) => {
                drafting.cite(quote, replacing);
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
      }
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
              onRevise={goOnWith}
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
      default:
        return opened satisfies never;
    }
  }
  const shown = page();

  return (
    <RecordPanel
      label={t("title")}
      listPending={!listing.value && listing.error === undefined}
      header={<PanelHeader title={t("title")} />}
      view={`${part} ${search}`}
      controls={
        <PartsBar
          part={part}
          claims={claims}
          works={works}
          onPart={(next) => {
            leave();
            places.show(next);
          }}
          field={field}
          typed={typed}
          onTyped={setTyped}
          onSearch={() => {
            if (part === "materials" && search) void contents.search(search);
          }}
          action={records.length > 0 && addButton}
          t={t}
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
          <KeptStateNotice issues={[drafting.issue]} t={t} />
          <SnapshotStatus
            snapshot={listing}
            failed={t("lists.failed")}
            explain={refusalText}
            t={t}
          />
          {!task && (
            <CommandStatus
              command={command}
              explain={refusalText}
              remedy={remedy}
              t={t}
            />
          )}
          {fault !== undefined && (
            <Notice status="danger">{failureText(fault, t)}</Notice>
          )}
          {dropped && (
            <Notice
              action={{
                label: t("draft.restore"),
                onClick: () => goOnWith(dropped),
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
              remedy={remedy}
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
            remedy={remedy}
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
