import { useRef, useState } from "react";
import {
  CommandStatus,
  SnapshotStatus,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { GitPullRequest, Plus } from "@flame/icons/react";
import {
  Announcement,
  Button,
  DialogPresence,
  EmptyState,
  Icon,
  isFindKey,
  Notice,
  PanelHeader,
  RecordPanel,
  Toolbar,
  useFocusReturn,
  type ReviewReader,
} from "@flame/ui";
import { AddDialog } from "./addDialog";
import { useOperations } from "./operations";
import { PullList } from "./pullList";
import { PullReview } from "./pullReview";
import {
  pullKey,
  pullName,
  addressText,
  type Address,
  type Reference,
} from "./references";
import { refusalCode, refusalRemedy, refusalText } from "./refusals";
import type { Part } from "./reviewToolbar";
import { useLinks } from "./useLinks";
import { usePulls } from "./usePulls";

export function ProjectReviews({
  context,
  address: { projectId, opened },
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
  const operations = useOperations(context);
  const links = useLinks(context, operations, projectId);
  const listed = usePulls(context, operations, links.links);
  const own = usePulls(context, operations, opened ? [opened] : []);
  const reader = useRef<ReviewReader>(null);
  const [adding, setAdding] = useState(false);
  const [said, setSaid] = useState("");
  const { openedFrom, finalFocus } = useFocusReturn();

  const key = opened && pullKey(opened);
  // Belongs to the pull request it names, which a link may replace.
  const [visit, setVisit] = useState<{
    of: string;
    row?: HTMLElement;
    part: Part;
  }>();
  const { row, part } =
    visit && visit.of === key
      ? visit
      : { row: undefined, part: "overview" as const };
  const pull = key
    ? (own.value?.get(key)?.pull ?? listed.value?.get(key)?.pull)
    : undefined;

  function open(reference: Reference, row?: HTMLElement) {
    links.command.leave();
    setSaid("");
    setVisit({ of: pullKey(reference), row, part: "overview" });
    onAddress({ projectId, opened: reference });
  }

  function askForMore(opener: HTMLElement) {
    links.command.leave();
    openedFrom(opener);
    setAdding(true);
  }

  const remedy = refusalRemedy(context, t);
  const unread = [...(listed.value?.values() ?? [])].find(
    ({ error }) => error !== undefined && refusalCode(error) !== "not_found",
  )?.error;
  const addButton = (
    <Button
      variant="primary"
      onClick={(event) => askForMore(event.currentTarget)}
    >
      <Icon glyph={Plus} size="sm" /> {t("add")}
    </Button>
  );

  return (
    <RecordPanel
      label={t("title")}
      header={<PanelHeader title={t("title")} />}
      edgeToEdge={opened && (part === "changes" || "controls")}
      onKeyDown={(event) => {
        if (
          part !== "changes" ||
          event.defaultPrevented ||
          !isFindKey(event.nativeEvent)
        ) {
          return;
        }
        event.preventDefault();
        reader.current?.find?.();
      }}
      controls={
        links.links.length > 0 && (
          <Toolbar label={t("title")} actions={addButton}>
            {null}
          </Toolbar>
        )
      }
      opened={
        opened && {
          id: pullKey(opened),
          row,
          title: pull?.title ?? pullName(opened),
          view: part,
          backLabel: t("back"),
          onBack: () => onAddress({ projectId }),
          children: (
            <PullReview
              key={pullKey(opened)}
              projectId={projectId}
              context={context}
              operations={operations}
              links={links}
              reference={opened}
              pull={pull}
              part={part}
              reader={reader}
              onPart={(part) => setVisit({ of: pullKey(opened), row, part })}
              onVersion={(revision) =>
                onAddress({ projectId, opened: { ...opened, revision } })
              }
              onRemove={() =>
                void links.remove(opened, () => {
                  setSaid(t("removed"));
                  onAddress({ projectId });
                })
              }
              address={(revision) =>
                context.views?.reference(
                  context.component.componentId,
                  addressText({ projectId, opened: { ...opened, revision } }),
                )
              }
              locale={locale}
              t={t}
            />
          ),
        }
      }
      feedback={
        <>
          <Announcement>{said}</Announcement>
          {!adding && part !== "changes" && (
            <CommandStatus
              command={links.command}
              explain={refusalText}
              t={t}
            />
          )}
        </>
      }
    >
      <SnapshotStatus
        snapshot={links.reading}
        failed={t("list.failed")}
        explain={refusalText}
        t={t}
      />
      {unread !== undefined && (
        <Notice
          status="danger"
          title={t("pulls.failed")}
          action={
            remedy(unread) ?? {
              label: t("common.retry"),
              onClick: listed.reload,
              isPending: listed.loading,
            }
          }
        >
          {refusalText(unread, t)}
        </Notice>
      )}
      {links.reading.value &&
        (links.links.length > 0 ? (
          <PullList
            links={links.links}
            pulls={listed.value}
            onOpen={open}
            t={t}
          />
        ) : (
          <EmptyState
            icon={GitPullRequest}
            title={t("list.empty")}
            sub={t("list.emptyHint")}
            action={addButton}
          />
        ))}
      <DialogPresence>
        {adding && (
          <AddDialog
            operations={operations}
            links={links}
            remedy={remedy}
            finalFocus={finalFocus}
            onAdded={(reference) => {
              setAdding(false);
              open(reference);
            }}
            onClose={() => {
              links.command.leave();
              setAdding(false);
            }}
            t={t}
          />
        )}
      </DialogPresence>
    </RecordPanel>
  );
}
