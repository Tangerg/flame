import { useEffect, useMemo, useState } from "react";
import {
  bindOperations,
  failureText,
  useContextState,
  contributionTopic,
  watchRuntimeTopics,
  type WorkbenchContext,
  type SessionSummaryInput,
  type useTranslator,
} from "@flame/component-sdk";
import {
  Disclosure,
  Metadata,
  PanelSection,
  RecordBody,
  RecordGroup,
  ListRow,
  SkeletonList,
} from "@flame/ui";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";

const read = "flame.github/checkout-review.v1";
const checks = "flame.github/list-check-runs.v1";
type Target = MethodInputs[typeof read];
type Match = NonNullable<MethodOutputs[typeof read]["review"]>;
type CheckPage = MethodOutputs[typeof checks];
type Operations = ReturnType<
  typeof bindOperations<MethodInputs, MethodOutputs>
>;
type Translation = ReturnType<typeof useTranslator>;

function githubRepository(address: string | undefined): string | undefined {
  if (!address) return;
  const url = URL.parse(address);
  if (url?.hostname !== "github.com" || url.username || url.password) return;
  if (url.port && !(url.protocol === "ssh:" && url.port === "22")) return;
  const path = url.pathname.replace(/\.git\/?$/i, "").replace(/\/$/, "");
  if (/^\/[\w.-]+\/[\w.-]+$/u.test(path)) return path.slice(1);
}

export function CheckoutReview({
  context,
  checkout,
  t,
}: {
  context: WorkbenchContext;
  checkout: SessionSummaryInput["checkout"];
  t: Translation;
}) {
  const projectId = context.project?.id;
  const repository = githubRepository(checkout?.upstreamUrl);
  const branch = checkout?.upstreamBranch;
  const head = checkout?.head;
  const target = useMemo(
    () =>
      projectId && repository && branch && head
        ? { projectId, repository, branch, head }
        : undefined,
    [projectId, repository, branch, head],
  );
  if (!context.sessionId || !target) return null;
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
  target: Target;
  t: Translation;
}) {
  const operations = useMemo(() => {
    if (!context.binding)
      throw new Error("Checkout reviews require their own contribution");
    return bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      { scope: "installation", reference: context.binding.installationId },
    );
  }, [context]);
  const [review, setReview] = useContextState<Match>(context);
  useEffect(() => {
    const watching = new AbortController();
    let reading: AbortController | undefined;
    const refresh = () => {
      reading?.abort();
      reading = new AbortController();
      const signal = AbortSignal.any([reading.signal, context.signal]);
      void operations.query(read, target, signal).then(
        (result) => {
          if (!signal.aborted) setReview(result.review);
        },
        () => {
          if (!signal.aborted) setReview(undefined);
        },
      );
    };
    void context
      .track((signal) =>
        watchRuntimeTopics(
          context.runtime,
          { topics: [contributionTopic(context)] },
          AbortSignal.any([signal, watching.signal]),
          refresh,
        ),
      )
      .catch(() => {
        if (!watching.signal.aborted) setReview(undefined);
      });
    return () => {
      watching.abort();
      reading?.abort();
    };
  }, [context, operations, setReview, target]);

  if (!review) return null;
  const reference = `${review.repository} #${review.number}`;
  return (
    <PanelSection title={t("taskReview")}>
      <RecordGroup variant="list">
        <ListRow>
          <Disclosure>
            <Disclosure.Heading>
              <Disclosure.Trigger>
                {`#${review.number} ${review.title}`}
                <Disclosure.Indicator />
              </Disclosure.Trigger>
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                <Metadata>
                  <a
                    className="underline"
                    href={`https://github.com/${review.repository}/pull/${review.number}`}
                  >
                    {reference}
                  </a>
                </Metadata>
                <CheckoutChecks
                  operations={operations}
                  review={review}
                  head={target.head}
                  t={t}
                />
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
        </ListRow>
      </RecordGroup>
    </PanelSection>
  );
}

function CheckoutChecks({
  operations,
  review,
  head,
  t,
}: {
  operations: Operations;
  review: Match;
  head: string;
  t: Translation;
}) {
  const [page, setPage] = useState<CheckPage>();
  const [error, setError] = useState<unknown>();
  const { repository } = review;
  useEffect(() => {
    const request = new AbortController();
    const signal = request.signal;
    void operations
      .query(checks, { repository, ref: head, page: 1, limit: 32 }, signal)
      .then(
        (result) => {
          if (!signal.aborted) setPage(result);
        },
        (cause) => {
          if (!signal.aborted) setError(cause);
        },
      );
    return () => request.abort();
  }, [head, operations, repository]);

  if (error !== undefined)
    return <Metadata role="status">{failureText(error, t)}</Metadata>;
  if (!page)
    return <SkeletonList variant="label" label={t("common.loading")} />;
  const rows = page.checkRuns.filter((check) => check.headSha === head);
  const partial =
    page.nextPage !== undefined || rows.length !== page.checkRuns.length;
  return (
    <>
      {rows.length > 0 && (
        <RecordGroup aria-label={t("checks")}>
          {rows.map((check) => (
            <RecordBody key={String(check.id)}>
              {check.name} · {check.conclusion ?? check.status}
            </RecordBody>
          ))}
        </RecordGroup>
      )}
      {partial && <Metadata>{t("checksPartial")}</Metadata>}
      {!partial && rows.length === 0 && <Metadata>{t("checksEmpty")}</Metadata>}
    </>
  );
}
