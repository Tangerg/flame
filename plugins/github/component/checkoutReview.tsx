import {
  contributionTopic,
  useRuntimeSnapshot,
  type SessionSummaryInput,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { GitPullRequest } from "@flame/icons/react";
import { GlanceRow } from "@flame/ui";
import { githubChecks } from "./checks";
import { METHODS } from "./methods";
import {
  useOperations,
  type CheckoutTarget,
  type Operations,
} from "./operations";
import { addressText, pullName, type Reference } from "./references";

const MAX_CHECKS = 32;

function githubRepository(address: string | undefined): string | undefined {
  if (!address) return;
  const url = URL.parse(address);
  if (url?.hostname !== "github.com" || url.username || url.password) return;
  if (url.port && !(url.protocol === "ssh:" && url.port === "22")) return;
  const path = url.pathname.replace(/\.git\/?$/i, "").replace(/\/$/, "");
  if (/^\/[\w.-]+\/[\w.-]+$/u.test(path)) return path.slice(1);
}

/** The saved pull request that the task's checkout belongs to. */
export function CheckoutReview({
  context,
  checkout,
  t,
}: {
  context: WorkbenchContext;
  checkout: SessionSummaryInput["checkout"];
  t: Translate;
}) {
  const projectId = context.project?.id;
  const repository = githubRepository(checkout?.upstreamUrl);
  const branch = checkout?.upstreamBranch;
  const head = checkout?.head;
  if (!context.sessionId || !projectId || !repository || !branch || !head) {
    return null;
  }
  const target = { projectId, repository, branch, head };
  return (
    <MatchedReview
      key={JSON.stringify(target)}
      context={context}
      target={target}
      t={t}
    />
  );
}

function MatchedReview({
  context,
  target,
  t,
}: {
  context: WorkbenchContext;
  target: CheckoutTarget;
  t: Translate;
}) {
  const operations = useOperations(context);
  const { value, error } = useRuntimeSnapshot(
    context,
    [contributionTopic(context)],
    (signal) => operations.query(METHODS.checkout, target, signal),
  );
  // A summary only adds what is certain.
  const review = error === undefined ? value?.review : undefined;
  if (!review) return null;
  return (
    <ReviewRow
      context={context}
      operations={operations}
      review={review}
      target={target}
      t={t}
    />
  );
}

function ReviewRow({
  context,
  operations,
  review,
  target: { projectId, head },
  t,
}: {
  context: WorkbenchContext;
  operations: Operations;
  review: Reference & { title: string };
  target: CheckoutTarget;
  t: Translate;
}) {
  const { views } = context;
  const { repository, number, title } = review;
  const { value } = useRuntimeSnapshot(context, [], (signal) =>
    operations.query(
      METHODS.checkRuns,
      { repository, ref: head, page: 1, limit: MAX_CHECKS },
      signal,
    ),
  );
  const failing = githubChecks(
    value?.checkRuns.filter(({ headSha }) => headSha === head) ?? [],
    t,
  ).some(({ standing }) => standing === "failed");
  return (
    <GlanceRow
      icon={GitPullRequest}
      tone={failing ? "danger" : undefined}
      label={<bdi>{title}</bdi>}
      title={`${title}\n${pullName(review)}`}
      meta={failing ? t("task.failing") : `#${number}`}
      onPress={
        views &&
        ((origin) =>
          views.open(
            "github-reviews",
            addressText({ projectId, opened: review }),
            origin,
          ))
      }
    />
  );
}
