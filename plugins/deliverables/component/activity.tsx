import type { Translate } from "@flame/component-sdk";
import {
  Button,
  Disclosure,
  Metadata,
  RecordBody,
  RecordGroup,
} from "@flame/ui";
import { formatTimestamp } from "./archive";
import type { DocumentRead } from "./types";
import type { DeliverablesState } from "./useDeliverables";

type Entry = {
  key: string;
  at: string;
  title: string;
  body?: string;
  open?: () => void;
};

type Props = {
  document: DocumentRead;
  state: DeliverablesState;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
};

export function RevisionActivity(props: Props) {
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {props.t("timeline.title")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <Entries {...props} />
        </Disclosure.Body>
      </Disclosure.Content>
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
  const records: Entry[] = [
    {
      key: revision.id,
      at: revision.createdAt,
      title: t("operation." + revision.operation),
      open: compare,
    },
  ];
  for (const evidence of document.assessments) {
    if (
      evidence.revision !== revision.id ||
      evidence.sourceSha256 !== revision.sha256
    )
      continue;
    const review = evidence.kind === "review" ? evidence.review : undefined;
    const id = review?.renderId ?? evidence.id;
    const page = Number(review?.pages[0] ?? 1);
    records.push({
      key: evidence.id,
      at: evidence.createdAt,
      title: review
        ? [
            t("origin." + review.reviewer.origin),
            t("review." + review.verdict),
            review.pages.join(", "),
          ].join(" · ")
        : t("preview.renderChoice"),
      body: id.slice(0, 12),
      open: () => state.open({ ...selected, render: { id, page } }),
    });
  }
  for (const thread of state.threads?.value?.entries ?? []) {
    if (thread.documentId !== selected.id) continue;
    const anchored = thread.anchor.revision === revision.id;
    for (const message of thread.messages) {
      if (!anchored && message.revision !== revision.id) continue;
      const object = thread.anchor.object;
      records.push({
        key: message.id,
        at: message.createdAt,
        title: [
          t("comments.title"),
          t("comments.author." + message.author.origin),
        ].join(" · "),
        body: message.body,
        open:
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
        key: proposal.id,
        at: proposal.createdAt,
        title: t("timeline.proposed"),
        body: proposal.note,
      });
      if (proposal.status !== "pending")
        records.push({
          key: proposal.id + "-decision",
          at: proposal.settledAt,
          title:
            proposal.status === "dismissed"
              ? t("suggestions.dismissed")
              : t("suggestions.chosen", {
                  items: proposal.chosen
                    .map((index) => Number(index) + 1)
                    .join(", "),
                }),
          body: proposal.note,
        });
    } else if (
      proposal.status === "adopted" &&
      proposal.publication?.revision === revision.id
    ) {
      records.push({
        key: proposal.id,
        at: revision.createdAt,
        title: t("timeline.saved", {
          items: proposal.publication.choices
            .map((index) => Number(index) + 1)
            .join(", "),
        }),
        body: proposal.note,
        open: compare,
      });
    }
  }
  return (
    <>
      {(state.threads?.error || state.suggestions?.error) && (
        <Metadata>{t("annotations.incomplete")}</Metadata>
      )}
      {records
        .sort((a, b) => a.at.localeCompare(b.at))
        .map((entry) => (
          <RecordGroup key={entry.key}>
            <Metadata>{formatTimestamp(entry.at, dateTime)}</Metadata>
            {entry.open ? (
              <Button variant="ghost" onClick={entry.open}>
                {entry.title}
              </Button>
            ) : (
              <bdi>{entry.title}</bdi>
            )}
            {entry.body && <RecordBody>{entry.body}</RecordBody>}
          </RecordGroup>
        ))}
    </>
  );
}
