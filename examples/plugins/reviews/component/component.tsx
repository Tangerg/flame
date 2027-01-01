import { useMemo, useState } from "react";
import {
  Button,
  EmptyState,
  Metadata,
  Panel,
  PanelTitle,
  RecordBody,
  RecordGroup,
  Select,
  Toolbar,
} from "@flame/ui";
import {
  bindOperations,
  contributionTopic,
  mutationSettlementIsUnknown,
  useCommands,
  useContextState,
  useRuntimeSnapshot,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  analyzerPoint,
  analyzeMethod,
  listMethod,
  updateMethod,
  reviewStatuses,
} from "./board.generated";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "./methods.generated";

type Review = MethodOutputs[typeof listMethod]["reviews"][number];
type Analysis = MethodOutputs[typeof analyzeMethod];
type UpdateResult = MethodOutputs[typeof updateMethod];
type Status = MethodInputs[typeof updateMethod]["status"];

const statusLabels = { open: "Open", resolved: "Resolved" } satisfies Record<
  Status,
  string
>;
const statusOptions = reviewStatuses.map((value) => ({
  value,
  label: statusLabels[value],
}));

/** Whether an analyzer is enabled for reviews of this status. */
async function findAnalyzers(
  { component, runtime }: WorkbenchContext,
  reviewStatus: Status,
  signal: AbortSignal,
): Promise<{ available: boolean; error?: unknown }> {
  const { installationId, release } = component;
  try {
    const { matches } = await runtime.bindings.point(
      {
        owner: { installationId, release },
        pointId: analyzerPoint,
        target: { scope: "installation", reference: installationId },
        attributes: { reviewStatus },
      },
      signal,
    );
    return { available: matches.length > 0 };
  } catch (error) {
    return { available: false, error };
  }
}

function resultMessage({ type }: UpdateResult) {
  if (type === "updated") return "Status saved.";
  return type === "revisionConflict"
    ? "The review changed after you read it. Inspect the current revision before submitting another change."
    : `The change was refused: ${type}.`;
}

function failureMessage(error: unknown) {
  return error instanceof Error
    ? error.message
    : "The operation could not be completed.";
}

export function Board({ context }: { context: WorkbenchContext }) {
  const operations = useMemo(() => {
    if (!context.binding) {
      throw new Error("Reviews requires its declared callable contribution");
    }
    return bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      { scope: "installation", reference: context.binding.installationId },
    );
  }, [context]);
  const inspection = useRuntimeSnapshot(
    context,
    [contributionTopic(context), { name: "bindings" }],
    async (signal) => {
      const { reviews } = await operations.query(listMethod, {}, signal);
      const [first] = reviews;
      const analyzers =
        first && (await findAnalyzers(context, first.status, signal));
      return { reviews, analyzers };
    },
  );
  const { loading, reload } = inspection;
  const { reviews = [], analyzers } = inspection.value ?? {};
  const [status, setStatus] = useState<Status>("resolved");
  const [message, setMessage] = useContextState<string>(context);
  const [lookupError, setLookupError] = useContextState<{
    key: string;
    text: string;
  }>(context);
  const [analysis, setAnalysis] = useContextState<Analysis>(context);
  const [analyzing, setAnalyzing] = useState(false);
  const commands = useCommands(context, operations, [updateMethod]);
  const locked = analyzing || commands.length > 0;
  const analyzed = reviews.find(
    ({ id, revision }) =>
      id === analysis?.review.id &&
      String(revision) === String(analysis.review.revision),
  );

  async function follow(key: string, answer: Promise<UpdateResult>) {
    setMessage(undefined);
    setLookupError(undefined);
    let result: UpdateResult;
    try {
      result = await answer;
    } catch (error) {
      const text = failureMessage(error);
      if (mutationSettlementIsUnknown(error)) {
        setLookupError({ key, text });
      } else {
        setMessage(`The change failed: ${text}`);
      }
      return;
    }
    if (context.signal.aborted) return;
    setAnalysis(undefined);
    setMessage(resultMessage(result));
    if (result.type !== "updated") reload();
  }

  function change({ id, revision: expectedRevision }: Review) {
    const command = operations.command(updateMethod, {
      id,
      expectedRevision,
      status,
    });
    void follow(command.idempotencyKey, command);
  }

  function analyze() {
    setAnalyzing(true);
    operations
      .query(analyzeMethod, {})
      .then(setAnalysis, (error: unknown) =>
        setMessage(`Analysis failed: ${failureMessage(error)}`),
      )
      .finally(() => setAnalyzing(false));
  }

  return (
    <Panel label="Reviews">
      <Toolbar label="Review actions">
        <PanelTitle>Reviews</PanelTitle>
        <Button
          disabled={loading || analyzing}
          onClick={reload}
          variant="ghost"
        >
          Refresh
        </Button>
        {analyzers?.available && (
          <Button
            disabled={loading || locked}
            onClick={analyze}
            variant="ghost"
          >
            Analyze
          </Button>
        )}
      </Toolbar>
      {loading && <p role="status">Reading current reviews…</p>}
      {inspection.error !== undefined && (
        <p role="alert">
          The current review could not be read:{" "}
          {failureMessage(inspection.error)}
        </p>
      )}
      {message && <p role="status">{message}</p>}
      {analyzers?.error !== undefined && (
        <p role="alert">
          Analyzer actions could not be resolved:{" "}
          {failureMessage(analyzers.error)}
        </p>
      )}
      {commands.map(
        (command) =>
          command.state === "recoverable" && (
            <Toolbar
              key={command.idempotencyKey}
              label="Original command recovery"
            >
              <Metadata>Command: {command.idempotencyKey}</Metadata>
              {lookupError?.key === command.idempotencyKey && (
                <p role="alert">{lookupError.text}</p>
              )}
              <Button
                disabled={analyzing}
                onClick={() =>
                  void follow(command.idempotencyKey, command.recover())
                }
                variant="ghost"
              >
                Check original outcome
              </Button>
            </Toolbar>
          ),
      )}
      <RecordGroup aria-label="Current reviews">
        {!loading && !reviews.length && (
          <EmptyState
            title="No reviews"
            sub="Refresh to read the current owner."
          />
        )}
        {reviews.map((review) => (
          <section key={review.id} aria-label={review.title}>
            <RecordBody>{review.title}</RecordBody>
            <Metadata>
              {review.status} · Revision {String(review.revision)} · {review.id}
            </Metadata>
            <Toolbar label={`Change ${review.title}`}>
              <Select
                aria-label="New status"
                disabled={locked}
                value={status}
                onValueChange={(value) => {
                  const selected = reviewStatuses.find(
                    (status) => status === value,
                  );
                  if (selected !== undefined) setStatus(selected);
                }}
                options={statusOptions}
              />
              <Button
                disabled={locked || loading || review.status === status}
                onClick={() => change(review)}
                variant="ghost"
              >
                Save status
              </Button>
            </Toolbar>
          </section>
        ))}
      </RecordGroup>
      {analysis && analyzed && (
        <section aria-label="Analyzer findings">
          <h2>Findings for revision {String(analysis.review.revision)}</h2>
          {!analysis.findings.length && <p>No applicable findings.</p>}
          <ul>
            {analysis.findings.map((finding, index) => (
              <li key={`${finding.code}/${index}`}>
                <RecordBody>{finding.message}</RecordBody>
                <Metadata>
                  {finding.code} · {finding.reviewId} · Revision{" "}
                  {String(finding.revision)}
                </Metadata>
              </li>
            ))}
          </ul>
        </section>
      )}
    </Panel>
  );
}
