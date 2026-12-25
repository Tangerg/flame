import { useMemo } from "react";
import {
  contributionTopic,
  useRuntimeSnapshot,
  type SessionSummaryInput,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  Button,
  Disclosure,
  ListRow,
  Metadata,
  PanelSection,
  RecordGroup,
  RecordSummary,
  SkeletonList,
} from "@flame/ui";
import { CheckList, ExternalLink, githubChecks } from "./checks";
import { METHODS } from "./methods";
import {
  useOperations,
  type CheckoutTarget,
  type Operations,
} from "./operations";
import {
  addressText,
  pullAddress,
  pullName,
  type Reference,
} from "./references";
import { refusalText } from "./refusals";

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
  if (!context.sessionId || !projectId || !repository || !branch || !head)
    return null;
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
  const { projectId, head } = target;
  const { views } = context;
  return (
    <PanelSection title={t("task")}>
      <RecordGroup variant="list">
        <ListRow>
          <Disclosure>
            <Disclosure.Heading>
              <Disclosure.Trigger>
                <RecordSummary
                  title={review.title}
                  description={pullName(review)}
                />
                <Disclosure.Indicator />
              </Disclosure.Trigger>
              {views && (
                <Button
                  variant="tertiary"
                  size="sm"
                  onClick={(event) =>
                    views.open(
                      "github-reviews",
                      addressText({ projectId, opened: review }),
                      event.currentTarget,
                    )
                  }
                >
                  {t("task.open")}
                </Button>
              )}
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                <CheckoutChecks
                  context={context}
                  operations={operations}
                  review={review}
                  head={head}
                  t={t}
                />
                <Metadata>
                  <ExternalLink href={pullAddress(review)}>
                    {t("github.open")}
                  </ExternalLink>
                </Metadata>
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
        </ListRow>
      </RecordGroup>
    </PanelSection>
  );
}

function CheckoutChecks({
  context,
  operations,
  review: { repository },
  head,
  t,
}: {
  context: WorkbenchContext;
  operations: Operations;
  review: Reference;
  head: string;
  t: Translate;
}) {
  const { value, error } = useRuntimeSnapshot(context, [], (signal) =>
    operations.query(
      METHODS.checkRuns,
      { repository, ref: head, page: 1, limit: MAX_CHECKS },
      signal,
    ),
  );
  const checks = useMemo(
    () =>
      githubChecks(
        value?.checkRuns.filter(({ headSha }) => headSha === head) ?? [],
        t,
      ),
    [head, t, value],
  );
  if (error !== undefined)
    return <Metadata role="status">{refusalText(error, t)}</Metadata>;
  if (!value)
    return <SkeletonList variant="label" label={t("common.loading")} />;
  const isPartial =
    value.nextPage !== undefined || checks.length !== value.checkRuns.length;
  return (
    <>
      {checks.length > 0 && <CheckList checks={checks} t={t} />}
      {isPartial ? (
        <Metadata>{t("checks.partial")}</Metadata>
      ) : (
        checks.length === 0 && <Metadata>{t("checks.empty")}</Metadata>
      )}
    </>
  );
}
