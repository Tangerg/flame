import type { ComposerReference } from "@flame/component-sdk";
import type { Comment, Finding, Rechecked, Version, Work } from "./operations";
import { shortCommit } from "./references";

// The agent reads these texts, so they stay in English and name exact commits.

const tipOf = ({ side }: Finding, version: Version) =>
  side === "LEFT" ? version.baseSha : version.headSha;

export function findingQuote(
  { repository, number }: Work,
  selected: Version,
  finding: Finding,
): ComposerReference {
  const { path, side, line, summary } = finding;
  const tip = tipOf(finding, selected);
  const source = side === "LEFT" ? repository : selected.headRepository;
  return {
    label: `${path}:${line} · ${shortCommit(tip)}`,
    text: `Pull request ${repository} #${number}, reviewed revision ${selected.id}. Read ${source} at commit ${tip}, file ${path}, side ${side}, line ${line}. Finding: ${summary}`,
  };
}

export function recheckQuote(
  { repository, number, versions }: Work,
  selected: Version,
  finding: Finding,
  result: Rechecked | undefined,
): ComposerReference {
  const { path, side, line, summary, decisions } = finding;
  const { recheck } = selected;
  const sourceId = result?.sourceRevision ?? recheck?.previousRevision;
  const source = versions.find(({ id }) => id === sourceId);
  const from = source && tipOf(finding, source);
  const to = tipOf(finding, selected);
  const original = decisions.at(-1);
  return {
    label: `${path} · ${shortCommit(to)}`,
    text: [
      `Recheck finding from pull request ${repository} #${number}, side ${side}, file ${path}, original line ${line}.`,
      `Original commit ${from ?? sourceId ?? "unavailable"}. Selected commit ${to}. Finding: ${summary}`,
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
  };
}

export const commentQuote = (
  { repository, number }: Work,
  { id, author, body, url, updatedAt, receivedAtRevision }: Comment,
): ComposerReference => ({
  label: `#${number} · ${author}`,
  text: `Continue review of ${repository} #${number} at ${receivedAtRevision}. Discussion comment ${id} observed at version ${updatedAt}: ${url}\n${body}`,
});
