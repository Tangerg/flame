import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import { DiffStat, Disclosure, Markdown, RecordMeta } from "@flame/ui";
import { layout } from "@flame/ui/tokens.stylex";
import { ExternalLink } from "./checks";
import type { Pull, Version } from "./operations";
import { pullState } from "./pullList";
import {
  pullAddress,
  pullName,
  shortCommit,
  type Reference,
} from "./references";

const SPACED = { display: "grid", gap: layout.controlGap };
const ABOUT = {
  display: "flex",
  flexWrap: "wrap",
  alignItems: "center",
  justifyContent: "space-between",
  gap: layout.contentGap,
} as const;

/** What the pull request is, before any review of it. */
export function About({
  pull,
  reference,
  selected,
  children,
  t,
}: {
  pull: Pull | undefined;
  reference: Reference;
  selected: Version | undefined;
  /** What is set for the review as a whole. */
  children: ReactNode;
  t: Translate;
}) {
  const state = pull && pullState(pull);
  // The figures are those of the newest commits.
  const counted =
    pull?.changedFiles !== undefined &&
    (!selected || selected.headSha === pull.head.sha);
  return (
    <div style={SPACED}>
      <div style={ABOUT}>
        <RecordMeta>
          <ExternalLink href={pull?.url ?? pullAddress(reference)}>
            {pullName(pull ?? reference)}
          </ExternalLink>
          {pull && <span>{pull.author}</span>}
          {state && <span>{t(state)}</span>}
          {selected && <span>{shortCommit(selected.headSha)}</span>}
          {counted && (
            <span>
              {t("files", { count: Number(pull.changedFiles) })}{" "}
              <DiffStat
                added={Number(pull.additions ?? 0)}
                removed={Number(pull.deletions ?? 0)}
              />
            </span>
          )}
        </RecordMeta>
        {children}
      </div>
      {pull?.body.trim() && (
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("description")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              <Markdown size="sm" breaks html>
                {pull.body}
              </Markdown>
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      )}
    </div>
  );
}
