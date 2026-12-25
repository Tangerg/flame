import type { Translate } from "@flame/component-sdk";
import { GitPullRequest } from "@flame/icons/react";
import {
  RecordButton,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  Skeleton,
} from "@flame/ui";
import type { Pull } from "./operations";
import {
  pullKey,
  pullName,
  referenceText,
  shortCommit,
  type Reference,
} from "./references";
import { refusalCode } from "./refusals";
import type { PullReading } from "./usePulls";

/** The state of a pull request, unless it is simply open. */
export function pullState({ draft, state, mergedAt }: Pull) {
  if (mergedAt) return "state.merged";
  if (state === "closed") return "state.closed";
  if (draft) return "state.draft";
}

export function PullList({
  links,
  pulls,
  onOpen,
  t,
}: {
  links: readonly Reference[];
  pulls: ReadonlyMap<string, PullReading> | undefined;
  onOpen(link: Reference, row: HTMLElement): void;
  t: Translate;
}) {
  return (
    <RecordGroup variant="list">
      {links.map((link) => (
        <RecordButton
          key={referenceText(link)}
          onClick={(event) => onOpen(link, event.currentTarget)}
        >
          <PullSummary link={link} reading={pulls?.get(pullKey(link))} t={t} />
        </RecordButton>
      ))}
    </RecordGroup>
  );
}

function PullSummary({
  link,
  reading,
  t,
}: {
  link: Reference;
  reading: PullReading | undefined;
  t: Translate;
}) {
  const { pull, error } = reading ?? {};
  const name = pullName(pull ?? link);
  const state = pull && pullState(pull);
  const known = [
    (pull || !reading) && name,
    pull?.author,
    link.revision && shortCommit(link.revision.split(":")[1]!),
    refusalCode(error) === "not_found" && t("pull.missing"),
  ].filter(Boolean);
  return (
    <RecordSummary
      icon={GitPullRequest}
      title={
        pull?.title ??
        (reading ? (
          name
        ) : (
          <Skeleton style={{ width: "16rem", height: "1em" }} />
        ))
      }
      status={state && <RecordMeta>{t(state)}</RecordMeta>}
      description={
        known.length > 0 && (
          <RecordMeta>
            {known.map((word) => (
              <span key={String(word)}>{word}</span>
            ))}
          </RecordMeta>
        )
      }
    />
  );
}
