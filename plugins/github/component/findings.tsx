import {
  codeLabels,
  type ComposerReference,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  ButtonPrimitive,
  CodeBlock,
  Disclosure,
  Facts,
  Link,
  Markdown,
  Metadata,
  PanelSection,
  RecordGroup,
  RecordMeta,
  type Fact,
} from "@flame/ui";
import { layout } from "@flame/ui/tokens.stylex";
import type { Decision, Finding, Rechecked, Version, Work } from "./operations";
import { QuotableRow } from "./quotableRow";
import { findingQuote, recheckQuote } from "./quotes";
import { shortCommit } from "./references";

// Installed component bundles use host UI styles without StyleX compilation.
const FOOT = {
  display: "flex",
  flexWrap: "wrap",
  alignItems: "center",
  justifyContent: "space-between",
  gap: layout.controlGap,
} as const;

/** What the review came to. A finding met again after new commits is still there, not accepted. */
export const decisionWord = ({ disposition }: Decision, isRecheck: boolean) =>
  isRecheck && disposition === "accepted"
    ? "decided.remains"
    : `decided.${disposition}`;

interface FindingsProps {
  work: Work;
  selected: Version;
  /** Another change to this review has to end first. */
  busy: boolean;
  onDecide(finding: Finding, opener: HTMLElement): void;
  onQuote?(reference: ComposerReference): void;
  t: Translate;
}

export function Findings({
  onRecord,
  onShow,
  ...review
}: FindingsProps & {
  onRecord(opener: HTMLElement): void;
  /** Leads to its line, as long as the changes can be read. */
  onShow?(finding: Finding): void;
}) {
  const { work, selected, onQuote, t } = review;
  return (
    <PanelSection
      title={t("findings")}
      actions={
        <Button
          variant="tertiary"
          size="sm"
          onClick={(event) => onRecord(event.currentTarget)}
        >
          {t("finding.record")}
        </Button>
      }
    >
      {work.findings.length > 0 ? (
        <RecordGroup variant="list">
          {work.findings.map((finding) => (
            <FindingRow
              key={finding.id}
              {...review}
              finding={finding}
              decision={finding.decisions.at(-1)}
              onShow={onShow}
              onQuote={
                onQuote &&
                (() => onQuote(findingQuote(work, selected, finding)))
              }
            />
          ))}
        </RecordGroup>
      ) : (
        <Metadata>{t("findings.empty")}</Metadata>
      )}
    </PanelSection>
  );
}

/** What the version before this one left to look at again. */
export function EarlierFindings(review: FindingsProps) {
  const { work, selected, onQuote, t } = review;
  const { recheck } = selected;
  if (work.needsRecheck.length === 0) return null;
  const shaOf = (finding: Finding, id: string | undefined) => {
    const version = work.versions.find((version) => version.id === id);
    return finding.side === "LEFT" ? version?.baseSha : version?.headSha;
  };
  return (
    <PanelSection
      title={t("earlier")}
      description={
        recheck?.status === "pending"
          ? t("earlier.pending")
          : recheck?.findingsPartial && t("earlier.partial")
      }
    >
      <RecordGroup variant="list">
        {work.needsRecheck.map((finding) => {
          const result = recheck?.findings.find(
            (result) => result.finding === finding.id,
          );
          const commits = [
            shaOf(finding, result?.sourceRevision),
            shaOf(finding, selected.id),
          ];
          return (
            <FindingRow
              key={finding.id}
              {...review}
              isRecheck
              finding={finding}
              before={finding.decisions.at(-1)}
              decision={result?.decisions?.at(-1)}
              since={result}
              commits={commits
                .map((sha) => sha && shortCommit(sha))
                .join(" → ")}
              onDecide={result && review.onDecide}
              onQuote={
                onQuote &&
                (() => onQuote(recheckQuote(work, selected, finding, result)))
              }
            />
          );
        })}
      </RecordGroup>
    </PanelSection>
  );
}

function FindingRow({
  finding,
  before,
  decision,
  isRecheck = false,
  since,
  commits,
  busy,
  onDecide,
  onShow,
  onQuote,
  t,
}: Pick<FindingsProps, "busy" | "t"> & {
  finding: Finding;
  /** What was decided on the version it was found in. */
  before?: Decision;
  decision: Decision | undefined;
  isRecheck?: boolean;
  /** What became of the file between the two commits. */
  since?: Rechecked;
  commits?: string;
  onDecide?: FindingsProps["onDecide"];
  onShow?(finding: Finding): void;
  onQuote?(): void;
}) {
  const { summary, path, line, side } = finding;
  const place = `${path}:${line}`;
  const words = (made: Decision | undefined, isRecheck: boolean) =>
    made && `${t(decisionWord(made, isRecheck))} · ${made.reason}`;
  const facts: Fact[] = [
    [t("fact.before"), words(before, false)],
    [t("fact.decision"), words(decision, isRecheck)],
  ];
  return (
    <QuotableRow
      head={
        <Markdown size="sm" breaks>
          {summary}
        </Markdown>
      }
      onQuote={onQuote}
      t={t}
    >
      <div style={FOOT}>
        <RecordMeta>
          {onShow ? (
            <Link render={<ButtonPrimitive onClick={() => onShow(finding)} />}>
              {place}
            </Link>
          ) : (
            <span>{place}</span>
          )}
          {side === "LEFT" && <span>{t("side.LEFT")}</span>}
          {since && !since.patch && <span>{t(`since.${since.status}`)}</span>}
        </RecordMeta>
        {onDecide && (
          <Button
            variant={decision ? "ghost" : "tertiary"}
            size="sm"
            disabled={busy}
            focusableWhenDisabled
            onClick={(event) => onDecide(finding, event.currentTarget)}
          >
            {t(decision ? "decide.change" : "decide")}
          </Button>
        )}
      </div>
      {facts.some(([, value]) => value) && (
        <Facts layout="rows" values={facts} />
      )}
      {since?.patch && (
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t(`since.${since.status}`)}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              <CodeBlock
                label={path}
                caption={commits}
                language="diff"
                labels={codeLabels(t)}
              >
                {since.patch}
              </CodeBlock>
              {since.patchTruncated && <Metadata>{t("output.cut")}</Metadata>}
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      )}
    </QuotableRow>
  );
}
