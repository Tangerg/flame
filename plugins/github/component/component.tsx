import * as stylex from "@stylexjs/stylex";
import {
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import {
  bindOperations,
  failureText,
  mutationSettlementIsUnknown,
  useTranslator,
  watchRuntimeTopics,
  type ComponentContext,
  type PluginComponentProps,
  type SessionSummaryInput,
} from "@flame/component-sdk";
import type { MutationPromise } from "@flame/runtime-client";
import { compareJSONNumbers } from "@frame/sdk/json";
import {
  Button,
  FormActions,
  FormField,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  RecordBody,
  RecordGroup,
  Select,
  TextArea,
  vocab,
  Input,
  ListBox,
} from "@flame/ui";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { ProjectCheckEvidence, ReviewPatch } from "./reviewEvidence";
import { CheckoutReview } from "./checkoutReview";
import {
  parseReviewReference,
  ProjectReviewLinks,
  reviewReference,
} from "./reviewLinks";

export { GitHubIssueDeliveries } from "./issueDelivery";

const catalogs = { en, zh, "zh-TW": zhTW, de, es, fr, ja, ko };
const read = "flame.github/review-work.v1";
const update = "flame.github/update-review-work.v1";
const publish = "flame.github/submit-pull-request-review.v1";
type Target = MethodInputs[typeof read];
type Work = MethodOutputs[typeof read];
type Change = MethodInputs[typeof update];
type Finding = Work["findings"][number];
type Disposition = NonNullable<Change["decision"]>["disposition"];
type Translation = ReturnType<typeof useTranslator>;

function newerWork(current: Work | undefined, observed: Work): Work {
  return current && compareJSONNumbers(current.version, observed.version) > 0
    ? current
    : observed;
}

export function GitHubTaskReview({
  context,
  input,
  locale,
}: PluginComponentProps<SessionSummaryInput>) {
  const t = useTranslator(catalogs, locale);
  return <CheckoutReview context={context} checkout={input?.checkout} t={t} />;
}

export function GitHubReviews({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const [project, setProject] = useState("");
  useEffect(() => context.views?.subscribeTarget(setProject), [context.views]);

  return (
    <Panel label={t("title")} header={<PanelTitle>{t("title")}</PanelTitle>}>
      {project ? (
        <ProjectReviews
          key={project}
          project={project}
          context={context}
          t={t}
        />
      ) : (
        <p role="status">{t("linksProject")}</p>
      )}
    </Panel>
  );
}

function ProjectReviews({
  project,
  context,
  t,
}: {
  project: string;
  context: ComponentContext;
  t: Translation;
}) {
  const [address, setAddress] = useState("");
  const [target, setTarget] = useState<Target>();
  const selected = parseReviewReference(address.trim());

  return (
    <>
      <ProjectReviewLinks
        projectId={project}
        context={context}
        t={t}
        openReview={(reference) => {
          setAddress(reviewReference(reference));
          setTarget(reference);
        }}
      />
      <PanelSection title={t("open")}>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (selected) setTarget(selected);
          }}
        >
          <FormField label={t("address")}>
            <Input
              value={address}
              placeholder="owner/repo#42"
              onChange={(event) => setAddress(event.target.value)}
            />
          </FormField>
          <FormActions label={t("open")}>
            <Button type="submit" disabled={!selected} variant="ghost">
              {t("open")}
            </Button>
          </FormActions>
        </form>
      </PanelSection>
      {target && (
        <Review
          key={reviewReference(target)}
          target={target}
          context={context}
          t={t}
        />
      )}
    </>
  );
}

function Review({
  target,
  context,
  t,
}: {
  target: Target;
  context: ComponentContext;
  t: Translation;
}) {
  const operations = useMemo(() => {
    if (!context.binding)
      throw new Error("GitHub Reviews requires its own contribution");
    return bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      { scope: "installation", reference: context.binding.installationId },
    );
  }, [context]);
  const [state, setState] = useState<Work>();
  const [revision, setRevision] = useState(target.revision);
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [readError, setReadError] = useState<string>();
  const [writeError, setWriteError] = useState<string>();
  const [message, setMessage] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [recover, setRecover] = useState<() => void>();
  const selected = state?.selected;
  const recheck = selected?.recheck;
  const stale = selected && selected.headSha !== state.currentHead;
  useEffect(() => {
    const watching = new AbortController();
    let reading: AbortController | undefined;
    let pinned = revision;
    const refresh = () => {
      reading?.abort();
      reading = new AbortController();
      const signal = reading.signal;
      setReadError(undefined);
      setLoading(true);
      void operations.query(read, { ...target, revision: pinned }, signal).then(
        (result) => {
          if (signal.aborted) return;
          pinned ??= result.selected?.id;
          setState((current) => newerWork(current, result));
          setLoading(false);
        },
        (error) => {
          if (signal.aborted) return;
          setReadError(failureText(error));
          setLoading(false);
        },
      );
    };
    void context
      .track(() =>
        watchRuntimeTopics(
          context.runtime,
          { topics: ["plugins.dataChanged"] },
          AbortSignal.any([watching.signal, context.signal]),
          refresh,
        ),
      )
      .catch((error) => {
        if (watching.signal.aborted) return;
        if (reading) setReadError(failureText(error));
        else refresh();
      });
    return () => {
      watching.abort();
      reading?.abort();
    };
  }, [context, operations, revision, target]);

  async function apply<T>(
    command: MutationPromise<T>,
    accept: (value: T) => void,
  ) {
    setBusy(true);
    setWriteError(undefined);
    setRecover(undefined);
    try {
      accept(await command);
    } catch (error) {
      setWriteError(failureText(error));
      if (mutationSettlementIsUnknown(error))
        setRecover(() => () => {
          void apply(command.retry(), accept);
        });
    } finally {
      setBusy(false);
    }
  }
  const change = (
    input: Pick<Change, "finding" | "decision" | "follow" | "revision">,
  ) => {
    if (!state || busy || loading || recover) return;
    void apply(
      operations.command(update, {
        ...target,
        ...input,
        expectedVersion: state.version,
      }),
      (value) => {
        setState((current) => newerWork(current, value));
        setRevision(value.selected?.id);
      },
    );
  };
  useSyncExternalStore(
    operations.subscribeCommands,
    operations.commandsVersion,
  );
  const publications = context.signal.aborted
    ? []
    : operations.commands(publish);
  const pendingPublications = publications.filter(
    (original) => original.state === "recoverable",
  );
  const recoverPublication = async (
    original: (typeof pendingPublications)[number],
  ) => {
    setBusy(true);
    setWriteError(undefined);
    try {
      const receipt = await original.recover();
      setMessage(t("published", { id: String(receipt.id) }));
    } catch (error) {
      setWriteError(failureText(error));
    } finally {
      setBusy(false);
    }
  };
  const attach = (label: string, text: string) => {
    if (!context.composer?.addReference({ label, text }))
      setMessage(t("composerUnavailable"));
  };
  const link =
    selected &&
    context.views?.href(
      context.component.componentId,
      `${state.repository}#${state.number}@${selected.id}`,
    );

  return (
    <PanelSection
      title={selected?.title ?? `${target.repository} #${target.number}`}
    >
      {readError && <p role="alert">{readError}</p>}
      {writeError && <p role="alert">{writeError}</p>}
      {message && <p role="status">{message}</p>}
      {!state && !readError && <p role="status">{t("loading")}</p>}
      {state && (
        <>
          <FormActions label={t("revision")}>
            <Button
              disabled={busy || loading || !!recover}
              onClick={() => change({ revision: undefined })}
              variant="ghost"
            >
              {t("inspect")}
            </Button>
            {selected && (
              <>
                <Button
                  disabled={busy || loading || !!recover}
                  onClick={() => change({ revision: selected.id })}
                  variant="ghost"
                >
                  {t("checksRefresh")}
                </Button>
                <Button
                  disabled={busy || loading || !!recover}
                  onClick={() =>
                    change({ revision: selected.id, follow: !state.following })
                  }
                  variant="ghost"
                >
                  {t(state.following ? "pauseFollow" : "follow")}
                </Button>
              </>
            )}
            {recover && (
              <Button disabled={busy} onClick={recover} variant="ghost">
                {t("recover")}
              </Button>
            )}
            {link && <a href={link}>{t("revisionLink")}</a>}
          </FormActions>
          {state.following && <Metadata>{t("following")}</Metadata>}
          {state.followError && <p role="alert">{state.followError}</p>}
          {selected && (
            <>
              <Select
                value={selected.id}
                disabled={busy || loading}
                onValueChange={(value) => value !== null && setRevision(value)}
                items={state.versions.map(({ id, baseSha, headSha }) => ({
                  value: id,
                  label: `${baseSha.slice(0, 12)} → ${headSha.slice(0, 12)}`,
                }))}
              >
                <Select.Trigger aria-label={t("revision")}>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    {(option) => (
                      <ListBox.Item
                        id={option.value}
                        textValue={option.label}
                        disabled={option.disabled}
                      >
                        {option.label}
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                    )}
                  </ListBox>
                </Select.Popover>
              </Select>
              {stale && (
                <p role="status">
                  {t("stalePublish", { sha: state.currentHead.slice(0, 12) })}
                </p>
              )}
              {recheck && (
                <RecordGroup aria-label={t("localRecheck")}>
                  <Metadata>
                    {t("recheck." + recheck.status)}
                    {recheck.checkedHead && (
                      <>
                        {" "}
                        · <code>{recheck.checkedHead}</code>
                      </>
                    )}
                  </Metadata>
                  {recheck.diagnostic && (
                    <RecordBody>
                      <pre className="break-words whitespace-pre-wrap">
                        {recheck.diagnostic}
                      </pre>
                    </RecordBody>
                  )}
                </RecordGroup>
              )}
              {recheck?.project && (
                <ProjectCheckEvidence project={recheck.project} t={t} />
              )}
              <RecordGroup aria-label={t("checks")}>
                {state.checks.map((check) => (
                  <RecordBody key={String(check.id)}>
                    {check.name} · {check.conclusion ?? check.status}
                  </RecordBody>
                ))}
                {state.checksPartial && (
                  <Metadata>{t("checksPartial")}</Metadata>
                )}
              </RecordGroup>
              <FindingForm
                key={selected.id}
                t={t}
                disabled={busy || loading || !!recover}
                record={(finding) => change({ finding, revision: selected.id })}
              />
              <RecordGroup aria-label={t("findings")}>
                {state.findings.map((finding) => (
                  <FindingRow
                    key={finding.id}
                    finding={finding}
                    t={t}
                    disabled={busy || loading || !!recover}
                    decide={(disposition, reason) =>
                      change({
                        revision: selected.id,
                        decision: { finding: finding.id, disposition, reason },
                      })
                    }
                    ask={() => {
                      const tip =
                        finding.side === "LEFT"
                          ? selected.baseSha
                          : selected.headSha;
                      const repository =
                        finding.side === "LEFT"
                          ? state.repository
                          : selected.headRepository;
                      attach(
                        `${finding.path}:${finding.line} · ${tip.slice(0, 12)}`,
                        `Pull request ${state.repository} #${state.number}, reviewed revision ${selected.id}. Read ${repository} at commit ${tip}, file ${finding.path}, side ${finding.side}, line ${finding.line}. Finding: ${finding.summary}`,
                      );
                    }}
                  />
                ))}
              </RecordGroup>
              {(state.needsRecheck.length > 0 || recheck?.findingsPartial) && (
                <RecordGroup aria-label={t("recheck")}>
                  <Metadata>{t("recheck")}</Metadata>
                  {state.needsRecheck.map((finding) => {
                    const result = recheck?.findings.find(
                      (value) => value.finding === finding.id,
                    );
                    const sourceId =
                      result?.sourceRevision ?? recheck?.previousRevision;
                    const source = state.versions.find(
                      ({ id }) => id === sourceId,
                    );
                    const from =
                      finding.side === "LEFT"
                        ? source?.baseSha
                        : source?.headSha;
                    const to =
                      finding.side === "LEFT"
                        ? selected.baseSha
                        : selected.headSha;
                    const original = finding.decisions.at(-1);
                    return (
                      <FindingRow
                        key={selected.id + ":" + finding.id}
                        finding={{
                          ...finding,
                          decisions: result?.decisions ?? [],
                        }}
                        t={t}
                        disabled={busy || loading || !!recover}
                        resolve
                        decide={
                          result
                            ? (disposition, reason) =>
                                change({
                                  revision: selected.id,
                                  decision: {
                                    finding: finding.id,
                                    disposition,
                                    reason,
                                  },
                                })
                            : undefined
                        }
                        ask={() =>
                          attach(
                            `${finding.path} · ${to.slice(0, 12)}`,
                            [
                              `Recheck finding from pull request ${state.repository} #${state.number}, side ${finding.side}, file ${finding.path}, original line ${finding.line}.`,
                              `Original commit ${from ?? sourceId ?? "unavailable"}. Selected commit ${to}. Finding: ${finding.summary}`,
                              original &&
                                `Original decision: ${original.disposition}. ${original.reason}`,
                              result && `File comparison: ${result.status}.`,
                              result?.patch,
                              ...(recheck?.project?.checks ?? []).map(
                                ({ name, status }) => `${name}: ${status}`,
                              ),
                            ]
                              .filter(Boolean)
                              .join("\n"),
                          )
                        }
                      >
                        {original && (
                          <Metadata>
                            {t("originalDecision")} · {t(original.disposition)}{" "}
                            · {original.reason}
                          </Metadata>
                        )}
                        {result && (
                          <>
                            <Metadata>
                              {t("findingFile." + result.status)}
                              {from && (
                                <>
                                  {" "}
                                  ·{" "}
                                  <code>
                                    {from.slice(0, 12)} → {to.slice(0, 12)}
                                  </code>
                                </>
                              )}
                            </Metadata>
                            {result.patch && (
                              <ReviewPatch
                                patch={result.patch}
                                truncated={result.patchTruncated}
                                t={t}
                              />
                            )}
                          </>
                        )}
                      </FindingRow>
                    );
                  })}
                  {recheck?.findingsPartial && (
                    <Metadata>{t("findingsPartial")}</Metadata>
                  )}
                </RecordGroup>
              )}
              {!recover &&
                pendingPublications.map((original) => (
                  <Button
                    key={original.idempotencyKey}
                    disabled={busy}
                    onClick={() => void recoverPublication(original)}
                    variant="ghost"
                  >
                    {t("recover")}
                  </Button>
                ))}
              <PublishForm
                key={selected.id}
                t={t}
                body={drafts[selected.id] ?? ""}
                edit={(body) =>
                  setDrafts((current) => ({ ...current, [selected.id]: body }))
                }
                disabled={
                  busy ||
                  loading ||
                  !!readError ||
                  !!stale ||
                  !!recover ||
                  publications.length > 0
                }
                publishReview={(body) => {
                  if (
                    context.signal.aborted ||
                    operations.commands(publish).length > 0
                  )
                    return;
                  void apply(
                    operations.command(publish, {
                      repository: state.repository,
                      number: state.number,
                      commitId: selected.headSha,
                      event: "COMMENT",
                      body,
                    }),
                    (receipt) => {
                      setMessage(t("published", { id: String(receipt.id) }));
                      setDrafts((current) =>
                        current[selected.id]?.trim() === body
                          ? { ...current, [selected.id]: "" }
                          : current,
                      );
                    },
                  );
                }}
              />
            </>
          )}
          <RecordGroup aria-label={t("discussion")}>
            {state.discussion.map((comment) => (
              <RecordGroup
                key={`${comment.id}:${comment.updatedAt}:${comment.receivedAtRevision}`}
              >
                <Metadata>
                  {comment.author} · {comment.updatedAt}
                </Metadata>
                <RecordBody>{comment.body}</RecordBody>
                <Button
                  onClick={() =>
                    attach(
                      `#${state.number} · ${comment.author}`,
                      `Continue review of ${state.repository} #${state.number} at ${comment.receivedAtRevision}. Discussion comment ${comment.id} observed at version ${comment.updatedAt}: ${comment.url}\n${comment.body}`,
                    )
                  }
                  variant="ghost"
                >
                  {t("continue")}
                </Button>
              </RecordGroup>
            ))}
          </RecordGroup>
        </>
      )}
    </PanelSection>
  );
}

function FindingForm({
  t,
  disabled,
  record,
}: {
  t: Translation;
  disabled: boolean;
  record(finding: NonNullable<Change["finding"]>): void;
}) {
  const [path, setPath] = useState("");
  const [line, setLine] = useState("");
  const [summary, setSummary] = useState("");
  const [side, setSide] = useState<"LEFT" | "RIGHT">("RIGHT");
  const number = /^[1-9][0-9]*$/u.test(line.trim()) ? Number(line) : NaN;
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        if (path.trim() && Number.isSafeInteger(number) && summary.trim())
          record({
            path,
            side,
            line: number,
            summary: summary.trim(),
          });
      }}
    >
      <FormField label={t("path")}>
        <Input value={path} onChange={(event) => setPath(event.target.value)} />
      </FormField>
      <FormField label={t("line")}>
        <Input
          inputMode="numeric"
          value={line}
          onChange={(event) => setLine(event.target.value)}
        />
      </FormField>
      <Select
        value={side}
        onValueChange={(value) => value !== null && setSide(value)}
        items={[
          { value: "LEFT", label: t("base") },
          { value: "RIGHT", label: t("head") },
        ]}
      >
        <Select.Trigger aria-label={t("side")}>
          <Select.Value />
          <Select.Indicator />
        </Select.Trigger>
        <Select.Popover>
          <ListBox>
            {(option) => (
              <ListBox.Item
                id={option.value}
                textValue={option.label}
                disabled={option.disabled}
              >
                {option.label}
                <ListBox.ItemIndicator />
              </ListBox.Item>
            )}
          </ListBox>
        </Select.Popover>
      </Select>
      <FormField label={t("summary")}>
        <TextArea
          value={summary}
          onChange={(event) => setSummary(event.target.value)}
          {...stylex.props(vocab.autosize)}
        />
      </FormField>
      <FormActions label={t("record")}>
        <Button
          type="submit"
          disabled={
            disabled ||
            !path.trim() ||
            !Number.isSafeInteger(number) ||
            !summary.trim()
          }
          variant="ghost"
        >
          {t("record")}
        </Button>
      </FormActions>
    </form>
  );
}

function FindingRow({
  finding,
  disabled,
  decide,
  ask,
  t,
  resolve = false,
  children,
}: {
  finding: Finding;
  disabled: boolean;
  decide?(disposition: Disposition, reason: string): void;
  ask(): void;
  t: Translation;
  resolve?: boolean;
  children?: ReactNode;
}) {
  const [reason, setReason] = useState("");
  const decision = finding.decisions.at(-1);
  return (
    <RecordGroup>
      <Metadata>
        {finding.path}:{String(finding.line)} ·{" "}
        {t(finding.side === "LEFT" ? "base" : "head")}
      </Metadata>
      <RecordBody>{finding.summary}</RecordBody>
      {children}
      {decision && (
        <Metadata>
          {t(decision.disposition)} · {decision.reason}
        </Metadata>
      )}
      {decide && (
        <FormField label={t("reason")}>
          <Input
            value={reason}
            onChange={(event) => setReason(event.target.value)}
          />
        </FormField>
      )}
      <FormActions label={t("findings")}>
        {decide && (
          <>
            <Button
              disabled={disabled || !reason.trim()}
              onClick={() => decide("accepted", reason.trim())}
              variant="ghost"
            >
              {t(resolve ? "confirmFinding" : "accept")}
            </Button>
            {resolve && (
              <Button
                disabled={disabled || !reason.trim()}
                onClick={() => decide("resolved", reason.trim())}
                variant="ghost"
              >
                {t("resolveFinding")}
              </Button>
            )}
            <Button
              disabled={disabled || !reason.trim()}
              onClick={() => decide("deferred", reason.trim())}
              variant="ghost"
            >
              {t("defer")}
            </Button>
          </>
        )}
        <Button onClick={ask} variant="ghost">
          {t("ask")}
        </Button>
      </FormActions>
    </RecordGroup>
  );
}

function PublishForm({
  t,
  body,
  edit,
  disabled,
  publishReview,
}: {
  t: Translation;
  body: string;
  edit(body: string): void;
  disabled: boolean;
  publishReview(body: string): void;
}) {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        if (!disabled && body.trim()) publishReview(body.trim());
      }}
    >
      <FormField label={t("publishComment")}>
        <TextArea
          value={body}
          onChange={(event) => edit(event.target.value)}
          {...stylex.props(vocab.autosize)}
        />
      </FormField>
      <FormActions label={t("publish")}>
        <Button
          type="submit"
          disabled={disabled || !body.trim()}
          variant="ghost"
        >
          {t("publish")}
        </Button>
      </FormActions>
    </form>
  );
}

export { GitHubProjectTeam } from "./projectTeam";
