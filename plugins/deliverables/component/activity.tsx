import type { Translate } from "@flame/component-sdk";
import {
  Disclosure,
  EventHistory,
  type HistoryEvent,
  Metadata,
} from "@flame/ui";
import {
  choiceRanges,
  reviewSummary,
  revisionAssessments,
} from "./assessments";
import { assessmentChoices } from "./evidence";
import type { DocumentRead } from "./types";
import type { DeliverablesState } from "./useDeliverables";

type Props = {
  document: DocumentRead;
  state: DeliverablesState;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
};

export function RevisionActivity(props: Props) {
  return (
    <Disclosure summary={props.t("timeline.title")}>
      <Entries {...props} />
    </Disclosure>
  );
}

function Entries({ document, state, dateTime, t }: Props) {
  const { revision } = document;
  const selected = { id: revision.documentId, revision: revision.id };
  const compare =
    revision.parent && revision.format !== "pdf"
      ? () => state.open({ ...selected, changes: true })
      : undefined;
  const locale = dateTime.resolvedOptions().locale;
  const records: HistoryEvent[] = [
    {
      id: revision.id,
      at: revision.createdAt,
      title: t("operation." + revision.operation),
      onOpen: compare,
    },
  ];
  const assessments = revisionAssessments(document);
  const codes = new Map(
    assessmentChoices(
      assessments.filter((entry) => entry.kind === "render"),
      dateTime,
    ).map(({ value, code }) => [value, code]),
  );
  for (const evidence of assessments) {
    const review = evidence.kind === "review" ? evidence.review : undefined;
    const id = review?.renderId ?? evidence.id;
    const page = Number(review?.pages[0] ?? 1);
    records.push({
      id: evidence.id,
      at: evidence.createdAt,
      ...(review
        ? reviewSummary(review, locale, t)
        : { title: t("preview.ready"), status: codes.get(id) }),
      onOpen: () => state.open({ ...selected, render: { id, page } }),
    });
  }
  for (const thread of state.threads?.value?.entries ?? []) {
    if (thread.documentId !== selected.id) continue;
    const anchored = thread.anchor.revision === revision.id;
    for (const message of thread.messages) {
      if (!anchored && message.revision !== revision.id) continue;
      const object = thread.anchor.object;
      records.push({
        id: message.id,
        at: message.createdAt,
        title: t("comments.title"),
        status: t("comments.author." + message.author.origin),
        body: message.body,
        onOpen:
          anchored && object
            ? () => state.open({ ...selected, object })
            : compare,
      });
    }
  }
  for (const proposal of state.suggestions?.value?.entries ?? []) {
    if (proposal.documentId !== selected.id) continue;
    if (proposal.revision === revision.id) {
      records.push({
        id: proposal.id,
        at: proposal.createdAt,
        title: t("timeline.proposed"),
        body: proposal.note,
      });
      if (proposal.status !== "pending") {
        records.push({
          id: proposal.id + "-decision",
          at: proposal.settledAt,
          title:
            proposal.status === "dismissed"
              ? t("suggestions.dismissed")
              : t("suggestions.chosen", {
                  items: choiceRanges(proposal.chosen, locale),
                }),
          body: proposal.note,
        });
      }
    } else if (
      proposal.status === "adopted" &&
      proposal.publication?.revision === revision.id
    ) {
      records.push({
        id: proposal.id,
        at: revision.createdAt,
        title: t("timeline.saved", {
          items: choiceRanges(proposal.publication.choices, locale),
        }),
        body: proposal.note,
        onOpen: compare,
      });
    }
  }
  return (
    <>
      {(state.threads?.error || state.suggestions?.error) && (
        <Metadata>{t("annotations.incomplete")}</Metadata>
      )}
      <EventHistory
        label={t("timeline.title")}
        locale={locale}
        precision="second"
        events={records.sort((a, b) => a.at.localeCompare(b.at))}
      />
    </>
  );
}
